package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// The directory is set once at application startup. Tests that do not start
// the application have no on-disk plan store.
var planStoreDir string
var planStoreErr error

type storedJivPlan struct {
	Plan *Plan             `json:"plan"`
	Memo map[string]string `json:"memo,omitempty"`
}

func writeStoredPlan(dir string, p *Plan) error {
	if !jivCheckpointID.MatchString(p.ID) {
		return errors.New("invalid plan ID")
	}
	b, err := json.Marshal(storedJivPlan{Plan: p, Memo: p.memo})
	if err != nil {
		return err
	}
	if len(b) > 4<<20 {
		return errors.New("plan checkpoint exceeds 4 MiB")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".plan-*")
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
	return os.Rename(f.Name(), filepath.Join(dir, p.ID+".json"))
}

// Never replay an operation whose outcome is unknown. The existing Retry
// button requires a fresh user action, and risky steps get a new token.
func recoverStoredPlan(dir, id string) (*Plan, error) {
	if !jivCheckpointID.MatchString(id) {
		return nil, errors.New("invalid plan ID")
	}
	path := filepath.Join(dir, id+".json")
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, errors.New("invalid plan checkpoint file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var saved storedJivPlan
	if err := json.Unmarshal(b, &saved); err != nil {
		return nil, err
	}
	p := saved.Plan
	if p == nil || p.ID != id || len(p.Steps) == 0 || len(p.Steps) > 100 {
		return nil, errors.New("invalid plan checkpoint")
	}
	switch p.State {
	case "ready", "running", "waiting", "failed", "done", "cancelled":
	default:
		return nil, errors.New("invalid plan state")
	}
	p.memo = saved.Memo
	if p.memo == nil {
		p.memo = map[string]string{}
	}
	interrupted := false
	for i, st := range p.Steps {
		if st == nil || st.N != i+1 {
			return nil, errors.New("invalid plan step")
		}
		tool := planToolByName(st.Tool)
		if tool == nil {
			return nil, fmt.Errorf("unsupported saved plan tool %q", st.Tool)
		}
		st.Risky, st.Read = st.Risky || tool.Risky || !tool.Read, tool.Read
		st.Token = ""
		if st.Fix != nil {
			st.Fix.Card = nil // action cards are process-local
		}
		switch st.State {
		case "running", "waiting", "confirmed", "needs_confirm":
			if p.State == "cancelled" {
				st.State = "skipped"
				continue
			}
			st.State = "failed"
			st.Error = "Rover restarted before this step was confirmed complete. Check its effects before retrying or skipping."
			st.Fix, st.Progress, st.Stage = nil, nil, ""
			interrupted = true
		case "pending", "done", "failed", "skipped":
		default:
			return nil, errors.New("invalid saved step state")
		}
	}
	if interrupted {
		p.State = "failed"
	} else if p.State == "running" || p.State == "waiting" {
		p.State = "ready"
	}
	return p, nil
}

func initPlanStore() {
	dir, err := configDir()
	if err != nil {
		planStoreErr = err
		log.Printf("Jiv plan recovery unavailable: %v", err)
		return
	}
	planStoreDir = filepath.Join(dir, "jiv-plans")
	entries, err := os.ReadDir(planStoreDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			planStoreErr = err
			log.Printf("Jiv plan recovery unavailable: %v", err)
		}
		return
	}
	planMu.Lock()
	defer planMu.Unlock()
	for _, entry := range entries {
		if entry.Type() != 0 || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		p, err := recoverStoredPlan(planStoreDir, id)
		if err != nil {
			log.Printf("Jiv plan %q could not be recovered: %v", id, err)
			continue
		}
		plans[id] = p
	}
}

func checkpointPlan(p *Plan) error {
	planMu.Lock()
	defer planMu.Unlock()
	if planStoreErr != nil {
		return planStoreErr
	}
	if planStoreDir == "" {
		return nil
	}
	return writeStoredPlan(planStoreDir, p)
}

func stopForPlanCheckpoint(p *Plan, err error) {
	log.Printf("Jiv checkpoint failed: %v", err)
	planUpdate(func() {
		if p.State != "running" && p.State != "waiting" {
			return
		}
		p.State = "failed"
		for _, st := range p.Steps {
			if st.State != "done" && st.State != "skipped" {
				st.State, st.Error, st.Token = "failed", "Could not save task progress: "+err.Error(), ""
				st.Fix = nil
				break
			}
		}
	})
}
