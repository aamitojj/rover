package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConfigMutationRollback(t *testing.T) {
	isolate(t)
	before := snapshotConfig()
	if err := withConfig(func(c *Config) error {
		c.SSHUser = "changed"
		return errors.New("rejected")
	}); err == nil {
		t.Fatal("mutation should fail")
	}
	if snapshotConfig().SSHUser != before.SSHUser {
		t.Fatal("rejected change escaped transaction")
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ROVER_CONFIG_DIR", blocked)
	if err := withConfig(func(c *Config) error {
		c.SSHUser = "unsaved"
		return nil
	}); err == nil {
		t.Fatal("save should fail")
	}
	if snapshotConfig().SSHUser != before.SSHUser {
		t.Fatal("unsaved settings remained active")
	}
}

func TestAnalyticsConcurrentSalt(t *testing.T) {
	isolate(t)
	if err := withConfig(func(c *Config) error {
		c.Analytics = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	values := make([]string, 16)
	for i := range values {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			values[i] = uniqueHash("2026-12-07", "192.0.2.1", "test")
		}(i)
	}
	wg.Wait()
	for _, v := range values {
		if v == "" || v != values[0] {
			t.Fatal("visitor hash changed during concurrent initialisation")
		}
	}
	if err := recordEvent(analyticsEvent{Site: "../other", Day: "2026-12-07"}); err == nil {
		t.Fatal("invalid analytics site accepted")
	}
	if err := recordEvent(analyticsEvent{Site: "test", Day: "../other"}); err == nil {
		t.Fatal("invalid analytics day accepted")
	}
}

func TestJobLogByteLimit(t *testing.T) {
	j := &Job{}
	j.Logf("%s", strings.Repeat("x", 1<<20))
	if got := j.Lines(1); len(got) != 1 || len(got[0]) > maxJobLineBytes+32 {
		t.Fatal("unbounded log line")
	}
	_, _ = j.Write([]byte(strings.Repeat("x", 1<<20)))
	if len(j.partial) > maxJobLineBytes+32 {
		t.Fatal("unbounded partial log")
	}
}
