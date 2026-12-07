package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type jivCheckpoint struct {
	Task        string   `json:"task"`
	Sequence    int      `json:"sequence"`
	Instruction string   `json:"instruction"`
	Completed   []string `json:"completed"`
	Remaining   []string `json:"remaining"`
	State       string   `json:"state,omitempty"`
	Cloud       bool     `json:"cloud,omitempty"`
	KeepRunning bool     `json:"keep_running,omitempty"`
	Failures    int      `json:"failures,omitempty"`
	LastError   string   `json:"last_error,omitempty"`
	RetryAfter  string   `json:"retry_after,omitempty"`
}

var jivCheckpointID = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// Each checkpoint is a new file; never overwrite the preceding good state.
// The caller owns task scheduling and must serialize writes for each task.
func saveJivCheckpoint(root string, cp jivCheckpoint) error {
	if !jivCheckpointID.MatchString(cp.Task) || cp.Sequence < 1 || cp.Sequence > 1000000 {
		return errors.New("invalid checkpoint identity")
	}
	b, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	if len(b) > 1<<20 {
		return errors.New("checkpoint too large")
	}
	dir := filepath.Join(root, cp.Task)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(dir, fmt.Sprintf("%07d.json", cp.Sequence))
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return errors.New("checkpoint already exists or cannot be inspected")
	}
	f, err := os.CreateTemp(dir, ".checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), dst)
}

// Load the newest valid snapshot; ignore interrupted temporary writes.
func loadJivCheckpoint(root, task string) (jivCheckpoint, error) {
	if !jivCheckpointID.MatchString(task) {
		return jivCheckpoint{}, errors.New("invalid task identity")
	}
	dir := filepath.Join(root, task)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return jivCheckpoint{}, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		name := e.Name()
		if e.Type() != 0 || len(name) != 12 || !strings.HasSuffix(name, ".json") {
			continue
		}
		n, err := strconv.Atoi(name[:7])
		if err != nil || n < 1 || n > 1000000 {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() > 1<<20 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		var cp jivCheckpoint
		if err == nil && len(b) <= 1<<20 && json.Unmarshal(b, &cp) == nil && cp.Task == task && cp.Sequence == n {
			return cp, nil
		}
	}
	return jivCheckpoint{}, errors.New("no valid checkpoint")
}
