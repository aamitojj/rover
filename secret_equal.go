package main

import "crypto/subtle"

// secretEqual compares two secrets or OAuth state values in constant time.
// An empty expected value never matches, so a missing state cannot pass.
func secretEqual(got, want string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
