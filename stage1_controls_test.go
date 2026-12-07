package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectServingRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "shop")
	if err := os.MkdirAll(filepath.Join(base, "nginx"), 0o755); err != nil {
		t.Fatal(err)
	}
	inc := filepath.Join(dir, "dilreet-shop.conf")
	for p, data := range map[string]string{
		filepath.Join(base, "nginx", "default.conf"): "config",
		inc:                                          "include " + base + "/nginx/default.conf;\n",
		filepath.Join(dir, "nginx"):                  "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(p, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, enable := range []bool{false, true} {
		cmd := exec.Command("bash", "-c", directServingScript(base, "shop", enable))
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HP_NGINX_CONFD="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		_, err := os.Stat(inc)
		if enable && err != nil || !enable && !os.IsNotExist(err) {
			t.Fatalf("include state for enable=%t: %v", enable, err)
		}
	}
}

func TestManagedCertCommand(t *testing.T) {
	s := certbotScript("shop", "admin@example.com", []string{"shop.example", "bad$(id).example", "bad;name.example"})
	for _, want := range []string{"certonly --nginx", "rover-shop", "shop.example", "certbot.timer", "hp_conf_install"} {
		if !strings.Contains(s, want) {
			t.Fatal("missing " + want)
		}
	}
	if strings.Contains(s, "bad$(id)") || strings.Contains(s, "bad;name") {
		t.Fatal("unsafe host in certificate command")
	}
}

func TestManagedTLSRetainedAcrossReleases(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "site")
	cert := filepath.Join(dir, "certs", "rover-shop")
	for _, p := range []string{filepath.Join(base, "nginx"), cert} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"fullchain.pem", "privkey.pem"} {
		if err := os.WriteFile(filepath.Join(cert, name), []byte("test certificate fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "nginx"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "candidate.conf")
	if err := os.WriteFile(conf, []byte(liteConf(defaultNginxConf(), "shop", base, []string{"shop.example"})), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		cmd := exec.Command("bash", "-c", "set -e\nBASE="+shellQuote(base)+"\n"+liteShellFuncs("shop")+"\nhp_conf_install "+shellQuote(conf))
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HP_NGINX_CONFD="+dir, "HP_NGINX_CERT_ROOT="+filepath.Join(dir, "certs"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("install %d: %v %s", i, err, out)
		}
		data, err := os.ReadFile(filepath.Join(base, "nginx", "default.conf"))
		if err != nil || !strings.Contains(string(data), "ssl_certificate "+cert+"/fullchain.pem;") || strings.Contains(string(data), "ssl-cert-snakeoil") {
			t.Fatalf("managed certificate not retained: %v %s", err, data)
		}
	}
}
