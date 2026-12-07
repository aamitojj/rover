package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectDeletePreservesOtherSites(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "site")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	inc := filepath.Join(dir, "dilreet-shop.conf")
	other := filepath.Join(dir, "other.conf")
	for p, data := range map[string]string{inc: "include " + base + "/nginx/default.conf;\n", other: "other site", filepath.Join(dir, "nginx"): "#!/bin/sh\nexit 0\n"} {
		if err := os.WriteFile(p, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-c", directDeleteScript(base, "shop", true))
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HP_NGINX_CONFD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(inc); !os.IsNotExist(err) {
		t.Fatal("site include not removed")
	}
	for _, p := range []string{base, other} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDirectLogsAreProjectSpecific(t *testing.T) {
	s := directLogScript("/data/hostpanel/sites/shop", 30000)
	if !strings.Contains(s, "tail -n 20000") || strings.Contains(s, "/var/log/nginx") {
		t.Fatal(s)
	}
}
