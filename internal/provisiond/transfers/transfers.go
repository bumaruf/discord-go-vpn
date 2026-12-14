// Package transfers is the meeting point of a file transfer between two accounts: a sender's
// offer, the 4-digit code the receiver types, and the pairing each side needs to reach the
// other directly. It lives in memory, like the leases, and never carries a file.
package transfers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

const (
	// CodeTTL is how long an offer's code can be claimed.
	CodeTTL = 10 * time.Minute
	// IdleTTL ends an accepted transfer neither app has read for this long.
	IdleTTL = 3 * time.Minute
	// keepEnded is how long an ended transfer can still be read, so both apps see how it ended.
	keepEnded = 10 * time.Minute

	// MaxOpenOffers is how many offers one account keeps open at once.
	MaxOpenOffers = 3
	// wrongPerAccount wrong codes per account within wrongWindow; then claims are refused.
	wrongPerAccount = 5
	wrongWindow     = time.Hour
	// wrongPerCode wrong codes from any account while an offer is open void it, so several
	// accounts can't guess one together.
	wrongPerCode = 20
)

// PairRange holds the pair addresses. No room uses it, so the relay has no route to them;
// wg1 itself holds its first host, which pairAddresses skips.
var PairRange = netip.MustParsePrefix("10.20.0.0/24")

// firstPairHost and lastPairHost bound the pair addresses' last byte.
const firstPairHost, lastPairHost = 2, 254

// State is where a transfer is, stored as is and translated by the app.
type State string

const (
	StateOpen      State = "open"
	StateClaimed   State = "claimed"
	StateAccepted  State = "accepted"
	StateDone      State = "done"
	StateCancelled State = "cancelled"
	StateFailed    State = "failed"
	StateExpired   State = "expired"
	StateVoided    State = "voided"
)

func (s State) ended() bool {
	return s != StateOpen && s != StateClaimed && s != StateAccepted
}

var (
	ErrNoConnection   = errors.New("no room connection with direct connections on")
	ErrPeerGone       = errors.New("the other side has no room connection")
	ErrTooManyOffers  = errors.New("too many open offers")
	ErrTooManyTries   = errors.New("too many wrong codes")
	ErrCodeNotFound   = errors.New("no open offer with this code")
	ErrOwnCode        = errors.New("the code of one's own offer")
	ErrNotFound       = errors.New("transfer not found")
	ErrEnded          = errors.New("transfer not in a state that allows this")
	ErrInvalidOffer   = errors.New("an offer needs at least one file and no negative size")
	ErrInvalidOutcome = errors.New("unknown outcome")
	ErrNoPairAddress  = errors.New("no free pair address")
)

// Party is one side of a transfer.
type Party struct {
	AccountID string
	Nickname  string
}

// Connections is what transfers need from the room connections.
type Connections interface {
	Get(accountID string) (rooms.Connection, bool)
}

// Notifier tells accounts' event streams that their transfers changed.
type Notifier interface {
	Notify(sig rooms.Signal, accountIDs ...string)
}

// Transfer is one offer, from its code to its end.
type Transfer struct {
	ID        string
	Code      string // set while the offer is open
	State     State
	Sender    Party
	Receiver  Party // set once claimed
	Files     int
	Bytes     int64
	ExpiresAt time.Time
	// Set once accepted.
	Secret       string
	SenderAddr   netip.Addr
	ReceiverAddr netip.Addr
	SenderKey    string
	ReceiverKey  string

	wrongAtStart int
	seen         time.Time
	endedAt      time.Time
}

// Pairing is how one side reaches the other: the other's room connection, as it is now.
type Pairing struct {
	PubKey       string
	Endpoint     string
	LANEndpoints []string
	Address      netip.Addr
	PeerAddress  netip.Addr
	Secret       string
}

// View is a transfer as one of its parties sees it.
type View struct {
	Transfer
	Sender  bool
	Peer    Party
	Pairing *Pairing
}

type Options struct {
	Connections Connections
	Broker      Notifier
	Now         func() time.Time
	Random      io.Reader
}

type Service struct {
	conns  Connections
	broker Notifier
	now    func() time.Time
	random io.Reader

	mu     sync.Mutex
	byID   map[string]*Transfer
	byCode map[string]*Transfer
	wrong  map[string][]time.Time // account id -> its wrong codes within wrongWindow
	// wrongTotal counts every wrong code ever; an offer voids once it grew wrongPerCode
	// since the offer opened.
	wrongTotal int
}

func New(o Options) *Service {
	if o.Random == nil {
		o.Random = rand.Reader
	}
	return &Service{
		conns: o.Connections, broker: o.Broker, now: o.Now, random: o.Random,
		byID: map[string]*Transfer{}, byCode: map[string]*Transfer{}, wrong: map[string][]time.Time{},
	}
}

