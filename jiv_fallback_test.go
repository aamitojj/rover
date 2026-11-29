package main

import (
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
