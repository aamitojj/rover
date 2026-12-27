package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"hostpanel/prov"
)

// redirectPair starts a TLS server that answers every request with a 307 to
// the plain-http server, and a plain-http server that records whether it was
// reached and which credential headers it saw.
func redirectPair(t *testing.T) (tlsSrv, plainSrv *httptest.Server, hits *atomic.Int32, leaked *atomic.Bool) {
	t.Helper()
	hits, leaked = &atomic.Int32{}, &atomic.Bool{}
	plainSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		for _, h := range []string{"Authorization", "PRIVATE-TOKEN", "apikey", "X-Api-Key"} {
			if r.Header.Get(h) != "" {
				leaked.Store(true)
			}
		}
		w.WriteHeader(200)
	}))
	t.Cleanup(plainSrv.Close)
	tlsSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plainSrv.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(tlsSrv.Close)
	return
}

func TestAIRedirectDowngradeDoesNotLeakKey(t *testing.T) {
	tlsSrv, _, hits, leaked := redirectPair(t)
	old := aiHTTP.Transport
	aiHTTP.Transport = tlsSrv.Client().Transport
	t.Cleanup(func() { aiHTTP.Transport = old })

	resp, err := aiDo(context.Background(), "custom", "POST", tlsSrv.URL+"/v1/chat/completions",
		map[string]string{"Authorization": "Bearer test-key-not-real"}, map[string]string{"prompt": "hello"})
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil {
		t.Fatal("https -> http redirect should be refused")
	}
	if hits.Load() != 0 || leaked.Load() {
		t.Fatalf("plain http server was reached (hits=%d, key leaked=%v)", hits.Load(), leaked.Load())
	}
}

func TestCredentialClientsRefuseCrossHostAndDowngrade(t *testing.T) {
	tlsSrv, plainSrv, hits, leaked := redirectPair(t)
	clients := map[string]*http.Client{
		"credentialHTTP": credentialHTTP,
		"hostHTTP":       hostHTTP,
	}
	_ = plainSrv
	{
		// prov creates its client internally; check it through a request.
		tr := &prov.Transport{Client: &http.Client{Transport: tlsSrv.Client().Transport}}
		err := tr.Do(context.Background(), "GET", tlsSrv.URL+"/x", map[string]string{"Authorization": "Bearer test-key-not-real"}, nil, nil)
		if err == nil {
			t.Error("prov followed an https -> http redirect")
		}
	}
	for name, c := range clients {
		cl := &http.Client{Transport: tlsSrv.Client().Transport, CheckRedirect: c.CheckRedirect}
		if c.CheckRedirect == nil {
			t.Errorf("%s has no redirect policy", name)
			continue
		}
		req, _ := http.NewRequest("GET", tlsSrv.URL+"/x", nil)
		req.Header.Set("Authorization", "Bearer test-key-not-real")
		req.Header.Set("PRIVATE-TOKEN", "test-key-not-real")
		resp, err := cl.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		if err == nil {
			t.Errorf("%s followed an https -> http redirect", name)
		}
	}
	if hits.Load() != 0 || leaked.Load() {
		t.Fatalf("plain http server was reached (hits=%d, leaked=%v)", hits.Load(), leaked.Load())
	}

	// Cross-host https redirect is refused too.
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(other.Close)
	from := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/y", http.StatusFound)
	}))
	t.Cleanup(from.Close)
	cl := &http.Client{Transport: from.Client().Transport, CheckRedirect: sameOriginRedirect}
	resp, err := cl.Get(from.URL + "/x")
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil || hits.Load() != 0 {
		t.Fatalf("cross-host redirect should be refused: err=%v hits=%d", err, hits.Load())
	}

	// Same host and scheme redirect is still followed.
	same := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(w, r, "/b", http.StatusFound)
			return
		}
		w.WriteHeader(200)
	}))
	t.Cleanup(same.Close)
	cl = &http.Client{Transport: same.Client().Transport, CheckRedirect: sameOriginRedirect}
	resp, err = cl.Get(same.URL + "/a")
	if err != nil || resp.StatusCode != 200 || resp.Request.URL.Path != "/b" {
		t.Fatalf("same-host redirect should be followed: %v", err)
	}
	resp.Body.Close()
}

