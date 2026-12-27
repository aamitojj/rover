package main

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

const jivPoolPrefix = "pool:"

type jivPoolView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Model     string    `json:"model"`
	KeyHint   string    `json:"key_hint"`
	Consent   bool      `json:"consent"`
	RetryAt   time.Time `json:"retry_at,omitempty"`
	Available bool      `json:"available"`
}

func poolIDs(c *Config) []string {
	var ids []string
	for id, cn := range c.AIConns {
		if strings.HasPrefix(id, jivPoolPrefix) && cn != nil {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func poolTargets(c *Config) []*aiTarget {
	var out []*aiTarget
	seen := map[string]bool{}
	if cn := c.AIConns["openrouter"]; cn != nil {
		seen[secret(cn.Key)] = true
	}
	for _, id := range poolIDs(c) {
		cn := c.AIConns[id]
		if !cn.Consent || !freeCloudModel("openrouter", cn.Model) || !freeAvailable(id) {
			continue
		}
		key := secret(cn.Key)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, &aiTarget{
			Label: cn.Name, Company: "OpenRouter", Cloud: true, Model: cn.Model, ConnID: id,
			Adapter: &openAIAdapter{name: "OpenRouter", base: "https://openrouter.ai/api/v1", key: key, freeOnly: true, extra: map[string]string{"X-Title": "Rover"}},
		})
	}
	return out
}

func registerJivPoolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/jiv/pool", func(w http.ResponseWriter, r *http.Request) {
		c := snapshotConfig()
		out := []jivPoolView{}
		for _, id := range poolIDs(&c) {
			cn := c.AIConns[id]
			freeCooldown.Lock()
			retry := freeCooldown.until[id]
			freeCooldown.Unlock()
			out = append(out, jivPoolView{ID: id, Name: cn.Name, Model: cn.Model, KeyHint: cn.KeyHint, Consent: cn.Consent, RetryAt: retry, Available: cn.Consent && freeAvailable(id)})
		}
		writeJSON(w, 200, out)
	})
	mux.HandleFunc("POST /api/jiv/pool", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string `json:"name"`
			Key     string `json:"key"`
			Model   string `json:"model"`
			Consent bool   `json:"consent"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		req.Name, req.Key, req.Model = strings.TrimSpace(req.Name), strings.TrimSpace(req.Key), strings.TrimSpace(req.Model)
		if !req.Consent || req.Name == "" || len(req.Name) > 80 || len(req.Key) < 12 || len(req.Key) > 512 || !modelNameRe.MatchString(req.Model) || !freeCloudModel("openrouter", req.Model) {
			writeErr(w, errors.New("enter a name, authorised API key, explicit :free model and consent"))
			return
		}
		enc, err := protectString(req.Key)
		if err != nil {
			writeErr(w, err)
			return
		}
		id := jivPoolPrefix + randHex(8)
		err = withConfig(func(c *Config) error {
			if len(poolIDs(c)) >= 8 {
				return errors.New("maximum eight additional profiles")
			}
			for k, cn := range c.AIConns {
				if cn != nil && (k == "openrouter" || strings.HasPrefix(k, jivPoolPrefix)) && secretEqual(secret(cn.Key), req.Key) {
					return errors.New("this API key is already connected")
				}
			}
			if c.AIConns == nil {
				c.AIConns = map[string]*AIConn{}
			}
			c.AIConns[id] = &AIConn{Name: req.Name, Key: enc, KeyHint: keyHint(req.Key), Model: req.Model, Consent: true}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"id": id})
	})
	mux.HandleFunc("DELETE /api/jiv/pool/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !strings.HasPrefix(id, jivPoolPrefix) {
			writeErr(w, errors.New("invalid pool profile"))
			return
		}
		if err := withConfig(func(c *Config) error {
			delete(c.AIConns, id)
			return nil
		}); err != nil {
			writeErr(w, err)
			return
		}
		freeCooldown.Lock()
		delete(freeCooldown.until, id)
		freeCooldown.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
