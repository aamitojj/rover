package main

import (
	"net/url"
	"testing"
)

func TestContactInputAllowlist(t *testing.T) {
	v := url.Values{"email": {"reader@example.com"}, "message": {"Hello"}, "consent": {"yes"}}
	msg, err := decodeContact(v)
	if err != nil || msg.Message != "Hello" {
		t.Fatalf("valid message rejected: %+v %v", msg, err)
	}
	for _, key := range []string{"password", "card", "attachment"} {
		v.Set(key, "secret")
		if _, err := decodeContact(v); err == nil {
			t.Fatalf("accepted %s", key)
		}
		v.Del(key)
	}
	v.Set("website", "spam")
	if _, err := decodeContact(v); err == nil {
		t.Fatal("accepted honeypot")
	}
	v.Del("website")
	v.Del("consent")
	if _, err := decodeContact(v); err == nil {
		t.Fatal("accepted missing consent")
	}
}