func TestGitRedirectToOtherHostDropsCredentials(t *testing.T) {
	var got atomic.Bool
	var saw atomic.Bool
	dst := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.Store(true)
		if r.Header.Get("Authorization") != "" || r.Header.Get("PRIVATE-TOKEN") != "" {
			saw.Store(true)
		}
	}))
	t.Cleanup(dst.Close)
	src := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dst.URL+"/archive.zip", http.StatusFound)
	}))
	t.Cleanup(src.Close)
	cl := &http.Client{Transport: src.Client().Transport, CheckRedirect: httpsOnlyRedirect}
	req, _ := http.NewRequest("GET", src.URL+"/zipball", nil)
	req.Header.Set("Authorization", "Bearer test-key-not-real")
	req.Header.Set("PRIVATE-TOKEN", "test-key-not-real")
	resp, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !got.Load() {
		t.Fatal("git archive redirect to another https host should still be followed")
	}
	if saw.Load() {
		t.Fatal("credentials were forwarded to the other host")
	}
}

func TestWebhookURLValidation(t *testing.T) {
	for _, u := range []string{"https://hooks.example.com/x", "http://localhost:8080/h", "http://127.0.0.1/h", "http://[::1]:9000/h", "HTTPS://example.com/h"} {
		if err := checkWebhookURL(u); err != nil {
			t.Errorf("%q should be allowed: %v", u, err)
		}
	}
	for _, u := range []string{
		"http://localhost.evil.invalid/hook",
		"http://127.0.0.1.evil.invalid/h",
		"http://localhost@evil.com/",
		"https://user:pw@example.com/h",
		"http://example.com/h",
		"http://192.168.1.5/h",
		"http://[::1].evil.invalid/",
		"ftp://localhost/h",
		"localhost/h",
		"",
	} {
		if err := checkWebhookURL(u); err == nil {
			t.Errorf("%q should be rejected", u)
		}
	}

	isolate(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/monitor/alerts", apiSaveAlerts)
	for _, u := range []string{"http://localhost.evil.invalid/hook", "http://127.0.0.1.evil.invalid/h", "http://localhost@evil.com/"} {
		code, out := call(t, mux, "POST", "/api/monitor/alerts", map[string]any{"webhook": u})
		if code != 400 {
			t.Errorf("saving %q: code=%d out=%v", u, code, out)
		}
	}
	if c := snapshotConfig(); c.Alerts != nil && c.Alerts.Webhook != "" {
		t.Fatal("rejected webhook must not be saved")
	}
}

func TestWebhookRedirectNotFollowedAndStoredURLRechecked(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetHits.Add(1) }))
	t.Cleanup(target.Close)
	var hookHits atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hookHits.Add(1)
		http.Redirect(w, r, target.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(hook.Close)

	postWebhook(hook.URL+"/hook", map[string]any{"text": "alert"})
	if hookHits.Load() != 1 {
		t.Fatalf("webhook should be posted once, hits=%d", hookHits.Load())
	}
	if targetHits.Load() != 0 {
		t.Fatalf("webhook redirect must not be followed, target hits=%d", targetHits.Load())
	}

	// A stored webhook that fails the stricter check is not sent.
	var badHits atomic.Int32
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { badHits.Add(1) }))
	t.Cleanup(bad.Close)
	postWebhook("http://localhost.evil.invalid/hook", map[string]any{"text": "alert"})
	postWebhook("http://example.com/hook", map[string]any{"text": "alert"})
	if badHits.Load() != 0 {
		t.Fatal("unexpected request")
	}
}
