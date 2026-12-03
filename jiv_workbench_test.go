package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkbenchNames(t *testing.T) {
	for _, req := range []workbenchRequest{
		{Files: []string{"index.html", "INDEX.HTML"}},
		{NewFiles: []string{"../outside.html"}},
		{NewFiles: []string{"src/.env.txt"}},
		{Files: []string{"src//main.js"}},
	} {
		if workbenchNames(req) == nil {
			t.Fatalf("accepted invalid paths: %+v", req)
		}
	}
	if err := workbenchNames(workbenchRequest{Files: []string{"index.html"}, NewFiles: []string{"blog/new.html"}}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkbenchBatchIsolated(t *testing.T) {
	root := t.TempDir()
	original := "<html><title>Old</title><body><h1>Old</h1></body></html>"
	p := filepath.Join(root, "index.html")
	if err := os.WriteFile(p, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := dirEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := newWorkspace(entries, "batch test")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	before, err := workbenchManifest(ws)
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := studioReadFile(ws, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if err := workbenchApply(ws, []workbenchEdit{
		{File: "index.html", SHA256: hash, Replacement: "<html><title>New</title><body><h1>New</h1></body></html>"},
		{File: "blog/new.html", Create: true, Replacement: "<html><title>New blog</title><body>New blog</body></html>"},
	}); err != nil {
		t.Fatal(err)
	}
	after, err := workbenchManifest(ws)
	if err != nil || before == after {
		t.Fatal("manifest did not change")
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != original {
		t.Fatal("original changed")
	}
	if _, err := os.Stat(filepath.Join(root, "blog", "new.html")); !os.IsNotExist(err) {
		t.Fatal("new file escaped snapshot")
	}
	if _, err := workbenchNewPath(ws, "INDEX.HTML"); err == nil {
		t.Fatal("case alias accepted")
	}
}

func TestWorkbenchSEO(t *testing.T) {
	p, err := inspectWorkbenchHTML(strings.NewReader("<html><head><title>Example</title></head><body><h1>Heading</h1><p>Two words</p><script>ignored script text</script><img src='x'><a href='/about'>About</a></body></html>"), "index.html")
	if err != nil || p.Title != "Example" || p.Words != 4 || p.H1 != 1 || p.MissingAlt != 1 || p.Links != 1 {
		t.Fatalf("unexpected audit: %+v %v", p, err)
	}
	if len(p.Findings) != 3 {
		t.Fatalf("expected missing description, short text and missing alt: %v", p.Findings)
	}
}

func TestWorkbenchGoogleSample(t *testing.T) {
	rows := make([][]string, 25)
	for i := range rows {
		rows[i] = []string{"query", "10"}
	}
	got := workbenchGoogleTable(map[string]any{"connected": true, "provider": "search-console", "who": "private", "table": map[string]any{"headers": []string{"query", "clicks"}, "rows": rows}})
	if got["returned_rows"] != 25 || got["sample_size"] != 20 || got["who"] != nil {
		t.Fatalf("bad sample: %+v", got)
	}
}
