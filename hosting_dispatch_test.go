package main

import "testing"

func TestResolvedHostingIDs(t *testing.T) {
	c := &Config{ActiveServer: "direct", Servers: []*ServerProfile{{ID: "direct", Engine: "lite"}, {ID: "docker"}}}
	s := &Site{Servers: []string{"direct", "docker"}}
	ids := resolvedHostingIDs(c, s)
	if len(ids) != 2 || ids[0] != "direct" || ids[1] != "docker" || s.Server != "" {
		t.Fatalf("resolved targets: %v; original server: %q", ids, s.Server)
	}
	if !activeDirectEngine(c) || hostingProfile(c, s).ID != "direct" {
		t.Fatal("failed to recognize direct hosting")
	}
	s.Server = "docker"
	if hostingProfile(c, s).ID != "docker" {
		t.Fatal("assigned server must take precedence over active server")
	}
}
