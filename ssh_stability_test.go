package main

import (
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestSSHHandshakeDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			defer c.Close()
			<-done
		}
	}()
	start := time.Now()
	c, err := dialSSHBounded(ln.Addr().String(), &ssh.ClientConfig{User: "test", Timeout: 100 * time.Millisecond})
	if c != nil {
		c.Close()
		t.Fatal("unexpected connection")
	}
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("handshake deadline: %v", err)
	}
}

func TestSSHRetryDelay(t *testing.T) {
	if sshRetryDelay(0) != 5*time.Second || sshRetryDelay(1) != 10*time.Second || sshRetryDelay(100) != time.Minute {
		t.Fatal("unexpected retry delays")
	}
}

func TestSSHServerIdentity(t *testing.T) {
	a := Config{ActiveServer: "a", ServerIP: "192.0.2.1", SSHPort: 22, SSHUser: "opc", HostKey: "pinned"}
	b := a
	b.ActiveServer = "b"
	if sameSSHServer(a, b) || !sameSSHServer(a, a) {
		t.Fatal("server identity must include the selected profile")
	}
}
