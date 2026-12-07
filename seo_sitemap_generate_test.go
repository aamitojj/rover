package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedSitemapExclusions(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"index.html":     "<html><body>Home</body></html>",
		"about.html":     "<html><body>About</body></html>",
		"private.html":   "<meta name='robots' content='noindex'>",
		"redirect.html":  "<meta http-equiv='refresh' content='0;url=/'>",
		"duplicate.html": "<link rel='canonical' href='https://example.com/about.html'>",
		"404.html":       "<html>Not found</html>",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := dirEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := newWorkspace(entries, "sitemap test")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	base, err := sitemapBase("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	b, count, skipped, err := generateSitemap(ws, base)
	if err != nil || count != 2 || skipped != 4 || !strings.Contains(string(b), "https://example.com/about.html") || strings.Contains(string(b), "private.html") {
		t.Fatalf("unexpected sitemap %s: %d, %d, %v", b, count, skipped, err)
	}
	if _, err := sitemapBase("https://example.com/path?token=abc"); err == nil {
		t.Fatal("unsafe origin accepted")
	}
}
