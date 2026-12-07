package main

import (
	"testing"
	"time"
)

func TestDraftRetryBackoffAndProgress(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	cp := jivCheckpoint{Task: "retry", Sequence: 1, State: "queued", Remaining: []string{"one", "two"}}
	if err := saveJivCheckpoint(root, cp); err != nil {
		t.Fatal(err)
	}
	if err := recordDraftFailure(root, cp, "no provider", now); err != nil {
		t.Fatal(err)
	}
	got, err := loadJivCheckpoint(root, cp.Task)
	if err != nil {
		t.Fatal(err)
	}
	if got.Failures != 1 || got.LastError != "no provider" || draftRetryDue(got, now) || !draftRetryDue(got, now.Add(time.Minute)) {
		t.Fatalf("unexpected backoff: %+v", got)
	}
	if err := recordDraftFailure(root, cp, "stale", now); err != nil {
		t.Fatal(err)
	}
	latest, err := loadJivCheckpoint(root, cp.Task)
	if err != nil || latest.Sequence != got.Sequence {
		t.Fatal("stale attempt replaced checkpoint")
	}
	if err := advanceDraft(root, got, "a valid draft"); err != nil {
		t.Fatal(err)
	}
	latest, err = loadJivCheckpoint(root, cp.Task)
	if err != nil || latest.Failures != 0 || latest.LastError != "" || latest.RetryAfter != "" || len(latest.Completed) != 1 {
		t.Fatalf("retry state not cleared after success: %+v, %v", latest, err)
	}
}
