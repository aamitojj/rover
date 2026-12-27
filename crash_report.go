package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// Opt-in crash reports. When Rover crashes, a redacted report is written to
// <config folder>/crashes. Nothing is sent anywhere. The UI offers to open a
// prefilled GitHub issue, which the user can review and submit, or dismiss.

const (
	maxCrashReports = 10
	maxCrashURLLen  = 6000
	crashIssueBase  = "https://github.com/aamitojj/rover/issues/new"
)

var crashMu sync.Mutex

// Extra patterns for crash reports, in case a stack or error contains an
// auth header or token that the general log redaction does not catch.
var crashExtraRedact = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9\-._~+/=]{8,}`),
	regexp.MustCompile(`\b(gh[pousr]_|github_pat_|sk-|xox[baprs]-|ya29\.|GOCSPX-)[A-Za-z0-9\-._~+/=]{6,}`),
	regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`),
}

func redactCrash(s string) string {
	// Run before redact(), which can replace "Bearer" itself and leave the token.
	for _, re := range crashExtraRedact {
		s = re.ReplaceAllString(s, "[hidden]")
	}
	return redact(s, true)
}

func crashDir() (string, error) {
	d, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "crashes"), nil
}

var reCrashName = regexp.MustCompile(`^crash-[0-9]{8}-[0-9]{6}(\.[0-9]+)?\.txt$`)

// writeCrashReport saves a redacted crash report and keeps the newest 10.
func writeCrashReport(where string, r any, stack []byte) string {
	crashMu.Lock()
	defer crashMu.Unlock()
	dir, err := crashDir()
	if err != nil {
		return ""
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	now := time.Now()
	name := "crash-" + now.Format("20060102-150405") + ".txt"
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			break
		}
		name = fmt.Sprintf("crash-%s.%d.txt", now.Format("20060102-150405"), i)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Rover crash report\n")
	fmt.Fprintf(&b, "Version: %s\n", Version)
	fmt.Fprintf(&b, "System: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "Time: %s\n", now.Format(time.RFC3339))
	fmt.Fprintf(&b, "Where: %s\n", where)
	fmt.Fprintf(&b, "Error: %v\n\n", r)
	b.Write(stack)
	text := redactCrash(b.String())
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		return ""
	}
	rotateCrashReports(dir)
	return name
}

func crashFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && reCrashName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

func rotateCrashReports(dir string) {
	names := crashFiles(dir)
	for len(names) > maxCrashReports {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

// recordPanic writes a crash report for a recovered panic.
func recordPanic(where string, r any) {
	defer func() { _ = recover() }()
	writeCrashReport(where, r, debug.Stack())
}

// recoverMain records a crash in the main goroutine, then lets it crash as before.
func recoverMain() {
	if r := recover(); r != nil {
		recordPanic("main", r)
		panic(r)
	}
}

// crashMiddleware records panics in HTTP handlers. net/http recovers them
// afterwards, so the request still fails the same way as before.
func crashMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p != http.ErrAbortHandler {
					recordPanic("HTTP handler "+r.Method+" "+r.URL.Path, p)
				}
				panic(p)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func crashSeenPath(dir string) string { return filepath.Join(dir, "seen.txt") }

func crashSeen(dir string) string {
	b, err := os.ReadFile(crashSeenPath(dir))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// latestUnseenCrash returns the newest crash report not yet dismissed.
func latestUnseenCrash() (string, string) {
	crashMu.Lock()
	defer crashMu.Unlock()
	dir, err := crashDir()
	if err != nil {
		return "", ""
	}
	names := crashFiles(dir)
	if len(names) == 0 {
		return "", ""
	}
	last := names[len(names)-1]
	if last <= crashSeen(dir) {
		return "", ""
	}
	b, err := os.ReadFile(filepath.Join(dir, last))
	if err != nil {
		return "", ""
	}
	return last, string(b)
}

func dismissCrashes() error {
	crashMu.Lock()
	defer crashMu.Unlock()
	dir, err := crashDir()
	if err != nil {
		return err
	}
	names := crashFiles(dir)
	if len(names) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(crashSeenPath(dir), []byte(names[len(names)-1]+"\n"), 0o600)
}

// crashIssueURL builds a prefilled new-issue URL that fits URL length limits.
func crashIssueURL(report string) string {
	title := "Crash report: Rover " + Version
	prefix := "Rover closed unexpectedly. Please describe what you were doing:\n\n\n\nCrash report (secrets and IP addresses removed):\n\n```\n"
	suffix := "\n```\n"
	build := func(body string) string {
		return crashIssueBase + "?title=" + url.QueryEscape(title) + "&body=" + url.QueryEscape(prefix+body+suffix)
	}
	body := strings.TrimSpace(report)
	u := build(body)
	for len(u) > maxCrashURLLen && len(body) > 0 {
		cut := len(body) - (len(u) - maxCrashURLLen) - 16
		if cut < 0 {
			cut = 0
		}
		body = strings.TrimSpace(body[:cut]) + "\n[truncated]"
		u = build(body)
	}
	return u
}

func registerCrashRoutes(mux *http.ServeMux) {
	// The existing safe external-open handler (http/https only) was not
	// reachable before. The crash notice uses it to open the GitHub issue.
	mux.HandleFunc("POST /api/open-external", apiOpenExternal)
	mux.HandleFunc("GET /api/crash/pending", func(w http.ResponseWriter, r *http.Request) {
		name, report := latestUnseenCrash()
		if name == "" {
			writeJSON(w, 200, map[string]any{"pending": false})
			return
		}
		writeJSON(w, 200, map[string]any{"pending": true, "id": name, "report": report, "issue_url": crashIssueURL(report)})
	})
	mux.HandleFunc("POST /api/crash/dismiss", func(w http.ResponseWriter, r *http.Request) {
		if err := dismissCrashes(); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
