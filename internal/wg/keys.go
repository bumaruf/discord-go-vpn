package wg

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"

	"golang.org/x/crypto/curve25519"
)

// NewKeyPair returns a fresh base64 private and public key.
func NewKeyPair() (priv, pub string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	// Curve25519 clamping.
	raw[0] &= 248
	raw[31] &= 127
	raw[31] |= 64

	public, err := curve25519.X25519(raw, curve25519.Basepoint)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(raw), base64.StdEncoding.EncodeToString(public), nil
}

// HexKey turns a base64 key into the hex wireguard-go's UAPI takes.
func HexKey(key string) (string, error) {
	raw, err := decodeKey(key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
