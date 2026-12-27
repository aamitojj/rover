package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func installerTestSetup(t *testing.T) *mockGH {
	t.Helper()
	m := updateTestSetup(t)
	yes := true
	oldInstalled, oldAfter := installedCopyForTest, afterDownloadHook
	installedCopyForTest = &yes
	t.Cleanup(func() { installedCopyForTest, afterDownloadHook = oldInstalled, oldAfter })
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))
	return m
}

func TestInstallerDownloadsToPrivateRandomFolder(t *testing.T) {
	m := installerTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new", "Rover-Setup-0.7.0.exe": "setup"}, nil)
	var gotKind, gotPath string
	installHook = func(kind, path string) error {
		gotKind, gotPath = kind, path
		b, _ := os.ReadFile(path)
		if string(b) != "setup" {
			t.Errorf("installer content %q", b)
		}
		return nil
	}
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err != nil {
		t.Fatal(err)
	}
	if gotKind != "installer" {
		t.Fatalf("kind %q, path %q", gotKind, gotPath)
	}
	predictable := filepath.Join(os.TempDir(), "Rover-Setup-0.7.0.exe")
	if gotPath == predictable {
		t.Fatalf("installer is at the predictable path %s", gotPath)
	}
	dir := filepath.Dir(gotPath)
	if filepath.Dir(dir) != filepath.Clean(os.TempDir()) || !strings.HasPrefix(filepath.Base(dir), installerDirPrefix) || filepath.Base(dir) == installerDirPrefix {
		t.Fatalf("installer folder is not a random private folder: %s", gotPath)
	}
	if filepath.Base(gotPath) != "Rover-Setup-0.7.0.exe" {
		t.Fatalf("unexpected file name %s", gotPath)
	}
	_ = os.RemoveAll(dir)

	// A second download gets a different folder.
	var second string
	installHook = func(kind, path string) error { second = path; return nil }
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(second) == dir {
		t.Fatal("two downloads used the same folder")
	}
	_ = os.RemoveAll(filepath.Dir(second))
}

func TestInstallerChangedAfterVerifyIsNotLaunched(t *testing.T) {
	m := installerTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new", "Rover-Setup-0.7.0.exe": "setup"}, nil)
	var tampered string
	afterDownloadHook = func(path string) {
		tampered = path
		if err := os.WriteFile(path, []byte("swapped installer"), 0o755); err != nil {
			t.Error(err)
		}
	}
	installHook = func(kind, path string) error {
		t.Errorf("changed installer must not be launched: %s", path)
		return nil
	}
	err := updateJob("0.7.0")(&Job{ID: "t"})
	if err == nil || !strings.Contains(err.Error(), "changed after it was verified") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if tampered == "" {
		t.Fatal("installer was not downloaded")
	}
	if _, err := os.Stat(filepath.Dir(tampered)); !os.IsNotExist(err) {
		t.Fatal("refused installer folder should be removed")
	}
}

func TestInstallerRemovedAfterVerifyIsNotLaunched(t *testing.T) {
	m := installerTestSetup(t)
	m.release("v0.7.0", false, map[string]string{"rover.exe": "new", "Rover-Setup-0.7.0.exe": "setup"}, nil)
	afterDownloadHook = func(path string) { _ = os.Remove(path) }
	installHook = func(kind, path string) error {
		t.Errorf("missing installer must not be launched")
		return nil
	}
	if err := updateJob("0.7.0")(&Job{ID: "t"}); err == nil {
		t.Fatal("expected refusal when the installer disappeared")
	}
}

func TestStaleInstallerFoldersCleaned(t *testing.T) {
	isolate(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	oldDir := filepath.Join(tmp, installerDirPrefix+"old")
	newDir := filepath.Join(tmp, installerDirPrefix+"new")
	other := filepath.Join(tmp, "other-old")
	for _, d := range []string{oldDir, newDir, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(oldDir, past, past)
	_ = os.Chtimes(other, past, past)
	cleanupStaleInstallerDirs()
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Error("old installer folder should be removed")
	}
	for _, d := range []string{newDir, other} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s should stay: %v", d, err)
		}
	}
}
