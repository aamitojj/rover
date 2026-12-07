package main

import (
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
