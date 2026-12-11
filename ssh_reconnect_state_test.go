package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func overviewMap(t *testing.T) map[string]any {
	t.Helper()
	mux := http.NewServeMux()
	registerAutomationRoutes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/overview", nil))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad overview JSON: %v", err)
	}
	return out
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// savedKeyServer connects once by password (installing Rover's key and pinning
// the host key), lets the fake server accept that key, then drops the session:
// exactly the state of Rover right after a restart.
func savedKeyServer(t *testing.T) *fakeSSHServer {
	t.Helper()
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw"}`)
	c := snapshotConfig()
	if c.ManagedKey == "" || c.HostKey == "" || !c.KeyRemembered {
		t.Fatal("setup: expected a saved key and a pinned host key")
	}
	f.allowKey(t, c.ManagedKeyPub)
	sshS.close()
	sshS.setDiagnostic(nil)
	f.mu.Lock()
	f.accepts = 0
	f.mu.Unlock()
	// Registered after isolate(t): runs first, so no attempt outlives the test.
	t.Cleanup(func() {
		waitFor(t, "reconnect goroutine to finish", func() bool { return !autoReconnectBusy.Load() })
		sshS.close()
	})
	return f
}

func TestOverviewReconnectsSavedKeyWithoutBlocking(t *testing.T) {
	isolate(t)
	f := savedKeyServer(t)

	start := time.Now()
	out := overviewMap(t)
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("overview blocked for %v", time.Since(start))
	}
	if out["ssh_state"] != "reconnecting" || out["ssh_reconnecting"] != true {
		t.Fatalf("first overview after launch must be 'reconnecting': %v", out["ssh_state"])
	}
	// Hammer the endpoint: the attempt must be deduplicated to a single dial.
	for i := 0; i < 5; i++ {
		overviewMap(t)
	}
	waitFor(t, "saved-key reconnect", func() bool { return sshS.connected() })
	waitFor(t, "overview to report connected", func() bool { return overviewMap(t)["ssh_state"] == "connected" })
	out = overviewMap(t)
	if out["ssh_reconnecting"] != false || out["ssh_connected"] != true {
		t.Fatalf("after reconnect: %v", out)
	}
	f.mu.Lock()
	n := f.accepts
	f.mu.Unlock()
	if n != 1 {
		t.Fatalf("expected exactly one deduplicated SSH dial, got %d", n)
	}
	if a, _ := overviewFlags(t); a {
		t.Fatal("a server that reconnected by key must not offer 'remember'")
	}
}

func TestOverviewDoesNotReconnectWhenManuallyDisconnected(t *testing.T) {
	isolate(t)
	f := savedKeyServer(t)
	sshS.mu.Lock() // what POST /api/ssh/disconnect does
	sshS.paused, sshS.lastError = true, "Manually disconnected"
	sshS.mu.Unlock()

	out := overviewMap(t)
	if out["ssh_reconnecting"] != false || out["ssh_state"] != "disconnected" || out["ssh_paused"] != true {
		t.Fatalf("manual disconnect must stay disconnected: %v", out)
	}
	time.Sleep(200 * time.Millisecond)
	f.mu.Lock()
	n := f.accepts
	f.mu.Unlock()
	if sshS.connected() || n != 0 {
		t.Fatalf("must not auto-reconnect after Disconnect (connected=%v dials=%d)", sshS.connected(), n)
	}
}

func TestOverviewDoesNotReconnectWithoutSavedKey(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw","remember_key":false}`) // pins host key, no key saved
	sshS.close()
	sshS.setDiagnostic(nil)
	f.mu.Lock()
	f.accepts = 0
	f.mu.Unlock()

	out := overviewMap(t)
	if out["ssh_reconnecting"] != false || out["ssh_state"] != "disconnected" {
		t.Fatalf("no saved key: must show disconnected, not reconnecting: %v", out)
	}
	time.Sleep(200 * time.Millisecond)
	f.mu.Lock()
	n := f.accepts
	f.mu.Unlock()
	if n != 0 || sshS.connected() {
		t.Fatalf("no key means no attempt (dials=%d)", n)
	}
}

func TestReconnectFailureFallsBackToDisconnected(t *testing.T) {
	isolate(t)
	f := savedKeyServer(t)
	// The server forgot Rover's key (reinstalled): the saved-key attempt fails.
	f.mu.Lock()
	f.allowedPub = nil
	f.mu.Unlock()

	if out := overviewMap(t); out["ssh_reconnecting"] != true {
		t.Fatalf("expected reconnecting first: %v", out["ssh_state"])
	}
	waitFor(t, "failed attempt to be recorded", func() bool { e, _ := sshS.diagnostic(); return e != "" })
	out := overviewMap(t)
	if out["ssh_reconnecting"] != false || out["ssh_state"] != "disconnected" || out["ssh_error"] == "" {
		t.Fatalf("a failed reconnect must fall back to the normal disconnected state: %v", out)
	}
	f.mu.Lock()
	before := f.accepts
	f.mu.Unlock()
	for i := 0; i < 5; i++ {
		overviewMap(t) // after a failure only the background back-off retries, never /api/overview
	}
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	after := f.accepts
	f.mu.Unlock()
	if after != before {
		t.Fatalf("overview must not hammer a failing server (%d -> %d dials)", before, after)
	}
}

