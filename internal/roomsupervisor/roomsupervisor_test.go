package roomsupervisor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
)

const serverKey = "bXlzZXJ2ZXJwdWJsaWNrZXl0aGF0aXMzMmJ5dGVzISE="

// fakeTTL makes the renewal's timer, a third of it, differ from takenOverWait.
const (
	fakeTTL    = 270 * time.Second
	renewEvery = fakeTTL / 3
)

type fakeAPI struct {
	mu        sync.Mutex
	connects  int
	lists     int
	renews    int
	closed    []string
	connErr   error
	renewErr  error
	networks  apiclient.Networks
	events    chan event
	renewSeen chan apiclient.RenewRequest
	lan       []string
	// connected holds each Connect's selection.
	connected [][]string
	// rooms, when set, is the account's rooms, and answers carry the ones turned on.
	rooms []apiclient.Room
	// ignoresSelection makes it a server from before switched_off.
	ignoresSelection bool
	roomsErr         error
	// renewGate, when set, holds each renewal until it receives or closes.
	renewGate chan struct{}
	selection []string
}

// networksOn answers as provisiond does. The caller holds mu.
func (f *fakeAPI) networksOn() apiclient.Networks {
	if f.rooms == nil {
		return f.networks
	}
	n := apiclient.Networks{Addresses: []string{}, Routes: []string{}}
	for _, room := range f.rooms {
		if f.ignoresSelection || !slices.Contains(f.selection, room.ID) {
			n.Addresses = append(n.Addresses, room.Members[0].Address+"/32")
			n.Routes = append(n.Routes, room.Subnet)
		}
	}
	return n
}

type event struct {
	name string
	data string
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		networks:  apiclient.Networks{Addresses: []string{"10.20.7.1/32"}, Routes: []string{"10.20.7.0/24"}},
		events:    make(chan event, 4),
		renewSeen: make(chan apiclient.RenewRequest, 16),
	}
}

func (f *fakeAPI) Connect(_ context.Context, req apiclient.ConnectRequest) (apiclient.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects++
	f.lan = req.LANEndpoints
	f.connected = append(f.connected, req.SwitchedOff)
	if f.connErr != nil {
		return apiclient.Connection{}, f.connErr
	}
	f.selection = req.SwitchedOff
	return apiclient.Connection{ID: "c1", Networks: f.networksOn(), ServerPubKey: serverKey, Endpoint: "203.0.113.1:51822", TTLSeconds: int(fakeTTL.Seconds())}, nil
}

func (f *fakeAPI) Renew(_ context.Context, req apiclient.RenewRequest) (apiclient.Renewal, error) {
	f.mu.Lock()
	gate := f.renewGate
	f.mu.Unlock()
	f.renewSeen <- req
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	f.renews++
	err := f.renewErr
	if err == nil && req.SwitchedOff != nil {
		f.selection = req.SwitchedOff
	}
	n := f.networksOn()
	f.mu.Unlock()
	if err != nil {
		return apiclient.Renewal{}, err
	}
	return apiclient.Renewal{Networks: n, TTLSeconds: int(fakeTTL.Seconds())}, nil
}

func (f *fakeAPI) Rooms(context.Context) ([]apiclient.Room, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	if f.roomsErr != nil || f.rooms != nil {
		return f.rooms, f.roomsErr
	}
	return []apiclient.Room{{Subnet: "10.20.7.0/24", Members: []apiclient.Member{
		{Nickname: "eu", Address: "10.20.7.1"}, {Nickname: "bia", Address: "10.20.7.3"},
	}}, {Subnet: "10.20.200.0/24"}}, nil
}

func (f *fakeAPI) CloseConnection(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeAPI) Events(ctx context.Context, fn func(string, []byte)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-f.events:
			fn(ev.name, []byte(ev.data))
		}
	}
}

