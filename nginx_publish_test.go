package main

import "testing"

func TestSingleDirectUsesTargetDeployment(t *testing.T) {
	c := &Config{ActiveServer: "nginx", Servers: []*ServerProfile{
		{ID: "nginx", Engine: "lite"},
		{ID: "coolify"},
	}}
	for _, tc := range []struct {
		id   string
		want bool
	}{
		{"nginx", true},
		{"coolify", false},
		{"", true},
	} {
		if got := useTargetDeployment(c, &Site{Server: tc.id}); got != tc.want {
			t.Errorf("server %q: got %v, want %v", tc.id, got, tc.want)
		}
	}
}
