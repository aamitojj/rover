package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoredPlanRecoveryDoesNotReplay(t *testing.T) {
	dir := t.TempDir()
	p := &Plan{ID: "safe-plan", State: "running", memo: map[string]string{"key": "value"}, Steps: []*PlanStep{
		{N: 1, Tool: "create_project", State: "done"},
		{N: 2, Tool: "deploy_folder", State: "running", Token: "old-token"},
		{N: 3, Tool: "deploy_folder", State: "pending"},
	}}
	if err := writeStoredPlan(dir, p); err != nil {
		t.Fatal(err)
	}
	got, err := recoverStoredPlan(dir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "failed" || got.Steps[0].State != "done" || got.Steps[1].State != "failed" || got.Steps[1].Token != "" || got.Steps[2].State != "pending" || got.memo["key"] != "value" {
		t.Fatalf("incorrect recovery: %+v", got)
	}
	p.State, p.Steps[1].State = "running", "done"
	if err := writeStoredPlan(dir, p); err != nil {
		t.Fatal(err)
	}
	got, err = recoverStoredPlan(dir, p.ID)
	if err != nil || got.State != "ready" || got.Steps[1].State != "done" {
		t.Fatalf("completed checkpoint not preserved: %+v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, p.ID+".json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := recoverStoredPlan(dir, p.ID); err == nil {
		t.Fatal("corrupt checkpoint accepted")
	}
}
