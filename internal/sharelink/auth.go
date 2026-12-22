package sharelink

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// Secret travels after the # of a link, which browsers never send, so the server can't open the
// link nor stand between the two sides.
type Secret [32]byte

func newSecret() (s Secret, err error) {
	_, err = rand.Read(s[:])
	return s, err
}

func (s Secret) String() string { return base64.RawURLEncoding.EncodeToString(s[:]) }

// offerMAC and answerMAC must match site/public/share-link.js. Each session description holds its
// side's DTLS fingerprint, so signing it authenticates the connection.
func (s Secret) offerMAC(offer string) string { return s.mac("offer:" + offer) }

func (s Secret) answerMAC(offer, answer string) string {
	return s.mac("answer:" + offer + "\n" + answer)
}

func (s Secret) mac(message string) string {
	h := hmac.New(sha256.New, s[:])
	h.Write([]byte(message))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (s Secret) signedOffer(offer, mac string) bool {
	return hmac.Equal([]byte(s.offerMAC(offer)), []byte(mac))
}
