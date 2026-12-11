package wg

import (
	"encoding/base64"
	"testing"
)

// A generated key must pass the validator that reads profiles from disk, or the
// tunnel would only fail when coming up.
func TestKeyPairHasWireGuardFormat(t *testing.T) {
	priv, pub, err := NewKeyPair()
	if err != nil {
		t.Fatalf("NewKeyPair: %v", err)
	}
	for name, key := range map[string]string{"private": priv, "public": pub} {
		raw, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			t.Errorf("%s key is not base64: %v", name, err)
		}
		if len(raw) != 32 {
			t.Errorf("%s key has %d bytes, want 32", name, len(raw))
		}
	}
	if priv == pub {
		t.Error("the public key equals the private key")
	}
}

func TestKeyPairIsUnique(t *testing.T) {
	a, _, _ := NewKeyPair()
	b, _, _ := NewKeyPair()
	if a == b {
		t.Error("two calls generated the same private key")
	}
}

func TestHexKey(t *testing.T) {
	got, err := HexKey(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil || got != "0000000000000000000000000000000000000000000000000000000000000000" {
		t.Fatalf("HexKey = %q, %v", got, err)
	}
	if _, err := HexKey("short"); err == nil {
		t.Fatal("HexKey accepted a short key")
	}
}
