// Package roomsupervisor keeps the room interface connected, as supervisor
// does for Discord's tunnel: it opens a room connection on the server, mirrors
// its rooms onto the interface, renews it, follows room changes the server
// announces, and reconnects with backoff when the connection drops.
package roomsupervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type State int

const (
	StateConnecting State = iota
	StateConnected
	// StateRetrying: the connection dropped or never came up; another attempt follows.
	StateRetrying
	// StateSignedOut: the session is no longer valid; only a new login helps.
	StateSignedOut
	StateStopped
	// StateUnavailable: the server has the rooms off; retrying won't help. Last, so the
	// numbers older clients and services read keep their meaning.
	StateUnavailable
)

type Status struct {
	State State
	// Addresses are this device's addresses in its rooms, while connected.
	Addresses []netip.Prefix
	// Paths is how each account with a direct peer is reached, while connected.
	Paths map[string]rooms.PathKind
	// DirectPairs lists the transfers whose pair is reached directly, the only way it can be.
	DirectPairs []string
	// SwitchedOff lists the ids of the rooms turned off on this device; never nil from Updates.
	SwitchedOff []string
	Since       time.Time
	Attempt     int
	LastError   error
}

// API is what the supervisor needs from apiclient.Client.
type API interface {
	Connect(ctx context.Context, req apiclient.ConnectRequest) (apiclient.Connection, error)
	Renew(ctx context.Context, req apiclient.RenewRequest) (apiclient.Renewal, error)
	CloseConnection(ctx context.Context, id string) error
	Events(ctx context.Context, fn func(name string, data []byte)) error
	Rooms(ctx context.Context) ([]apiclient.Room, error)
}

// Interface is what the supervisor needs from rooms.Device.
type Interface interface {
	Apply(rooms.Config) error
	SetDirectory(rooms.Directory)
	Handshakes() map[string]rooms.Handshake
	Probe(from netip.Addr, p rooms.Probe)
	Heard() map[netip.Addr]rooms.Heard
	ListenPort() int
	Closed() <-chan struct{}
	Close()
}

type Options struct {
	API API
	// Open creates the interface; nil means rooms.Open.
	Open func() (Interface, error)
	// Label is the device's name on the server.
	Label string
	// SwitchedOff lists the ids of the rooms that start turned off.
	SwitchedOff []string
	// LANEndpoints nil means rooms.LANEndpoints.
	LANEndpoints func(port int) []string
	// OnLAN nil means rooms.OnLAN.
	OnLAN func(netip.Addr) bool
}

var (
	// ErrSignedOut ends Run when the server no longer accepts the session.
	ErrSignedOut = profile.ErrSignedOut
	// ErrUnavailable ends Run when the server has the rooms turned off.
	ErrUnavailable = errors.New("as salas ainda não estão ligadas neste servidor")
)

const (
	backoffStart = 3 * time.Second
	backoffMax   = 30 * time.Second
	// minRenewInterval keeps a short TTL from renewing in a tight loop.
	minRenewInterval = 20 * time.Second
	// askAgainAfter is how soon a selection the server didn't take is sent again.
	askAgainAfter = 3 * time.Second
	// takenOverWait is how long a device waits to take the connection back from the account's
	// other one. Taking over can tell the other members' devices, displaced ones too, to renew,
	// so without it two accounts with two devices each would trade connections nonstop.
	takenOverWait = time.Minute
	eventsRetry   = 5 * time.Second
	// pathEvery is how often the direct paths are probed and judged.
	pathEvery      = 500 * time.Millisecond
	closeTimeout   = 5 * time.Second
	requestTimeout = 20 * time.Second
)

// dropConnection clears what only a connected session has.
func (st *Status) dropConnection() {
	st.Addresses, st.Paths, st.DirectPairs = nil, nil, nil
}

// Pair is a file transfer's peer: the other device, reached only by a direct path.
//
// Its address goes on the interface as a /32, so pairs never share a subnet; the interface
// routes PairRange, and a connection to the other device binds this pair address as its source.
type Pair struct {
	// ID is the transfer's id.
	ID        string `json:"id"`
	PublicKey string `json:"pubkey"`
	// Endpoints are the candidates, LAN first, then the public one.
	Endpoints []string `json:"endpoints"`
	// Address is this device's pair address; PeerAddress the other device's.
	Address     netip.Addr `json:"address"`
	PeerAddress netip.Addr `json:"peer_address"`
}

