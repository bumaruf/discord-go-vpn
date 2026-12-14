package transferflow

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
)

// fakeServer is /v2/transfers with one transfer, seen by the sender or the receiver.
type fakeServer struct {
	mu sync.Mutex
	t  apiclient.Transfer
}

func newFakeServer() *fakeServer { return &fakeServer{} }

type fakeAPI struct {
	srv  *fakeServer
	role string
}

const (
	senderAddr   = "10.20.0.2"
	receiverAddr = "10.20.0.3"
)

func (a fakeAPI) view() apiclient.Transfer {
	t := a.srv.t
	t.Role = a.role
	if t.Pairing != nil {
		p := *t.Pairing
		p.Address, p.PeerAddress = senderAddr, receiverAddr
		if a.role == "receiver" {
			p.Address, p.PeerAddress = receiverAddr, senderAddr
		}
		t.Pairing = &p
	}
	return t
}

func (a fakeAPI) CreateTransfer(_ context.Context, files int, bytes int64) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	a.srv.t = apiclient.Transfer{ID: "t1", Code: "1234", State: apiclient.TransferOpen, Files: files, Bytes: bytes}
	return a.view(), nil
}

func (a fakeAPI) ClaimTransfer(_ context.Context, code string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if code != a.srv.t.Code || a.srv.t.State != apiclient.TransferOpen {
		return apiclient.Transfer{}, errors.New("código errado")
	}
	a.srv.t.State, a.srv.t.Code, a.srv.t.PeerNickname = apiclient.TransferClaimed, "", "bia"
	return a.view(), nil
}

func (a fakeAPI) AcceptTransfer(_ context.Context, id string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if a.srv.t.State != apiclient.TransferClaimed {
		return apiclient.Transfer{}, errors.New("not claimed")
	}
	a.srv.t.State = apiclient.TransferAccepted
	a.srv.t.Pairing = &apiclient.Pairing{PubKey: "key", Endpoint: "198.51.100.1:51820", Secret: "segredo"}
	return a.view(), nil
}

func (a fakeAPI) Transfer(context.Context, string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	return a.view(), nil
}

func (a fakeAPI) CloseTransfer(_ context.Context, _, outcome string) (apiclient.Transfer, error) {
	a.srv.mu.Lock()
	defer a.srv.mu.Unlock()
	if endedErr(a.srv.t.State) == nil {
		a.srv.t.State, a.srv.t.Pairing = outcome, nil
	}
	return a.view(), nil
}

func (s *fakeServer) state() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.t.State
}

func (s *fakeServer) setState(state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.State = state
}

// fakePairs is a room interface; blocked never reaches a pair directly.
type fakePairs struct {
	mu      sync.Mutex
	set     map[string]roomsupervisor.Pair
	blocked bool
}

func (p *fakePairs) Set(pair roomsupervisor.Pair) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set == nil {
		p.set = map[string]roomsupervisor.Pair{}
	}
	p.set[pair.ID] = pair
	return nil
}

func (p *fakePairs) Remove(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.set, id)
}

func (p *fakePairs) WaitDirect(ctx context.Context, _ string) error {
	if p.blocked {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func (p *fakePairs) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.set)
}

// link stands in for the pair addresses with loopback: the sender's listener is what the
// receiver dials, whatever addresses they ask for.
type link struct {
	addr chan string
}

func newLink() *link { return &link{addr: make(chan string, 1)} }

func (l *link) listen(want netip.AddrPort) (net.Listener, error) {
	if want.Addr().String() != senderAddr || want.Port() != transfer.Port {
		return nil, errors.New("listening on " + want.String())
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		l.addr <- ln.Addr().String()
	}
	return ln, err
}

