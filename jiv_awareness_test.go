package main

import (
	"strings"
	"testing"
)

func TestJivInfrastructureContext(t *testing.T) {
	c := &Config{Integrations: []*Integration{
		{Nickname: "Example", Provider: "supabase", Status: "connected", Checked: "2026-11-29", Cred: "never-display-credential", Error: "never-display-error"},
		{Nickname: "Other", Provider: "firebase", Status: "unrecognised"},
		nil,
	}}
	got := jivInfrastructureContext(c)
	for _, want := range []string{"supabase", "connected", "2026-11-29", "firebase", "unknown", "not live probes"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing context %q", want)
		}
	}
	for _, unwanted := range []string{"never-display-credential", "never-display-error"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("sensitive value leaked")
		}
	}
}

func TestJivCloudContextOptOut(t *testing.T) {
	c := &Config{AINoContext: true}
	got := buildJivSystem(c, nil, nil, "en", "private-context-marker", true)
	if !strings.Contains(got, "withheld") || strings.Contains(got, "private-context-marker") || strings.Contains(got, "Integration accounts (last recorded") {
		t.Fatal("cloud context opt-out was not respected")
	}
}
