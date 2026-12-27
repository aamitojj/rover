package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// sshState holds the live SSH connection. The SSH password / key passphrase is
// only kept in memory for this session and never written to disk.
type sshState struct {
	mu        sync.Mutex
	client    *ssh.Client
	user      string
	password  string // used for sudo when the SSH user is not root
	lastError string
	paused    bool
	// recovering: the primary session dropped and an immediate saved-key
	// recovery attempt is running (primary sshS only).
	recovering bool
}

var sshS = &sshState{}
var sshConnectMu sync.Mutex

// Dial deadlines cover both TCP establishment and the SSH handshake.
func dialSSHBounded(addr string, conf *ssh.ClientConfig) (*ssh.Client, error) {
	timeout := conf.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	// OS-level TCP keepalives help stop NAT/routers from dropping an idle SSH connection.
	conn, err := (&net.Dialer{Timeout: timeout, KeepAlive: 15 * time.Second}).Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		conn.Close()
		return nil, err
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, conf)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		cc.Close()
		return nil, err
	}
	return ssh.NewClient(cc, chans, reqs), nil
}

func sameSSHServer(a, b Config) bool {
	return a.ActiveServer == b.ActiveServer && a.ServerIP == b.ServerIP &&
		a.SSHPort == b.SSHPort && a.SSHUser == b.SSHUser &&
		a.SSHKeyPath == b.SSHKeyPath && a.HostKey == b.HostKey && a.ManagedKey == b.ManagedKey
}

var errNotConnected = errors.New("not connected to the server over SSH. Rover reconnects by itself when it has saved the server's key; otherwise click Reconnect at the top of the window (or open Settings > Server) and sign in once. Your SSH password is only kept in memory for this session")

func (s *sshState) get() (*ssh.Client, string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return nil, "", "", errNotConnected
	}
	return s.client, s.user, s.password, nil
}

func (s *sshState) connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client != nil
}

func (s *sshState) diagnostic() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastError, s.paused
}

func (s *sshState) setDiagnostic(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.lastError = ""
	} else {
		s.lastError = err.Error()
	}
}

// Invalidate only the failed connection, never a newer replacement.
func (s *sshState) invalidate(client *ssh.Client, err error) {
	c := snapshotConfig() // before s.mu: never take cfgMu while holding s.mu
	s.mu.Lock()
	if s.client != client {
		s.mu.Unlock()
		return
	}
	s.client = nil
	s.password = ""
	s.lastError = err.Error()
	primary := s == sshS
	if primary {
		// Mark recovery before anyone can observe the drop, so the UI never
		// flashes "Disconnected" for a session Rover can restore by itself.
		s.recovering = !s.paused && c.ServerIP != "" && c.HostKey != "" && (c.ManagedKey != "" || c.SSHKeyPath != "")
	}
	s.mu.Unlock()
	_ = client.Close()
	if primary && s.isRecovering() {
		go recoverDroppedSSH()
	}
}

// recoverDroppedSSH makes one immediate saved-key attempt after the primary
// session dropped, instead of waiting for the next background tick. It shares
// autoReconnectBusy with the background loop and /api/overview.
func recoverDroppedSSH() {
	_, _ = runSavedReconnect(snapshotConfig())
	sshS.mu.Lock()
	sshS.recovering = false
	sshS.mu.Unlock()
}

func (s *sshState) isRecovering() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recovering
}

func (s *sshState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		_ = s.client.Close()
	}
	s.client = nil
	s.password = ""
	s.recovering = false
}

// connectSSH dials the server. Host key is pinned on first use (TOFU) and
// verified on every later connection.
func connectSSH(password, passphrase string) (fingerprint string, firstTime bool, err error) {
	sshConnectMu.Lock()
	defer sshConnectMu.Unlock()
	return connectSSHLocked(password, passphrase)
}

// Automatic reconnect never trusts a new host or prompts for credentials.
func reconnectSavedSSH(expected Config) error {
	sshConnectMu.Lock()
	defer sshConnectMu.Unlock()
	current := snapshotConfig()
	if !sameSSHServer(expected, current) {
		return errors.New("server selection changed; retry on the selected server")
	}
	_, paused := sshS.diagnostic()
	if paused {
		return errors.New("SSH was manually disconnected; click Connect to resume")
	}
	if sshS.connected() {
		return nil
	}
	if current.HostKey == "" || (current.ManagedKey == "" && current.SSHKeyPath == "") {
		return errNotConnected
	}
	_, _, err := connectSSHLocked("", "")
	sshS.setDiagnostic(err)
	return err
}