// Valid says both addresses are pair addresses: one elsewhere would take that address's
// traffic, a room-mate's for instance, to this peer.
func (p Pair) Valid() bool {
	return p.ID != "" && p.PublicKey != "" && p.Address != p.PeerAddress &&
		rooms.PairRange.Contains(p.Address) && rooms.PairRange.Contains(p.PeerAddress)
}

type Supervisor struct {
	opts    Options
	updates chan Status

	mu     sync.Mutex
	status Status
	pairs  map[string]Pair
	// switchedOff is sorted, never nil and replaced whole, so it is shared without copying.
	switchedOff []string
	// pairsChanged wakes the session when a pair comes or goes.
	pairsChanged chan struct{}
	// selected wakes Run when the rooms turned off change.
	selected chan struct{}
	// refresh asks for a renewal or a reconnection now.
	refresh chan struct{}
	// roomList is the account's rooms as last read; only Run's goroutine uses it.
	roomList   []apiclient.Room
	now        func() time.Time
	after      func(time.Duration) <-chan time.Time
	pathTicker func() (<-chan time.Time, func())
}

func New(opts Options) *Supervisor {
	if opts.LANEndpoints == nil {
		opts.LANEndpoints = rooms.LANEndpoints
	}
	if opts.Open == nil {
		opts.Open = func() (Interface, error) { return rooms.Open() }
	}
	return &Supervisor{
		opts:         opts,
		updates:      make(chan Status, 8),
		refresh:      make(chan struct{}, 1),
		pairs:        map[string]Pair{},
		switchedOff:  selection(opts.SwitchedOff),
		pairsChanged: make(chan struct{}, 1),
		selected:     make(chan struct{}, 1),
		now:          time.Now,
		after:        time.After,
		pathTicker: func() (<-chan time.Time, func()) {
			t := time.NewTicker(pathEvery)
			return t.C, t.Stop
		},
	}
}

// Updates carries each new Status; frames a slow reader misses are dropped.
func (s *Supervisor) Updates() <-chan Status { return s.updates }

// Refresh renews now, or reconnects without waiting, for something the person did on this
// device. It never blocks.
func (s *Supervisor) Refresh() { wake(s.refresh) }

// SelectRooms replaces the rooms turned off, by id, in this connection and in those that
// follow a reconnection. A room turned off leaves the interface before the server is told; one
// turned on comes back with the server's answer. It never blocks.
func (s *Supervisor) SelectRooms(switchedOff []string) {
	next := selection(switchedOff)
	s.mu.Lock()
	changed := !slices.Equal(next, s.switchedOff)
	s.switchedOff = next
	s.mu.Unlock()
	if changed {
		wake(s.selected)
	}
}

func (s *Supervisor) currentSelection() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.switchedOff
}

// selection puts room ids in the form two selections are compared in.
func selection(ids []string) []string {
	out := append([]string{}, ids...)
	slices.Sort(out)
	return slices.Compact(out)
}