// Create opens an offer and draws its code. The sender needs its room connection, with
// direct connections on, since that is what the receiver will reach.
func (s *Service) Create(sender Party, files int, bytes int64) (View, error) {
	if files < 1 || bytes < 0 {
		return View{}, ErrInvalidOffer
	}
	if _, ok := s.connection(sender.AccountID); !ok {
		return View{}, ErrNoConnection
	}
	now, unlock := s.lock()
	defer unlock()
	open := 0
	for _, t := range s.byID {
		if t.Sender.AccountID == sender.AccountID && !t.State.ended() {
			open++
		}
	}
	if open >= MaxOpenOffers {
		return View{}, ErrTooManyOffers
	}
	id, err := s.token(16)
	if err != nil {
		return View{}, err
	}
	code, err := s.freeCode()
	if err != nil {
		return View{}, err
	}
	t := &Transfer{
		ID: id, Code: code, State: StateOpen, Sender: sender, Files: files, Bytes: bytes,
		ExpiresAt: now.Add(CodeTTL), wrongAtStart: s.wrongTotal, seen: now,
	}
	s.byID[id], s.byCode[code] = t, t
	return s.view(t, sender.AccountID), nil
}

// Claim binds an open offer to the receiver and spends its code, so nobody else can see or
// take it. A code that matches no open offer counts against the account and against every
// open offer.
func (s *Service) Claim(receiver Party, code string) (View, error) {
	now, unlock := s.lock()
	var changed []string
	defer func() { unlock(changed...) }()
	if s.blocked(receiver.AccountID, now) {
		return View{}, ErrTooManyTries
	}
	t, ok := s.byCode[code]
	if !ok {
		changed = s.countWrong(receiver.AccountID, now)
		return View{}, ErrCodeNotFound
	}
	if t.Sender.AccountID == receiver.AccountID {
		return View{}, ErrOwnCode
	}
	delete(s.byCode, code)
	t.Code, t.State, t.Receiver, t.seen = "", StateClaimed, receiver, now
	changed = []string{t.Sender.AccountID}
	return s.view(t, receiver.AccountID), nil
}

// Accept gives both sides their pairing. Only the receiver who claimed the offer accepts it,
// and both need their room connection with direct connections on.
func (s *Service) Accept(accountID, id string) (View, error) {
	now, unlock := s.lock()
	var changed []string
	defer func() { unlock(changed...) }()
	t, ok := s.byID[id]
	if !ok || t.Receiver.AccountID != accountID {
		return View{}, ErrNotFound
	}
	if t.State != StateClaimed {
		return View{}, ErrEnded
	}
	receiverConn, ok := s.connection(accountID)
	if !ok {
		return View{}, ErrNoConnection
	}
	senderConn, ok := s.connection(t.Sender.AccountID)
	if !ok {
		return View{}, ErrPeerGone
	}
	addrs, err := s.freePair(t.Sender.AccountID, accountID)
	if err != nil {
		return View{}, err
	}
	secret, err := s.token(32)
	if err != nil {
		return View{}, err
	}
	t.State, t.Secret, t.seen = StateAccepted, secret, now
	t.SenderAddr, t.ReceiverAddr = addrs[0], addrs[1]
	t.SenderKey, t.ReceiverKey = senderConn.PubKey, receiverConn.PubKey
	changed = []string{t.Sender.AccountID}
	return s.view(t, accountID), nil
}

// Get returns the transfer as the account sees it. The apps read an accepted transfer at
// least every minute while it runs, which keeps it from expiring after IdleTTL.
func (s *Service) Get(accountID, id string) (View, error) {
	now, unlock := s.lock()
	defer unlock()
	t, ok := s.byID[id]
	if !ok || !t.party(accountID) {
		return View{}, ErrNotFound
	}
	t.touch(now)
	return s.view(t, accountID), nil
}

// List returns the account's transfers, open and recently ended, oldest first.
func (s *Service) List(accountID string) []View {
	now, unlock := s.lock()
	defer unlock()
	var out []View
	for _, t := range s.byID {
		if t.party(accountID) {
			t.touch(now)
			out = append(out, s.view(t, accountID))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiresAt.Before(out[j].ExpiresAt) })
	return out
}

// Close ends the transfer with how it went: done, cancelled (also a receiver declining) or failed.
func (s *Service) Close(accountID, id string, outcome State) (View, error) {
	if outcome != StateDone && outcome != StateCancelled && outcome != StateFailed {
		return View{}, ErrInvalidOutcome
	}
	now, unlock := s.lock()
	var changed []string
	defer func() { unlock(changed...) }()
	t, ok := s.byID[id]
	if !ok || !t.party(accountID) {
		return View{}, ErrNotFound
	}
	if !t.State.ended() {
		s.end(t, outcome, now)
		changed = t.parties()
	}
	return s.view(t, accountID), nil
}

// Run expires offers and idle transfers in the background, so their apps hear of it.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_, unlock := s.lock()
			unlock()
		}
	}
}

// lock takes s.mu and ends what expired; unlock releases it and tells the accounts whose
// transfers changed, those ended by the sweep included.
func (s *Service) lock() (now time.Time, unlock func(changed ...string)) {
	s.mu.Lock()
	now = s.now()
	swept := s.sweep(now)
	return now, func(changed ...string) {
		s.mu.Unlock()
		s.notify(append(swept, changed...)...)
	}
}

