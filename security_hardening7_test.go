package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGuardHostRequiresNumericPort(t *testing.T) {
	isolate(t)
	old := listenAddr
	listenAddr = "127.0.0.1:8787"
	t.Cleanup(func() { listenAddr = old })
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	cases := []struct {
		host string
		ok   bool
	}{
		{"localhost:8787", true},
		{"127.0.0.1:8787", true},
		{"localhost", true},
		{"127.0.0.1", true},
		{"localhost:evil", false},
		{"127.0.0.1:evil", false},
		{"localhost:", false},
		{"localhost:87a7", false},
		{"localhost:+8787", false},
		{"localhost:8787 ", false},
		{"localhost:9999", false},
		{"evil.example:8787", false},
		{"localhost.evil:8787", false},
		{"[::1]:8787", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "http://127.0.0.1/", nil)
		r.Host = c.host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if c.ok && w.Code == http.StatusForbidden {
			t.Errorf("Host %q refused", c.host)
		}
		if !c.ok && w.Code != http.StatusForbidden {
			t.Errorf("Host %q accepted: %d", c.host, w.Code)
		}
	}
	// Leading zeros still name the same port.
	r := httptest.NewRequest("GET", "http://127.0.0.1/", nil)
	r.Host = "localhost:08787"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code == http.StatusForbidden {
		t.Errorf("localhost:08787 refused")
	}
}

func portableTestSetup(t *testing.T) *mockGH {
	t.Helper()
	m := updateTestSetup(t)
	no := false
	oldInstalled, oldAfter := installedCopyForTest, afterDownloadHook
	installedCopyForTest = &no
	t.Cleanup(func() { installedCopyForTest, afterDownloadHook = oldInstalled, oldAfter })
	return m
}

func TestPortableUpdateUsesPrivateRandomFolder(t *testing.T) {
	m := portableTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new program"}, nil)
	exe, _ := os.Executable()
	if resolved, e := filepath.EvalSymlinks(exe); e == nil {
		exe = resolved
	}
	var gotKind, gotPath string
	installHook = func(kind, path string) error {
		gotKind, gotPath = kind, path
		b, _ := os.ReadFile(path)
		if string(b) != "new program" {
			t.Errorf("download content %q", b)
		}
		return nil
	}
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err != nil {
		t.Fatal(err)
	}
	if gotKind != "exe" {
		t.Fatalf("kind %q path %q", gotKind, gotPath)
	}
	if gotPath == exe+".new" || fileExists(exe+".new") {
		t.Fatalf("portable download used the predictable path %s", exe+".new")
	}
	dir := filepath.Dir(gotPath)
	if filepath.Dir(dir) != filepath.Dir(exe) || !strings.HasPrefix(filepath.Base(dir), portableDirPrefix) {
		t.Fatalf("download is not in a random folder next to the program: %s", gotPath)
	}
	if fileExists(dir) {
		t.Errorf("download folder left behind: %s", dir)
	}
}

func TestPortableUpdateChangedAfterVerifyIsNotSwapped(t *testing.T) {
	m := portableTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new program"}, nil)
	var tampered string
	afterDownloadHook = func(path string) {
		tampered = path
		if err := os.WriteFile(path, []byte("swapped program"), 0o755); err != nil {
			t.Error(err)
		}
	}
	installHook = func(kind, path string) error {
		t.Errorf("changed download must not be installed: %s", path)
		return nil
	}
	err := updateJob("0.7.0")(&Job{ID: "t"})
	if err == nil || !strings.Contains(err.Error(), "changed after it was verified") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if tampered == "" {
		t.Fatal("hook did not run")
	}
	if fileExists(filepath.Dir(tampered)) {
		t.Errorf("changed download folder left behind")
	}
}

func TestPortableUpdateRemovedAfterVerifyIsNotSwapped(t *testing.T) {
	m := portableTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new program"}, nil)
	afterDownloadHook = func(path string) { _ = os.Remove(path) }
	installHook = func(kind, path string) error {
		t.Errorf("removed download must not be installed: %s", path)
		return nil
	}
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err == nil {
		t.Fatal("expected refusal")
	}
}