// wake signals ch, whose buffer of one merges the signals its reader hasn't taken.
func wake(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// SetPair adds a transfer's pair, or replaces the one with its ID, in this connection and
// in those that follow a reconnection.
// A pair that isn't Valid, or that reuses another pair's address, is refused.
func (s *Supervisor) SetPair(p Pair) bool {
	if !p.Valid() {
		return false
	}
	s.mu.Lock()
	for id, other := range s.pairs {
		if id != p.ID && (other.Address == p.Address || other.PeerAddress == p.PeerAddress) {
			s.mu.Unlock()
			return false
		}
	}
	s.pairs[p.ID] = p
	s.mu.Unlock()
	wake(s.pairsChanged)
	return true
}

func (s *Supervisor) RemovePair(id string) {
	s.mu.Lock()
	delete(s.pairs, id)
	s.mu.Unlock()
	wake(s.pairsChanged)
}

func (s *Supervisor) currentPairs() []Pair {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Pair, 0, len(s.pairs))
	for _, p := range s.pairs {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Pair) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func (s *Supervisor) publish(update func(*Status)) {
	s.mu.Lock()
	update(&s.status)
	s.status.SwitchedOff = s.switchedOff
	st := s.status
	s.mu.Unlock()
	select {
	case s.updates <- st:
	default:
	}
}

// Run keeps the room connection up until ctx ends, then closes it. It returns
// ErrSignedOut when the session stops being accepted, ErrUnavailable when the server has the
// rooms off, and nil when ctx ends.
func (s *Supervisor) Run(ctx context.Context) error {
	defer close(s.updates)
	backoff := backoffStart
	for attempt := 1; ; attempt++ {
		s.publish(func(st *Status) {
			st.State, st.Attempt = StateConnecting, attempt
			st.dropConnection()
		})
		up, err := s.session(ctx)
		switch {
		case ctx.Err() != nil:
			s.publish(func(st *Status) {
				st.State, st.Since = StateStopped, s.now()
				st.dropConnection()
			})
			return nil
		case errors.Is(err, ErrSignedOut):
			s.publish(func(st *Status) {
				st.State, st.LastError, st.Since = StateSignedOut, err, s.now()
				st.dropConnection()
			})
			return err
		case errors.Is(err, ErrUnavailable):
			s.publish(func(st *Status) {
				st.State, st.LastError, st.Since = StateUnavailable, err, s.now()
				st.dropConnection()
			})
			return err
		}
		if up {
			attempt, backoff = 0, backoffStart
		}
		wait := backoff
		if errors.As(err, new(takenOverError)) {
			wait = takenOverWait
		}
		s.publish(func(st *Status) {
			st.State, st.LastError, st.Since = StateRetrying, err, s.now()
			st.dropConnection()
		})
		select {
		case <-ctx.Done():
			s.publish(func(st *Status) { st.State = StateStopped })
			return nil
		case <-s.refresh:
		case <-s.selected:
		case <-s.after(wait):
		}
		backoff = min(backoff*2, backoffMax)
	}
}

// session runs one room connection until it drops, saying whether it came up.
func (s *Supervisor) session(ctx context.Context) (up bool, err error) {
	priv, pub, err := wg.NewKeyPair()
	if err != nil {
		return false, err
	}
	// Opened first: the connection announces the device's port to other members.
	iface, err := s.opts.Open()
	if err != nil {
		return false, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	// serverHas is the last selection the server confirmed.
	serverHas := s.currentSelection()
	conn, err := s.opts.API.Connect(reqCtx, apiclient.ConnectRequest{
		PubKey: pub, Label: s.opts.Label, P2P: true, LANEndpoints: s.opts.LANEndpoints(iface.ListenPort()),
		SwitchedOff: serverHas,
	})
	cancel()
	if err != nil {
		iface.Close()
		return false, classify(err)
	}
	// The interface goes before the connection, as the Discord tunnel does with its lease.
	defer func() {
		iface.Close()
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()
		_ = s.opts.API.CloseConnection(closeCtx, conn.ID)
	}()

	relay := rooms.Peer{PublicKey: conn.ServerPubKey, Endpoint: conn.Endpoint}
	paths := rooms.NewPaths(s.opts.OnLAN)
	accounts := map[string]string{} // public key → account id
	// received are the addresses the server gave; addresses, those in the rooms turned on.
	received, err := rooms.Addresses(conn.Addresses, conn.Routes)
	if err != nil {
		return false, err
	}
	var addresses []netip.Prefix
	var on func(netip.Addr) bool // set by configure
	var roomMates []apiclient.Peer
	var pairs []Pair
	setMembers := func() {
		var mates []rooms.Member
		clear(accounts)
		for _, p := range roomMates {
			// A room without an address of ours has nowhere to answer from, nor a route.
			here := func(a netip.Addr) bool {
				_, ok := ownAddressFor(a, addresses, nil)
				return ok && on(a)
			}
			if m := member(p, here); len(m.Addresses) > 0 {
				mates = append(mates, m)
				accounts[p.PubKey] = p.AccountID
			}
		}
		pairs = s.currentPairs()
		paths.SetMembers(withPairs(mates, pairs), s.now())
	}
	apply := func() error {
		relay.AllowedIPs = rooms.Routes(addresses)
		peers := append([]rooms.Peer{relay}, paths.Peers()...)
		all := slices.Clone(addresses)
		for _, p := range pairs {
			all = append(all, netip.PrefixFrom(p.Address, p.Address.BitLen()))
		}
		if err := iface.Apply(rooms.Config{PrivateKey: priv, Addresses: all, Peers: peers}); err != nil {
			return err
		}
		kinds := map[string]rooms.PathKind{}
		for key, kind := range paths.Kinds() {
			if id, ok := accounts[key]; ok {
				kinds[id] = kind
			}
		}
		reached := paths.Direct()
		var directPairs []string
		for _, p := range pairs {
			if slices.Contains(reached, p.PublicKey) {
				directPairs = append(directPairs, p.ID)
			}
		}
		s.publish(func(st *Status) {
			if st.State != StateConnected {
				st.Since = s.now()
			}
			st.State, st.Addresses, st.Paths, st.DirectPairs, st.LastError = StateConnected, addresses, kinds, directPairs, nil
		})
		return nil
	}
	// configure puts the rooms turned on, and nothing of the others, on the interface.
	configure := func() error {
		on = turnedOn(s.roomList, s.currentSelection())
		addresses = nil
		for _, a := range received {
			if on(a.Addr()) {
				addresses = append(addresses, a)
			}
		}
		setMembers()
		if err := apply(); err != nil {
			return err
		}
		iface.SetDirectory(directory(s.roomList, addresses))
		return nil
	}
	if err := configure(); err != nil {
		return false, err
	}

	sessionCtx, stop := context.WithCancel(ctx)
	defer stop()
	announced := make(chan struct{}, 1)
	peerLists := make(chan []apiclient.Peer, 1)
	go s.followEvents(sessionCtx, announced, peerLists)

	ticks, stopTicks := s.pathTicker()
	defer stopTicks()

	ttl := time.Duration(conn.TTLSeconds) * time.Second
	interval := max(ttl/3, minRenewInterval)
	renewAt := s.after(interval)
	// Without the monotonic clock, which stops while the computer sleeps.
	wallClock := func() time.Time { return s.now().Round(0) }
	lastRenewed := wallClock()
	expired := func() bool { return ttl > 0 && wallClock().Sub(lastRenewed) >= ttl }

	// The server is asked in the background: a room turned off meanwhile can't wait for it.
	renewals := newInquiry[apiclient.Renewal](sessionCtx)
	var asked []string // the selection the renewal in flight carries
	renew := func() {
		req := apiclient.RenewRequest{ID: conn.ID, Direct: paths.Direct(), SwitchedOff: s.currentSelection()}
		if renewals.start(func(ctx context.Context) (apiclient.Renewal, error) { return s.opts.API.Renew(ctx, req) }) {
			asked, renewAt = req.SwitchedOff, nil
		}
	}
	lists := newInquiry[[]apiclient.Room](sessionCtx)
	var listAt <-chan time.Time
	readRooms := func() {
		if lists.start(s.opts.API.Rooms) {
			listAt = nil
		}
	}
	// unsure: a renewal with another selection failed, and the server may have taken it or not.
	unsure := false
	outdated := func() bool { return unsure || !slices.Equal(serverHas, s.currentSelection()) }

	readRooms()
	if outdated() {
		renew()
	}
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-iface.Closed():
			return true, errors.New("a interface das salas caiu")
		case roomMates = <-peerLists:
			setMembers()
			if err := apply(); err != nil {
				return true, err
			}
		case <-s.pairsChanged:
			setMembers()
			if err := apply(); err != nil {
				return true, err
			}
		case <-ticks:
			if paths.Update(iface.Handshakes(), iface.Heard(), s.now()) {
				if err := apply(); err != nil {
					return true, err
				}
			}
			for _, p := range paths.Probes(s.now()) {
				if from, ok := ownAddressFor(p.To, addresses, pairs); ok {
					iface.Probe(from, p)
				}
			}
		case <-s.selected:
			if err := configure(); err != nil {
				return true, err
			}
			// The list may miss a room that is on, which stays out until it is there.
			readRooms()
			if outdated() {
				renew()
			}
		case <-announced:
			renew()
		case <-s.refresh:
			renew()
		case <-renewAt:
			renew()
		case <-listAt:
			readRooms()

		case list := <-lists.answers:
			again := lists.finish()
			if list.err == nil {
				s.roomList = list.value
				if err := configure(); err != nil {
					return true, err
				}
			} else if len(s.currentSelection()) > 0 {
				// Names and broadcasts can wait for the next renewal; a room kept out for not
				// being in the list can't.
				listAt = s.after(askAgainAfter)
			}
			if again {
				readRooms()
			}

		case renewal := <-renewals.answers:
			again, err := renewals.finish(), renewal.err
			switch {
			case err == nil:
				serverHas, unsure, lastRenewed = asked, false, wallClock()
				if renewal.value.TTLSeconds > 0 {
					ttl = time.Duration(renewal.value.TTLSeconds) * time.Second
					interval = max(ttl/3, minRenewInterval)
				}
				if received, err = rooms.Addresses(renewal.value.Addresses, renewal.value.Routes); err != nil {
					return true, err
				}
				if err := configure(); err != nil {
					return true, err
				}
				readRooms()
				renewAt = s.after(interval)
				if again || outdated() {
					renew()
				}
			case apiclient.IsGone(err) && !expired():
				return true, takenOverError{err}
			case apiclient.IsGone(err), apiclient.IsSignedOut(err), apiclient.IsNotFound(err):
				return true, classify(err)
			case expired():
				// The server has dropped the connection by now; start over.
				return true, err
			default:
				s.publish(func(st *Status) { st.LastError = err })
				unsure = unsure || !slices.Equal(asked, serverHas)
				retry := interval
				if again || outdated() {
					retry = askAgainAfter
				}
				renewAt = s.after(retry)
			}
		}
	}
}

