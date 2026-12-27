package main

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Analytics retention: delete per-day analytics files older than the
// retention setting (90 days by default), on startup and then once a day.

var retentionMu sync.Mutex
var lastRetentionRun time.Time

func analyticsRetentionDays() int {
	c := snapshotConfig()
	if c.Analytics != nil && c.Analytics.RetentionDays > 0 {
		return c.Analytics.RetentionDays
	}
	return 90
}

// pruneAllAnalytics prunes every project's analytics folder. Returns how many
// project folders were checked.
func pruneAllAnalytics() int {
	d, err := configDir()
	if err != nil || d == "" {
		return 0
	}
	root := filepath.Join(d, "analytics")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	keep := analyticsRetentionDays()
	n := 0
	for _, e := range entries {
		if !e.IsDir() || !validSlug(e.Name()) {
			continue
		}
		pruneAnalytics(e.Name(), keep)
		n++
	}
	return n
}

// analyticsRetentionTick runs the prune at most once every 24 hours.
func analyticsRetentionTick(now time.Time) {
	retentionMu.Lock()
	due := lastRetentionRun.IsZero() || now.Sub(lastRetentionRun) >= 24*time.Hour
	if due {
		lastRetentionRun = now
	}
	retentionMu.Unlock()
	if due {
		pruneAllAnalytics()
	}
}
