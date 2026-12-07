package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func TestSigningKeyMatch(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPublicKey(priv, base64.StdEncoding.EncodeToString(pub)); err != nil {
		t.Fatal(err)
	}
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPublicKey(priv, base64.StdEncoding.EncodeToString(other)); err == nil {
		t.Fatal("mismatched release signing key accepted")
	}
}