// takenOverError says the server gave the connection up before its time: the account
// connected on another device.
type takenOverError struct{ error }

func (e takenOverError) Unwrap() error { return e.error }

type answer[T any] struct {
	value T
	err   error
}

// inquiry keeps at most one request of a kind to the server in flight, answered on answers.
type inquiry[T any] struct {
	ctx              context.Context
	answers          chan answer[T]
	inFlight, wanted bool
}

func newInquiry[T any](ctx context.Context) *inquiry[T] {
	return &inquiry[T]{ctx: ctx, answers: make(chan answer[T], 1)}
}

// start asks, or with a request already in flight only notes, for finish, that another is wanted.
func (q *inquiry[T]) start(ask func(context.Context) (T, error)) bool {
	if q.inFlight {
		q.wanted = true
		return false
	}
	q.inFlight = true
	go func() {
		ctx, cancel := context.WithTimeout(q.ctx, requestTimeout)
		defer cancel()
		value, err := ask(ctx)
		q.answers <- answer[T]{value, err}
	}()
	return true
}

// finish takes note of an answer and says whether another request was wanted meanwhile.
func (q *inquiry[T]) finish() bool {
	again := q.wanted
	q.inFlight, q.wanted = false, false
	return again
}

// followEvents asks for a renewal whenever the server says the rooms changed,
// and hands over each new member list, keeping only the latest.
func (s *Supervisor) followEvents(ctx context.Context, announced chan struct{}, peerLists chan []apiclient.Peer) {
	for ctx.Err() == nil {
		_ = s.opts.API.Events(ctx, func(name string, data []byte) {
			switch name {
			case apiclient.EventRooms:
				wake(announced)
			case apiclient.EventPeers:
				var body struct {
					Peers []apiclient.Peer `json:"peers"`
				}
				if json.Unmarshal(data, &body) != nil {
					return
				}
				select {
				case <-peerLists:
				default:
				}
				peerLists <- body.Peers
			}
		})
		select {
		case <-ctx.Done():
		case <-s.after(eventsRetry):
		}
	}
}

