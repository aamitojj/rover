package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRedactHidesURLPasswordsAndEnvNames(t *testing.T) {
	cases := []struct{ in, secret string }{
		{"connecting to postgres://appuser:S3cr3tPw@db.example.com:5432/app", "S3cr3tPw"},
		{"clone https://user:p%40ssword@github.com/org/repo.git", "p%40ssword"},
		{"redis://:onlypass@cache:6379", "onlypass"},
		{"CLOUDFLARE_API_TOKEN=cf-token-value-123", "cf-token-value-123"},
		{"DO_TOKEN=dop_v1_abcdef", "dop_v1_abcdef"},
		{"MY_SECRET=topsecretvalue", "topsecretvalue"},
		{"AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI", "wJalrXUtnFEMI"},
		{"DB_PASSWORD=hunter2hunter", "hunter2hunter"},
		{"export STRIPE_KEY=sk_live_abcdef", "sk_live_abcdef"},
		{"key=abcdef123", "abcdef123"},
		{"pass=abcdef123", "abcdef123"},
		{"PASSWORD%3DS3cr3t", "S3cr3t"},
		{"password%3ds3cr3tvalue", "s3cr3tvalue"},
		{"token%3A%20abcdef123", "abcdef123"},
		{"CLOUDFLARE_API_TOKEN%3Dcf-encoded-123", "cf-encoded-123"},
	}
	for _, c := range cases {
		out := redact(c.in, false)
		if strings.Contains(out, c.secret) {
			t.Errorf("%q: secret still visible in %q", c.in, out)
		}
		if !strings.Contains(out, "[hidden]") {
			t.Errorf("%q: nothing hidden in %q", c.in, out)
		}
	}
	if out := redact("postgres://appuser:S3cr3tPw@db:5432/app", false); out != "postgres://appuser:[hidden]@db:5432/app" {
		t.Errorf("URL user and host should stay visible: %q", out)
	}
}

func TestRedactKeepsOrdinaryWordsAroundKeyAndPass(t *testing.T) {
	for _, s := range []string{
		"key frame interval is 2 seconds",
		"pass through the proxy",
		"monkey=banana",
		"keyboard=us layout",
		"bypass=true",
		"token expired, please sign in again",
		"password reset link sent",
		"https://example.com/path?q=1",
		"listening on http://localhost:8080",
	} {
		if out := redact(s, false); out != s {
			t.Errorf("ordinary log changed: %q => %q", s, out)
		}
	}
}

// scriptPayloads are values that must never run as shell code.
func scriptPayloads(marker string) []string {
	bt := "`"
	return []string{
		"x; touch " + marker + "; ",
		"$(touch " + marker + ")",
		bt + "touch " + marker + bt,
		`x'" ; touch ` + marker + ` ; #`,
		"x\ntouch " + marker,
		"x' ; touch " + marker + " ; '",
		`x"; touch ` + marker + `; "`,
		`x"$(touch ` + marker + `)"`,
	}
}

func runScriptNoMarker(t *testing.T, name, script, marker string) {
	t.Helper()
	for _, sh := range []string{"bash", "sh"} {
		if _, err := exec.LookPath(sh); err != nil {
			continue
		}
		cmd := exec.Command(sh, "-c", script)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
		_, _ = cmd.CombinedOutput()
		if _, err := os.Stat(marker); err == nil {
			os.Remove(marker)
			t.Errorf("%s: payload ran under %s", name, sh)
		}
		// Syntax check with bash only: these scripts use bash features, and
		// /bin/sh here is dash, which rejects ordinary scripts too.
		if sh == "bash" {
			if out, err := exec.Command(sh, "-n", "-c", script).CombinedOutput(); err != nil {
				t.Errorf("%s: bash -n rejected script: %v\n%s", name, err, out)
			}
		}
	}
}

func TestScriptBuildersQuoteSlugAndRelease(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "pwned")
	for _, p := range scriptPayloads(marker) {
		base := "/tmp/rover-quote-test/" + p
		runScriptNoMarker(t, "directDelete", directDeleteScript(base, p, false), marker)
		runScriptNoMarker(t, "directDeleteKeep", directDeleteScript("/var/www/site", p, true), marker)
		runScriptNoMarker(t, "activate", activateScript("/var/www/site", p, p, true, "ok", []string{"example.com"}), marker)
		runScriptNoMarker(t, "activateCoolify", activateScript("/var/www/site", p, "app-uuid", false, "ok", nil), marker)
		runScriptNoMarker(t, "release", releaseScript("/var/www/site", "/tmp/"+p, p, &Site{Slug: "ok"}, "server {}", nil), marker)
		runScriptNoMarker(t, "releaseInc", releaseScript("/var/www/site", "/tmp/up.tar.gz", p, &Site{Slug: "ok"}, "server {}", &incPlan{Prev: p}), marker)
		runScriptNoMarker(t, "liteShellFuncs", liteShellFuncs(p)+"\ntrue", marker)
		runScriptNoMarker(t, "incPrelude", incPrelude(&incPlan{Prev: p})+"\ntrue", marker)
	}
	// Ordinary values still produce a working script.
	if s := directDeleteScript("/var/www/site", "shop", false); !strings.Contains(s, "shop") {
		t.Errorf("slug missing from delete script: %s", s)
	}
}

func TestLoadConfigDropsInvalidSlugs(t *testing.T) {
	isolate(t)
	p, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"config_version":` + strconv.Itoa(currentConfigVersion) + `,"ssh_port":22,"ssh_user":"root","sites":[{"slug":"shop","name":"Shop"},{"slug":"x; touch /tmp/nope","name":"Bad"},{"slug":"Blog","name":"Upper"},{"slug":"blog-2","name":"Blog"}]}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	var warned bool
	oldHook := notifyHook
	notifyHook = func(level, site, text string) {
		if level == "warn" && strings.Contains(text, "invalid project id") {
			warned = true
		}
	}
	t.Cleanup(func() { notifyHook = oldHook })
	if err := loadConfig(); err != nil {
		t.Fatal(err)
	}
	c := snapshotConfig()
	var got []string
	for _, s := range c.Sites {
		got = append(got, s.Slug)
	}
	if strings.Join(got, ",") != "shop,blog-2" {
		t.Errorf("sites after load: %v", got)
	}
	if !warned {
		t.Error("no notice about ignored projects")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var saved Config
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	for _, s := range saved.Sites {
		if !validSlug(s.Slug) {
			t.Errorf("invalid slug %q saved back", s.Slug)
		}
	}
}
