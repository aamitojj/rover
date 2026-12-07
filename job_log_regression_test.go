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
