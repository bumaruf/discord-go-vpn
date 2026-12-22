package httpapi

import (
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
	connectionTokens, accountSessions, loginLinks, loginQRs, roomCodes failureLimiter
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

// giveBack undoes one take, for an event that didn't happen after all.
func (l *windowLimiter) giveBack(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.rollWindow(now)
	if l.counts[key] > 0 {
		l.counts[key]--
	}
}

func (l *windowLimiter) clear(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.rollWindow(now)
	delete(l.counts, key)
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
