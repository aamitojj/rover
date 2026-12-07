package main

import (
	"encoding/json"
	"errors"
	"log"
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
	info, err := os.Stat(taskHistory.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		log.Print("Rover task history unavailable or oversized")
		return
	}
	b, err := os.ReadFile(taskHistory.path)
	if err != nil {
		log.Print("Rover could not read task history")
		return
	}
	var rows []taskSummary
	if json.Unmarshal(b, &rows) != nil {
		log.Print("Rover task history is invalid")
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
	if err := writePrivateAtomic(taskHistory.path, b); err != nil {
		log.Print("Rover could not persist task history")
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
