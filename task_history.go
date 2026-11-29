package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

var taskHistory = struct {
	sync.Mutex
	path string
	rows map[string]taskSummary
}{rows: map[string]taskSummary{}}

func initTaskHistory() {
	dir, err := configDir()
	if err != nil {
		return
	}
	taskHistory.Lock()
	defer taskHistory.Unlock()
	taskHistory.path = filepath.Join(dir, "task-history.json")
	b, err := os.ReadFile(taskHistory.path)
	if err != nil || len(b) > 1<<20 {
		return
	}
	var rows []taskSummary
	if json.Unmarshal(b, &rows) != nil {
		return
	}
	for _, row := range rows {
		if row.State == "running" || row.State == "waiting" {
			row.State = "interrupted"
		}
		taskHistory.rows[row.ID] = row
	}
	saveTaskHistoryLocked()
}

func saveTaskHistoryLocked() {
	rows := make([]taskSummary, 0, len(taskHistory.rows))
	for _, row := range taskHistory.rows {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Started.After(rows[j].Started) })
	for len(rows) > 100 {
		delete(taskHistory.rows, rows[len(rows)-1].ID)
		rows = rows[:len(rows)-1]
	}
	b, err := json.Marshal(rows)
	if err != nil || os.MkdirAll(filepath.Dir(taskHistory.path), 0o700) != nil {
		return
	}
	tmp := taskHistory.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, taskHistory.path)
	}
}

func rememberTask(row taskSummary) {
	taskHistory.Lock()
	defer taskHistory.Unlock()
	if taskHistory.path == "" {
		return
	}
	taskHistory.rows[row.ID] = row
	saveTaskHistoryLocked()
}

func previousTasks() []taskSummary {
	taskHistory.Lock()
	defer taskHistory.Unlock()
	rows := make([]taskSummary, 0, len(taskHistory.rows))
	for _, row := range taskHistory.rows {
		rows = append(rows, row)
	}
	return rows
}

func rememberPlan(p *Plan) {
	planMu.Lock()
	row := taskSummary{p.ID, "Jiv plan", p.State, -1, p.Created}
	planMu.Unlock()
	rememberTask(row)
}
