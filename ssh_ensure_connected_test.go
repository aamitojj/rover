package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// savedKeyDisconnected prepares a server Rover logged in to with its saved key,
// then drops the session, as after a restart or a network drop.
func savedKeyDisconnected(t *testing.T) *fakeSSHServer {
	t.Helper()
	f := savedKeyServer(t)
	return f
}

func postAction(t *testing.T, register func(*http.ServeMux), path string) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func isNotConnectedError(out map[string]any) bool {
	e, _ := out["error"].(string)
	return strings.Contains(e, "not connected to the server over SSH")
}

func TestEnsureSSHConnectedReconnectsWithSavedKey(t *testing.T) {
	isolate(t)
	savedKeyDisconnected(t)
	if err := ensureSSHConnected(); err != nil {
		t.Fatalf("saved-key reconnect failed: %v", err)
	}
	if !sshS.connected() {
		t.Fatal("not connected after ensureSSHConnected")
	}
	if err := ensureSSHConnected(); err != nil {
		t.Fatalf("already connected must be a no-op: %v", err)
	}
}

func TestEnsureSSHConnectedFailsWhenPausedOrNoKey(t *testing.T) {
	isolate(t)
	f := savedKeyDisconnected(t)
	sshS.mu.Lock()
	sshS.paused = true
	sshS.mu.Unlock()
	if err := ensureSSHConnected(); err == nil {
		t.Fatal("manual Disconnect must not be overridden by auto-reconnect")
	}
	if sshS.connected() {
		t.Fatal("must stay disconnected after manual Disconnect")
	}
	f.mu.Lock()
	n := f.accepts
	f.mu.Unlock()
	if n != 0 {
		t.Fatalf("paused: no dial expected, got %d", n)
	}

	isolate(t)
	g := startFakeSSH(t, "pw")
	connectViaAPI(t, g, `{"password":"pw","remember_key":false}`)
	sshS.close()
	if err := ensureSSHConnected(); err == nil {
		t.Fatal("without a saved key ensureSSHConnected must fail")
	}
	if sshS.connected() {
		t.Fatal("without a saved key it must stay disconnected")
	}
}

func TestNewCoolifyViaSSHReconnects(t *testing.T) {
	isolate(t)
	savedKeyDisconnected(t)
	if err := withConfig(func(c *Config) error {
		tok, err := protectString("test-token")
		if err != nil {
			return err
		}
		c.CoolifyToken, c.APIViaSSH, c.CoolifyURL = tok, true, "http://127.0.0.1:8000"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	api, err := newCoolify()
	if err != nil {
		t.Fatalf("Coolify via SSH should reconnect with the saved key: %v", err)
	}
	if api == nil || !sshS.connected() {
		t.Fatal("expected a client over a reconnected SSH session")
	}
}

func TestActionEndpointsReconnectWithSavedKey(t *testing.T) {
	isolate(t)
	savedKeyDisconnected(t)
	code, out := postAction(t, registerMonitor09Routes, "/api/monitor/check")
	if isNotConnectedError(out) || !sshS.connected() {
		t.Fatalf("monitor check should reconnect first: %d %v", code, out)
	}

	sshS.close()
	code, out = postAction(t, registerV07Routes, "/api/home/setup")
	if isNotConnectedError(out) || !sshS.connected() {
		t.Fatalf("home setup should reconnect first: %d %v", code, out)
	}
}

func TestActionEndpointsStillFailWhenPausedOrNoKey(t *testing.T) {
	isolate(t)
	savedKeyDisconnected(t)
	sshS.mu.Lock()
	sshS.paused = true
	sshS.mu.Unlock()
	_, out := postAction(t, registerMonitor09Routes, "/api/monitor/check")
	if sshS.connected() {
		t.Fatal("paused: monitor check must not reconnect")
	}
	if e, _ := out["error"].(string); e == "" {
		t.Fatalf("paused: expected an error, got %v", out)
	}

	isolate(t)
	g := startFakeSSH(t, "pw")
	connectViaAPI(t, g, `{"password":"pw","remember_key":false}`)
	sshS.close()
	_, out = postAction(t, registerMonitor09Routes, "/api/monitor/check")
	if !isNotConnectedError(out) || sshS.connected() {
		t.Fatalf("no saved key: expected not-connected error, got %v", out)
	}
}
