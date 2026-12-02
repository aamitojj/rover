package main

import (
	"testing"
	"time"
)

func TestFreeAttemptTimeout(t *testing.T) {
	if got := freeAttemptTimeout(true); got != 45*time.Second {
		t.Fatalf("cloud deadline = %v", got)
	}
	if got := freeAttemptTimeout(false); got != 5*time.Minute {
		t.Fatalf("local deadline = %v", got)
	}
}
