package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"time"
)

// Only explicitly free OpenRouter model IDs may be routed automatically.
// Gemini and Groq keys do not establish whether the account is billable.
func freeCloudModel(provider, model string) bool {
	return provider == "openrouter" && strings.HasSuffix(model, ":free") && len(model) > len(":free")
}

var freeCooldown = struct {
	sync.Mutex
	until map[string]time.Time
}{until: map[string]time.Time{}}

var freeSlots = struct {
	sync.Mutex
	busy map[string]bool
}{busy: map[string]bool{}}

func claimFreeSlot(t *aiTarget) (func(), bool) {
	key := "local"
	if t.Cloud {
		key = "cloud:" + t.ConnID
	}
	freeSlots.Lock()
	defer freeSlots.Unlock()
	if freeSlots.busy[key] {
		return nil, false
	}
	freeSlots.busy[key] = true
	return func() {
		freeSlots.Lock()
		delete(freeSlots.busy, key)
		freeSlots.Unlock()
	}, true
}

func freeAvailable(key string) bool {
	freeCooldown.Lock()
	defer freeCooldown.Unlock()
	return !time.Now().Before(freeCooldown.until[key])
}

func freePause(key string, err error) bool {
	var ae *AIError
	if !errors.As(err, &ae) {
		return false
	}
	var delay time.Duration
	switch ae.Kind {
	case "quota":
		delay = 24 * time.Hour
	case "rate":
		delay = 5 * time.Minute
	case "overloaded", "network":
		delay = time.Minute
	case "auth", "bad_request":
		delay = 10 * time.Minute
	default:
		return false
	}
	freeCooldown.Lock()
	freeCooldown.until[key] = time.Now().Add(delay)
	freeCooldown.Unlock()
	return true
}

func freeTargets(ctx context.Context, c *Config) []*aiTarget {
	var out []*aiTarget
	if cn := c.AIConns["openrouter"]; cn != nil && cn.Consent && freeCloudModel("openrouter", cn.Model) && freeAvailable("openrouter") {
		if t, err := resolveTarget(ctx, "openrouter", cn.Model); err == nil {
			if adapter, ok := t.Adapter.(*openAIAdapter); ok {
				adapter.freeOnly = true
				out = append(out, t)
			}
		}
	}
	out = append(out, poolTargets(c)...)
	if freeAvailable("local:ollama") {
		if model := installedFreeOllama(ctx); model != "" {
			out = append(out, &aiTarget{
				Label: "Ollama", Company: "this PC", Model: model, ConnID: "local:ollama",
				Adapter: &openAIAdapter{name: "Ollama", base: "http://127.0.0.1:11434/v1"},
			})
		}
	}
	return out
}

// A localhost API is not proof of local inference. Ollama also exposes cloud
// models on its local API; only use installed, non-remote entries in strict mode.
type freeOllamaModel struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	RemoteHost  string `json:"remote_host"`
	RemoteModel string `json:"remote_model"`
}

func chooseFreeOllama(models []freeOllamaModel) string {
	best := ""
	for _, m := range models {
		name := strings.ToLower(m.Name)
		if m.Size <= 0 || m.RemoteHost != "" || m.RemoteModel != "" || strings.Contains(name, "cloud") || m.Name == "" {
			continue
		}
		if m.Name == "qwen2.5-coder:3b" {
			return m.Name
		}
		if best == "" {
			best = m.Name
		}
	}
	return best
}

func installedFreeOllama(ctx context.Context) string {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	r, err := aiDo(probe, "Ollama", "GET", "http://127.0.0.1:11434/api/tags", nil, nil)
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	var data struct {
		Models []freeOllamaModel `json:"models"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&data) != nil {
		return ""
	}
	return chooseFreeOllama(data.Models)
}

// Local inference can be much slower than cloud inference, especially on CPU.
// Keep each attempt bounded while allowing slow local models to finish.
func freeAttemptTimeout(cloud bool) time.Duration {
	if cloud {
		return 45 * time.Second
	}
	return 5 * time.Minute
}

// Buffer each attempt: a failed response never emits stale tool proposals
// or mixes two different providers' partial answers.
func freeStream(ctx context.Context, targets []*aiTarget, build func(*aiTarget) ChatRequest, send func(map[string]any)) (string, []ToolCall, bool) {
	return freeStreamValidated(ctx, targets, build, send, nil)
}

func freeStreamValidated(ctx context.Context, targets []*aiTarget, build func(*aiTarget) ChatRequest, send func(map[string]any), validate func(string, []ToolCall) bool) (string, []ToolCall, bool) {
	for _, t := range targets {
		if ctx.Err() != nil {
			break
		}
		if !freeAvailable(t.ConnID) {
			continue
		}
		release, claimed := claimFreeSlot(t)
		if !claimed {
			continue
		}
		send(map[string]any{"t": "status", "v": "Trying " + t.Label + " (free-only routing)"})
		attempt, cancel := context.WithTimeout(ctx, freeAttemptTimeout(t.Cloud))
		var full strings.Builder
		var calls []ToolCall
		oversize := false
		err := t.Adapter.Stream(attempt, build(t), func(ev StreamEvent) {
			if len(ev.Text) <= 128000-full.Len() {
				full.WriteString(ev.Text)
			} else {
				oversize = true
			}
			if ev.Tool != nil {
				if len(calls) < 20 {
					calls = append(calls, *ev.Tool)
				} else {
					oversize = true
				}
			}
		})
		cancel()
		if ctx.Err() != nil {
			release()
			return "", nil, false
		}
		if err == nil && (oversize || (validate != nil && !validate(full.String(), calls))) {
			err = &AIError{Kind: "bad_request", Message: "AI output failed validation"}
		}
		if err != nil || (full.Len() == 0 && len(calls) == 0) {
			limited := false
			var ae *AIError
			if errors.As(err, &ae) {
				limited = ae.Kind == "quota" || ae.Kind == "rate"
			}
			recordAIUsage(t.ConnID, false, limited)
			freePause(t.ConnID, err)
			release()
			send(map[string]any{"t": "note", "v": t.Label + " unavailable; switching to the next eligible free model."})
			continue
		}
		recordAIUsage(t.ConnID, true, false)
		release()
		mode := "local"
		if t.Cloud {
			mode = "cloud"
		}
		send(map[string]any{"t": "start", "mode": mode, "label": t.Label, "model": t.Model})
		send(map[string]any{"t": "text", "v": full.String()})
		return full.String(), calls, true
	}
	return "", nil, false
}
