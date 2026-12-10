package main

import (
	"errors"
	"testing"
	"time"
)

func TestScheduleWindow(t *testing.T) {
	due := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	value := due.Format(time.RFC3339)
	if scheduleTimeState(value, due.Add(-time.Second)) != "waiting" || scheduleTimeState(value, due) != "due" || scheduleTimeState(value, due.Add(16*time.Minute)) != "expired" || scheduleTimeState("invalid", due) != "expired" {
		t.Fatal("invalid schedule window behavior")
	}
}

func TestScheduleTargetDrift(t *testing.T) {
	s := &Site{Slug: "test", Server: "server"}
	c := &Config{Servers: []*ServerProfile{{ID: "server", Engine: "lite"}}}
	first, err := scheduleTarget(c, s)
	if err != nil {
		t.Fatal(err)
	}
	s.Release = "changed"
	next, err := scheduleTarget(c, s)
	if err != nil || next == first {
		t.Fatal("release drift was not detected")
	}
	s.Locked = true
	if _, err := scheduleTarget(c, s); err == nil {
		t.Fatal("locked site allowed")
	}
}

func TestSchedulePersistentClaim(t *testing.T) {
	isolate(t) // temp ROVER_CONFIG_DIR; plain CONFIG_DIR is ignored by envOr
	s := scheduledDeploy{ID: "test-id", Slug: "test", Draft: "20261207-120000_abcdef", State: "running"}
	if err := saveScheduled(s); err != nil {
		t.Fatal(err)
	}
	got, err := loadScheduled("test")
	if err != nil || got.State != "running" || got.Draft != s.Draft {
		t.Fatalf("schedule not persisted: %+v %v", got, err)
	}
	if _, err := schedulePath("../outside"); err == nil {
		t.Fatal("invalid schedule path accepted")
	}
}

func TestPublishedSnapshotEligibility(t *testing.T) {
	if !publishedSnapshotEligible(nil) || publishedSnapshotEligible(errors.New("upload failed")) || publishedSnapshotEligible(&partialError{Nothing: true}) || !publishedSnapshotEligible(&partialError{Nothing: false}) {
		t.Fatal("incorrect local current snapshot eligibility")
	}
}
