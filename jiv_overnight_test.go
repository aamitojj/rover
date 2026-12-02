package main

import "testing"

func TestOvernightTaskLifecycle(t *testing.T) {
	root := t.TempDir()
	cp := jivCheckpoint{Task: "night", Sequence: 1, Remaining: []string{"Article"}, State: "queued"}
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if hasOvernightDrafts(root) {
		t.Fatal("ordinary task must not prevent exit")
	}
	cp.Sequence++
	cp.KeepRunning = true
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if !hasOvernightDrafts(root) {
		t.Fatal("authorised queued task must prevent idle exit")
	}
	cp.Sequence++
	cp.State = "paused"
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if hasOvernightDrafts(root) {
		t.Fatal("paused task must permit exit")
	}
	cp.Sequence++
	cp.State = "queued"
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if err := advanceDraft(root, cp, "Completed article"); err != nil {
		t.Fatal(err)
	}
	if hasOvernightDrafts(root) {
		t.Fatal("completed task must permit exit")
	}
}
