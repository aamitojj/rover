package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The built-in key must be a well-formed ed25519 public key, otherwise every
// update would fail with "the built-in update key is invalid".
func TestDefaultUpdatePublicKeyIsValid(t *testing.T) {
	pub, err := base64.StdEncoding.DecodeString(defaultUpdatePublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("defaultUpdatePublicKey is not a base64 32-byte ed25519 key: %v", err)
	}
}

// An empty -ldflags "-X main.updatePublicKey=" (unset repository variable)
// must not switch signature checks off.
func TestEmptyBuildKeyFallsBackToDefault(t *testing.T) {
	old := updatePublicKey
	defer func() { updatePublicKey = old }()
	for _, v := range []string{"", "   "} {
		updatePublicKey = v
		if got := effectiveUpdatePublicKey(); got != defaultUpdatePublicKey {
			t.Fatalf("empty build key %q gave %q, want the built-in default", v, got)
		}
	}
	updatePublicKey = "override"
	if effectiveUpdatePublicKey() != "override" {
		t.Fatal("explicit build key should win")
	}
}

// With the built-in default key in force: a release signed by another key, a
// tampered SHA256SUMS.txt and an unsigned release are all refused; nothing is
// installed.
func TestBuiltInKeyRejectsForeignTamperedAndUnsigned(t *testing.T) {
	m := updateTestSetup(t)
	old := updatePublicKey
	updatePublicKey = "" // as if built with an empty ldflags value
	defer func() { updatePublicKey = old }()
	installHook = func(kind, path string) error {
		t.Error("must not install")
		return nil
	}
	m.signWith = nil
	m.release("v0.7.0", false, map[string]string{"rover.exe": "unsigned"}, nil)
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Fatalf("unsigned release must be refused: %v", err)
	}

	_, foreign, _ := ed25519.GenerateKey(rand.Reader)
	m.signWith = foreign
	m.release("v0.7.1", false, map[string]string{"rover.exe": "foreign"}, nil)
	if err := updateJob("0.7.1")(&Job{ID: "t"}); err == nil || !strings.Contains(err.Error(), "signature is not valid") {
		t.Fatalf("release signed by another key must be refused: %v", err)
	}

	// Signed by the foreign key, then SHA256SUMS.txt altered afterwards.
	m.mu.Lock()
	m.files["v0.7.1/SHA256SUMS.txt"] = append([]byte(strings.Repeat("0", 64)+"  rover.exe\n"), m.files["v0.7.1/SHA256SUMS.txt"]...)
	m.mu.Unlock()
	if err := updateJob("0.7.1")(&Job{ID: "t"}); err == nil || !strings.Contains(err.Error(), "signature is not valid") {
		t.Fatalf("tampered SHA256SUMS.txt accepted: %v", err)
	}
}

// Round trip through the real release tool: tools/signsums signs
// SHA256SUMS.txt with the private seed from UPDATE_SIGNING_KEY, and the
// updater accepts it with the matching public key but rejects a SHA256SUMS.txt
// changed after signing.
func TestSignsumsToolRoundTripWithUpdater(t *testing.T) {
	m := updateTestSetup(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := updatePublicKey
	updatePublicKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { updatePublicKey = old }()
	m.signWith = nil
	installHook = func(kind, path string) error { os.Remove(path); return nil }
	m.release("v0.7.0", false, map[string]string{"rover.exe": "signed by tool"}, nil)

	dir := t.TempDir()
	sumsPath := filepath.Join(dir, "SHA256SUMS.txt")
	m.mu.Lock()
	sums := append([]byte(nil), m.files["v0.7.0/SHA256SUMS.txt"]...)
	m.mu.Unlock()
	if err := os.WriteFile(sumsPath, sums, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", "./tools/signsums", sumsPath)
	cmd.Env = append(os.Environ(),
		"UPDATE_SIGNING_KEY="+base64.StdEncoding.EncodeToString(priv.Seed()),
		"UPDATE_PUBLIC_KEY="+base64.StdEncoding.EncodeToString(pub))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("signsums failed: %v\n%s", err, out)
	}
	sig, err := os.ReadFile(sumsPath + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.files["v0.7.0/SHA256SUMS.txt.sig"] = sig
	assets := m.releases[0]["assets"].([]map[string]any)
	m.releases[0]["assets"] = append(assets, map[string]any{"name": "SHA256SUMS.txt.sig", "browser_download_url": m.srv.URL + "/dl/v0.7.0/SHA256SUMS.txt.sig"})
	m.mu.Unlock()
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err != nil {
		t.Fatalf("release signed by tools/signsums refused: %v", err)
	}

	// Tamper with SHA256SUMS.txt after signing (keep GitHub digest out of it).
	m.mu.Lock()
	m.files["v0.7.0/SHA256SUMS.txt"] = append(append([]byte(nil), sums...), []byte(strings.Repeat("0", 64)+"  evil.exe\n")...)
	m.mu.Unlock()
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err == nil || !strings.Contains(err.Error(), "signature is not valid") {
		t.Fatalf("tampered SHA256SUMS.txt accepted: %v", err)
	}
}
