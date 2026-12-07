package main

import "time"

// Keep transient retries quick, but cap repeated failures at one per minute.
func sshRetryDelay(failures int) time.Duration {
	if failures < 0 {
		failures = 0
	}
	if failures > 4 {
		failures = 4
	}
	delay := 5 * time.Second * time.Duration(1<<failures)
	if delay > time.Minute {
		return time.Minute
	}
	return delay
}
