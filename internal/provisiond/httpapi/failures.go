package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"sync"
	"time"
)

const (
	maxFailures   = 20
	failureWindow = time.Minute
)

// windowLimiter counts events per key within a fixed window and drops the counts every
// window, so the map can't grow past one window of keys. Zero max and window mean the
// invite-guessing defaults: maxFailures a failureWindow.
type windowLimiter struct {
	max    int
	window time.Duration

	mu          sync.Mutex
	windowStart time.Time
	counts      map[string]int
}

// failureLimiter counts, per address, the secrets refused, so guessing one costs at most
// maxFailures database lookups a minute per address.
type failureLimiter = windowLimiter

// guessLimits keeps one failureLimiter per kind of secret, so typos in one never lock the same
// address out of another: wrong room codes leave the Discord tunnel's renewals alone.
type guessLimits struct {
	invites  failureLimiter // connection tokens
	sessions failureLimiter // account sessions
	links    failureLimiter // login links
	codes    failureLimiter // room and signup codes
}

func (l *windowLimiter) blocked(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.rollWindow(now)
	return l.counts[key] >= l.limit()
}

func (l *windowLimiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.rollWindow(now)
	l.counts[key]++
}

// take counts one event and reports whether it was within the limit.
func (l *windowLimiter) take(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.rollWindow(now)
	if l.counts[key] >= l.limit() {
		return false
	}
	l.counts[key]++
	return true
}

func (l *windowLimiter) limit() int {
	if l.max == 0 {
		return maxFailures
	}
	return l.max
}

// rollWindow starts a new window once the current one is over. The caller holds l.mu.
func (l *windowLimiter) rollWindow(now time.Time) {
	window := l.window
	if window == 0 {
		window = failureWindow
	}
	if l.counts == nil || now.Sub(l.windowStart) >= window {
		l.counts = make(map[string]int)
		l.windowStart = now
	}
}

// The panel calls the public login routes from its Worker, so they arrive from Cloudflare's
// address; it names the visitor in these headers, signed with VPN_PANEL_SECRET.
const (
	visitorAddrHeader      = "X-Visitor-Addr"
	visitorSignatureHeader = "X-Visitor-Signature"
)

// visitorSignature must match visitorSignature in panel/lib/visitor.ts: unpadded base64url of
// HMAC-SHA256(secret, addr).
func visitorSignature(secret, addr string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(addr))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// visitorAddr is the address the limits count: the panel's visitor when the panel signed it,
// otherwise whoever made the request.
func (s *server) visitorAddr(r *http.Request) string {
	addr, signature := r.Header.Get(visitorAddrHeader), r.Header.Get(visitorSignatureHeader)
	if s.config.PanelSecret == "" || addr == "" ||
		!hmac.Equal([]byte(signature), []byte(visitorSignature(s.config.PanelSecret, addr))) {
		return clientAddr(r)
	}
	return addr
}