func connectSSHLocked(password, passphrase string) (fingerprint string, firstTime bool, err error) {
	c := snapshotConfig()
	if c.ServerIP == "" || c.SSHUser == "" {
		return "", false, errors.New("enter the server IP and SSH user first")
	}
	if err := checkSSHUser(c.SSHUser); err != nil {
		return "", false, err
	}
	var auths []ssh.AuthMethod
	if c.SSHKeyPath != "" {
		keyBytes, err := os.ReadFile(c.SSHKeyPath)
		if err != nil {
			return "", false, fmt.Errorf("read SSH key: %w", err)
		}
		var signer ssh.Signer
		if passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			var pm *ssh.PassphraseMissingError
			if errors.As(err, &pm) {
				return "", false, errors.New("this SSH key is protected by a passphrase: enter it in the passphrase field")
			}
			return "", false, fmt.Errorf("parse SSH key (OpenSSH/PEM format expected; PuTTY .ppk files must be converted with PuTTYgen): %w", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	if c.SSHKeyPath == "" && c.ManagedKey != "" {
		// Rover's own key (created by "Remember this server" or when
		// Rover created the server). Stored encrypted, never as a file.
		if signer, err := ssh.ParsePrivateKey([]byte(secret(c.ManagedKey))); err == nil {
			auths = append(auths, ssh.PublicKeys(signer))
		}
	}
	if password != "" {
		auths = append(auths, ssh.Password(password))
		auths = append(auths, ssh.KeyboardInteractive(func(user, instr string, qs []string, echos []bool) ([]string, error) {
			ans := make([]string, len(qs))
			for i := range qs {
				ans[i] = password
			}
			return ans, nil
		}))
	}
	if len(auths) == 0 {
		return "", false, errors.New("enter the server's root password (or choose an SSH key file)")
	}
	var seenKey ssh.PublicKey
	pinned := strings.TrimSpace(c.HostKey)
	hostKeyCB := func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		seenKey = key
		if pinned == "" {
			return nil // first connection: trust and pin below
		}
		want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pinned))
		if err != nil {
			return fmt.Errorf("stored host key is invalid: %w", err)
		}
		if !bytes.Equal(want.Marshal(), key.Marshal()) {
			return fmt.Errorf("SERVER HOST KEY CHANGED (expected %s, got %s). If you reinstalled the server, click 'Forget host key' in Setup; otherwise someone may be intercepting the connection", ssh.FingerprintSHA256(want), ssh.FingerprintSHA256(key))
		}
		return nil
	}
	conf := &ssh.ClientConfig{
		User:            c.SSHUser,
		Auth:            auths,
		HostKeyCallback: hostKeyCB,
		Timeout:         15 * time.Second,
	}
	port := c.SSHPort
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(c.ServerIP, strconv.Itoa(port))
	client, err := dialSSHBounded(addr, conf)
	if err != nil {
		return "", false, fmt.Errorf("SSH connection to %s failed: %w", addr, err)
	}
	if !sameSSHServer(c, snapshotConfig()) {
		client.Close()
		return "", false, errors.New("server settings changed during SSH login; retry")
	}
	if pinned == "" && seenKey != nil {
		firstTime = true
		line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(seenKey)))
		if err := withConfig(func(now *Config) error {
			if !sameSSHServer(c, *now) {
				return errors.New("server settings changed before saving host key")
			}
			now.HostKey = line
			return nil
		}); err != nil {
			client.Close()
			return "", false, err
		}
	}
	sshS.close()
	sshS.mu.Lock()
	sshS.client = client
	sshS.user = c.SSHUser
	sshS.password = password
	sshS.lastError = ""
	sshS.paused = false
	sshS.recovering = false
	sshS.mu.Unlock()
	go keepAliveOn(sshS, client)
	if password == "" && c.SSHKeyPath == "" && c.ManagedKey != "" {
		_ = setKeyRemembered(true) // Rover's key alone opened the session, so it is on the server
	}
	if seenKey != nil {
		fingerprint = ssh.FingerprintSHA256(seenKey)
	}
	return fingerprint, firstTime, nil
}

// Heartbeat settings (OpenSSH ServerAliveInterval / ServerAliveCountMax style).
// Tests shorten the durations and restore them afterwards.
var (
	sshHeartbeatMu        sync.RWMutex
	sshHeartbeatInterval  = 15 * time.Second
	sshHeartbeatTimeout   = 12 * time.Second
	sshHeartbeatMaxMisses = 3
)

