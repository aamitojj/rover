package main

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
	"time"
)

// Capture the selected server for a job. Never send a later command to a
// different active server after the user changes hosting accounts.
type activeSSHRunner struct {
	expected Config
}

func (r activeSSHRunner) withConnection(fn func() error) error {
	if err := reconnectSavedSSH(r.expected); err != nil {
		return err
	}
	sshConnectMu.Lock()
	defer sshConnectMu.Unlock()
	if !sameSSHServer(r.expected, snapshotConfig()) {
		return errors.New("hosting server changed during the job; retry on the original server")
	}
	return fn()
}

func (r activeSSHRunner) Upload(local, remote string, progress func(done, total int64)) error {
	return r.withConnection(func() error { return sshS.upload(local, remote, progress) })
}

func (r activeSSHRunner) Run(ctx context.Context, script string, out io.Writer) error {
	return r.withConnection(func() error { return sshS.run(ctx, script, out) })
}

func (r activeSSHRunner) User() string { return r.expected.SSHUser }

func transientUploadError(err error) bool {
	var ne net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, errNotConnected) || (errors.As(err, &ne) && ne.Timeout())
}

// Only retry archive transfer, never commands that might have switched the site.
func retryArchiveUpload(send func(int) error) error {
	for attempt := 0; ; attempt++ {
		err := send(attempt)
		if err == nil || attempt >= 2 || !transientUploadError(err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * time.Second)
	}
}
