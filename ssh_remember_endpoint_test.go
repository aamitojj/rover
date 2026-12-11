package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postRemember(t *testing.T) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	apiSSHRemember(w, httptest.NewRequest(http.MethodPost, "/api/ssh/remember", nil))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad JSON %q: %v", w.Body.String(), err)
	}
	return w.Code, out
}

func overviewFlags(t *testing.T) (available, remembered bool) {
	t.Helper()
	mux := http.NewServeMux()
	registerAutomationRoutes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad overview JSON: %v", err)
	}
	a, ok1 := out["remember_server_available"].(bool)
	r, ok2 := out["key_remembered"].(bool)
	if !ok1 || !ok2 {
		t.Fatalf("overview is missing remember_server_available/key_remembered: %v", out)
	}
	return a, r
}

func TestSSHRememberNotConnected(t *testing.T) {
	isolate(t)
	sshS.close()
	code, out := postRemember(t)
	if code != http.StatusConflict || out["ok"] != false || out["key_installed"] != false {
		t.Fatalf("expected 409 not ok: %d %v", code, out)
	}
	if e, _ := out["error"].(string); !strings.Contains(e, "Connect first") {
		t.Fatalf("error should tell the user to connect first: %q", e)
	}
	if snapshotConfig().ManagedKey != "" {
		t.Fatal("nothing should be created when not connected")
	}
	if a, _ := overviewFlags(t); a {
		t.Fatal("remember must not be offered while disconnected")
	}
}

func TestSSHRememberInstallsAndUpdatesStatus(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw","remember_key":false}`)
	if n, _ := f.installs(); n != 0 || snapshotConfig().ManagedKey != "" {
		t.Fatal("remember_key=false must start with no key installed")
	}
	if a, r := overviewFlags(t); !a || r {
		t.Fatalf("password-only session should offer remember: available=%v remembered=%v", a, r)
	}

	code, out := postRemember(t)
	if code != 200 || out["ok"] != true || out["key_installed"] != true {
		t.Fatalf("remember failed: %d %v", code, out)
	}
	if m, _ := out["message"].(string); !strings.Contains(m, "127.0.0.1") {
		t.Fatalf("message should name the server: %q", m)
	}
	c := snapshotConfig()
	if c.ManagedKey == "" || !c.KeyRemembered {
		t.Fatal("key and key_remembered must be saved to config")
	}
	if n, script := f.installs(); n != 1 || !strings.Contains(script, strings.Fields(c.ManagedKeyPub)[1]) {
		t.Fatalf("install script missing or without Rover's key (installs=%d)", n)
	}
	var onProfile bool
	for _, p := range c.Servers {
		if p.ServerIP == "127.0.0.1" {
			onProfile = p.KeyRemembered
		}
	}
	if !onProfile {
		t.Fatal("the flag must be stored on the server profile too (ManagedKey is shared between servers)")
	}
	if a, r := overviewFlags(t); a || !r {
		t.Fatalf("prompt must disappear once saved: available=%v remembered=%v", a, r)
	}
}

func TestSSHRememberFailureKeepsPromptAndSession(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw","remember_key":false}`)
	f.mu.Lock()
	f.failInstall = true
	f.mu.Unlock()
	code, out := postRemember(t)
	if code != http.StatusBadGateway || out["ok"] != false || out["key_installed"] != false {
		t.Fatalf("expected a clear failure: %d %v", code, out)
	}
	if !sshS.connected() {
		t.Fatal("password session must survive a failed install")
	}
	if a, r := overviewFlags(t); !a || r {
		t.Fatalf("prompt should stay after a failure: available=%v remembered=%v", a, r)
	}
}

func TestKeyLoginConfirmsRememberedFlag(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw"}`) // default: installs the key
	c := snapshotConfig()
	if !c.KeyRemembered {
		t.Fatal("default password login should end with the key remembered")
	}
	// Simulate a server whose authorized_keys already has Rover's key but the
	// local flag was never recorded (older install): a key-only login confirms it.
	f.allowKey(t, c.ManagedKeyPub)
	sshS.close()
	if err := setKeyRemembered(false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := connectSSH("", ""); err != nil {
		t.Fatalf("key-only reconnect failed: %v", err)
	}
	if !snapshotConfig().KeyRemembered {
		t.Fatal("a successful key-only login must mark the server as remembered")
	}
	if a, _ := overviewFlags(t); a {
		t.Fatal("no prompt for a server that reconnects by key")
	}
}

func TestKeyFlagDoesNotCarryToAnotherServer(t *testing.T) {
	isolate(t)
	if err := withConfig(func(c *Config) error {
		c.ServerIP, c.KeyRemembered = "10.0.0.1", true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := withConfig(func(c *Config) error {
		selectSavedSSHProfile(c, "10.0.0.2", 22, "root", "")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c := snapshotConfig()
	if c.ServerIP != "10.0.0.2" || c.KeyRemembered {
		t.Fatalf("a new server must start without the key flag: ip=%s flag=%v", c.ServerIP, c.KeyRemembered)
	}
	for _, p := range c.Servers {
		if p.ServerIP == "10.0.0.2" && p.KeyRemembered {
			t.Fatal("new profile inherited the old server's flag")
		}
	}
}