func TestSwitchServerActionReconnectsWithManagedKey(t *testing.T) {
	isolate(t)
	a := startFakeSSHOn(t, "127.0.0.2", "pw")
	b := startFakeSSHOn(t, "127.0.0.1", "pw")
	_, pub, err := ensureManagedKey()
	if err != nil {
		t.Fatal(err)
	}
	a.allowKey(t, pub)
	b.allowKey(t, pub)
	if err := withConfig(func(c *Config) error {
		c.Servers = []*ServerProfile{
			{ID: "srv-a", Label: "Server A", ServerIP: "127.0.0.2", SSHPort: a.port, SSHUser: "root"},
			{ID: "srv-b", Label: "Server B", ServerIP: "127.0.0.1", SSHPort: b.port, SSHUser: "root"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sshS.close() })
	if err := activateServer("srv-a"); err != nil {
		t.Fatal(err)
	}
	if err := tryConnectManaged(); err != nil || !sshS.connected() {
		t.Fatalf("setup: connect to A failed: %v", err)
	}

	card, err := proposeAction(ToolCall{Name: "switch_server", Args: map[string]any{"server": "srv-b"}})
	if err != nil {
		t.Fatal(err)
	}
	code, out := runAction(card.ID, true)
	if code != 200 || out["ok"] != true || out["connected"] != true {
		t.Fatalf("switch_server should connect to B with Rover's key: %d %v", code, out)
	}
	c := snapshotConfig()
	if c.ActiveServer != "srv-b" || c.ServerIP != "127.0.0.1" || c.SSHPort != b.port {
		t.Fatalf("B is not the active server: %s %s:%d", c.ActiveServer, c.ServerIP, c.SSHPort)
	}
	if !sshS.connected() {
		t.Fatal("Jiv switch must leave the user connected")
	}
	b.mu.Lock()
	n := b.accepts
	b.mu.Unlock()
	if n < 1 {
		t.Fatalf("server B was never dialled (accepts=%d)", n)
	}
}

func TestSwitchServerActionWithoutKeyStillSwitches(t *testing.T) {
	isolate(t)
	b := startFakeSSHOn(t, "127.0.0.1", "pw") // never allows a key
	if err := withConfig(func(c *Config) error {
		c.ManagedKey, c.ManagedKeyPub = "", ""
		c.Servers = []*ServerProfile{{ID: "srv-b", Label: "Server B", ServerIP: "127.0.0.1", SSHPort: b.port, SSHUser: "root"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sshS.close() })
	card, err := proposeAction(ToolCall{Name: "switch_server", Args: map[string]any{"server": "srv-b"}})
	if err != nil {
		t.Fatal(err)
	}
	code, out := runAction(card.ID, true)
	if code != 200 || out["ok"] != true || out["connected"] != false {
		t.Fatalf("expected a successful switch that reports not connected: %d %v", code, out)
	}
	if m, _ := out["message"].(string); m == "" || snapshotConfig().ActiveServer != "srv-b" {
		t.Fatalf("message/active server wrong: %q", m)
	}
}

func turnOffBackgroundChecks(t *testing.T) {
	t.Helper()
	off := false
	if err := withConfig(func(c *Config) error { c.BackgroundChecks = &off; return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestReconnectStillWorksWithBackgroundChecksOff(t *testing.T) {
	isolate(t)
	savedKeyServer(t)
	turnOffBackgroundChecks(t)

	out := overviewMap(t)
	if out["background_checks"] != false {
		t.Fatalf("setup: background checks should be off: %v", out["background_checks"])
	}
	if out["ssh_reconnecting"] != true || out["ssh_state"] != "reconnecting" {
		t.Fatalf("overview must still reconnect with a saved key when background checks are off: %v", out["ssh_state"])
	}
	waitFor(t, "saved-key reconnect with background checks off", func() bool { return sshS.connected() })

	// The background loop path (bgReconnect) must also reconnect in this state.
	sshS.close()
	sshS.setDiagnostic(nil)
	c := snapshotConfig()
	bg.lastConnect = time.Time{}
	bg.connectFails = 0
	bgReconnect(&c, time.Now())
	if !sshS.connected() {
		t.Fatal("bgReconnect must reconnect with the saved key even when background checks are off")
	}
	if !snapshotConfig().KeyRemembered {
		t.Fatal("key-only reconnect must keep the server marked as remembered")
	}
}

func TestManualDisconnectStillBlocksWithBackgroundChecksOff(t *testing.T) {
	isolate(t)
	f := savedKeyServer(t)
	turnOffBackgroundChecks(t)
	sshS.mu.Lock() // what POST /api/ssh/disconnect does
	sshS.paused, sshS.lastError = true, "Manually disconnected"
	sshS.mu.Unlock()

	out := overviewMap(t)
	if out["ssh_reconnecting"] != false || out["ssh_state"] != "disconnected" {
		t.Fatalf("manual disconnect must stay disconnected: %v", out["ssh_state"])
	}
	c := snapshotConfig()
	bg.lastConnect = time.Time{}
	bgReconnect(&c, time.Now())
	time.Sleep(200 * time.Millisecond)
	f.mu.Lock()
	n := f.accepts
	f.mu.Unlock()
	if sshS.connected() || n != 0 {
		t.Fatalf("must not reconnect after a manual Disconnect (connected=%v dials=%d)", sshS.connected(), n)
	}
}

func TestNoSavedKeyStaysDisconnectedWithBackgroundChecksOff(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw","remember_key":false}`)
	sshS.close()
	sshS.setDiagnostic(nil)
	turnOffBackgroundChecks(t)
	if out := overviewMap(t); out["ssh_reconnecting"] != false {
		t.Fatalf("no saved key: must not claim reconnecting: %v", out["ssh_state"])
	}
}
