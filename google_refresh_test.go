package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"hostpanel/prov"
)

type googleTestEnv struct {
	mu           sync.Mutex
	tokenCalls   int
	lastForm     map[string]string
	refreshReply func(w http.ResponseWriter)
	apiTokens    []string // Authorization headers seen by the fake GA4 API
}

func setupGoogleTest(t *testing.T) *googleTestEnv {
	t.Helper()
	isolate(t)
	env := &googleTestEnv{}
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		env.mu.Lock()
		env.tokenCalls++
		env.lastForm = map[string]string{}
		for k := range r.Form {
			env.lastForm[k] = r.Form.Get(k)
		}
		reply := env.refreshReply
		env.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if reply != nil {
			reply(w)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fresh-access", "expires_in": 3600, "token_type": "Bearer"})
	}))
	t.Cleanup(tokenSrv.Close)
	oldTok := googleTokenBase
	googleTokenBase = tokenSrv.URL
	t.Cleanup(func() { googleTokenBase = oldTok })

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		env.mu.Lock()
		env.apiTokens = append(env.apiTokens, auth)
		env.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if auth != "Bearer fresh-access" && auth != "Bearer good-access" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401,"message":"Invalid Credentials"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"rows":[]}`))
	}))
	t.Cleanup(apiSrv.Close)
	oldTr := integTransport
	integTransport = func() *prov.Transport { return &prov.Transport{Base: map[string]string{"ga4-data": apiSrv.URL}} }
	t.Cleanup(func() { integTransport = oldTr })
	return env
}

func (e *googleTestEnv) calls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tokenCalls
}

func saveGoogleAccount(t *testing.T, access, refresh string, expiry time.Time, expirySet bool) {
	t.Helper()
	acc, err := protectString(access)
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	if refresh != "" {
		if ref, err = protectString(refresh); err != nil {
			t.Fatal(err)
		}
	}
	g := &GoogleAccount{Sub: "sub-1", Email: "u@example.com", AccessToken: acc, RefreshToken: ref}
	if access == "" {
		g.AccessToken = ""
	}
	if expirySet {
		g.Expiry = expiry.UTC().Format(time.RFC3339)
	}
	if err := withConfig(func(c *Config) error {
		c.GoogleClientID = "client-123.apps.googleusercontent.com"
		c.GoogleAccount = g
		c.Sites = append(c.Sites, &Site{Slug: "demo", Name: "Demo"})
		id := "int-ga4"
		cred, _ := protectString(`{"property_id":"properties/123"}`)
		c.Integrations = append(c.Integrations, &Integration{ID: id, Provider: "ga4", Cred: cred})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func ga4Report(t *testing.T) map[string]any {
	t.Helper()
	c := snapshotConfig()
	s := findSite(&c, "demo")
	return fetchGA4Report(t.Context(), integTransport(), &c, s, "2026-12-01", "2026-12-07")
}

func TestGoogleProactiveRefreshWhenExpired(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "old-access", "refresh-1", time.Now().Add(-time.Hour), true)
	rep := ga4Report(t)
	if rep["error"] != nil {
		t.Fatalf("report failed: %v", rep["error"])
	}
	if env.calls() != 1 {
		t.Fatalf("expected one refresh, got %d", env.calls())
	}
	env.mu.Lock()
	form := env.lastForm
	env.mu.Unlock()
	if form["grant_type"] != "refresh_token" || form["refresh_token"] != "refresh-1" || form["client_id"] == "" {
		t.Fatalf("unexpected refresh form fields: grant_type=%q client_id set=%v", form["grant_type"], form["client_id"] != "")
	}
	g := snapshotConfig().GoogleAccount
	if secret(g.AccessToken) != "fresh-access" {
		t.Fatal("new access token was not saved")
	}
	exp, err := time.Parse(time.RFC3339, g.Expiry)
	if err != nil || time.Until(exp) < 50*time.Minute {
		t.Fatalf("new expiry not saved: %q", g.Expiry)
	}
	if secret(g.RefreshToken) != "refresh-1" {
		t.Fatal("refresh token must be kept when Google returns none")
	}
	if g.AccessToken == "fresh-access" {
		t.Fatal("access token must be stored protected")
	}
}

func TestGoogleProactiveRefreshNearExpiryAndMissingAccess(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "old-access", "refresh-1", time.Now().Add(time.Minute), true) // within 2 minute skew
	if rep := ga4Report(t); rep["error"] != nil || env.calls() != 1 {
		t.Fatalf("near expiry should refresh: err=%v calls=%d", rep["error"], env.calls())
	}

	env2 := setupGoogleTest(t)
	saveGoogleAccount(t, "", "refresh-1", time.Time{}, false) // no access token at all
	if rep := ga4Report(t); rep["error"] != nil || env2.calls() != 1 {
		t.Fatalf("missing access token should refresh: err=%v calls=%d", rep["error"], env2.calls())
	}
}

func TestGoogleReactiveRefreshOn401(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "revoked-but-unexpired", "refresh-1", time.Time{}, false) // no expiry recorded
	rep := ga4Report(t)
	if rep["error"] != nil {
		t.Fatalf("report should succeed after refresh: %v", rep["error"])
	}
	if env.calls() != 1 {
		t.Fatalf("expected exactly one refresh, got %d", env.calls())
	}
	env.mu.Lock()
	seen := append([]string(nil), env.apiTokens...)
	env.mu.Unlock()
	if len(seen) != 2 || seen[0] != "Bearer revoked-but-unexpired" || seen[1] != "Bearer fresh-access" {
		t.Fatalf("expected 401 then retry with fresh token, got %v", seen)
	}
	if secret(snapshotConfig().GoogleAccount.AccessToken) != "fresh-access" {
		t.Fatal("fresh token not saved")
	}
}

func TestGoogleInvalidGrantAsksToSignInAgain(t *testing.T) {
	env := setupGoogleTest(t)
	env.refreshReply = func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`))
	}
	saveGoogleAccount(t, "old-access", "refresh-1", time.Now().Add(-time.Hour), true)
	rep := ga4Report(t)
	msg, _ := rep["error"].(string)
	if msg != errGoogleSignInAgain.Error() {
		t.Fatalf("expected sign-in-again error, got %q", msg)
	}
	if env.calls() != 1 {
		t.Fatalf("must not loop: token endpoint calls=%d", env.calls())
	}
}

func TestGoogleValidTokenDoesNotRefresh(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "good-access", "refresh-1", time.Now().Add(time.Hour), true)
	if rep := ga4Report(t); rep["error"] != nil {
		t.Fatalf("report failed: %v", rep["error"])
	}
	if env.calls() != 0 {
		t.Fatalf("valid token must not call the token endpoint, calls=%d", env.calls())
	}
}

func TestGoogleNoRefreshTokenKeepsOldBehaviour(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "good-access", "", time.Now().Add(-time.Hour), true) // pasted token, expired stamp
	if rep := ga4Report(t); rep["error"] != nil {
		t.Fatalf("pasted token should be used as before: %v", rep["error"])
	}
	if env.calls() != 0 {
		t.Fatalf("no refresh token: token endpoint must not be called, calls=%d", env.calls())
	}
}

func TestGoogleConcurrentRefreshIsSerialised(t *testing.T) {
	env := setupGoogleTest(t)
	saveGoogleAccount(t, "old-access", "refresh-1", time.Now().Add(-time.Hour), true)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = freshGoogleAccessToken(t.Context(), "")
		}()
	}
	wg.Wait()
	if env.calls() != 1 {
		t.Fatalf("concurrent callers should share one refresh, calls=%d", env.calls())
	}
}