func heartbeatSettings() (time.Duration, time.Duration, int) {
	sshHeartbeatMu.RLock()
	defer sshHeartbeatMu.RUnlock()
	return sshHeartbeatInterval, sshHeartbeatTimeout, sshHeartbeatMaxMisses
}

func keepAliveOn(st *sshState, c *ssh.Client) {
	interval, timeout, maxMisses := heartbeatSettings()
	keepAliveLoop(st, c, interval, timeout, maxMisses)
}

// keepAliveLoop sends "keepalive@openssh.com" every interval. A heartbeat that
// gets no answer within timeout counts as one miss; the connection is dropped
// only after maxMisses misses in a row, and any answer resets the count. A hard
// transport error (EOF, connection closed, ...) means the socket is already
// dead, so the connection is dropped at once.
//
// At most one heartbeat is outstanding: while an unanswered one is still
// pending, later ticks only count misses, so a stalled server cannot pile up
// goroutines. Each pending SendRequest has a buffered result channel, so its
// goroutine never blocks, and invalidate closes the client, which unblocks it.
func keepAliveLoop(st *sshState, c *ssh.Client, interval, timeout time.Duration, maxMisses int) {
	if maxMisses < 1 {
		maxMisses = 1
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	misses := 0
	var pending chan error // result of an unanswered heartbeat, if any
	timedOut := func() bool {
		misses++
		if misses < maxMisses {
			return false
		}
		st.invalidate(c, fmt.Errorf("SSH heartbeat timed out %d times in a row; the network or server stopped responding", misses))
		return true
	}
	for range t.C {
		st.mu.Lock()
		current := st.client == c
		st.mu.Unlock()
		if !current {
			return
		}
		if pending != nil {
			select {
			case err := <-pending:
				pending = nil
				if err != nil {
					st.invalidate(c, fmt.Errorf("SSH heartbeat failed: %w", err))
					return
				}
				misses = 0 // late answer: the connection is alive
			default:
				if timedOut() {
					return
				}
				continue
			}
		}
		done := make(chan error, 1)
		go func() {
			_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
			done <- err
		}()
		timer := time.NewTimer(timeout)
		select {
		case err := <-done:
			timer.Stop()
			if err != nil {
				st.invalidate(c, fmt.Errorf("SSH heartbeat failed: %w", err))
				return
			}
			misses = 0
		case <-timer.C:
			pending = done
			if timedOut() {
				return
			}
		}
	}
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(b)
}

// ---------- automatic saved-key reconnect state ----------

// autoReconnectBusy is true while one saved-key reconnect attempt is running,
// so the background loop and /api/overview never dial the server twice at once.
var autoReconnectBusy atomic.Bool

// autoReconnectPossible: Rover could log in again by itself (pinned host key,
// saved key, background checks on, and the user did not click Disconnect).
func autoReconnectPossible(c *Config) bool {
	// Deliberately independent of BackgroundChecks: that setting only controls polling.
	if c.ServerIP == "" || c.HostKey == "" || (c.ManagedKey == "" && c.SSHKeyPath == "") {
		return false
	}
	_, paused := sshS.diagnostic()
	return !paused
}

// autoReconnectPending: not connected, an automatic reconnect is possible and it
// has not failed yet. After a failure the UI falls back to "Disconnected"; the
// background loop keeps retrying with its own back-off.
func autoReconnectPending(c *Config) bool {
	if sshS.connected() || !autoReconnectPossible(c) {
		return false
	}
	if sshS.isRecovering() || autoReconnectBusy.Load() {
		return true // a saved-key attempt is running right now
	}
	lastErr, _ := sshS.diagnostic()
	return lastErr == ""
}

// sshConnState is "connected", "reconnecting" or "disconnected".
func sshConnState(c *Config) string {
	switch {
	case sshS.connected():
		return "connected"
	case autoReconnectPending(c):
		return "reconnecting"
	}
	return "disconnected"
}

// runSavedReconnect makes one saved-key attempt unless another is running.
func runSavedReconnect(c Config) (ran bool, err error) {
	if !autoReconnectBusy.CompareAndSwap(false, true) {
		return false, nil
	}
	defer autoReconnectBusy.Store(false)
	return true, reconnectSavedSSH(c)
}

// kickSavedReconnect starts one background attempt (never blocks the caller;
// the dial itself is bounded to 15 seconds) when a first automatic reconnect is
// pending. Later retries after a failure are left to bgReconnect's back-off.
func kickSavedReconnect(c Config) bool {
	if autoReconnectBusy.Load() || !autoReconnectPending(&c) {
		return false
	}
	go func() { _, _ = runSavedReconnect(c) }()
	return true
}

// ensureSSHConnected makes sure the primary SSH session is up before an action
// uses it. If it is down, it tries one saved-key reconnect first (never a
// password; reconnectSavedSSH also refuses after a manual Disconnect), so an
// action does not fail with "not connected" while Rover could reconnect itself.
func ensureSSHConnected() error {
	if sshS.connected() {
		return nil
	}
	if err := reconnectSavedSSH(snapshotConfig()); err != nil {
		return err
	}
	if !sshS.connected() {
		return errNotConnected
	}
	return nil
}

// setKeyRemembered records (for the active server) whether Rover's key is
// confirmed there. It only writes the config when the value changes.
func setKeyRemembered(v bool) error {
	if snapshotConfig().KeyRemembered == v {
		return nil
	}
	return withConfig(func(c *Config) error { c.KeyRemembered = v; return nil })
}

// rememberServerAvailable: SSH is up right now, but Rover cannot yet log in to
// this server by itself (no confirmed key and no key file), so the UI can offer
// "Remember this server for next time".
func rememberServerAvailable(c *Config) bool {
	return c.ServerIP != "" && c.SSHKeyPath == "" && !c.KeyRemembered && sshS.connected()
}

// installManagedKeyFn is replaced in tests.
var installManagedKeyFn = installManagedKey

// rememberManagedKey runs after a successful SSH login. When the user logged
// in with a password (so Rover's key was not what opened the session) and
// remember is not explicitly false, it installs Rover's own key on the server
// with the existing installManagedKey helper (idempotent, key stored with
// DPAPI like before). It never closes the live session: a failure only
// returns a warning for the UI. Key-file logins are skipped because they
// already reconnect without a password.
func rememberManagedKey(ctx context.Context, usedPassword bool, remember *bool) (installed bool, warning string) {
	if remember != nil && !*remember {
		return false, ""
	}
	if !usedPassword || snapshotConfig().SSHKeyPath != "" {
		return false, ""
	}
	if err := installManagedKeyFn(ctx); err != nil {
		return false, "Connected, but Rover could not save its key on the server, so you may need the password again next time: " + err.Error()
	}
	return true, ""
}

// shellInDoubleQuote quotes s for use inside an existing double-quoted shell
// string: the double quotes are closed, s is single-quoted, and they reopen.
func shellInDoubleQuote(s string) string {
	return `"` + shellQuote(s) + `"`
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// runRemote runs a shell command as root (via sudo if the SSH user is not
// root), streaming stdout+stderr to out.
func runRemote(ctx context.Context, script string, out io.Writer) error {
	if !sshS.connected() {
		if err := reconnectSavedSSH(snapshotConfig()); err != nil {
			return err
		}
	}
	return sshS.run(ctx, script, out)
}

// run runs a shell script as root on this connection (see runRemote).
func (s *sshState) run(ctx context.Context, script string, out io.Writer) error {
	client, user, password, err := s.get()
	if err != nil {
		return err
	}
	sess, err := client.NewSession()
	if err != nil {
		var rejected *ssh.OpenChannelError
		if !errors.As(err, &rejected) {
			s.invalidate(client, fmt.Errorf("open SSH session: %w", err))
		}
		return fmt.Errorf("open SSH session: %w", err)
	}
	defer sess.Close()
	// stdout and stderr are copied by two goroutines: serialise their writes
	// so a shared bytes.Buffer / job log is never written concurrently.
	lw := &lockedWriter{w: out}
	sess.Stdout = lw
	sess.Stderr = lw
	cmd := "bash -c " + shellQuote(script)
	if user != "root" {
		if password != "" {
			cmd = "sudo -S -p '' bash -c " + shellQuote(script)
			sess.Stdin = strings.NewReader(password + "\n")
		} else {
			// Key auth without a password: only passwordless sudo can work.
			cmd = "sudo -n bash -c " + shellQuote(script)
		}
	}
	if err := sess.Start(cmd); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			var ee *ssh.ExitError
			if errors.As(err, &ee) {
				if user != "root" && password == "" {
					return fmt.Errorf("remote command exited with status %d (SSH user %s via passwordless sudo; if no preceding output, verify sudo -n true)", ee.ExitStatus(), user)
				}
				return fmt.Errorf("remote command exited with status %d", ee.ExitStatus())
			}
		}
		if err != nil {
			if transientUploadError(err) {
				s.invalidate(client, fmt.Errorf("SSH command interrupted: %w", err))
			}
			return fmt.Errorf("SSH command interrupted; remote outcome may be unknown: %w", err)
		}
		return nil
	case <-ctx.Done():
		// The command timed out or its caller went away. Stop only this
		// command's channel and keep the SSH connection: other commands and
		// the heartbeat keep using it. If the socket is really dead, the
		// heartbeat or the next NewSession detects and recovers it.
		// Do not retry a command that may already have changed the server.
		go func() { _ = sess.Signal(ssh.SIGTERM) }() // best effort, never blocks the caller
		_ = sess.Close()                             // ends the channel; sess.Wait (buffered result) then returns
		return ctx.Err()
	}
}

