package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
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

func TestContactHTTPPersistence(t *testing.T) {
	isolate(t) // temp ROVER_CONFIG_DIR; plain CONFIG_DIR is ignored by envOr
	body := url.Values{"email": {"reader@example.com"}, "message": {"Hello"}, "consent": {"yes"}}.Encode()
	r := httptest.NewRequest("POST", "https://test.local/__rover/contact", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	handleLocalContact(w, r, "test")
	if w.Code != 403 {
		t.Fatalf("cross-origin status %d", w.Code)
	}
	r = httptest.NewRequest("POST", "https://test.local/__rover/contact", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://test.local")
	w = httptest.NewRecorder()
	handleLocalContact(w, r, "test")
	if w.Code != 201 {
		t.Fatalf("submission status %d: %s", w.Code, w.Body.String())
	}
	rows, err := readContacts("test")
	if err != nil || len(rows) != 1 || rows[0].Email != "reader@example.com" {
		t.Fatalf("unexpected inbox: %+v %v", rows, err)
	}
	other, err := readContacts("other")
	if err != nil || len(other) != 0 {
		t.Fatal("message leaked across projects")
	}
}