func (l *link) dial(ctx context.Context, local, remote netip.AddrPort) (net.Conn, error) {
	if local.Addr().String() != receiverAddr || remote.Addr().String() != senderAddr {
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

type sides struct {
	srv              *fakeServer
	sender, receiver *Flow
	senderPairs      *fakePairs
	receiverPairs    *fakePairs
}

func newSides() *sides {
	s := &sides{srv: newFakeServer(), senderPairs: &fakePairs{}, receiverPairs: &fakePairs{}}
	l := newLink()
	flow := func(role string, pairs *fakePairs) *Flow {
		return &Flow{
			API: fakeAPI{srv: s.srv, role: role}, Pairs: pairs,
			Poll: 5 * time.Millisecond, KeepAlive: 10 * time.Millisecond, DirectTimeout: 300 * time.Millisecond,
			Listen: l.listen, Dial: l.dial,
		}
	}
	s.sender, s.receiver = flow("sender", s.senderPairs), flow("receiver", s.receiverPairs)
	return s
}

func bundleOf(t *testing.T, files map[string]string) transfer.Bundle {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pasta")
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := transfer.Collect([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// offer starts Send and returns its result channel once the code is out.
func (s *sides) offer(t *testing.T, ctx context.Context, b transfer.Bundle) (code string, result chan error) {
	t.Helper()
	offered := make(chan string, 1)
	s.sender.Events.Offered = func(tr apiclient.Transfer) { offered <- tr.Code }
	result = make(chan error, 1)
	go func() { result <- s.sender.Send(ctx, b) }()
	select {
	case code = <-offered:
	case err := <-result:
		t.Fatalf("Send ended before offering: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no code offered")
	}
	return code, result
}

func wait(t *testing.T, result chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Send never returned")
		return nil
	}
}

func TestSendAndReceive(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	var claimedBy string
	s.sender.Events.Claimed = func(tr apiclient.Transfer) { claimedBy = tr.PeerNickname }
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um", "sub/b.txt": "dois"}))

	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if offer.Files != 2 || offer.Bytes != int64(len("um")+len("dois")) {
		t.Fatalf("offer = %+v", offer)
	}
	dir := t.TempDir()
	saved, err := s.receiver.Receive(ctx, offer.ID, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if len(saved) != 1 || saved[0] != filepath.Join(dir, "pasta") {
		t.Fatalf("saved %q, want the folder", saved)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pasta", "sub", "b.txt")); string(got) != "dois" {
		t.Errorf("sub/b.txt = %q", got)
	}
	if claimedBy != "bia" {
		t.Errorf("Claimed told %q, want the receiver's nickname", claimedBy)
	}
	if st := s.srv.state(); st != apiclient.TransferDone {
		t.Errorf("server state %q, want done", st)
	}
	if n := s.senderPairs.count() + s.receiverPairs.count(); n != 0 {
		t.Errorf("%d pairs left on the room interfaces", n)
	}
	pair := pairOfTest(t, s)
	if pair.Endpoints[0] != "198.51.100.1:51820" || pair.PublicKey != "key" {
		t.Errorf("pair %+v", pair)
	}
}

func pairOfTest(t *testing.T, s *sides) roomsupervisor.Pair {
	t.Helper()
	tr := fakeAPI{srv: s.srv, role: "receiver"}.view()
	tr.Pairing = &apiclient.Pairing{PubKey: "key", Endpoint: "198.51.100.1:51820", Secret: "x", Address: receiverAddr, PeerAddress: senderAddr}
	p, err := pairOf(tr)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNoDirectPathFailsBothSidesWithNothingSaved(t *testing.T) {
	s := newSides()
	s.senderPairs.blocked, s.receiverPairs.blocked = true, true
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	started := time.Now()
	if _, err := s.receiver.Receive(ctx, offer.ID, dir); !errors.Is(err, ErrNoDirectPath) {
		t.Fatalf("Receive = %v, want ErrNoDirectPath", err)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("Receive took %v to give up", took)
	}
	if err := wait(t, result); !errors.Is(err, ErrNoDirectPath) && !errors.Is(err, transfer.ErrPeerGone) {
		t.Fatalf("Send = %v, want no direct path", err)
	}
	if st := s.srv.state(); st != apiclient.TransferFailed {
		t.Errorf("server state %q, want failed", st)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("saved %d entries", len(entries))
	}
	if n := s.senderPairs.count() + s.receiverPairs.count(); n != 0 {
		t.Errorf("%d pairs left on the room interfaces", n)
	}
}

func TestDeclinedOfferEndsTheSender(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.receiver.Decline(ctx, offer.ID); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); !errors.Is(err, ErrDeclined) {
		t.Fatalf("Send = %v, want ErrDeclined", err)
	}
	if st := s.srv.state(); st != apiclient.TransferCancelled {
		t.Errorf("server state %q, want cancelled", st)
	}
}

func TestAnOfferEndedOnTheServerSaysWhy(t *testing.T) {
	for state, want := range map[string]error{
		apiclient.TransferExpired: ErrExpired,
		apiclient.TransferVoided:  ErrVoided,
		apiclient.TransferFailed:  transfer.ErrPeerGone,
	} {
		s := newSides()
		_, result := s.offer(t, context.Background(), bundleOf(t, map[string]string{"a.txt": "um"}))
		s.srv.setState(state)
		if err := wait(t, result); !errors.Is(err, want) {
			t.Errorf("%s: Send = %v, want %v", state, err, want)
		}
	}
}

func TestCancellingTheSenderCancelsOnTheServer(t *testing.T) {
	s := newSides()
	ctx, cancel := context.WithCancel(context.Background())
	_, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	cancel()
	if err := wait(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("Send = %v, want context.Canceled", err)
	}
	if st := s.srv.state(); st != apiclient.TransferCancelled {
		t.Errorf("server state %q, want cancelled", st)
	}
}

func TestPairOfRefusesWhatIsNotAPair(t *testing.T) {
	for name, p := range map[string]*apiclient.Pairing{
		"none":         nil,
		"no key":       {Secret: "s", Address: senderAddr, PeerAddress: receiverAddr},
		"no secret":    {PubKey: "k", Address: senderAddr, PeerAddress: receiverAddr},
		"room address": {PubKey: "k", Secret: "s", Address: "10.20.1.2", PeerAddress: receiverAddr},
		"same address": {PubKey: "k", Secret: "s", Address: senderAddr, PeerAddress: senderAddr},
		"garbage":      {PubKey: "k", Secret: "s", Address: "x", PeerAddress: receiverAddr},
	} {
		if _, err := pairOf(apiclient.Transfer{ID: "t1", Pairing: p}); !errors.Is(err, ErrNoPairing) {
			t.Errorf("%s: pairOf = %v, want ErrNoPairing", name, err)
		}
	}
}

func TestServicePairsWaitsForTheServiceToReachThePairDirectly(t *testing.T) {
	var sent []control.Request
	p := NewServicePairs(func(r control.Request) error { sent = append(sent, r); return nil })
	pair := roomsupervisor.Pair{ID: "t1", PublicKey: "k", Address: netip.MustParseAddr(senderAddr), PeerAddress: netip.MustParseAddr(receiverAddr)}
	if err := p.Set(pair); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- p.WaitDirect(context.Background(), "t1") }()
	p.Update(control.RoomsStatus{DirectPairs: []string{"other"}})
	select {
	case err := <-done:
		t.Fatalf("WaitDirect returned %v before the pair was direct", err)
	case <-time.After(50 * time.Millisecond):
	}
	p.Update(control.RoomsStatus{DirectPairs: []string{"other", "t1"}})
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.WaitDirect(ctx, "t2"); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitDirect on a cancelled ctx = %v", err)
	}
	p.Remove("t1")
	if len(sent) != 2 || sent[0].Op != control.OpPairSet || sent[0].Pair.ID != "t1" ||
		sent[1].Op != control.OpPairRemove || sent[1].PairID != "t1" {
		t.Errorf("sent %+v", sent)
	}
}
