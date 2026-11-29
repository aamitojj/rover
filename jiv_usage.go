package main

import (
	"sort"
	"sync"
	"time"
)

type aiUsageSummary struct {
	Provider string    `json:"provider"`
	Attempts int       `json:"attempts"`
	Success  int       `json:"success"`
	Failures int       `json:"failures"`
	Limited  int       `json:"limited"`
	Last     time.Time `json:"last"`
}

var aiUsage = struct {
	sync.Mutex
	entries map[string]aiUsageSummary
}{entries: map[string]aiUsageSummary{}}

func recordAIUsage(provider string, ok, limited bool) {
	aiUsage.Lock()
	defer aiUsage.Unlock()
	if _, exists := aiUsage.entries[provider]; !exists && len(aiUsage.entries) >= 32 {
		provider = "Other"
	}
	u := aiUsage.entries[provider]
	u.Provider = provider
	u.Attempts++
	u.Last = time.Now()
	if ok {
		u.Success++
	} else {
		u.Failures++
	}
	if limited {
		u.Limited++
	}
	aiUsage.entries[provider] = u
}

func aiUsageSnapshot() []aiUsageSummary {
	aiUsage.Lock()
	defer aiUsage.Unlock()
	out := make([]aiUsageSummary, 0, len(aiUsage.entries))
	for _, u := range aiUsage.entries {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Provider < out[j].Provider })
	return out
}
