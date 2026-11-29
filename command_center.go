package main

import (
	"net/http"
	"sort"
	"time"
)

// Summaries deliberately exclude prompts, arguments, logs, credentials and
// confirmation tokens. The existing Jiv plan cards remain the control surface.
type taskSummary struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	State    string    `json:"state"`
	Progress int       `json:"progress"`
	Started  time.Time `json:"started"`
}

func commandTasks() []taskSummary {
	out := []taskSummary{}
	planMu.Lock()
	for _, p := range plans {
		pct := 0
		for _, st := range p.Steps {
			if st.State == "done" {
				pct += 100
			} else if st.State == "running" && st.Progress != nil {
				pct += min(99, max(0, *st.Progress))
			}
		}
		if len(p.Steps) > 0 {
			pct /= len(p.Steps)
		}
		out = append(out, taskSummary{p.ID, "Jiv plan", p.State, pct, p.Created})
	}
	planMu.Unlock()
	jobsMu.Lock()
	for _, j := range jobs {
		j.mu.Lock()
		state := "running"
		if j.done {
			state = "done"
			if j.err != "" {
				state = "failed"
			}
		}
		out = append(out, taskSummary{j.ID, j.Kind, state, j.progress, j.started})
		j.mu.Unlock()
	}
	jobsMu.Unlock()
	seen := map[string]bool{}
	for _, row := range out {
		seen[row.ID] = true
	}
	for _, row := range previousTasks() {
		if !seen[row.ID] {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ai := out[i].State == "running" || out[i].State == "waiting"
		aj := out[j].State == "running" || out[j].State == "waiting"
		if ai != aj {
			return ai
		}
		return out[i].Started.After(out[j].Started)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func registerCommandCenterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/command-center", func(w http.ResponseWriter, r *http.Request) {
		c := snapshotConfig()
		domains, tlsMissing := 0, 0
		for _, s := range c.Sites {
			if s == nil || s.Archived || s.Domain == "" {
				continue
			}
			domains++
			if !s.HTTPSActive {
				tlsMissing++
			}
		}
		writeJSON(w, 200, map[string]any{
			"tasks":                  commandTasks(),
			"ai_usage":               aiUsageSnapshot(),
			"servers":                len(c.Servers),
			"integrations":           len(c.Integrations),
			"ssh_connected":          sshS.connected(),
			"engine":                 dashboardEngine(&c),
			"domains":                domains,
			"tls_not_confirmed":      tlsMissing,
			"backup_enabled":         backupSettings(&c).Every != "off",
			"cloud_context_disabled": c.AINoContext,
			"version":                Version,
		})
	})
}