// turnedOn says which addresses belong to a room turned on. While some room is off, an address
// in no listed room stays out: it may be the one turned off, from a server that ignores the
// selection.
func turnedOn(list []apiclient.Room, switchedOff []string) func(netip.Addr) bool {
	if len(switchedOff) == 0 {
		return func(netip.Addr) bool { return true }
	}
	var on []netip.Prefix
	for _, room := range list {
		if network, err := netip.ParsePrefix(room.Subnet); err == nil && !slices.Contains(switchedOff, room.ID) {
			on = append(on, network)
		}
	}
	return func(a netip.Addr) bool {
		return slices.ContainsFunc(on, func(network netip.Prefix) bool { return network.Contains(a) })
	}
}

// member turns one of the server's peers into a direct-path candidate, with its addresses in
// the rooms turned on: LAN endpoints first, which work behind the same router, then the public one.
func member(p apiclient.Peer, on func(netip.Addr) bool) rooms.Member {
	m := rooms.Member{PublicKey: p.PubKey, LANEndpoints: p.LANEndpoints, Endpoints: append(slices.Clone(p.LANEndpoints), p.Endpoint)}
	if p.Endpoint == "" {
		// Without a public address the member has no direct path turned on.
		m.Endpoints = nil
	}
	for _, a := range p.Addresses {
		if addr, err := netip.ParseAddr(a); err == nil && addr.Is4() && on(addr) {
			m.Addresses = append(m.Addresses, addr)
		}
	}
	return m
}

