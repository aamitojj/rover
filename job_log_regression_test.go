package main

import (
	"sync"
	"testing"
)

func TestConcurrentJobLogWrites(t *testing.T) {
	j := &Job{}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = j.Write([]byte("diagnostic\n"))
		}()
	}
	wg.Wait()
	if got := len(j.Lines(1000)); got != 100 {
		t.Fatalf("lost log lines: got %d, want 100", got)
	}
	if len(j.Lines(-1)) != 0 {
		t.Fatal("negative limit should return no lines")
	}
}

func TestJobLogCursorAfterTruncation(t *testing.T) {
	j := &Job{}
	for i := 0; i < maxJobLines; i++ {
		j.Logf("old")
	}
	before := j.snapshot(0)["next"].(int)
	j.Logf("new")
	got := j.snapshot(before)
	lines := got["lines"].([]string)
	if len(lines) != 1 || lines[0] != "new" || got["next"].(int) != before+1 {
		t.Fatalf("incremental cursor skipped or repeated lines: %v", lines)
	}
}
