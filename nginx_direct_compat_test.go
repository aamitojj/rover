package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxDirectWithoutPreviewCertificate(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	confd := filepath.Join(dir, "conf.d")
	base := filepath.Join(dir, "site")
	for _, p := range []string{bin, confd} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "nginx"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		cmd := exec.Command("bash", "-c", liteSiteScript(base, "test-site", []string{"test-site.local"}))
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "HP_NGINX_CONFD="+confd, "HP_NGINX_PREVIEW_TLS=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prepare: %v\n%s", err, out)
		}
	}
	run()
	run()
	conf, err := os.ReadFile(filepath.Join(base, "nginx", "default.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(conf), "ssl-cert-snakeoil") || strings.Contains(string(conf), "443 ssl") || !strings.Contains(string(conf), "server_name test-site.local;") {
		t.Fatalf("unexpected HTTP config:\n%s", conf)
	}
	if _, err := os.Stat(filepath.Join(confd, "dilreet-test-site.conf")); err != nil {
		t.Fatal(err)
	}
}
