// Package roomsupervisor keeps the room interface connected, as supervisor
// does for Discord's tunnel: it opens a room connection on the server, mirrors
// its rooms onto the interface, renews it, follows room changes the server
// announces, and reconnects with backoff when the connection drops.
package roomsupervisor

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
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
)

type Status struct {
	State State
	// Addresses are this device's addresses in its rooms, while connected.
	Addresses []netip.Prefix
	Since     time.Time
	Attempt   int
	LastError error
}

// API is what the supervisor needs from apiclient.Client.
type API interface {
	Connect(ctx context.Context, req apiclient.ConnectRequest) (apiclient.Connection, error)
	Renew(ctx context.Context, req apiclient.RenewRequest) (apiclient.Renewal, error)
	CloseConnection(ctx context.Context, id string) error
	Events(ctx context.Context, fn func(name string, data []byte)) error
}

// Interface is what the supervisor needs from rooms.Device.
type Interface interface {
	Apply(rooms.Config) error
	Closed() <-chan struct{}
	Close()
}

type Options struct {
	API API
	// Open creates the interface; nil means rooms.Open.
	Open func() (Interface, error)
	// Label is the device's name on the server.
	Label string
}

// ErrSignedOut ends Run when the server no longer accepts the session.
var ErrSignedOut = errors.New("sua sessão expirou; entre de novo")

const (
	backoffStart = 3 * time.Second
	backoffMax   = 30 * time.Second
	// minRenewInterval keeps a short TTL from renewing in a tight loop.
	minRenewInterval = 20 * time.Second
	eventsRetry      = 5 * time.Second
	closeTimeout     = 5 * time.Second
	requestTimeout   = 20 * time.Second
)

type Supervisor struct {
	opts    Options
	updates chan Status

	mu     sync.Mutex
	status Status
	// refresh asks for a renewal now, as when the server announces a room change.
	refresh chan struct{}
	now     func() time.Time
	after   func(time.Duration) <-chan time.Time
}

func New(opts Options) *Supervisor {
	if opts.Open == nil {
		opts.Open = func() (Interface, error) { return rooms.Open() }
	}
	return &Supervisor{
		opts:    opts,
		updates: make(chan Status, 8),
		refresh: make(chan struct{}, 1),
		now:     time.Now,
		after:   time.After,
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
// ErrSignedOut when the session stops being accepted, and nil when ctx ends.
func (s *Supervisor) Run(ctx context.Context) error {
	defer close(s.updates)
	backoff := backoffStart
	for attempt := 1; ; attempt++ {
		s.publish(func(st *Status) {
			st.State, st.Attempt, st.Addresses = StateConnecting, attempt, nil
		})
		up, err := s.session(ctx)
		switch {
		case ctx.Err() != nil:
			s.publish(func(st *Status) { st.State, st.Addresses, st.Since = StateStopped, nil, s.now() })
			return nil
		case errors.Is(err, ErrSignedOut):
			s.publish(func(st *Status) {
				st.State, st.Addresses, st.LastError, st.Since = StateSignedOut, nil, err, s.now()
			})
			return err
		}
		if up {
			attempt, backoff = 0, backoffStart
		}
		s.publish(func(st *Status) {
			st.State, st.Addresses, st.LastError, st.Since = StateRetrying, nil, err, s.now()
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
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	conn, err := s.opts.API.Connect(reqCtx, apiclient.ConnectRequest{PubKey: pub, Label: s.opts.Label})
	cancel()
	if err != nil {
		return false, classify(err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()
		_ = s.opts.API.CloseConnection(closeCtx, conn.ID)
	}()

	iface, err := s.opts.Open()
	if err != nil {
		return false, err
	}
	defer iface.Close()

	relay := rooms.Peer{PublicKey: conn.ServerPubKey, Endpoint: conn.Endpoint}
	apply := func(n apiclient.Networks) error {
		addresses, err := rooms.Addresses(n.Addresses, n.Routes)
		if err != nil {
			return err
		}
		relay.AllowedIPs = rooms.Routes(addresses)
		if err := iface.Apply(rooms.Config{PrivateKey: priv, Addresses: addresses, Peers: []rooms.Peer{relay}}); err != nil {
			return err
		}
		s.publish(func(st *Status) {
			if st.State != StateConnected {
				st.Since = s.now()
			}
			st.State, st.Addresses, st.LastError = StateConnected, addresses, nil
		})
		return nil
	}
	if err := apply(conn.Networks); err != nil {
		return false, err
	}

	sessionCtx, stop := context.WithCancel(ctx)
	defer stop()
	go s.followEvents(sessionCtx)

	ttl := time.Duration(conn.TTLSeconds) * time.Second
	interval := max(ttl/3, minRenewInterval)
	lastRenewed := s.now()
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-iface.Closed():
			return true, errors.New("a interface das salas caiu")
		case <-s.refresh:
		case <-s.after(interval):
		}

		reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
		renewal, err := s.opts.API.Renew(reqCtx, apiclient.RenewRequest{ID: conn.ID, Direct: []string{}})
		cancel()
		switch {
		case err == nil:
			lastRenewed = s.now()
			if renewal.TTLSeconds > 0 {
				ttl = time.Duration(renewal.TTLSeconds) * time.Second
				interval = max(ttl/3, minRenewInterval)
			}
			if err := apply(renewal.Networks); err != nil {
				return true, err
			}
		case apiclient.IsGone(err), apiclient.IsSignedOut(err):
			return true, classify(err)
		case ttl > 0 && s.now().Sub(lastRenewed) >= ttl:
			// The server has dropped the connection by now; start over.
			return true, err
		default:
			s.publish(func(st *Status) { st.LastError = err })
		}
	}
}

// followEvents asks for a renewal whenever the server says the rooms changed.
func (s *Supervisor) followEvents(ctx context.Context) {
	for ctx.Err() == nil {
		_ = s.opts.API.Events(ctx, func(name string, _ []byte) {
			if name == apiclient.EventRooms {
				s.Refresh()
			}
		})
		select {
		case <-ctx.Done():
		case <-s.after(eventsRetry):
		}
	}
}

func classify(err error) error {
	if apiclient.IsSignedOut(err) {
		return ErrSignedOut
	}
	return err
}
