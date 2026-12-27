package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// heartbeatServer answers SSH logins and counts keepalive requests. While
// swallow is set it never answers them (a stalled link); closeAll drops every
// live connection (a hard drop).
type heartbeatServer struct {
	port    int
	swallow atomic.Bool
	pings   atomic.Int32
	mu      sync.Mutex
	conns   []net.Conn
	held    []*ssh.Request // keepalive requests not answered while swallowing
}

// release answers every keepalive that was held back while swallowing (late replies).
func (h *heartbeatServer) release() {
	h.swallow.Store(false)
	h.mu.Lock()
	held := h.held
	h.held = nil
	h.mu.Unlock()
	for _, r := range held {
		if r.WantReply {
			_ = r.Reply(false, nil)
		}
	}
}

func (h *heartbeatServer) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.conns {
		_ = c.Close()
	}
	h.conns = nil
}

func startHeartbeatServer(t *testing.T) *heartbeatServer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	conf := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }}
	conf.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := &heartbeatServer{port: ln.Addr().(*net.TCPAddr).Port}
	t.Cleanup(func() { ln.Close(); h.closeAll() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			h.mu.Lock()
			h.conns = append(h.conns, nc)
			h.mu.Unlock()
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(nc, conf)
				if err != nil {
					return
				}
				defer sc.Close()
				go func() {
					for ch := range chans {
						_ = ch.Reject(ssh.UnknownChannelType, "no")
					}
				}()
				for r := range reqs {
					if r.Type == "keepalive@openssh.com" {
						h.pings.Add(1)
						h.mu.Lock()
						hold := h.swallow.Load()
						if hold {
							h.held = append(h.held, r)
						}
						h.mu.Unlock()
						if hold {
							continue // answer later, on release
						}
					}
					if r.WantReply {
						_ = r.Reply(false, nil)
					}
				}
			}()
		}
	}()
	return h
}

// fastHeartbeat shortens the heartbeat timings for the test and restores them.
func fastHeartbeat(t *testing.T) {
	t.Helper()
	oi, ot, om := sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses
	sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses = 150*time.Millisecond, 100*time.Millisecond, 3
	t.Cleanup(func() { sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses = oi, ot, om })
}

func connectHeartbeat(t *testing.T, h *heartbeatServer) *ssh.Client {
	t.Helper()
	if err := withConfig(func(c *Config) error {
		c.ServerIP, c.SSHPort, c.SSHUser, c.SSHKeyPath, c.HostKey = "127.0.0.1", h.port, "root", "", ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := connectSSH("pw", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sshS.close() })
	client, _, _, err := sshS.get()
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func waitUntil(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestHeartbeatToleratesTwoMissesThenRecovers(t *testing.T) {
	isolate(t)
	fastHeartbeat(t)
	h := startHeartbeatServer(t)
	connectHeartbeat(t, h)

	h.swallow.Store(true)
	start := h.pings.Load()
	waitUntil(t, 3*time.Second, "first heartbeat", func() bool { return h.pings.Load() > start })
	// Miss 1 at ~timeout after the ping, miss 2 at the next tick, miss 3 one tick later.
	// Wait past miss 2 but well before miss 3.
	time.Sleep(sshHeartbeatTimeout + sshHeartbeatInterval/2)
	if !sshS.connected() {
		e, _ := sshS.diagnostic()
		t.Fatalf("two missed heartbeats must not drop the session: %s", e)
	}
	if n := h.pings.Load() - start; n != 1 {
		t.Fatalf("expected a single outstanding heartbeat while stalled, server saw %d", n)
	}
	h.release() // the stalled heartbeat is answered late
	before := h.pings.Load()
	waitUntil(t, 3*time.Second, "heartbeats to resume", func() bool { return h.pings.Load()-before >= 4 })
	if !sshS.connected() {
		e, _ := sshS.diagnostic()
		t.Fatalf("session dropped after heartbeats recovered: %s", e)
	}
	if e, _ := sshS.diagnostic(); e != "" {
		t.Fatalf("unexpected diagnostic: %s", e)
	}
}

func TestHeartbeatDropsAfterThreeMisses(t *testing.T) {
	isolate(t)
	fastHeartbeat(t)
	h := startHeartbeatServer(t)
	connectHeartbeat(t, h)

	h.swallow.Store(true)
	waitUntil(t, 3*time.Second, "session to be dropped after 3 misses", func() bool { return !sshS.connected() })
	e, _ := sshS.diagnostic()
	if e == "" || !containsAll(e, "heartbeat timed out", "3 times") {
		t.Fatalf("expected a clear timeout error, got %q", e)
	}
	if n := h.pings.Load(); n > 3 {
		t.Fatalf("only one heartbeat should be outstanding; server saw %d", n)
	}
}

func TestHeartbeatHardCloseDropsPromptly(t *testing.T) {
	isolate(t)
	fastHeartbeat(t)
	// Long per-ping timeout and interval would make a timeout-based drop slow;
	// a closed socket must still be noticed on the next heartbeat.
	sshHeartbeatInterval, sshHeartbeatTimeout = 60*time.Millisecond, 5*time.Second
	h := startHeartbeatServer(t)
	connectHeartbeat(t, h)

	h.closeAll()
	start := time.Now()
	waitUntil(t, 2*time.Second, "closed connection to be noticed", func() bool { return !sshS.connected() })
	if took := time.Since(start); took > time.Second {
		t.Fatalf("hard close took %v; should not wait for timeouts", took)
	}
	e, _ := sshS.diagnostic()
	if !containsAll(e, "heartbeat failed") {
		t.Fatalf("expected 'heartbeat failed' for a hard close, got %q", e)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		found := false
		for i := 0; i+len(p) <= len(s); i++ {
			if s[i:i+len(p)] == p {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
