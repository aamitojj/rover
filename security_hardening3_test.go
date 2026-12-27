package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestSSHUserValidation(t *testing.T) {
	for _, u := range []string{"root", "ubuntu", "deploy_user", "_svc", "a", "user-1", strings.Repeat("a", 32)} {
		if err := checkSSHUser(u); err != nil {
			t.Errorf("%q should be valid: %v", u, err)
		}
	}
	for _, u := range []string{"", "Root", "ubuntu.admin", "1user", "-oProxyCommand=x", "root; rm -rf /", "root'", `root"`, "root$(id)", "a b", "root\n", "user@host", strings.Repeat("a", 33), "../root"} {
		if err := checkSSHUser(u); err == nil {
			t.Errorf("%q should be rejected", u)
		}
	}
}

func TestSSHUserRejectedOnSave(t *testing.T) {
	isolate(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/server", apiSaveServer)
	for _, u := range []string{"root; id", "-oProxyCommand=calc", "Root", "a b"} {
		code, out := call(t, mux, "POST", "/api/server", map[string]any{"ip": "203.0.113.10", "user": u})
		msg, _ := out["error"].(string)
		if code != 400 || !strings.Contains(msg, "SSH user") {
			t.Errorf("user %q: code=%d out=%v", u, code, out)
		}
	}
	if c := snapshotConfig(); c.ServerIP == "203.0.113.10" {
		t.Fatal("rejected SSH user must not be saved")
	}
	code, out := call(t, mux, "POST", "/api/server", map[string]any{"ip": "203.0.113.10", "user": "ubuntu"})
	if code != 200 || snapshotConfig().SSHUser != "ubuntu" {
		t.Fatalf("valid user should be saved: code=%d out=%v", code, out)
	}

	for _, u := range []string{"pi; id", "Pi", "x y"} {
		if _, err := addHomeServer("home", "192.168.1.50", 22, u); err == nil || !strings.Contains(err.Error(), "SSH user") {
			t.Errorf("home server user %q: expected SSH user error, got %v", u, err)
		}
	}
	if _, err := addHomeServer("home", "192.168.1.50", 22, "pi"); err != nil {
		t.Fatalf("valid home user: %v", err)
	}
}

func TestSSHUserRejectedBeforeConnect(t *testing.T) {
	isolate(t)
	_ = withConfig(func(c *Config) error {
		c.ServerIP, c.SSHUser = "203.0.113.10", "root; id"
		return nil
	})
	if _, _, err := connectSSHLocked("", ""); err == nil || !strings.Contains(err.Error(), "SSH user") {
		t.Fatalf("saved crafted user should be refused before connecting, got %v", err)
	}
	if _, err := connectProfile(&Config{}, &ServerProfile{ID: "s1", Label: "other", SSHUser: "root$(id)"}); err == nil || !strings.Contains(err.Error(), "SSH user") {
		t.Fatalf("saved crafted profile user should be refused, got %v", err)
	}
}

func TestJobLogsRedactSecrets(t *testing.T) {
	j := &Job{ID: "t"}
	secrets := []string{"ghp_abcdefghijklmnopqrstuvwxyz0123", "hunter2secret"}
	j.Logf("cloning with token: %s", secrets[0])
	_, _ = j.Write([]byte("password=hunter2secret\n"))
	// Secret split across writes, finished by a newline.
	_, _ = j.Write([]byte("github token ghp_abcdefghij"))
	_, _ = j.Write([]byte("klmnopqrstuvwxyz0123\nplain line\n"))
	// Secret split across writes, left unfinished at the end.
	_, _ = j.Write([]byte("api_key=split"))
	_, _ = j.Write([]byte("secret99"))
	j.finish(nil)
	got := strings.Join(j.Lines(100), "\n")
	for _, s := range []string{secrets[0], secrets[1], "ghp_abcdefghij", "splitsecret99"} {
		if strings.Contains(got, s) {
			t.Errorf("secret %q still in job log:\n%s", s, got)
		}
	}
	if !strings.Contains(got, "[hidden]") || !strings.Contains(got, "plain line") {
		t.Errorf("expected redacted lines and plain text kept:\n%s", got)
	}

	j2 := &Job{ID: "t2"}
	j2.finish(errString("login failed: password=hunter2secret"))
	if strings.Contains(strings.Join(j2.Lines(100), "\n"), "hunter2secret") || strings.Contains(j2.snapshot(0)["error"].(string), "hunter2secret") {
		t.Error("secret in job error was not redacted")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
