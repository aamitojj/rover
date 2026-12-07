package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStudioBatchRejectsStaleBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"index.html": "<html><title>Old</title></html>", "style.css": "body{color:red}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := dirEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := newWorkspace(entries, "batch test")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	old, hash, err := studioReadFile(ws, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	_, cssHash, err := studioReadFile(ws, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	edits := []studioEdit{{File: "index.html", SHA256: hash, Replacement: "<html><title>New</title></html>"}, {File: "style.css", SHA256: "stale", Replacement: "body{color:blue}"}}
	if _, _, err := studioApplyBatch(ws, edits); err == nil {
		t.Fatal("accepted stale batch")
	}
	got, _, err := studioReadFile(ws, "index.html")
	if err != nil || got != old {
		t.Fatal("partially applied invalid batch")
	}
	edits[1].SHA256 = cssHash
	if _, _, err := studioApplyBatch(ws, edits); err != nil {
		t.Fatal(err)
	}
	got, _, err = studioReadFile(ws, "style.css")
	if err != nil || got != edits[1].Replacement {
		t.Fatal("valid batch not applied")
	}
	original, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil || string(original) != old {
		t.Fatal("original changed")
	}
	if studioBatchPaths([]string{"index.html", "INDEX.HTML"}) == nil {
		t.Fatal("accepted case-insensitive duplicate")
	}
}
