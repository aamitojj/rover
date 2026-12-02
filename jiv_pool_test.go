package main

import "testing"

func TestJivPoolTargets(t *testing.T) {
	key1, err := protectString("test-primary-key-123456")
	if err != nil {
		t.Fatal(err)
	}
	key2, err := protectString("test-independent-key-234567")
	if err != nil {
		t.Fatal(err)
	}
	c := Config{AIConns: map[string]*AIConn{
		"openrouter":  {Key: key1, Consent: true, Model: "vendor/primary:free"},
		"pool:test-a": {Key: key1, Consent: true, Model: "vendor/duplicate:free"},
		"pool:test-b": {Key: key2, Consent: true, Model: "vendor/eligible:free"},
		"pool:test-c": {Key: key2, Consent: true, Model: "vendor/paid"},
		"pool:test-d": {Key: key2, Consent: false, Model: "vendor/no-consent:free"},
	}}
	targets := poolTargets(&c)
	if len(targets) != 1 || targets[0].ConnID != "pool:test-b" || !targets[0].Cloud {
		t.Fatalf("unexpected eligible targets: %d", len(targets))
	}
	adapter, ok := targets[0].Adapter.(*openAIAdapter)
	if !ok || !adapter.freeOnly || adapter.base != "https://openrouter.ai/api/v1" {
		t.Fatal("free-only routing not enforced")
	}
	t.Cleanup(func() {
		freeCooldown.Lock()
		delete(freeCooldown.until, "pool:test-b")
		freeCooldown.Unlock()
	})
	freePause("pool:test-b", &AIError{Kind: "quota"})
	if len(poolTargets(&c)) != 0 {
		t.Fatal("limited profile still eligible")
	}
	if !freeAvailable("pool:test-a") {
		t.Fatal("unrelated profile was put on cooldown")
	}
}