type fakeIface struct {
	mu         sync.Mutex
	dir        rooms.Directory
	configs    []rooms.Config
	closed     bool
	down       chan struct{}
	handshakes map[string]rooms.Handshake
	probes     []rooms.Probe
	probedFrom []netip.Addr
	// mute makes the members with a session leave the probes unanswered.
	mute     bool
	answered map[netip.Addr]rooms.Heard
}

func (i *fakeIface) Probe(from netip.Addr, p rooms.Probe) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.probes, i.probedFrom = append(i.probes, p), append(i.probedFrom, from)
	if !i.mute {
		if i.answered == nil {
			i.answered = map[netip.Addr]rooms.Heard{}
		}
		i.answered[p.To] = rooms.Heard{Answered: p.ID}
	}
}

func (i *fakeIface) Heard() map[netip.Addr]rooms.Heard {
	i.mu.Lock()
	defer i.mu.Unlock()
	return maps.Clone(i.answered)
}

func (i *fakeIface) Handshakes() map[string]rooms.Handshake {
	i.mu.Lock()
	defer i.mu.Unlock()
	return maps.Clone(i.handshakes)
}
func (i *fakeIface) ListenPort() int { return 41000 }
func (i *fakeIface) SetDirectory(d rooms.Directory) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.dir = d
}
func (i *fakeIface) last() rooms.Config {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.configs[len(i.configs)-1]
}

func (i *fakeIface) Apply(c rooms.Config) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.configs = append(i.configs, c)
	return nil
}
func (i *fakeIface) Closed() <-chan struct{} { return i.down }
func (i *fakeIface) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
}

// harness runs a supervisor whose long timers fire only through elapse: renewals
// happen only through it, Refresh and events, and backoffs pass at once.
type harness struct {
	mu sync.Mutex
	// long holds the last timer of each duration above the backoff cap, until it fires.
	long map[time.Duration]chan time.Time
	// short holds the durations of the others.
	short []time.Duration
	// asleep is how far the clock jumped.
	asleep time.Duration
	api    *fakeAPI
	ifaces chan *fakeIface
	sup    *Supervisor
	ticks  chan time.Time
	cancel context.CancelFunc
	done   chan error
}

// current is the status now; the service only reads Updates.
func (s *Supervisor) current() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func atHome(a netip.Addr) bool { return netip.MustParsePrefix("192.168.0.0/24").Contains(a) }

func start(t *testing.T, api *fakeAPI, switchedOff ...string) *harness {
	t.Helper()
	h := &harness{api: api, long: map[time.Duration]chan time.Time{}, ifaces: make(chan *fakeIface, 8), ticks: make(chan time.Time), done: make(chan error, 1)}
	lan := func(port int) []string { return []string{fmt.Sprintf("192.168.0.10:%d", port)} }
	h.sup = New(Options{API: api, Label: "pc", SwitchedOff: switchedOff, LANEndpoints: lan, OnLAN: atHome, Open: func() (Interface, error) {
		i := &fakeIface{down: make(chan struct{})}
		// Tests look at the first interfaces; failed attempts open more.
		select {
		case h.ifaces <- i:
		default:
		}
		return i, nil
	}})
	h.sup.after = func(d time.Duration) <-chan time.Time {
		ch := make(chan time.Time, 1)
		h.mu.Lock()
		defer h.mu.Unlock()
		if d <= backoffMax {
			h.short = append(h.short, d)
			ch <- time.Time{}
		} else {
			h.long[d] = ch
		}
		return ch
	}
	h.sup.now = func() time.Time {
		h.mu.Lock()
		defer h.mu.Unlock()
		return time.Now().Add(h.asleep)
	}
	h.sup.pathTicker = func() (<-chan time.Time, func()) { return h.ticks, func() {} }
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() { h.done <- h.sup.Run(ctx) }()
	t.Cleanup(cancel)
	return h
}

// elapse fires the timer of that duration, once it starts.
func (h *harness) elapse(t *testing.T, d time.Duration) {
	t.Helper()
	waitFor(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		ch, ok := h.long[d]
		if ok {
			delete(h.long, d)
			ch <- time.Time{}
		}
		return ok
	})
}

