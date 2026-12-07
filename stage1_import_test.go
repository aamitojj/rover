package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSavedServerProfilePreservesCredentials(t *testing.T) {
	c := &Config{ActiveServer: "a", ServerIP: "192.0.2.1", SSHPort: 22, SSHUser: "opc", HostKey: "old", Servers: []*ServerProfile{
		{ID: "a", ServerIP: "192.0.2.1", SSHPort: 22},
		{ID: "b", ServerIP: "192.0.2.2", SSHPort: 22, SSHUser: "opc", SSHKeyPath: "saved-key", HostKey: "pinned", CoolifyToken: "saved-token"},
	}}
	selectSavedSSHProfile(c, "192.0.2.2", 22, "opc", "")
	if c.ActiveServer != "b" || c.HostKey != "pinned" || c.SSHKeyPath != "saved-key" || c.CoolifyToken != "saved-token" {
		t.Fatal("existing profile credentials were lost")
	}
}

func TestDirectImportDiscovery(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	root := t.TempDir()
	confd := t.TempDir()
	base := filepath.Join(root, "shop")
	rel := filepath.Join(base, "releases", "20261207-073000")
	for _, p := range []string{filepath.Join(base, "nginx"), rel, filepath.Join(root, "other")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(base, "nginx", "default.conf"), filepath.Join(rel, "index.html"), filepath.Join(base, "nginx", ".hosts")} {
		if err := os.WriteFile(p, []byte("test"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("releases/20261207-073000", filepath.Join(base, "html")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confd, "dilreet-shop.conf"), []byte("include "+base+"/nginx/default.conf;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", discoverDirectScript(root))
	cmd.Env = append(os.Environ(), "HP_NGINX_CONFD="+confd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	items := parseDirectImports(string(out))
	if len(items) != 1 || items[0].Slug != "shop" || items[0].Release != "20261207-073000" {
		t.Fatalf("unexpected discovery: %+v (%s)", items, out)
	}
}
