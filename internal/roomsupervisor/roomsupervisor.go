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
	// Direct lists the accounts whose device is reached without the relay.
	Direct []string
	// DirectPairs lists the transfers whose pair is reached directly, the only way it can be.
	DirectPairs []string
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
	Handshakes() map[string]time.Time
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
	// LANEndpoints nil means rooms.LANEndpoints.
	LANEndpoints func(port int) []string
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
	eventsRetry      = 5 * time.Second
	// pathEvery is how often handshakes are read to promote or demote direct paths.
	pathEvery      = 2 * time.Second
	closeTimeout   = 5 * time.Second
	requestTimeout = 20 * time.Second
)

// dropConnection clears what only a connected session has.
func (st *Status) dropConnection() {
	st.Addresses, st.Direct, st.DirectPairs = nil, nil, nil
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
	// pairsChanged wakes the session when a pair comes or goes.
	pairsChanged chan struct{}
	// refresh asks for a renewal now, as when the server announces a room change.
	refresh    chan struct{}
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
		pairsChanged: make(chan struct{}, 1),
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

func (s *Supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Refresh renews now, picking up rooms joined or left elsewhere. It never blocks.
func (s *Supervisor) Refresh() {
	select {
	case s.refresh <- struct{}{}:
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
	s.wakePairs()
	return true
}

func (s *Supervisor) RemovePair(id string) {
	s.mu.Lock()
	delete(s.pairs, id)
	s.mu.Unlock()
	s.wakePairs()
}

func (s *Supervisor) wakePairs() {
	select {
	case s.pairsChanged <- struct{}{}:
	default:
	}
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
				st.State, st.Addresses, st.Direct, st.DirectPairs, st.Since = StateStopped, nil, nil, nil, s.now()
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
		s.publish(func(st *Status) {
			st.State, st.LastError, st.Since = StateRetrying, err, s.now()
			st.dropConnection()
		})
		select {
		case <-ctx.Done():
			s.publish(func(st *Status) { st.State = StateStopped })
			return nil
		case <-s.refresh:
		case <-s.after(backoff):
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
	conn, err := s.opts.API.Connect(reqCtx, apiclient.ConnectRequest{
		PubKey: pub, Label: s.opts.Label, P2P: true, LANEndpoints: s.opts.LANEndpoints(iface.ListenPort()),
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
	paths := rooms.NewPaths()
	accounts := map[string]string{} // public key → account id
	var addresses []netip.Prefix
	var roomMates []apiclient.Peer
	var pairs []Pair
	setMembers := func() {
		pairs = s.currentPairs()
		paths.SetMembers(withPairs(members(roomMates), pairs), s.now())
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
		reached := paths.Direct()
		var direct, directPairs []string
		for _, key := range reached {
			if id, ok := accounts[key]; ok {
				direct = append(direct, id)
			}
		}
		for _, p := range pairs {
			if slices.Contains(reached, p.PublicKey) {
				directPairs = append(directPairs, p.ID)
			}
		}
		s.publish(func(st *Status) {
			if st.State != StateConnected {
				st.Since = s.now()
			}
			st.State, st.Addresses, st.Direct, st.DirectPairs, st.LastError = StateConnected, addresses, direct, directPairs, nil
		})
		return nil
	}
	setNetworks := func(n apiclient.Networks) error {
		next, err := rooms.Addresses(n.Addresses, n.Routes)
		if err != nil {
			return err
		}
		addresses = next
		if err := apply(); err != nil {
			return err
		}
		// Names and broadcasts lag a renewal behind when this fails; addresses don't.
		reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		if list, err := s.opts.API.Rooms(reqCtx); err == nil {
			iface.SetDirectory(directory(list, addresses))
		}
		return nil
	}
	setMembers()
	if err := setNetworks(conn.Networks); err != nil {
		return false, err
	}

	sessionCtx, stop := context.WithCancel(ctx)
	defer stop()
	peerLists := make(chan []apiclient.Peer, 1)
	go s.followEvents(sessionCtx, peerLists)

	ticks, stopTicks := s.pathTicker()
	defer stopTicks()

	ttl := time.Duration(conn.TTLSeconds) * time.Second
	interval := max(ttl/3, minRenewInterval)
	renewAt := s.after(interval)
	lastRenewed := s.now()
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-iface.Closed():
			return true, errors.New("a interface das salas caiu")
		case list := <-peerLists:
			clear(accounts)
			for _, p := range list {
				accounts[p.PubKey] = p.AccountID
			}
			roomMates = list
			setMembers()
			if err := apply(); err != nil {
				return true, err
			}
			continue
		case <-s.pairsChanged:
			setMembers()
			if err := apply(); err != nil {
				return true, err
			}
			continue
		case <-ticks:
			if paths.Update(iface.Handshakes(), s.now()) {
				if err := apply(); err != nil {
					return true, err
				}
			}
			continue
		case <-s.refresh:
		case <-renewAt:
		}

		reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
		renewal, err := s.opts.API.Renew(reqCtx, apiclient.RenewRequest{ID: conn.ID, Direct: paths.Direct()})
		cancel()
		renewAt = s.after(interval)
		switch {
		case err == nil:
			lastRenewed = s.now()
			if renewal.TTLSeconds > 0 {
				ttl = time.Duration(renewal.TTLSeconds) * time.Second
				interval = max(ttl/3, minRenewInterval)
			}
			if err := setNetworks(renewal.Networks); err != nil {
				return true, err
			}
		case apiclient.IsGone(err), apiclient.IsSignedOut(err), apiclient.IsNotFound(err):
			return true, classify(err)
		case ttl > 0 && s.now().Sub(lastRenewed) >= ttl:
			// The server has dropped the connection by now; start over.
			return true, err
		default:
			s.publish(func(st *Status) { st.LastError = err })
		}
	}
}

// followEvents asks for a renewal whenever the server says the rooms changed,
// and hands over each new member list, keeping only the latest.
func (s *Supervisor) followEvents(ctx context.Context, peerLists chan []apiclient.Peer) {
	for ctx.Err() == nil {
		_ = s.opts.API.Events(ctx, func(name string, data []byte) {
			switch name {
			case apiclient.EventRooms:
				s.Refresh()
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

// members turns the server's peers into direct-path candidates: LAN addresses
// first, which work behind the same router, then the public one.
func members(peers []apiclient.Peer) []rooms.Member {
	out := make([]rooms.Member, 0, len(peers))
	for _, p := range peers {
		m := rooms.Member{PublicKey: p.PubKey, Endpoints: append(slices.Clone(p.LANEndpoints), p.Endpoint)}
		if p.Endpoint == "" {
			// Without a public address the member has no direct path turned on.
			m.Endpoints = nil
		}
		for _, a := range p.Addresses {
			if addr, err := netip.ParseAddr(a); err == nil {
				m.Addresses = append(m.Addresses, addr)
			}
		}
		out = append(out, m)
	}
	return out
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
				r.Members = append(r.Members, rooms.DirectoryMember{Nickname: m.Nickname, Address: a})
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