func (h *harness) waitState(t *testing.T, want State) Status {
	t.Helper()
	return h.waitStatus(t, func(st Status) bool { return st.State == want })
}

// waitStatus waits for a status, never for the interface: the status is published after the
// interface is configured. It also polls the status, because Updates drops frames while its buffer
// is full: retries that never wait can fill it and drop the frame the test waits for.
func (h *harness) waitStatus(t *testing.T, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.After(5 * time.Second)
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case st, open := <-h.sup.Updates():
			if !open {
				t.Fatal("updates closed before the status")
			}
			if ok(st) {
				return st
			}
		case <-poll.C:
			if st := h.sup.current(); ok(st) {
				return st
			}
		case <-deadline:
			t.Fatalf("status never came; last %+v", h.sup.current())
		}
	}
}

func TestConnectsRenewsOnRoomChangeAndClosesOnStop(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)

	st := h.waitState(t, StateConnected)
	if len(st.Addresses) != 1 || st.Addresses[0].String() != "10.20.7.1/24" {
		t.Fatalf("addresses = %v", st.Addresses)
	}
	iface := <-h.ifaces
	waitFor(t, func() bool {
		iface.mu.Lock()
		defer iface.mu.Unlock()
		return len(iface.dir.Rooms) > 0
	})
	iface.mu.Lock()
	first, dir := iface.configs[0], iface.dir
	iface.mu.Unlock()
	// The room this device has no address in is left out.
	if len(dir.Rooms) != 1 || dir.Rooms[0].Self.String() != "10.20.7.1" || len(dir.Rooms[0].Members) != 2 {
		t.Fatalf("directory = %+v", dir)
	}
	if len(first.Peers) != 1 || first.Peers[0].PublicKey != serverKey || first.Peers[0].AllowedIPs[0].String() != "10.20.7.0/24" {
		t.Fatalf("relay = %+v", first.Peers)
	}

	api.mu.Lock()
	api.networks = apiclient.Networks{Addresses: []string{"10.20.7.1/32", "10.20.9.4/32"}, Routes: []string{"10.20.7.0/24", "10.20.9.0/24"}}
	api.mu.Unlock()
	api.events <- event{name: apiclient.EventRooms, data: "{}"}
	<-api.renewSeen
	h.waitStatus(t, func(st Status) bool { return len(st.Addresses) == 2 })

	h.cancel()
	if err := <-h.done; err != nil {
		t.Fatalf("Run = %v", err)
	}
	if !iface.closed || len(api.closed) != 1 {
		t.Fatalf("iface closed %v, connections closed %v", iface.closed, api.closed)
	}
}

func TestGoneConnectionReconnects(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)

	api.mu.Lock()
	api.renewErr = &apiclient.Error{Status: http.StatusGone}
	api.mu.Unlock()
	h.sup.Refresh()
	h.waitState(t, StateRetrying)

	api.mu.Lock()
	api.renewErr = nil
	api.mu.Unlock()
	h.elapse(t, takenOverWait)
	waitFor(t, func() bool { return api.connections() == 2 })
}

func TestRejectedSessionStops(t *testing.T) {
	api := newFakeAPI()
	api.connErr = &apiclient.Error{Status: http.StatusUnauthorized}
	h := start(t, api)
	if err := <-h.done; !errors.Is(err, ErrSignedOut) {
		t.Fatalf("Run = %v, want ErrSignedOut", err)
	}
	if st := h.sup.current(); st.State != StateSignedOut {
		t.Fatalf("state = %d", st.State)
	}
}

func TestASuspendedAccountStopsWithTheServersReason(t *testing.T) {
	api := newFakeAPI()
	api.connErr = &apiclient.Error{Status: http.StatusUnauthorized, Message: "esta conta está suspensa"}
	h := start(t, api)
	if err := <-h.done; !errors.Is(err, ErrSignedOut) || err.Error() != "esta conta está suspensa" {
		t.Fatalf("Run = %v, want ErrSignedOut saying the account is suspended", err)
	}
}

