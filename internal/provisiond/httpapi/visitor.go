package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// The panel calls the public login routes from its Worker, so they arrive from Cloudflare's
// address; it names the visitor in these headers, signed with VPN_PANEL_SECRET.
const (
	visitorAddrHeader      = "X-Visitor-Addr"
	visitorSignatureHeader = "X-Visitor-Signature"
	// visitorSignatureTTL bounds a signature replayed from a log: the panel signs for a minute.
	visitorSignatureTTL = 5 * time.Minute
)

// visitorSignature must match visitorSignature in panel/lib/visitor.ts: "<exp>." and the unpadded
// base64url HMAC-SHA256 of "visitor:<addr>:<exp>", exp in Unix seconds.
func visitorSignature(secret, addr string, exp int64) string {
	e := strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("visitor:" + addr + ":" + e))
	return e + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// visitorNetwork is what the limits count: visitorAddr, or its /64 for IPv6, since one person holds all
// of its addresses.
func (s *server) visitorNetwork(r *http.Request) string {
	addr := s.visitorAddr(r)
	ip, err := netip.ParseAddr(addr)
	if err != nil || ip.Unmap().Is4() {
		return addr
	}
	return netip.PrefixFrom(ip.WithZone(""), 64).Masked().String()
}

// visitorAddr is the panel's visitor when the panel signed it, otherwise whoever made the request.
func (s *server) visitorAddr(r *http.Request) string {
	addr, signature := r.Header.Get(visitorAddrHeader), r.Header.Get(visitorSignatureHeader)
	e, _, _ := strings.Cut(signature, ".")
	exp, err := strconv.ParseInt(e, 10, 64)
	now := s.now().Unix()
	if s.config.PanelSecret == "" || addr == "" || err != nil ||
		exp < now || exp > now+int64(visitorSignatureTTL/time.Second) ||
		!hmac.Equal([]byte(signature), []byte(visitorSignature(s.config.PanelSecret, addr, exp))) {
		return clientAddr(r)
	}
	return addr
}
