package main

import (
	"strings"
	"testing"
)

func TestRedactHidesLabelledTokens(t *testing.T) {
	cases := map[string]string{
		"Authorization: Bearer abcdef123456":                             "abcdef123456",
		"authorization: bearer abcdef123456":                             "abcdef123456",
		"Authorization: Basic dXNlcjpwYXNzd29yZA==":                      "dXNlcjpwYXNzd29yZA==",
		"Bearer abcdef123456":                                            "abcdef123456",
		"token abcdef123456":                                             "abcdef123456",
		"password=hunter2":                                               "hunter2",
		"password: hunter2":                                              "hunter2",
		`{"password": "hunter2"}`:                                        "hunter2",
		"api_key=abcd1234":                                               "abcd1234",
		"X-Api-Key: abcd1234":                                            "abcd1234",
		"client_secret=GOCSPX-abcdefghijklmnop":                          "GOCSPX-abcdefghijklmnop",
		"aws_secret_access_key=wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		"passphrase hunter2secret":                                       "hunter2secret",
	}
	for in, secret := range cases {
		out := redact(in, false)
		if strings.Contains(out, secret) {
			t.Errorf("%q: secret still visible in %q", in, out)
		}
		if !strings.Contains(out, "[hidden]") {
			t.Errorf("%q: nothing hidden in %q", in, out)
		}
	}
	if out := redact("Authorization: Bearer abcdef123456", false); out != "Authorization: Bearer [hidden]" {
		t.Errorf("scheme should be kept: %q", out)
	}
}

func TestRedactHidesKnownTokenShapes(t *testing.T) {
	for _, tok := range []string{
		"ghp_abcdefghijklmnopqrstuvwxyz0123",
		"gho_abcdefghijklmnopqrstuvwxyz0123",
		"ghu_abcdefghijklmnopqrstuvwxyz0123",
		"github_pat_11ABCDEFG0abcdefghijklmnop",
		"ya29.a0AfB_byC1234567890",
		"1//0gabcdefghijklmnop",
		"AKIAIOSFODNN7EXAMPLE",
		"ASIAIOSFODNN7EXAMPLE",
		"sk-proj-abcdefghijklmnop",
		"sk-ant-abcdefghijklmnop",
		"AIzaSyA-abcdefghijklmnopqrstuvwxyz123",
		"xoxb-1234567890-abcdefghij",
	} {
		in := "using " + tok + " now"
		if out := redact(in, false); strings.Contains(out, tok) {
			t.Errorf("token %q still visible in %q", tok, out)
		}
	}
	in := "key:\n-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAAsecretbody\n-----END OPENSSH PRIVATE KEY-----\ndone"
	if out := redact(in, false); strings.Contains(out, "secretbody") || !strings.Contains(out, "done") {
		t.Errorf("private key block: %q", out)
	}
	in = "-----BEGIN RSA PRIVATE KEY-----\nabcdefsecretbody"
	if out := redact(in, false); strings.Contains(out, "secretbody") {
		t.Errorf("unterminated private key block: %q", out)
	}
}

func TestRedactKeepsOrdinaryLogs(t *testing.T) {
	for _, s := range []string{
		"token expired, please sign in again",
		"password reset link sent",
		"secret santa party",
		"Bearer of bad news",
		"Deploy finished in 12 seconds.",
		"nginx: configuration file /etc/nginx/nginx.conf test is successful",
		"Authorization header missing",
	} {
		if out := redact(s, false); out != s {
			t.Errorf("ordinary log changed: %q => %q", s, out)
		}
	}
}

func TestSecretEqual(t *testing.T) {
	if !secretEqual("abc123", "abc123") {
		t.Error("equal values should match")
	}
	for _, p := range [][2]string{{"abc124", "abc123"}, {"", "abc123"}, {"abc123", ""}, {"", ""}, {"abc", "abc123"}} {
		if secretEqual(p[0], p[1]) {
			t.Errorf("%q vs %q should not match", p[0], p[1])
		}
	}
}