func TestRoomsOffOnTheServerStops(t *testing.T) {
	api := newFakeAPI()
	api.connErr = &apiclient.Error{Status: http.StatusNotFound, Message: "salas não estão habilitadas neste servidor"}
	h := start(t, api)
	if err := <-h.done; !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Run = %v, want ErrUnavailable", err)
	}
	if st := h.sup.current(); st.State != StateUnavailable {
		t.Fatalf("state = %d, want StateUnavailable", st.State)
	}
	if api.connects != 1 {
		t.Errorf("connects = %d, want 1: rooms off isn't retried", api.connects)
	}
}

// waitState falls back to Status, so this is the test that proves the frames reach Updates.
func TestUpdatesCarriesTheConnection(t *testing.T) {
	h := start(t, newFakeAPI())
	deadline := time.After(5 * time.Second)
	for {
		select {
		case st := <-h.sup.Updates():
			if st.State == StateConnected {
				return
			}
		case <-deadline:
			t.Fatal("no Connected frame on Updates")
		}
	}
}

func TestFailedConnectRetries(t *testing.T) {
	api := newFakeAPI()
	api.connErr = errors.New("sem rede")
	h := start(t, api)
	st := h.waitState(t, StateRetrying)
	if st.LastError == nil {
		t.Fatal("retrying without an error")
	}
	api.mu.Lock()
	api.connErr = nil
	api.mu.Unlock()
	h.waitState(t, StateConnected)
}

const biaKey = "b2Xc7Yd9Zf1Ag3Bh5Cj7Dk9El1Fm3Gn5Ho7Ip9Jq1K="

func TestHandshakeMakesAMemberDirect(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces
	api.mu.Lock()
	lan := api.lan
	api.mu.Unlock()
	if len(lan) != 1 || lan[0] != "192.168.0.10:41000" {
		t.Fatalf("LAN endpoints sent = %v", lan)
	}

	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { return len(iface.last().Peers) == 2 })
	direct := iface.last().Peers[1]
	if direct.PublicKey != biaKey || direct.Endpoint != "198.51.100.7:40000" || direct.Direct {
		t.Fatalf("direct peer before a handshake = %+v", direct)
	}

	iface.mu.Lock()
	iface.handshakes = map[string]rooms.Handshake{biaKey: {At: time.Now()}}
	iface.mu.Unlock()
	h.tick(2)
	waitFor(t, func() bool { return iface.last().Peers[1].Direct })
	if got := iface.last().Peers[1].Members; len(got) != 1 || got[0].String() != "10.20.7.3" {
		t.Fatalf("direct for %s", got)
	}
	if iface.probes[0].To.String() != "10.20.7.3" || iface.probedFrom[0].String() != "10.20.7.1" {
		t.Errorf("probed %s from %s", iface.probes[0].To, iface.probedFrom[0])
	}
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })

	h.sup.Refresh()
	if req := <-api.renewSeen; len(req.Direct) != 1 || req.Direct[0] != biaKey {
		t.Fatalf("renewal reported direct %v", req.Direct)
	}
}

