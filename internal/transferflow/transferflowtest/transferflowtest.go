// Package transferflowtest holds the fakes the transfer tests share: the server's side of
// one transfer, a room interface and the pair addresses over loopback.
package transferflowtest

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
)

// The pair addresses the server hands out.
const (
	SenderAddr   = "10.20.0.2"
	ReceiverAddr = "10.20.0.3"
)

// Server is /v2/transfers with one transfer, and GET /v2/events, which says "transfers"
// on every change, as provisiond does.
type Server struct {
	// ID is the transfer's, "t1" when empty.
	ID string

	mu      sync.Mutex
	t       apiclient.Transfer
	streams map[*stream]struct{}
	// muted holds the events back until Unmute; down refuses streams until Resume.
	muted, pending, down bool
	// failReads is how many reads of the transfer fail next, as over a flaky network.
	failReads int
}

type stream struct {
	wake   chan struct{}
	opened bool
}

func NewServer() *Server { return &Server{streams: map[*stream]struct{}{}} }

// API is the server as role's account reaches it.
func (s *Server) API(role string) *API { return &API{srv: s, role: role} }

func (s *Server) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.State
}

// SetState changes the transfer as the server would on its own, such as expiring it.
func (s *Server) SetState(state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.State = state
	s.notify()
}

// FailReads makes the next n reads of the transfer fail, as a network blip does.
func (s *Server) FailReads(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failReads = n
}

// Streams is how many event streams are open and done with their EventOpen.
func (s *Server) Streams() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for st := range s.streams {
		if st.opened {
			n++
		}
	}
	return n
}

// Mute holds every event back until Unmute, which sends one for them all.
func (s *Server) Mute() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.muted = true
}

func (s *Server) Unmute() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.muted = false
	if s.pending {
		s.pending = false
		s.notify()
	}
}

// Drop ends every open stream and refuses new ones until Resume.
func (s *Server) Drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = true
	for st := range s.streams {
		close(st.wake)
		delete(s.streams, st)
	}
}

func (s *Server) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = false
}

// notify wakes every stream. Callers hold mu.
func (s *Server) notify() {
	if s.muted {
		s.pending = true
		return
	}
	for st := range s.streams {
		select {
		case st.wake <- struct{}{}:
		default:
		}
	}
}

func ended(state string) bool {
	switch state {
	case apiclient.TransferOpen, apiclient.TransferClaimed, apiclient.TransferAccepted, "":
		return false
	}
	return true
}

type API struct {
	srv  *Server
	role string
}

// view is the transfer as the role sees it. Callers hold mu.
func (a *API) view() apiclient.Transfer {
	t := a.srv.t
	t.Role = a.role
	if t.Pairing != nil {
		p := *t.Pairing
		p.Address, p.PeerAddress = SenderAddr, ReceiverAddr
		if a.role == apiclient.TransferReceiver {
			p.Address, p.PeerAddress = ReceiverAddr, SenderAddr
		}
		t.Pairing = &p
	}
	if t.State != apiclient.TransferOpen {
		t.Code = ""
	}
	return t
}

func (a *API) CreateTransfer(_ context.Context, files int, bytes int64) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	a.srv.t = apiclient.Transfer{
		ID: cmp.Or(a.srv.ID, "t1"), Code: "1234", State: apiclient.TransferOpen, Files: files, Bytes: bytes,
		ExpiresAt: "2026-12-14T02:10:00Z",
	}
	return a.view(), nil
}

func (a *API) ClaimTransfer(_ context.Context, code string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if code != a.srv.t.Code || a.srv.t.State != apiclient.TransferOpen {
		return apiclient.Transfer{}, errors.New("código errado")
	}
	a.srv.t.State, a.srv.t.PeerNickname = apiclient.TransferClaimed, "bia"
	a.srv.notify()
	return a.view(), nil
}

func (a *API) AcceptTransfer(_ context.Context, _ string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if a.srv.t.State != apiclient.TransferClaimed {
		return apiclient.Transfer{}, errors.New("not claimed")
	}
	a.srv.t.State = apiclient.TransferAccepted
	a.srv.t.Pairing = &apiclient.Pairing{PubKey: "key", Endpoint: "198.51.100.1:51820", Secret: "segredo"}
	a.srv.notify()
	return a.view(), nil
}

func (a *API) Transfer(context.Context, string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if a.srv.failReads > 0 {
		a.srv.failReads--
		return apiclient.Transfer{}, errors.New("connection reset by peer")
	}
	return a.view(), nil
}

func (a *API) CloseTransfer(_ context.Context, _, outcome string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if !ended(a.srv.t.State) {
		a.srv.t.State, a.srv.t.Pairing = outcome, nil
		a.srv.notify()
	}
	return a.view(), nil
}

// Events opens with apiclient.EventOpen, as apiclient.Client.Events does, then says
// "transfers" on every change.
func (a *API) Events(ctx context.Context, fn func(name string, data []byte)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.srv.mu.Lock()
	if a.srv.down {
		a.srv.mu.Unlock()
		return errors.New("connection refused")
	}
	st := &stream{wake: make(chan struct{}, 1)}
	a.srv.streams[st] = struct{}{}
	a.srv.mu.Unlock()
	defer func() {
		a.srv.mu.Lock()
		delete(a.srv.streams, st)
		a.srv.mu.Unlock()
	}()

	fn(apiclient.EventOpen, nil)
	a.srv.mu.Lock()
	st.opened = true
	a.srv.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, open := <-st.wake:
			if !open {
				return io.ErrUnexpectedEOF
			}
			fn(apiclient.EventTransfers, []byte("{}"))
		}
	}
}

// Pairs is a room interface; Blocked never reaches a pair directly.
type Pairs struct {
	mu      sync.Mutex
	set     map[string]roomsupervisor.Pair
	Blocked bool
}

func (p *Pairs) Set(pair roomsupervisor.Pair) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set == nil {
		p.set = map[string]roomsupervisor.Pair{}
	}
	p.set[pair.ID] = pair
	return nil
}

func (p *Pairs) Remove(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.set, id)
}

func (p *Pairs) WaitDirect(ctx context.Context, _ string) error {
	if p.Blocked {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

// Count is how many pairs are on the interface.
func (p *Pairs) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.set)
}

// Link stands in for the pair addresses with loopback: the sender's listener is what the
// receiver dials, whatever addresses they ask for.
type Link struct {
	addr chan string
}

func NewLink() *Link { return &Link{addr: make(chan string, 1)} }

func (l *Link) Listen(want netip.AddrPort) (net.Listener, error) {
	if want.Addr().String() != SenderAddr || want.Port() != transfer.Port {
		return nil, errors.New("listening on " + want.String())
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		l.addr <- ln.Addr().String()
	}
	return ln, err
}

// Listening says the sender is waiting for the receiver.
func (l *Link) Listening() bool { return len(l.addr) > 0 }

func (l *Link) Dial(ctx context.Context, local, remote netip.AddrPort) (net.Conn, error) {
	if local.Addr().String() != ReceiverAddr || remote.Addr().String() != SenderAddr {
		return nil, errors.New("dialing " + remote.String() + " from " + local.String())
	}
	select {
	case addr := <-l.addr:
		l.addr <- addr
		var d net.Dialer
		return d.DialContext(ctx, "tcp", addr)
	default:
		return nil, errors.New("connection refused")
	}
}
