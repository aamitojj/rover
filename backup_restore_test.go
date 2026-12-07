package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func restoreTestArchive(t *testing.T, dir string, names ...string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, "rover-backup-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("test")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return f.Name()
}

func TestBackupRestoreExportIsolation(t *testing.T) {
	dir := t.TempDir()
	p := restoreTestArchive(t, dir, "projects/one/current/index.html", "projects/one/current/assets/style.css", "projects/two/current/secret.txt", "projects/one/deploys/old.zip")
	out, err := exportBackupProject(p, "one", dir)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 || z.File[0].Name != "index.html" || z.File[1].Name != "assets/style.css" {
		t.Fatal("export included unexpected files")
	}
	if _, err := localBackupPath(dir, "../"+filepath.Base(p)); err == nil {
		t.Fatal("accepted traversal")
	}
	for _, names := range [][]string{
		{"projects/one/current/../escape"},
		{"projects/one/current/a.txt", "projects/one/current/A.txt"},
		{"projects/one/current/a", "projects/one/current/a/b"},
		{"projects/one/current/CON.txt"},
	} {
		p := restoreTestArchive(t, dir, names...)
		if _, err := exportBackupProject(p, "one", dir); err == nil {
			t.Fatalf("accepted unsafe archive %v", names)
		}
	}
}