// withPairs adds the pairs to the members: a pair whose device is also a room-mate's
// shares its peer, since a key has one peer, and adds its address and candidates to it.
// Both sides of a pair have direct connections on, so its candidates may serve the
// room-mate's addresses too.
func withPairs(members []rooms.Member, pairs []Pair) []rooms.Member {
	for _, p := range pairs {
		i := slices.IndexFunc(members, func(m rooms.Member) bool { return m.PublicKey == p.PublicKey })
		if i < 0 {
			members = append(members, rooms.Member{PublicKey: p.PublicKey})
			i = len(members) - 1
		}
		m := &members[i]
		m.Addresses = append(m.Addresses, p.PeerAddress)
		for _, e := range p.Endpoints {
			if e != "" && !slices.Contains(m.Endpoints, e) {
				m.Endpoints = append(m.Endpoints, e)
			}
		}
	}
	return members
}

// ownAddressFor is this device's address in the room, or the pair, of a member's address. It has
// none in a room just joined, until the server's renewal.
func ownAddressFor(member netip.Addr, addresses []netip.Prefix, pairs []Pair) (netip.Addr, bool) {
	for _, a := range addresses {
		if a.Contains(member) {
			return a.Addr(), true
		}
	}
	for _, p := range pairs {
		if p.PeerAddress == member {
			return p.Address, true
		}
	}
	return netip.Addr{}, false
}

// directory lists the members of the rooms this device is connected to.
func directory(list []apiclient.Room, addresses []netip.Prefix) rooms.Directory {
	var d rooms.Directory
	for _, room := range list {
		network, err := netip.ParsePrefix(room.Subnet)
		if err != nil {
			continue
		}
		var self netip.Addr
		for _, a := range addresses {
			if a.Masked() == network.Masked() {
				self = a.Addr()
			}
		}
		if !self.IsValid() {
			continue
		}
		r := rooms.DirectoryRoom{Network: network, Self: self}
		for _, m := range room.Members {
			if a, err := netip.ParseAddr(m.Address); err == nil {
				r.Members = append(r.Members, rooms.DirectoryMember{Nickname: m.Nickname, Address: a, NameTaken: m.NameTaken})
			}
		}
		d.Rooms = append(d.Rooms, r)
	}
	return d
}

func classify(err error) error {
	if apiclient.IsSignedOut(err) {
		var e *apiclient.Error
		errors.As(err, &e)
		return profile.SignedOut(e.Message)
	}
	// The room routes answer 404 only while the server has the rooms off.
	if apiclient.IsNotFound(err) {
		return ErrUnavailable
	}
	return err
}