func TestTheStatusSaysHowEachMemberIsReached(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[
		{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000","lan_endpoints":["192.168.0.11:40000"]},
		{"account_id":"caio","pubkey":"` + pairKey + `","addresses":["10.20.7.4"]}]}`}
	is := func(want rooms.PathKind) {
		t.Helper()
		h.waitStatus(t, func(st Status) bool { return st.Paths["bia"] == want && st.Paths["caio"] == "" })
	}
	answers := func(at time.Time, endpoint string) {
		iface.mu.Lock()
		iface.handshakes = map[string]rooms.Handshake{biaKey: {At: at, Endpoint: endpoint}}
		iface.mu.Unlock()
		h.tick(2)
	}
	is(rooms.PathTrying)
	answers(time.Now(), "192.168.0.11:40000")
	is(rooms.PathLAN)
	answers(time.Now(), "198.51.100.7:40000")
	is(rooms.PathInternet)
	sleep := func(d time.Duration) {
		h.mu.Lock()
		h.asleep += d
		h.mu.Unlock()
	}
	iface.mu.Lock()
	iface.mute = true
	iface.mu.Unlock()
	sleep(time.Minute)
	answers(time.Now().Add(-time.Hour), "198.51.100.7:40000")
	is(rooms.PathTrying)
	sleep(time.Minute)
	h.tick(1)
	is(rooms.PathServer)

	iface.Close()
	close(iface.down)
	h.waitStatus(t, func(st Status) bool { return st.Paths == nil })
}

// A member whose answers stop goes to the relay, and the server hears of it, though WireGuard's
// handshake is still fresh.
func TestAMemberThatStopsAnsweringGoesToTheRelay(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })

	pass := func(d time.Duration) {
		for range d / pathEvery {
			h.mu.Lock()
			h.asleep += pathEvery
			h.mu.Unlock()
			h.tick(1)
		}
	}
	iface.mu.Lock()
	iface.mute = true
	iface.mu.Unlock()
	pass(8 * time.Second)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"] == rooms.PathTrying })
	if p, _ := peerOf(iface.last(), biaKey); p.Direct {
		t.Error("the interface still sends directly")
	}
	h.sup.Refresh()
	if req := <-api.renewSeen; len(req.Direct) != 0 {
		t.Errorf("the server hears %v is direct", req.Direct)
	}

	iface.mu.Lock()
	iface.mute = false
	iface.mu.Unlock()
	pass(10 * time.Second)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })
}

// The server tells of a mate in the room just joined before the renewal brings our address there.
func TestAMateInARoomNotYetOursIsNotAskedFromNowhere(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.5.9","fd00::1","10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })
	iface.mu.Lock()
	defer iface.mu.Unlock()
	for i, from := range iface.probedFrom {
		if from.String() != "10.20.7.1" || iface.probes[i].To.String() != "10.20.7.3" {
			t.Errorf("asked %s from %s", iface.probes[i].To, from)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

const pairKey = "c3Yd8Ze0Ag2Bh4Ci6Dj8Ek0Fl2Gm4Hn6Io8Jp0Kq2L="

func pairFor(key string) Pair {
	return Pair{
		ID: "t1", PublicKey: key, Endpoints: []string{"192.168.0.20:51900", "198.51.100.9:40000"},
		Address: netip.MustParseAddr("10.20.0.2"), PeerAddress: netip.MustParseAddr("10.20.0.3"),
	}
}

func peerOf(c rooms.Config, key string) (rooms.Peer, bool) {
	for _, p := range c.Peers {
		if p.PublicKey == key {
			return p, true
		}
	}
	return rooms.Peer{}, false
}

func TestPairIsReachedOnlyDirectlyAndNeverThroughTheRelay(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces

	h.sup.SetPair(pairFor(pairKey))
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), pairKey); return ok })
	cfg := iface.last()
	pair, _ := peerOf(cfg, pairKey)
	if pair.Endpoint != "192.168.0.20:51900" || pair.Direct {
		t.Errorf("pair peer before a handshake = %+v, want its first candidate and no addresses", pair)
	}
	if !slices.Contains(cfg.Addresses, netip.MustParsePrefix("10.20.0.2/32")) {
		t.Errorf("addresses = %v, want the pair address", cfg.Addresses)
	}
	relay, _ := peerOf(cfg, serverKey)
	for _, ip := range relay.AllowedIPs {
		if ip.Overlaps(netip.MustParsePrefix("10.20.0.0/24")) {
			t.Errorf("the relay carries %s", ip)
		}
	}
	if st := h.sup.current(); len(st.Addresses) != 1 || len(st.DirectPairs) != 0 {
		t.Errorf("status = %+v, want the room address alone and no direct pair", st)
	}

	iface.mu.Lock()
	iface.handshakes = map[string]rooms.Handshake{pairKey: {At: time.Now()}}
	iface.mu.Unlock()
	h.tick(2)
	waitFor(t, func() bool { p, _ := peerOf(iface.last(), pairKey); return p.Direct })
	if p, _ := peerOf(iface.last(), pairKey); p.Members[0] != netip.MustParseAddr("10.20.0.3") {
		t.Errorf("direct pair peer = %+v", p)
	}
	h.waitStatus(t, func(st Status) bool { return slices.Equal(st.DirectPairs, []string{"t1"}) })

	h.sup.RemovePair("t1")
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), pairKey); return !ok })
	if slices.Contains(iface.last().Addresses, netip.MustParsePrefix("10.20.0.2/32")) {
		t.Error("the pair address outlived the pair")
	}
	h.waitStatus(t, func(st Status) bool { return len(st.DirectPairs) == 0 })
}

func TestPairWithARoomMatesKeySharesItsPeer(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	iface := <-h.ifaces
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })

	h.sup.SetPair(pairFor(biaKey))
	iface.mu.Lock()
	iface.handshakes = map[string]rooms.Handshake{biaKey: {At: time.Now()}}
	iface.mu.Unlock()
	h.tick(2)
	want := []netip.Addr{netip.MustParseAddr("10.20.7.3"), netip.MustParseAddr("10.20.0.3")}
	waitFor(t, func() bool {
		p, _ := peerOf(iface.last(), biaKey)
		return p.Direct && len(p.Members) == 2 && slices.Contains(p.Members, want[0]) && slices.Contains(p.Members, want[1])
	})
	peers := 0
	for _, p := range iface.last().Peers {
		if p.PublicKey == biaKey {
			peers++
		}
	}
	if peers != 1 {
		t.Errorf("%d peers for one key", peers)
	}
	h.waitStatus(t, func(st Status) bool {
		return slices.Equal(st.DirectPairs, []string{"t1"}) && st.Paths["bia"].Direct()
	})

	h.sup.RemovePair("t1")
	waitFor(t, func() bool {
		p, _ := peerOf(iface.last(), biaKey)
		return slices.Equal(p.Members, want[:1])
	})
}

func TestPairsOutliveAReconnection(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)
	<-h.ifaces
	h.sup.SetPair(pairFor(pairKey))
	api.mu.Lock()
	api.renewErr = &apiclient.Error{Status: http.StatusGone}
	api.mu.Unlock()
	h.sup.Refresh()
	h.waitState(t, StateRetrying)
	api.mu.Lock()
	api.renewErr = nil
	api.mu.Unlock()
	h.elapse(t, takenOverWait)
	iface := <-h.ifaces
	waitFor(t, func() bool {
		iface.mu.Lock()
		applied := len(iface.configs) > 0
		iface.mu.Unlock()
		if !applied {
			return false
		}
		_, ok := peerOf(iface.last(), pairKey)
		return ok
	})
}

func TestPairsThatCouldStealAnAddressAreRefused(t *testing.T) {
	h := start(t, newFakeAPI())
	ok := pairFor(pairKey)
	if !h.sup.SetPair(ok) {
		t.Fatal("a valid pair was refused")
	}
	for name, p := range map[string]Pair{
		"a room address as the peer's":  func() Pair { p := ok; p.ID, p.PeerAddress = "t2", netip.MustParseAddr("10.20.7.3"); return p }(),
		"a room address as one's own":   func() Pair { p := ok; p.ID, p.Address = "t2", netip.MustParseAddr("10.20.7.1"); return p }(),
		"another pair's peer address":   func() Pair { p := ok; p.ID, p.Address = "t2", netip.MustParseAddr("10.20.0.9"); return p }(),
		"the same address on both ends": func() Pair { p := ok; p.ID, p.PeerAddress = "t2", p.Address; return p }(),
	} {
		if h.sup.SetPair(p) {
			t.Errorf("a pair with %s was accepted", name)
		}
	}
}