// runRemoteOutput runs a command and returns its combined output.
func runRemoteOutput(ctx context.Context, script string) (string, error) {
	var buf bytes.Buffer
	err := runRemote(ctx, script, &buf)
	return buf.String(), err
}

// uploadFile copies a local file to remotePath over SFTP (as the SSH user).
func uploadFile(localPath, remotePath string, progress func(done, total int64)) error {
	return sshS.upload(localPath, remotePath, progress)
}

// upload copies a local file over this connection's SFTP.
func (s *sshState) upload(localPath, remotePath string, progress func(done, total int64)) error {
	client, _, _, err := s.get()
	if err != nil {
		return err
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("start SFTP (is the SFTP subsystem enabled in sshd?): %w", err)
	}
	defer sc.Close()
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	dst, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("create remote file %s: %w", remotePath, err)
	}
	defer dst.Close()
	if err := dst.Chmod(0o600); err != nil {
		return fmt.Errorf("secure remote upload permissions: %w", err)
	}
	pr := &progressReader{r: src, total: st.Size(), cb: progress}
	if _, err := io.Copy(dst, pr); err != nil {
		if transientUploadError(err) {
			s.invalidate(client, fmt.Errorf("archive upload interrupted: %w", err))
		}
		return fmt.Errorf("upload: %w", err)
	}
	if err := dst.Close(); err != nil {
		if transientUploadError(err) {
			s.invalidate(client, fmt.Errorf("archive upload interrupted: %w", err))
		}
		return err
	}
	info, err := sc.Stat(remotePath)
	if err != nil {
		return fmt.Errorf("verify remote archive size: %w", err)
	}
	if info.Size() != st.Size() {
		return fmt.Errorf("remote archive size mismatch: expected %d, received %d", st.Size(), info.Size())
	}
	return nil
}

