//go:build realnginx

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Validates lite configs with a real nginx: go test -tags realnginx -run RealNginx .
func TestRealNginxLite(t *testing.T) {
	dir := t.TempDir()
	os.Chmod(dir, 0o755)
	var inc string
	for _, slug := range []string{"shop", "my-blog"} {
		src := t.TempDir()
		os.WriteFile(filepath.Join(src, "_redirects"), []byte("/old /new 301\n/app/* /index.html 200\n/blog/:slug /posts/:slug 302\n"), 0o644)
		os.WriteFile(filepath.Join(src, "_headers"), []byte("/*\n  X-Frame-Options: DENY\n/assets/*\n  Cache-Control: public, max-age=31536000\n"), 0o644)
		rules := loadSiteRules("", src)
		fs := &siteFiles{}
		conf := generateNginxConf(rules, fs)
		s := &Site{Slug: slug, Domain: slug + ".example", IncludeWWW: true, Primary: "apex"}
		conf = siteConfExtras(conf, s)
		base := filepath.Join(dir, slug)
		os.MkdirAll(filepath.Join(base, "html"), 0o755)
		os.MkdirAll(filepath.Join(base, "nginx"), 0o755)
		lc := liteConf(conf, slug, base, liteHosts(s, &ServerProfile{ServerIP: "192.168.1.9"}))
		p := filepath.Join(base, "nginx", "default.conf")
		os.WriteFile(p, []byte(lc), 0o644)
		inc += "include " + p + ";\n"
	}
	main := "pid " + dir + "/nginx.pid;\nerror_log " + dir + "/error.log;\nevents {}\nhttp {\naccess_log off;\n" + inc + "}\n"
	mp := filepath.Join(dir, "nginx.conf")
	os.WriteFile(mp, []byte(main), 0o644)
	out, err := exec.Command("sudo", "/usr/sbin/nginx", "-t", "-c", mp).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}

func TestRealNginxHTTP(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "html")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"index.html": "<h1>home</h1>",
		"404.html":   "missing page",
		"_redirects": "/old /new 301\n/app/* /index.html 200\n",
		"_headers":   "/*\n  X-Rover-Test: yes\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	conf := generateNginxConf(loadSiteRules("", root), &siteFiles{files: map[string]fileInfo{"index.html": {}, "404.html": {}}})
	conf = strings.ReplaceAll(conf, "listen 80 default_server;", "listen "+addr+" default_server;")
	conf = strings.ReplaceAll(conf, "/usr/share/nginx/html", root)
	main := "pid " + dir + "/nginx.pid;\nerror_log " + dir + "/error.log;\nevents {}\nhttp {\naccess_log off;\n" + conf + "\n}\n"
	fp := filepath.Join(dir, "nginx.conf")
	if err := os.WriteFile(fp, []byte(main), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/usr/sbin/nginx", "-p", dir+"/", "-c", fp, "-g", "daemon off; master_process off;")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := "http://" + addr
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get(base + "/")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(filepath.Join(dir, "error.log"))
			t.Fatalf("nginx failed to start: %v: %s", err, b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, tc := range []struct {
		path string
		code int
		body string
	}{
		{"/", 200, "<h1>home</h1>"},
		{"/app/deep", 200, "<h1>home</h1>"},
		{"/missing", 404, "missing page"},
		{"/_headers", 404, ""},
		{"/old", 301, ""},
	} {
		resp, err := client.Get(base + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.code || (tc.body != "" && !strings.Contains(string(b), tc.body)) {
			t.Fatalf("%s: status %d, body %q, error %v", tc.path, resp.StatusCode, b, err)
		}
		if tc.path == "/" && resp.Header.Get("X-Rover-Test") != "yes" {
			t.Fatal("custom response header missing")
		}
		if tc.path == "/old" && resp.Header.Get("Location") != "/new" {
			t.Fatal(fmt.Sprintf("redirect location %q", resp.Header.Get("Location")))
		}
	}
}
