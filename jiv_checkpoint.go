package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

type jivCheckpoint struct {
	Task        string   `json:"task"`
	Sequence    int      `json:"sequence"`
	Instruction string   `json:"instruction"`
	Completed   []string `json:"completed"`
	Remaining   []string `json:"remaining"`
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
