//go:build !windows

package main

// secureConfigDir is only needed on Windows; elsewhere the folder is created
// with mode 0700.
func secureConfigDir(dir string) {}
