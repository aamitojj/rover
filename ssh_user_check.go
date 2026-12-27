package main

import (
	"errors"
	"regexp"
)

// sshUserRe is a POSIX-style login name. It keeps an SSH username from
// carrying spaces, quotes or shell characters into remote scripts, such as
// the one that adds Rover's key (automation.go), where it is shell-quoted.
var sshUserRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

func checkSSHUser(user string) error {
	if !sshUserRe.MatchString(user) {
		return errors.New("the SSH user is not valid: use 1-32 lowercase letters, digits, hyphens or underscores, starting with a letter or underscore (for example root or ubuntu)")
	}
	return nil
}
