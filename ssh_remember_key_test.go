package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// fakeSSHServer accepts one password and answers exec requests. A command that
// contains HP_KEY_OK is Rover's key-install script: it is recorded and answered
// with HP_KEY_OK unless failInstall is set.
type fakeSSHServer struct {
	port        int
	mu          sync.Mutex
	cmds        []string
	failInstall bool
	accepts     int // TCP connections accepted
	slowClosed  int // slow commands whose channel the client closed
	slowStarted int
	allowedPub  []byte // marshaled public key allowed to log in (set by allowKey)
}

// allowKey lets the fake server accept the given authorized_keys line.
func (f *fakeSSHServer) allowKey(t *testing.T, line string) {
	t.Helper()
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.allowedPub = k.Marshal()
	f.mu.Unlock()
}

func (f *fakeSSHServer) installs() (n int, joined string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.cmds {
		if strings.Contains(c, "HP_KEY_OK") {
			n++
			joined += c
		}
	}
	return
}

func startFakeSSH(t *testing.T, password string) *fakeSSHServer {
	t.Helper()
	return startFakeSSHOn(t, "127.0.0.1", password)
}

// startFakeSSHOn listens on host (any 127.x.y.z loopback address) on a free port.
func startFakeSSHOn(t *testing.T, host, password string) *fakeSSHServer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	conf := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if string(pw) == password {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	conf.AddHostKey(hostSigner)
	var f *fakeSSHServer
	conf.PublicKeyCallback = func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.allowedPub != nil && string(f.allowedPub) == string(key.Marshal()) {
			return nil, nil
		}
		return nil, errors.New("denied")
	}
	ln, err := net.Listen("tcp", host+":0")
	if err != nil {
		t.Fatal(err)
	}
	f = &fakeSSHServer{port: ln.Addr().(*net.TCPAddr).Port}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.accepts++
			f.mu.Unlock()
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(nc, conf)
				if err != nil {
					nc.Close()
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for nch := range chans {
					if nch.ChannelType() != "session" {
						_ = nch.Reject(ssh.UnknownChannelType, "no")
						continue
					}
					ch, creqs, err := nch.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close()
						for r := range creqs {
							if r.Type != "exec" {
								_ = r.Reply(false, nil)
								continue
							}
							var p struct{ Cmd string }
							_ = ssh.Unmarshal(r.Payload, &p)
							_ = r.Reply(true, nil)
							f.mu.Lock()
							f.cmds = append(f.cmds, p.Cmd)
							fail := f.failInstall
							f.mu.Unlock()
							if strings.Contains(p.Cmd, "rover-slow-command") {
								f.mu.Lock()
								f.slowStarted++
								f.mu.Unlock()
								for r := range creqs { // ends when the client closes this channel
									_ = r.Reply(false, nil)
								}
								f.mu.Lock()
								f.slowClosed++
								f.mu.Unlock()
								return
							}
							if strings.Contains(p.Cmd, "HP_KEY_OK") && !fail {
								_, _ = ch.Write([]byte("HP_KEY_OK\n"))
							}
							_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{0}))
							return
						}
					}()
				}
			}()
		}
	}()
	return f
}

func connectViaAPI(t *testing.T, f *fakeSSHServer, body string) map[string]any {
	t.Helper()
	if err := withConfig(func(c *Config) error {
		c.ServerIP, c.SSHPort, c.SSHUser = "127.0.0.1", f.port, "root"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sshS.close() })
	w := httptest.NewRecorder()
	apiSSHConnect(w, httptest.NewRequest(http.MethodPost, "/api/ssh/connect", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("not ok: %v", out)
	}
	return out
}

func TestSSHConnectRemembersKeyByDefault(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	out := connectViaAPI(t, f, `{"password":"pw"}`) // remember_key omitted
	if out["key_installed"] != true || out["key_install_warning"] != "" {
		t.Fatalf("expected key installed with no warning: %v", out)
	}
	c := snapshotConfig()
	if c.ManagedKey == "" || c.ManagedKeyPub == "" {
		t.Fatal("managed key was not saved to config")
	}
	n, script := f.installs()
	if n != 1 || !strings.Contains(script, strings.Fields(c.ManagedKeyPub)[1]) {
		t.Fatalf("install script missing or without Rover's public key (installs=%d)", n)
	}
	if !sshS.connected() {
		t.Fatal("password session should stay connected")
	}
	if c.HostKey == "" {
		t.Fatal("host key should be pinned so the saved key can reconnect later")
	}
}

func TestSSHConnectRememberKeyExplicitFalse(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	out := connectViaAPI(t, f, `{"password":"pw","remember_key":false}`)
	if out["key_installed"] != false || out["key_install_warning"] != "" {
		t.Fatalf("remember_key=false must not install: %v", out)
	}
	if n, _ := f.installs(); n != 0 {
		t.Fatalf("install script ran %d times", n)
	}
	if snapshotConfig().ManagedKey != "" {
		t.Fatal("no managed key should be created when remember_key=false")
	}
	if !sshS.connected() {
		t.Fatal("session should be connected")
	}
}

func TestSSHConnectKeyInstallFailureIsNonFatal(t *testing.T) {
	isolate(t)
	f := startFakeSSH(t, "pw")
	// Only the install script fails; the "true" sudo check still succeeds.
	f.mu.Lock()
	f.failInstall = true
	f.mu.Unlock()
	out := connectViaAPI(t, f, `{"password":"pw","remember_key":true}`)
	if out["key_installed"] != false {
		t.Fatalf("install must report false: %v", out)
	}
	if w, _ := out["key_install_warning"].(string); !strings.Contains(w, "could not save its key") {
		t.Fatalf("expected a clear warning, got %q", w)
	}
	if !sshS.connected() {
		t.Fatal("password session must keep working after a key install failure")
	}
}

func TestRememberManagedKeyHelper(t *testing.T) {
	isolate(t)
	calls := 0
	old := installManagedKeyFn
	installManagedKeyFn = func(ctx context.Context) error { calls++; return nil }
	t.Cleanup(func() { installManagedKeyFn = old })
	tru, fls := true, false
	ctx := context.Background()

	if ok, w := rememberManagedKey(ctx, true, nil); !ok || w != "" || calls != 1 {
		t.Fatalf("nil must default to true: %v %q %d", ok, w, calls)
	}
	if ok, _ := rememberManagedKey(ctx, true, &tru); !ok || calls != 2 {
		t.Fatalf("explicit true must install, calls=%d", calls)
	}
	if ok, _ := rememberManagedKey(ctx, true, &fls); ok || calls != 2 {
		t.Fatalf("explicit false must not install, calls=%d", calls)
	}
	if ok, _ := rememberManagedKey(ctx, false, nil); ok || calls != 2 {
		t.Fatalf("a key login (no password) needs no install, calls=%d", calls)
	}
	withConfig(func(c *Config) error { c.SSHKeyPath = "/tmp/some-key"; return nil })
	if ok, _ := rememberManagedKey(ctx, true, nil); ok || calls != 2 {
		t.Fatalf("key-file logins already reconnect; no install, calls=%d", calls)
	}
	withConfig(func(c *Config) error { c.SSHKeyPath = ""; return nil })
	installManagedKeyFn = func(ctx context.Context) error { return errors.New("boom") }
	if ok, w := rememberManagedKey(ctx, true, nil); ok || !strings.Contains(w, "boom") {
		t.Fatalf("failure must return a warning: %v %q", ok, w)
	}
}
