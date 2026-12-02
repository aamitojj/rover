package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJivDraftRecovery(t *testing.T) {
	root := t.TempDir()
	cp := jivCheckpoint{Task: "test", Sequence: 1, Instruction: "Write articles", Remaining: []string{"First", "Second"}, State: "queued"}
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if err := advanceDraft(root, cp, "First completed draft"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, cp.Task, ".checkpoint-crash"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	next, err := loadJivCheckpoint(root, cp.Task)
	if err != nil || next.Sequence != 2 || len(next.Completed) != 1 || len(next.Remaining) != 1 || next.Remaining[0] != "Second" {
		t.Fatalf("resume: %+v, %v", next, err)
	}
	if err := advanceDraft(root, next, "Second completed draft"); err != nil {
		t.Fatal(err)
	}
	done, err := loadJivCheckpoint(root, cp.Task)
	if err != nil || done.State != "done" || len(done.Completed) != 2 || len(done.Remaining) != 0 {
		t.Fatalf("completion: %+v, %v", done, err)
	}
}

func TestJivDraftRejectInvalidOutput(t *testing.T) {
	root := t.TempDir()
	cp := jivCheckpoint{Task: "test", Sequence: 1, Remaining: []string{"First"}, State: "queued"}
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{"", "   ", strings.Repeat("a", 6001)} {
		if err := advanceDraft(root, cp, answer); err == nil {
			t.Fatal("accepted invalid output")
		}
	}
	if err := saveJivCheckpoint(root, cp); err == nil {
		t.Fatal("overwrote checkpoint")
	}
	if _, err := loadJivCheckpoint(root, "../outside"); err == nil {
		t.Fatal("accepted unsafe task path")
	}
	got, err := loadJivCheckpoint(root, cp.Task)
	if err != nil || got.Sequence != 1 || len(got.Completed) != 0 {
		t.Fatalf("checkpoint changed: %+v, %v", got, err)
	}
}
