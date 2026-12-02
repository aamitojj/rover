package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioAllowedFile(t *testing.T) {
	for _, path := range []string{"index.html", "src/main.ts", "blog/post.md"} {
		if !studioAllowedFile(path) {
			t.Fatalf("rejected %q", path)
		}
	}
	for _, path := range []string{"", "../index.html", "/index.html", "src/../index.html", "C:/index.html", "src\\index.html", ".env.txt", "src/credentials.js", "node_modules/a.js", "key.pem", "script.exe"} {
		if studioAllowedFile(path) {
			t.Fatalf("accepted %q", path)
		}
	}
}

func TestStudioDecodeEdit(t *testing.T) {
	got, err := studioDecodeEdit(`{"content":"<h1>New title</h1>"}`)
	if err != nil || got != "<h1>New title</h1>" {
		t.Fatalf("decode: %q, %v", got, err)
	}
	for _, answer := range []string{`{"content":""}`, `{"content":"hello","path":"../bad"}`, `{"content":"truncated`, `{"content":"hi"}{}`, `{"content":"\u0000"}`} {
		if _, err := studioDecodeEdit(answer); err == nil {
			t.Fatalf("accepted %q", answer)
		}
	}
}

func TestStudioSnapshotExport(t *testing.T) {
	dir := t.TempDir()
	original := "<html lang=\"en\"><title>Old</title><h1>Old</h1></html>"
	revised := "<html lang=\"en\"><title>New</title><h1>New</h1></html>"
	source := filepath.Join(dir, "index.html")
	if err := os.WriteFile(source, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := dirEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := newWorkspace(entries, "studio test")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	got, hash, err := studioReadFile(ws, "index.html")
	if err != nil || got != original || len(hash) != 64 {
		t.Fatalf("read: %q %q %v", got, hash, err)
	}
	if err := os.WriteFile(filepath.Join(ws.Root, "index.html"), []byte(revised), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := studioWriteZip(&buf, ws); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(z.File) != 1 || z.File[0].Name != "index.html" {
		t.Fatalf("bad export: %v", err)
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil || string(b) != revised {
		t.Fatalf("wrong replacement: %s %v", b, err)
	}
	old, err := os.ReadFile(source)
	if err != nil || string(old) != original {
		t.Fatal("original project changed")
	}
}