// sweep ends what expired and forgets what ended long ago, returning the accounts to tell.
// The caller holds s.mu.
func (s *Service) sweep(now time.Time) []string {
	var changed []string
	for id, t := range s.byID {
		switch {
		case t.State.ended():
			if now.Sub(t.endedAt) >= keepEnded {
				delete(s.byID, id)
			}
		case t.State == StateAccepted && now.Sub(t.seen) >= IdleTTL,
			t.State != StateAccepted && !now.Before(t.ExpiresAt):
			s.end(t, StateExpired, now)
			changed = append(changed, t.parties()...)
		}
	}
	return changed
}

// end moves t to a final state. The caller holds s.mu.
func (s *Service) end(t *Transfer, state State, now time.Time) {
	if t.Code != "" {
		delete(s.byCode, t.Code)
		t.Code = ""
	}
	t.State, t.endedAt, t.Secret = state, now, ""
}

func (s *Service) blocked(accountID string, now time.Time) bool {
	recent := s.wrong[accountID][:0]
	for _, at := range s.wrong[accountID] {
		if now.Sub(at) < wrongWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) == 0 {
		delete(s.wrong, accountID)
	} else {
		s.wrong[accountID] = recent
	}
	return len(recent) >= wrongPerAccount
}

// countWrong records a wrong code and voids the offers it pushed over the limit, returning
// their senders. The caller holds s.mu.
func (s *Service) countWrong(accountID string, now time.Time) []string {
	s.wrong[accountID] = append(s.wrong[accountID], now)
	s.wrongTotal++
	var voided []string
	for _, t := range s.byCode {
		if s.wrongTotal-t.wrongAtStart >= wrongPerCode {
			s.end(t, StateVoided, now)
			voided = append(voided, t.Sender.AccountID)
		}
	}
	return voided
}

func (s *Service) freeCode() (string, error) {
	if len(s.byCode) >= 10000 {
		return "", errors.New("no free transfer code")
	}
	for {
		n, err := rand.Int(s.random, big.NewInt(10000))
		if err != nil {
			return "", err
		}
		code := fmt.Sprintf("%04d", n.Int64())
		if _, taken := s.byCode[code]; !taken {
			return code, nil
		}
	}
}

// freePair picks two pair addresses that none of either account's accepted transfers hold:
// each account's device holds its own and routes the other's.
func (s *Service) freePair(a, b string) ([2]netip.Addr, error) {
	used := map[netip.Addr]bool{}
	for _, t := range s.byID {
		if t.State == StateAccepted && (t.party(a) || t.party(b)) {
			used[t.SenderAddr], used[t.ReceiverAddr] = true, true
		}
	}
	var out [2]netip.Addr
	n := 0
	base := PairRange.Addr().As4()
	for host := firstPairHost; host <= lastPairHost && n < 2; host++ {
		addr := netip.AddrFrom4([4]byte{base[0], base[1], base[2], byte(host)})
		if !used[addr] {
			out[n] = addr
			n++
		}
	}
	if n < 2 {
		return out, ErrNoPairAddress
	}
	return out, nil
}

func (s *Service) connection(accountID string) (rooms.Connection, bool) {
	c, ok := s.conns.Get(accountID)
	return c, ok && c.P2P
}

// view shows t to one of its parties, with the other side's endpoints as wg1 hears them now.
func (s *Service) view(t *Transfer, accountID string) View {
	v := View{Transfer: *t, Sender: t.Sender.AccountID == accountID}
	v.Peer = t.Receiver
	if !v.Sender {
		v.Peer = t.Sender
		v.Code = ""
	}
	if t.State != StateAccepted {
		return v
	}
	v.ExpiresAt = t.seen.Add(IdleTTL)
	p := &Pairing{Secret: t.Secret}
	peerID := t.Receiver.AccountID
	if v.Sender {
		p.PubKey, p.Address, p.PeerAddress = t.ReceiverKey, t.SenderAddr, t.ReceiverAddr
	} else {
		p.PubKey, p.Address, p.PeerAddress = t.SenderKey, t.ReceiverAddr, t.SenderAddr
		peerID = t.Sender.AccountID
	}
	if c, ok := s.connection(peerID); ok && c.PubKey == p.PubKey {
		p.Endpoint, p.LANEndpoints = c.Endpoint, c.LANEndpoints
	}
	v.Pairing = p
	return v
}

func (s *Service) notify(accountIDs ...string) {
	if s.broker != nil && len(accountIDs) > 0 {
		s.broker.Notify(rooms.SignalTransfers, accountIDs...)
	}
}

func (s *Service) token(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(s.random, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// touch keeps an accepted transfer from expiring.
func (t *Transfer) touch(now time.Time) {
	if !t.State.ended() {
		t.seen = now
	}
}

func (t *Transfer) party(accountID string) bool {
	return t.Sender.AccountID == accountID || (t.Receiver.AccountID != "" && t.Receiver.AccountID == accountID)
}

func (t *Transfer) parties() []string {
	if t.Receiver.AccountID == "" {
		return []string{t.Sender.AccountID}
	}
	return []string{t.Sender.AccountID, t.Receiver.AccountID}
}
