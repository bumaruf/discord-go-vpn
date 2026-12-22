package rooms

import "sync"

// Signal says what changed for an account; the app fetches what the signal names.
type Signal uint8

const (
	// SignalRooms: a room the account is in changed (members and their status, name, code, owner).
	SignalRooms Signal = 1 << iota
	// SignalPeers: who the account reaches in its rooms, or at which endpoint, changed.
	SignalPeers
	// SignalTransfers: one of the account's file transfers changed.
	SignalTransfers
	// SignalAccount: the account itself changed, such as its nickname.
	SignalAccount
)

// Broker fans signals out to each account's open event streams. Signals that arrive while
// a stream is busy are merged, so a slow stream never blocks a room change.
type Broker struct {
	mu     sync.Mutex
	subs   map[string]map[*Subscription]struct{}
	closed bool
}

func NewBroker() *Broker {
	return &Broker{subs: make(map[string]map[*Subscription]struct{})}
}

type Subscription struct {
	// Ready receives when signals are pending; it is closed when the broker closes.
	Ready   chan struct{}
	mu      sync.Mutex
	pending Signal
}

// Take returns and clears the pending signals.
func (s *Subscription) Take() Signal {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	s.pending = 0
	return p
}

func (s *Subscription) add(sig Signal) {
	s.mu.Lock()
	s.pending |= sig
	s.mu.Unlock()
	select {
	case s.Ready <- struct{}{}:
	default:
	}
}

func (b *Broker) Subscribe(accountID string) (*Subscription, func()) {
	s := &Subscription{Ready: make(chan struct{}, 1)}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(s.Ready)
		return s, func() {}
	}
	if b.subs[accountID] == nil {
		b.subs[accountID] = make(map[*Subscription]struct{})
	}
	b.subs[accountID][s] = struct{}{}
	return s, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[accountID][s]; ok {
			delete(b.subs[accountID], s)
			if len(b.subs[accountID]) == 0 {
				delete(b.subs, accountID)
			}
			close(s.Ready)
		}
	}
}

// Notify signals every stream of the accounts. A nil broker does nothing, for tests.
func (b *Broker) Notify(sig Signal, accountIDs ...string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, id := range accountIDs {
		for s := range b.subs[id] {
			s.add(sig)
		}
	}
}

// Close ends every stream, so a shutdown doesn't wait on them.
func (b *Broker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for id, set := range b.subs {
		for s := range set {
			close(s.Ready)
		}
		delete(b.subs, id)
	}
}