func doCallbackSetup(t *testing.T) (*oauthFlow, *atomic.Int32) {
	t.Helper()
	isolate(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","refresh_token":"ref","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)
	old := doOAuthBase
	doOAuthBase = srv.URL
	t.Cleanup(func() { doOAuthBase = old })
	_ = withConfig(func(c *Config) error { c.DOClientID = "client"; return nil })
	f, _, err := startDOOAuth(context.Background(), "do")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.ln.Close() })
	return f, &hits
}

func doGet(t *testing.T, u string) int {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		return -1
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestDOCallbackWrongStateKeepsSignInOpen(t *testing.T) {
	f, hits := doCallbackSetup(t)
	if code := doGet(t, f.Redirect+"?code=abc&state=wrong"); code != 400 {
		t.Errorf("wrong state: %d", code)
	}
	if code := doGet(t, f.Redirect+"?code=abc"); code != 400 {
		t.Errorf("missing state: %d", code)
	}
	oauthMu.Lock()
	done := f.Done
	oauthMu.Unlock()
	if done {
		t.Fatal("wrong state cancelled the sign-in")
	}
	if hits.Load() != 0 {
		t.Fatal("token requested for a bad state")
	}
	if code := doGet(t, f.Redirect+"?code=abc&state="+url.QueryEscape(f.State)); code != 200 {
		t.Fatalf("real callback after bad state: %d", code)
	}
	oauthMu.Lock()
	done, ferr := f.Done, f.Err
	oauthMu.Unlock()
	if !done || ferr != "" {
		t.Fatalf("real sign-in did not finish: done=%v err=%q", done, ferr)
	}
}

func TestDOCallbackReplayRefused(t *testing.T) {
	f, hits := doCallbackSetup(t)
	u := f.Redirect + "?code=abc&state=" + url.QueryEscape(f.State)
	if code := doGet(t, u); code != 200 {
		t.Fatalf("first callback: %d", code)
	}
	if code := doGet(t, u); code != 409 && code != -1 {
		t.Errorf("replay: %d", code)
	}
	time.Sleep(50 * time.Millisecond)
	if hits.Load() != 1 {
		t.Errorf("token endpoint hits: %d", hits.Load())
	}
}

func TestUpdateChecksOffMakesNoRequest(t *testing.T) {
	m := updateTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new"}, nil)
	var reqs atomic.Int32
	old := updateAPI
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	updateAPI = srv.URL
	t.Cleanup(func() { updateAPI = old })
	t.Setenv("ROVER_NO_UPDATE_CHECK", "1")
	in := checkForUpdate(context.Background())
	if in.Newer || !strings.Contains(in.Error, "switched off") {
		t.Errorf("check result: %+v", in)
	}
	updaterTick(context.Background(), time.Now().Add(48*time.Hour))
	if err := updateJob("")(&Job{ID: "t"}); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Errorf("update job: %v", err)
	}
	if reqs.Load() != 0 {
		t.Errorf("requests made while update checks are off: %d", reqs.Load())
	}
	t.Setenv("ROVER_NO_UPDATE_CHECK", "")
	_ = checkForUpdate(context.Background())
	if reqs.Load() == 0 {
		t.Error("no request made when update checks are on")
	}
}

func TestGoogleCallbackWrongStateKeepsSignInOpen(t *testing.T) {
	isolate(t)
	_ = withConfig(func(c *Config) error { c.GoogleClientID = "client"; return nil })
	w := httptest.NewRecorder()
	apiGoogleStart(w, httptest.NewRequest("POST", "/api/account/google/start", strings.NewReader("{}")))
	if w.Code != 200 {
		t.Fatalf("start: %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Flow     string `json:"flow"`
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	gflowMu.Lock()
	f := gflows[res.Flow]
	gflowMu.Unlock()
	if f == nil {
		t.Fatal("flow not registered")
	}
	if code := doGet(t, res.Redirect+"?code=abc&state=wrong"); code != 400 {
		t.Errorf("wrong state: %d", code)
	}
	if code := doGet(t, res.Redirect+"?code=abc"); code != 400 {
		t.Errorf("missing state: %d", code)
	}
	select {
	case err := <-f.done:
		t.Fatalf("bad state ended the sign-in: %v", err)
	default:
	}
	// The listener is still open, so the real callback can still arrive.
	if code := doGet(t, res.Redirect+"?error=access_denied&state="+url.QueryEscape(f.State)); code != 200 {
		t.Errorf("real callback after bad state: %d", code)
	}
}
