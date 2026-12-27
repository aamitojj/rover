package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeDay(t *testing.T, site, day string) string {
	t.Helper()
	dir := analyticsDir(site)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, day+".jsonl")
	if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnalyticsRetentionPrunesOldDays(t *testing.T) {
	isolate(t)
	day := func(ago int) string { return time.Now().UTC().AddDate(0, 0, -ago).Format("2006-01-02") }
	old := writeDay(t, "shop", day(120))
	edge := writeDay(t, "shop", day(30))
	recent := writeDay(t, "shop", day(1))
	if n := pruneAllAnalytics(); n != 1 {
		t.Fatalf("projects pruned: %d", n)
	}
	if fileExists(old) {
		t.Error("120-day-old analytics kept with default 90 days")
	}
	if !fileExists(edge) || !fileExists(recent) {
		t.Error("recent analytics removed")
	}
	// Custom retention.
	_ = withConfig(func(c *Config) error { c.Analytics = &AnalyticsSettings{Enabled: true, RetentionDays: 7}; return nil })
	pruneAllAnalytics()
	if fileExists(edge) {
		t.Error("30-day-old analytics kept with 7-day retention")
	}
	if !fileExists(recent) {
		t.Error("1-day-old analytics removed with 7-day retention")
	}
}

func TestAnalyticsRetentionTickRunsDaily(t *testing.T) {
	isolate(t)
	retentionMu.Lock()
	lastRetentionRun = time.Time{}
	retentionMu.Unlock()
	day := func(ago int) string { return time.Now().UTC().AddDate(0, 0, -ago).Format("2006-01-02") }
	now := time.Now()
	analyticsRetentionTick(now)
	old := writeDay(t, "blog", day(200))
	analyticsRetentionTick(now.Add(time.Hour))
	if !fileExists(old) {
		t.Fatal("prune ran again within a day")
	}
	analyticsRetentionTick(now.Add(25 * time.Hour))
	if fileExists(old) {
		t.Fatal("prune did not run after a day")
	}
	// The background tick also prunes when background checks are off.
	_ = withConfig(func(c *Config) error { off := false; c.BackgroundChecks = &off; return nil })
	retentionMu.Lock()
	lastRetentionRun = time.Time{}
	retentionMu.Unlock()
	old = writeDay(t, "blog", day(200))
	backgroundTick(t.Context(), time.Now())
	if fileExists(old) {
		t.Fatal("background tick did not prune")
	}
}

func crashDirT(t *testing.T) string {
	t.Helper()
	d, err := crashDir()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCrashReportRedactedAndRotated(t *testing.T) {
	isolate(t)
	writeCrashReport("test", "boom password=hunter2secret at 203.0.113.9", []byte("goroutine 1 [running]:\nAuthorization: Bearer abcdef123456\n"))
	dir := crashDirT(t)
	names := crashFiles(dir)
	if len(names) != 1 {
		t.Fatalf("reports: %v", names)
	}
	b, _ := os.ReadFile(filepath.Join(dir, names[0]))
	text := string(b)
	for _, secret := range []string{"hunter2secret", "abcdef123456", "203.0.113.9"} {
		if strings.Contains(text, secret) {
			t.Errorf("crash report still contains %q:\n%s", secret, text)
		}
	}
	for _, want := range []string{"Version: " + Version, "System: ", "Where: test"} {
		if !strings.Contains(text, want) {
			t.Errorf("crash report missing %q", want)
		}
	}
	for i := 0; i < 12; i++ {
		writeCrashReport("test", i, []byte("stack"))
	}
	if n := len(crashFiles(dir)); n != maxCrashReports {
		t.Errorf("kept %d reports, want %d", n, maxCrashReports)
	}
}

func TestCrashMiddlewareRecordsPanic(t *testing.T) {
	isolate(t)
	h := crashMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("handler broke token=abcdef123456") }))
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic should continue to net/http")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/state", nil))
	}()
	names := crashFiles(crashDirT(t))
	if len(names) != 1 {
		t.Fatalf("reports: %v", names)
	}
	b, _ := os.ReadFile(filepath.Join(crashDirT(t), names[0]))
	if strings.Contains(string(b), "abcdef123456") || !strings.Contains(string(b), "HTTP handler GET /api/state") {
		t.Errorf("report: %s", b)
	}
}

func TestCrashNoticePendingAndDismiss(t *testing.T) {
	isolate(t)
	if name, _ := latestUnseenCrash(); name != "" {
		t.Fatal("pending without reports")
	}
	writeCrashReport("test", "oops", []byte("stack"))
	name, report := latestUnseenCrash()
	if name == "" || !strings.Contains(report, "oops") {
		t.Fatalf("expected pending report, got %q", name)
	}
	if err := dismissCrashes(); err != nil {
		t.Fatal(err)
	}
	if name, _ := latestUnseenCrash(); name != "" {
		t.Fatal("dismissed report still pending")
	}
	time.Sleep(1100 * time.Millisecond)
	writeCrashReport("test", "again", []byte("stack"))
	if name, _ := latestUnseenCrash(); name == "" {
		t.Fatal("new report after dismiss should be pending")
	}
}

func TestCrashIssueURLFitsAndIsRedacted(t *testing.T) {
	isolate(t)
	writeCrashReport("test", "password=hunter2secret", []byte(strings.Repeat("frame github.com/x.Func\n", 2000)))
	_, report := latestUnseenCrash()
	u := crashIssueURL(report)
	if len(u) > maxCrashURLLen {
		t.Errorf("URL length %d", len(u))
	}
	if !strings.HasPrefix(u, "https://github.com/aamitojj/rover/issues/new?title=") {
		t.Errorf("URL %s", u[:60])
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	body := parsed.Query().Get("body")
	if strings.Contains(body, "hunter2secret") || !strings.Contains(body, "[truncated]") {
		t.Errorf("body not redacted or not truncated")
	}
}
