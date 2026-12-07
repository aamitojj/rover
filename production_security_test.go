package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnsafeUploadPaths(t *testing.T) {
	for _, p := range []string{"a/aux.txt", "a/file.txt:stream", "a/trailing. ", "a/COM1.txt", "a/line\nfeed", "a/../x"} {
		if _, err := cleanRel(p); err == nil {
			t.Errorf("accepted unsafe path %q", p)
		}
	}
}

func TestIncompleteWorkspaceCannotPublish(t *testing.T) {
	dir := writeTree(t, map[string]string{"index.html": "<h1>test</h1>"})
	entries, err := dirEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries = append(entries, entries[0])
	ws, err := newWorkspace(entries, "duplicate")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if !ws.unpackFailed {
		t.Fatal("duplicate upload was not marked incomplete")
	}
	if err := deployWorkspace(&Job{}, "unused", ws); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("incomplete deployment not blocked: %v", err)
	}
}

func TestTargetSpecificConnectionGate(t *testing.T) {
	c := &Config{Servers: []*ServerProfile{{ID: "local", Kind: "thispc"}, {ID: "direct", Engine: "lite"}, {ID: "legacy", Engine: "coolify"}}}
	for _, id := range []string{"local", "direct"} {
		if deploymentNeedsActiveSSH(c, &Site{Server: id}, false) {
			t.Fatalf("%s requires unrelated active SSH", id)
		}
	}
	if !deploymentNeedsActiveSSH(c, &Site{Server: "legacy"}, false) || deploymentNeedsActiveSSH(c, &Site{Server: "legacy"}, true) {
		t.Fatal("legacy or draft gate wrong")
	}
}

func TestLoopbackAPISecurity(t *testing.T) {
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name, host, origin, fetch, method, header string
		cookie                                    bool
		status                                    int
	}{
		{"valid read", "localhost:8787", "", "same-origin", "GET", "", true, 204},
		{"valid write", "127.0.0.1:8787", "http://127.0.0.1:8787", "same-origin", "POST", "1", true, 204},
		{"rebind", "evil.example", "", "", "GET", "", true, 403},
		{"cross site", "localhost:8787", "", "cross-site", "GET", "", true, 403},
		{"cross origin", "localhost:8787", "http://localhost:9999", "same-origin", "POST", "1", true, 403},
		{"no cookie", "localhost:8787", "", "", "GET", "", false, 401},
		{"no write header", "localhost:8787", "", "", "POST", "", true, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/state", nil)
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.fetch)
			r.Header.Set("X-Rover", tc.header)
			if tc.cookie {
				r.AddCookie(&http.Cookie{Name: "hp_session", Value: sessionToken})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d", w.Code, tc.status)
			}
		})
	}
}

func TestSecretRoundTripAndCorruption(t *testing.T) {
	enc, err := protectString("test secret")
	if err != nil {
		t.Fatal(err)
	}
	clear, err := unprotectString(enc)
	if err != nil || clear != "test secret" {
		t.Fatal("secret round trip failed")
	}
	if strings.HasPrefix(enc, "dpapi:") {
		if strings.Contains(enc, "test secret") {
			t.Fatal("secret exposed")
		}
		if _, err := unprotectString("dpapi:"); err == nil {
			t.Fatal("accepted empty encrypted credential")
		}
	}
}
