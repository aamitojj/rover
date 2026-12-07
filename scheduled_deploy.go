package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type scheduledDeploy struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Draft      string `json:"draft"`
	Due        string `json:"due"`
	ArchiveSHA string `json:"archive_sha256"`
	TargetSHA  string `json:"target_sha256"`
	State      string `json:"state"`
	Error      string `json:"error,omitempty"`
}

var scheduleMu sync.Mutex
var scheduleActive = map[string]bool{}

const scheduleGrace = 15 * time.Minute

func schedulePath(slug string) (string, error) {
	if !validSlug(slug) {
		return "", errors.New("invalid project")
	}
	d, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "scheduled-deploys", slug+".json"), nil
}

// Caller holds scheduleMu. A persisted running record is never automatically
// replayed after a crash, because publication might have already succeeded.
func loadScheduled(slug string) (scheduledDeploy, error) {
	var s scheduledDeploy
	p, err := schedulePath(slug)
	if err != nil {
		return s, err
	}
	info, err := os.Lstat(p)
	if err != nil {
		return s, err
	}
	if !info.Mode().IsRegular() || info.Size() > 16<<10 {
		return s, errors.New("invalid schedule record")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, err
	}
	if s.Slug != slug || !deployIDRe.MatchString(s.Draft) || s.ID == "" {
		return s, errors.New("invalid scheduled draft")
	}
	return s, nil
}

func saveScheduled(s scheduledDeploy) error {
	p, err := schedulePath(s.Slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".schedule-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}

func scheduleTarget(c *Config, s *Site) (string, error) {
	if s == nil || s.Disabled || s.Archived || s.Locked {
		return "", errors.New("choose an active, unlocked project")
	}
	// Restrict initial scheduling to an explicitly assigned single target.
	// Never depend on whichever unrelated server is currently selected.
	if s.Server == "" || len(siteServerIDs(s)) != 1 {
		return "", errors.New("scheduled publication requires a single explicitly assigned server")
	}
	p := findServer(c, s.Server)
	if p == nil || (p.Kind != "thispc" && p.Engine != "lite") {
		return "", errors.New("scheduled publication currently supports This PC and Nginx Direct")
	}
	// The digest includes the live release and target profile; changes to
	// deployment settings invalidate the schedule rather than guessing intent.
	b, err := json.Marshal(struct {
		Site   *Site
		Server *ServerProfile
	}{s, p})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}

func scheduledArchive(slug, id string) (string, string, error) {
	if !deployIDRe.MatchString(id) {
		return "", "", errors.New("invalid draft ID")
	}
	dir, _, err := projectDir(slug)
	if err != nil {
		return "", "", err
	}
	projMu.Lock()
	defer projMu.Unlock()
	ix, err := readIndex(dir)
	if err != nil {
		return "", "", err
	}
	d := ix.find(id)
	if d == nil || d.Status != "draft" || d.File != id+".zip" {
		return "", "", errors.New("the approved draft is no longer available")
	}
	p := filepath.Join(dir, "deploys", d.File)
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxSiteBytes {
		return "", "", errors.New("draft archive unavailable or oversized")
	}
	sum, err := fileSHA256(p)
	return p, sum, err
}

func scheduleTimeState(due string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, due)
	if err != nil || now.After(t.Add(scheduleGrace)) {
		return "expired"
	}
	if now.Before(t) {
		return "waiting"
	}
	return "due"
}

func runScheduledDeploy(j *Job, s scheduledDeploy) error {
	return withSiteLock(s.Slug, func() error {
		c := snapshotConfig()
		target, err := scheduleTarget(&c, findSite(&c, s.Slug))
		if err != nil || target != s.TargetSHA {
			return errors.New("project, release or server settings changed; schedule again")
		}
		if scheduleTimeState(s.Due, time.Now()) != "due" {
			return errors.New("scheduled publication window expired")
		}
		path, sum, err := scheduledArchive(s.Slug, s.Draft)
		if err != nil || sum != s.ArchiveSHA {
			return errors.New("approved draft changed or was removed")
		}
		// Copy and hash the exact bytes that will be unpacked, not a mutable
		// original archive that might be replaced between validation and read.
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		tmp, err := os.CreateTemp("", "rover-schedule-*.zip")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		n, err := io.Copy(tmp, io.LimitReader(src, maxSiteBytes+1))
		if err := errors.Join(err, tmp.Close()); err != nil {
			return err
		}
		if n > maxSiteBytes {
			return errors.New("draft archive exceeds size limit")
		}
		sum, err = fileSHA256(tmp.Name())
		if err != nil || sum != s.ArchiveSHA {
			return errors.New("draft archive changed during copy")
		}
		entries, cleanup, err := zipEntries(tmp.Name())
		if err != nil {
			return err
		}
		defer cleanup()
		ws, err := newWorkspace(entries, "scheduled draft "+s.Draft)
		if err != nil {
			return err
		}
		defer ws.Close()
		if runChecks(ws).Counts["fail"] != 0 {
			return errors.New("static checks found failures; scheduled publication blocked")
		}
		c = snapshotConfig()
		target, err = scheduleTarget(&c, findSite(&c, s.Slug))
		if err != nil || target != s.TargetSHA {
			return errors.New("deployment target changed during validation")
		}
		// Normal deploy path archives the newly published snapshot and updates
		// current files; keep the approved source draft in history.
		j.Logf("Publishing the previously approved draft %s", s.Draft)
		return deployWorkspace(j, s.Slug, ws)
	})
}

func scheduledDeployTick(now time.Time) {
	c := snapshotConfig()
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	for _, site := range c.Sites {
		if site == nil {
			continue
		}
		s, err := loadScheduled(site.Slug)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Printf("Scheduled deploy %s unavailable: %v", site.Slug, err)
			continue
		}
		if s.State == "running" && !scheduleActive[s.Slug] {
			s.State, s.Error = "interrupted", "Rover stopped during publication; check the site and history before scheduling again"
			if err := saveScheduled(s); err != nil {
				log.Printf("Scheduled deploy status could not be saved: %v", err)
			}
			continue
		}
		if s.State != "queued" {
			continue
		}
		switch scheduleTimeState(s.Due, now) {
		case "waiting":
			continue
		case "expired":
			s.State, s.Error = "expired", "Rover missed the publication window; schedule again"
			if err := saveScheduled(s); err != nil {
				log.Printf("Scheduled deploy expiry could not be saved: %v", err)
			}
			continue
		}
		if anyJobRunning() {
			continue
		}
		s.State = "running"
		if err := saveScheduled(s); err != nil {
			log.Printf("Scheduled deploy could not be claimed: %v", err)
			continue
		}
		scheduleActive[s.Slug] = true
		newJob("scheduled deployment", func(j *Job) (err error) {
			defer func() {
				if v := recover(); v != nil {
					err = errors.New("scheduled deployment interrupted by an internal error")
				}
				scheduleMu.Lock()
				defer scheduleMu.Unlock()
				delete(scheduleActive, s.Slug)
				s.State = "done"
				if err != nil {
					s.State, s.Error = "failed", redact(err.Error(), false)
				}
				if e := saveScheduled(s); e != nil {
					err = errors.Join(err, fmt.Errorf("could not persist scheduled result: %w", e))
				}
			}()
			return runScheduledDeploy(j, s)
		})
		break
	}
}

func registerScheduledDeployRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{slug}/schedule", func(w http.ResponseWriter, r *http.Request) {
		scheduleMu.Lock()
		defer scheduleMu.Unlock()
		s, err := loadScheduled(r.PathValue("slug"))
		if errors.Is(err, os.ErrNotExist) {
			writeJSON(w, 200, map[string]any{"schedule": nil})
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"schedule": s})
	})
	mux.HandleFunc("POST /api/projects/{slug}/schedule", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Draft     string `json:"draft"`
			Due       string `json:"due"`
			Confirmed bool   `json:"confirmed"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		due, err := time.Parse(time.RFC3339, req.Due)
		now := time.Now()
		if !req.Confirmed || err != nil || due.Before(now.Add(time.Minute)) || due.After(now.AddDate(0, 0, 30)) {
			writeErr(w, errors.New("confirm a publication time between one minute and 30 days ahead"))
			return
		}
		slug := r.PathValue("slug")
		c := snapshotConfig()
		target, err := scheduleTarget(&c, findSite(&c, slug))
		if err != nil {
			writeErr(w, err)
			return
		}
		_, sum, err := scheduledArchive(slug, req.Draft)
		if err != nil {
			writeErr(w, err)
			return
		}
		scheduleMu.Lock()
		defer scheduleMu.Unlock()
		old, err := loadScheduled(slug)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			writeErr(w, err)
			return
		}
		if old.State == "queued" || old.State == "running" {
			writeErr(w, errors.New("cancel the existing queued schedule first, or wait for it to finish"))
			return
		}
		s := scheduledDeploy{ID: randHex(12), Slug: slug, Draft: req.Draft, Due: due.UTC().Format(time.RFC3339), ArchiveSHA: sum, TargetSHA: target, State: "queued"}
		if err := saveScheduled(s); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"schedule": s})
	})
	mux.HandleFunc("DELETE /api/projects/{slug}/schedule", func(w http.ResponseWriter, r *http.Request) {
		scheduleMu.Lock()
		defer scheduleMu.Unlock()
		s, err := loadScheduled(r.PathValue("slug"))
		if err != nil {
			writeErr(w, err)
			return
		}
		if s.State != "queued" {
			writeErr(w, errors.New("only a queued schedule can be cancelled"))
			return
		}
		s.State = "cancelled"
		if err := saveScheduled(s); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"schedule": s})
	})
}
