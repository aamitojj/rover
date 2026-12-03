package main

import (
	"context"
	"testing"
)

func TestFreeCloudModel(t *testing.T) {
	for _, tc := range []struct {
		provider string
		model    string
		want     bool
	}{
		{"openrouter", "vendor/model:free", true},
		{"openrouter", "vendor/model", false},
		{"openrouter", ":free", false},
		{"gemini", "gemini-flash", false},
		{"groq", "llama", false},
		{"openai", "model:free", false},
	} {
		if got := freeCloudModel(tc.provider, tc.model); got != tc.want {
			t.Errorf("%s %s: got %v, want %v", tc.provider, tc.model, got, tc.want)
		}
	}
}

func TestFreeQuotaCooldown(t *testing.T) {
	key := "test-free-quota"
	if !freeAvailable(key) {
		t.Fatal("unexpected cooldown")
	}
	if !freePause(key, &AIError{Kind: "quota"}) || freeAvailable(key) {
		t.Fatal("quota failure must put provider on cooldown")
	}
}

type fallbackTestAdapter struct {
	events []StreamEvent
	err    error
}

func (a fallbackTestAdapter) Models(context.Context) ([]string, error) {
	return nil, nil
}

func (a fallbackTestAdapter) Stream(_ context.Context, _ ChatRequest, emit func(StreamEvent)) error {
	for _, ev := range a.events {
		emit(ev)
	}
	return a.err
}

func TestFreeFallbackDiscardsFailedAttempt(t *testing.T) {
	targets := []*aiTarget{
		{Label: "first", ConnID: "test-first", Adapter: fallbackTestAdapter{events: []StreamEvent{{Text: "partial"}, {Tool: &ToolCall{Name: "restart_site"}}}, err: &AIError{Kind: "rate"}}},
		{Label: "second", ConnID: "test-second", Adapter: fallbackTestAdapter{events: []StreamEvent{{Text: "complete"}}}},
	}
	var output string
	answer, calls, ok := freeStream(context.Background(), targets, func(*aiTarget) ChatRequest {
		return ChatRequest{}
	}, func(ev map[string]any) {
		if ev["t"] == "text" {
			output += ev["v"].(string)
		}
	})
	if !ok || answer != "complete" || output != "complete" || len(calls) != 0 {
		t.Fatalf("failed response leaked into successful response: %q, %q, %v", answer, output, calls)
	}
}

func TestFreeFallbackCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, ok := freeStream(ctx, []*aiTarget{{Label: "unused"}}, func(*aiTarget) ChatRequest {
		t.Fatal("cancelled request tried a model")
		return ChatRequest{}
	}, func(map[string]any) {})
	if ok {
		t.Fatal("cancelled request reported success")
	}
}

func TestFreeOllamaRejectsCloudModels(t *testing.T) {
	models := []freeOllamaModel{
		{Name: "large:cloud", Size: 1},
		{Name: "alias", Size: 1, RemoteHost: "https://ollama.com"},
		{Name: "remote", Size: 1, RemoteModel: "example"},
		{Name: "missing", Size: 0},
	}
	if got := chooseFreeOllama(models); got != "" {
		t.Fatalf("remote model selected: %s", got)
	}
	models = append(models, freeOllamaModel{Name: "qwen2.5-coder:3b", Size: 1})
	if got := chooseFreeOllama(models); got != "qwen2.5-coder:3b" {
		t.Fatalf("local model not selected: %s", got)
	}
}

func TestFreeValidatedFallback(t *testing.T) {
	targets := []*aiTarget{
		{Label: "invalid", ConnID: "test-validation-invalid", Adapter: fallbackTestAdapter{events: []StreamEvent{{Text: "bad draft"}}}},
		{Label: "valid", ConnID: "test-validation-good", Adapter: fallbackTestAdapter{events: []StreamEvent{{Text: "valid draft"}}}},
	}
	var output string
	answer, _, ok := freeStreamValidated(context.Background(), targets, func(*aiTarget) ChatRequest {
		return ChatRequest{}
	}, func(ev map[string]any) {
		if ev["t"] == "text" {
			output += ev["v"].(string)
		}
	}, func(text string, calls []ToolCall) bool {
		return text == "valid draft" && len(calls) == 0
	})
	if !ok || answer != "valid draft" || output != answer {
		t.Fatalf("invalid draft was not rejected: %q %q %v", answer, output, ok)
	}
}

func TestFreeSlotIsolation(t *testing.T) {
	release, ok := claimFreeSlot(&aiTarget{ConnID: "local:ollama"})
	if !ok {
		t.Fatal("first local slot unavailable")
	}
	defer release()
	if _, ok := claimFreeSlot(&aiTarget{ConnID: "local:brain"}); ok {
		t.Fatal("second local inference must not run concurrently")
	}
	cloud, ok := claimFreeSlot(&aiTarget{Cloud: true, ConnID: "test-cloud-1"})
	if !ok {
		t.Fatal("cloud must not be blocked by local inference")
	}
	defer cloud()
	if _, ok := claimFreeSlot(&aiTarget{Cloud: true, ConnID: "test-cloud-1"}); ok {
		t.Fatal("same cloud profile already busy")
	}
	other, ok := claimFreeSlot(&aiTarget{Cloud: true, ConnID: "test-cloud-2"})
	if !ok {
		t.Fatal("independent cloud profile blocked")
	}
	other()
}
