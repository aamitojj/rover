package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func (f *fakeSSHServer) counts() (accepts, started, closed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.accepts, f.slowStarted, f.slowClosed
}

func connectedFake(t *testing.T) *fakeSSHServer {
	t.Helper()
	f := startFakeSSH(t, "pw")
	connectViaAPI(t, f, `{"password":"pw","remember_key":false}`)
	if !sshS.connected() {
		t.Fatal("setup: not connected")
	}
	return f
}

func checkCancelKeepsConnection(t *testing.T, ctx context.Context, want error) {
	t.Helper()
	f := connectedFake(t)
	before, _, _ := f.counts()

	err := sshS.run(ctx, "rover-slow-command", &bytes.Buffer{})
	if !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
	if !sshS.connected() {
		e, _ := sshS.diagnostic()
		t.Fatalf("a cancelled/timed-out command must not drop the SSH connection: %s", e)
	}
	if e, _ := sshS.diagnostic(); e != "" {
		t.Fatalf("unexpected diagnostic after cancel: %s", e)
	}
	waitUntil(t, 3*time.Second, "the cancelled command's channel to close", func() bool {
		_, _, closed := f.counts()
		return closed == 1
	})
	// The next command works right away on the same connection.
	next, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if out, err := runRemoteOutput(next, "true"); err != nil {
		t.Fatalf("next command failed: %v (%s)", err, out)
	}
	after, started, _ := f.counts()
	if after != before || started != 1 {
		t.Fatalf("connection was redialled or slow command not seen: accepts %d -> %d, slow started %d", before, after, started)
	}
	if !sshS.connected() {
		t.Fatal("connection lost after the next command")
	}
}

func TestCancelledCommandKeepsSSHConnection(t *testing.T) {
	isolate(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	defer cancel()
	checkCancelKeepsConnection(t, ctx, context.Canceled)
}

func TestTimedOutCommandKeepsSSHConnection(t *testing.T) {
	isolate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	checkCancelKeepsConnection(t, ctx, context.DeadlineExceeded)
}
