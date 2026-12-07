package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectSwitchReloadFailureRestores(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "site")
	for _, p := range []string{filepath.Join(base, "nginx"), filepath.Join(base, "releases", "old"), filepath.Join(base, "releases", "new")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("releases/old", filepath.Join(base, "html")); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(base, "nginx", "default.conf")
	auth := filepath.Join(base, "nginx", ".htpasswd")
	for p, data := range map[string]string{conf: "old config", auth: "old access"} {
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"nginx", "systemctl", "service"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n[ \"$1\" = -t ] || exit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-c", "set -e\nBASE="+shellQuote(base)+"\n"+liteShellFuncs("shop")+directSwitchFuncs("shop")+"\nhp_switch_begin; trap hp_switch_exit EXIT\nprintf new > \"$BASE/nginx/default.conf\"\nrm \"$BASE/nginx/.htpasswd\"\nln -sfn releases/new \"$BASE/html\"\nhp_reload\nhp_switch_commit")
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HP_NGINX_CONFD="+dir)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "recovery files retained") {
		t.Fatalf("expected reload failure and recovery diagnostics: %v %s", err, out)
	}
	link, err := os.Readlink(filepath.Join(base, "html"))
	if err != nil || link != "releases/old" {
		t.Fatalf("old release not restored: %q %v", link, err)
	}
	for p, want := range map[string]string{conf: "old config", auth: "old access"} {
		data, err := os.ReadFile(p)
		if err != nil || string(data) != want {
			t.Fatalf("old file not restored: %q %v", data, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "nginx", ".switch-backup")); err != nil {
		t.Fatal("failed recovery must preserve snapshot", err)
	}
}
