package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type contactMessage struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

var contactID = regexp.MustCompile(`^[a-f0-9]{24}$`)
var contactMu sync.Mutex
var contactRate = map[string]struct {
	Minute int64
	Count  int
}{}

func contactDir(slug string) (string, error) {
	if !validSlug(slug) {
		return "", errors.New("invalid project")
	}
	root, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "contact-inbox", slug), nil
}

func decodeContact(values url.Values) (contactMessage, error) {
	out := contactMessage{}
	allowed := map[string]bool{"name": true, "email": true, "subject": true, "message": true, "consent": true, "website": true}
	for k, v := range values {
		if !allowed[k] || len(v) != 1 || !utf8.ValidString(v[0]) || strings.ContainsRune(v[0], 0) {
			return out, errors.New("unsupported or repeated form field")
		}
	}
	out.Name = strings.TrimSpace(values.Get("name"))
	out.Email = strings.TrimSpace(values.Get("email"))
	out.Subject = strings.TrimSpace(values.Get("subject"))
	out.Message = strings.TrimSpace(values.Get("message"))
	if values.Get("consent") != "yes" || values.Get("website") != "" || len(out.Name) > 150 || len(out.Email) > 254 || len(out.Subject) > 200 || len(out.Message) > 4000 || out.Message == "" {
		return out, errors.New("invalid message, spam check or missing consent")
	}
	a, err := mail.ParseAddress(out.Email)
	if err != nil || a.Address != out.Email {
		return out, errors.New("enter a valid email address")
	}
	return out, nil
}

func handleLocalContact(w http.ResponseWriter, r *http.Request, slug string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/x-www-form-urlencoded" {
		http.Error(w, "Only text contact forms are supported", 415)
		return
	}
	// A browser posting from a different origin is not an intended client.
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "Cross-origin submission blocked", 403)
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 24<<10)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Message is too large or unreadable", 400)
		return
	}
	v, err := url.ParseQuery(string(b))
	if err != nil {
		http.Error(w, "Invalid message", 400)
		return
	}
	msg, err := decodeContact(v)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	contactMu.Lock()
	defer contactMu.Unlock()
	now := time.Now().UTC()
	rate := contactRate[slug]
	if rate.Minute != now.Unix()/60 {
		rate.Minute, rate.Count = now.Unix()/60, 0
	}
	if rate.Count >= 20 {
		http.Error(w, "Please try again later", 429)
		return
	}
	rate.Count++
	contactRate[slug] = rate
	msg.ID, msg.Time = randHex(12), now.Format(time.RFC3339)
	if err := storeContact(slug, msg); err != nil {
		http.Error(w, "Inbox unavailable; your message was not accepted", 503)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, "Thank you. Your contact message was received.")
}

// Caller holds contactMu. Records are DPAPI encrypted on Windows; other
// development platforms use 0600 files, matching Rover credential storage.
func storeContact(slug string, msg contactMessage) error {
	dir, err := contactDir(slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) >= 500 {
		return errors.New("contact inbox full")
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	enc, err := protectString(string(b))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, msg.ID+".msg"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(enc)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func readContacts(slug string) ([]contactMessage, error) {
	out := []contactMessage{}
	dir, err := contactDir(slug)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".msg") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() > 64<<10 {
			return nil, errors.New("unreadable inbox record")
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		clear, err := unprotectString(string(b))
		if err != nil {
			return nil, err
		}
		var msg contactMessage
		if err := json.Unmarshal([]byte(clear), &msg); err != nil {
			return nil, err
		}
		if !contactID.MatchString(msg.ID) || e.Name() != msg.ID+".msg" {
			return nil, errors.New("invalid inbox record ID")
		}
		out = append(out, msg)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out, nil
}

func contactLocal(s *Site) bool {
	if s == nil || s.Archived {
		return false
	}
	for _, id := range siteServerIDs(s) {
		if id == thisPCID {
			return true
		}
	}
	return false
}

func registerContactRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/analytics/{slug}/inbox", func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		c := snapshotConfig()
		s := findSite(&c, slug)
		if s == nil {
			writeErr(w, errors.New("unknown project"))
			return
		}
		contactMu.Lock()
		defer contactMu.Unlock()
		rows, err := readContacts(slug)
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"enabled": s.ContactForms, "supported": contactLocal(s), "messages": rows, "storage": secretStorageNote})
	})
	mux.HandleFunc("POST /api/analytics/{slug}/inbox", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled   bool `json:"enabled"`
			Confirmed bool `json:"confirmed"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		if !req.Confirmed {
			writeErr(w, errors.New("confirm the contact collection setting"))
			return
		}
		if err := withConfig(func(c *Config) error {
			s := findSite(c, r.PathValue("slug"))
			if s == nil || (req.Enabled && !contactLocal(s)) {
				return errors.New("contact collection is supported only on This PC hosting")
			}
			s.ContactForms = req.Enabled
			return nil
		}); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("DELETE /api/analytics/{slug}/inbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		slug, id := r.PathValue("slug"), r.PathValue("id")
		c := snapshotConfig()
		if findSite(&c, slug) == nil || !contactID.MatchString(id) {
			writeErr(w, errors.New("unknown project or contact message"))
			return
		}
		dir, err := contactDir(slug)
		if err != nil {
			writeErr(w, err)
			return
		}
		contactMu.Lock()
		defer contactMu.Unlock()
		if err := os.Remove(filepath.Join(dir, id+".msg")); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("DELETE /api/analytics/{slug}/inbox", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Confirmed bool `json:"confirmed"`
		}
		if err := readJSON(r, &req); err != nil || !req.Confirmed {
			writeErr(w, errors.New("confirm permanent removal of contact messages"))
			return
		}
		slug := r.PathValue("slug")
		c := snapshotConfig()
		if findSite(&c, slug) == nil {
			writeErr(w, errors.New("unknown project"))
			return
		}
		dir, err := contactDir(slug)
		if err != nil {
			writeErr(w, err)
			return
		}
		contactMu.Lock()
		defer contactMu.Unlock()
		if err := os.RemoveAll(dir); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
