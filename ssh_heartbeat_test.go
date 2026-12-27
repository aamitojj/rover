package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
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
	port     int
	swallow  atomic.Bool
	pings    atomic.Int32
	mu       sync.Mutex
	conns    []net.Conn
	ln       net.Listener
	allowKey atomic.Bool
	accepts  atomic.Int32
	held     []*ssh.Request // keepalive requests not answered while swallowing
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

// stop closes the listener and all connections: the server becomes unreachable.
func (h *heartbeatServer) stop() {
	_ = h.ln.Close()
	h.closeAll()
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
	var h *heartbeatServer
	conf.PublicKeyCallback = func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		if h.allowKey.Load() {
			return nil, nil
		}
		return nil, errors.New("denied")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h = &heartbeatServer{port: ln.Addr().(*net.TCPAddr).Port, ln: ln}
	t.Cleanup(func() { ln.Close(); h.closeAll() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			h.accepts.Add(1)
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
	sshHeartbeatMu.Lock()
	oi, ot, om := sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses
	sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses = 150*time.Millisecond, 100*time.Millisecond, 3
	sshHeartbeatMu.Unlock()
	t.Cleanup(func() {
		sshHeartbeatMu.Lock()
		sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses = oi, ot, om
		sshHeartbeatMu.Unlock()
	})
}

func connectHeartbeat(t *testing.T, h *heartbeatServer) *ssh.Client {
	return connectHeartbeatKey(t, h, false)
}

func connectHeartbeatKey(t *testing.T, h *heartbeatServer, withKey bool) *ssh.Client {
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
	if withKey {
		if _, _, err := ensureManagedKey(); err != nil { // saved locally; the fake server accepts any key once allowKey is set
			t.Fatal(err)
		}
	}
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
	iv, to, _ := heartbeatSettings()
	time.Sleep(to + iv/2)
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
	sshHeartbeatMu.Lock()
	sshHeartbeatInterval, sshHeartbeatTimeout = 60*time.Millisecond, 5*time.Second
	sshHeartbeatMu.Unlock()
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

// ---------- Step 2: quiet recovery after a live session drops ----------

func connState() string {
	c := snapshotConfig()
	return sshConnState(&c)
}

func waitRecoveryDone(t *testing.T) {
	t.Helper()
	waitUntil(t, 20*time.Second, "recovery attempt to finish", func() bool {
		return !sshS.isRecovering() && !autoReconnectBusy.Load()
	})
}

func TestDroppedSavedKeySessionRecoversQuietly(t *testing.T) {
	isolate(t)
	h := startHeartbeatServer(t)
	connectHeartbeatKey(t, h, true)
	c := snapshotConfig()
	if c.ManagedKey == "" || c.HostKey == "" {
		t.Fatal("setup: expected a saved key and pinned host key")
	}
	h.allowKey.Store(true)
	client, _, _, _ := sshS.get()

	// The server drops the live session (still reachable afterwards).
	h.closeAll()
	sshS.invalidate(client, errors.New("SSH heartbeat failed: EOF"))
	if got := connState(); got != "reconnecting" {
		t.Fatalf("right after the drop the state must be reconnecting, got %q", got)
	}
	waitUntil(t, 10*time.Second, "automatic recovery", func() bool { return sshS.connected() })
	waitRecoveryDone(t)
	if got := connState(); got != "connected" {
		t.Fatalf("after recovery: %q", got)
	}
	if e, _ := sshS.diagnostic(); e != "" {
		t.Fatalf("error should be cleared after recovery, got %q", e)
	}
	if out := overviewMap(t); out["ssh_state"] != "connected" {
		t.Fatalf("overview: %v", out["ssh_state"])
	}
}

func TestDroppedSavedKeySessionFallsBackWhenUnreachable(t *testing.T) {
	isolate(t)
	h := startHeartbeatServer(t)
	connectHeartbeatKey(t, h, true)
	client, _, _, _ := sshS.get()

	h.stop() // server gone: nothing listens on that port any more
	sshS.invalidate(client, errors.New("SSH heartbeat failed: EOF"))
	if got := connState(); got != "reconnecting" {
		t.Fatalf("during recovery the state must be reconnecting, got %q", got)
	}
	waitRecoveryDone(t)
	if sshS.connected() {
		t.Fatal("must not be connected to a stopped server")
	}
	if got := connState(); got != "disconnected" {
		t.Fatalf("after a failed recovery the state must be disconnected, got %q", got)
	}
	if e, _ := sshS.diagnostic(); e == "" {
		t.Fatal("a failed recovery must leave an error for the UI")
	}
	before := h.accepts.Load()
	for i := 0; i < 5; i++ {
		overviewMap(t)
	}
	time.Sleep(200 * time.Millisecond)
	if n := h.accepts.Load() - before; n != 0 {
		t.Fatalf("/api/overview must not retry a failed recovery (dials=%d)", n)
	}
	if got := connState(); got != "disconnected" {
		t.Fatalf("state changed after overview polls: %q", got)
	}
}

func TestDroppedPasswordOnlySessionShowsDisconnected(t *testing.T) {
	isolate(t)
	h := startHeartbeatServer(t)
	connectHeartbeat(t, h)
	// Forget any saved key: this session was password-only.
	if err := withConfig(func(c *Config) error { c.ManagedKey, c.ManagedKeyPub, c.SSHKeyPath = "", "", ""; return nil }); err != nil {
		t.Fatal(err)
	}
	client, _, _, _ := sshS.get()
	h.closeAll()
	sshS.invalidate(client, errors.New("SSH heartbeat failed: EOF"))
	if got := connState(); got != "disconnected" {
		t.Fatalf("no saved key: must be disconnected right away, got %q", got)
	}
	time.Sleep(150 * time.Millisecond)
	if sshS.connected() || sshS.isRecovering() {
		t.Fatal("no recovery should run without a saved key")
	}
}

func TestManualDisconnectNeverRecovers(t *testing.T) {
	isolate(t)
	h := startHeartbeatServer(t)
	connectHeartbeatKey(t, h, true)
	h.allowKey.Store(true)
	client, _, _, _ := sshS.get()
	sshS.mu.Lock()
	sshS.paused = true
	sshS.mu.Unlock()
	sshS.invalidate(client, errors.New("SSH heartbeat failed: EOF"))
	if got := connState(); got != "disconnected" || sshS.isRecovering() {
		t.Fatalf("manual disconnect must stay disconnected, got %q", got)
	}
	time.Sleep(200 * time.Millisecond)
	if sshS.connected() {
		t.Fatal("must not reconnect after a manual disconnect")
	}
}

func TestPerServerStateDropDoesNotTouchPrimary(t *testing.T) {
	isolate(t)
	h := startHeartbeatServer(t)
	connectHeartbeat(t, h)
	other := &sshState{}
	cl, _, _, _ := sshS.get()
	other.client = cl // a pooled per-server state holding its own connection
	other.invalidate(cl, errors.New("SSH heartbeat failed: EOF"))
	if other.connected() {
		t.Fatal("the per-server state should have dropped its client")
	}
	if sshS.isRecovering() || !sshS.connected() {
		t.Fatal("a per-server state must not start primary recovery")
	}
}