type progressReader struct {
	r     io.Reader
	n     int64
	total int64
	last  time.Time
	cb    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.n += int64(n)
	if p.cb != nil && (time.Since(p.last) > time.Second || err == io.EOF) {
		p.last = time.Now()
		p.cb(p.n, p.total)
	}
	return n, err
}

// dialRemote opens a TCP connection from the server side (used to tunnel the
// Coolify API through SSH so the token never crosses the internet in clear).
func dialRemote(addr string) (net.Conn, error) {
	client, _, _, err := sshS.get()
	if err != nil {
		return nil, err
	}
	return client.Dial("tcp", addr)
}

// uploadSecret writes data to a new 0600 file in the SSH user's home folder
// over SFTP and returns its absolute path. Used so secrets never appear on a
// remote command line (where other processes could see them). The caller's
// remote script must delete the file.
func uploadSecret(data []byte) (string, error) {
	return sshS.uploadSecret(data)
}

func (s *sshState) uploadSecret(data []byte) (string, error) {
	client, _, _, err := s.get()
	if err != nil {
		return "", err
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		return "", fmt.Errorf("start SFTP: %w", err)
	}
	defer sc.Close()
	home, err := sc.Getwd()
	if err != nil || home == "" {
		home = "/tmp"
	}
	p := strings.TrimRight(home, "/") + "/.dilreet-" + randHex(8)
	f, err := sc.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", fmt.Errorf("create %s: %w", p, err)
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		_ = sc.Remove(p)
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = sc.Remove(p)
		return "", err
	}
	return p, f.Close()
}
