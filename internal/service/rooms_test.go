//go:build linux && !android

package service

import (
	"context"
	"net/netip"
	"os/user"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

type roomsAPI struct {
	session  string
	connects atomic.Int32
	closed   atomic.Int32
	// told gets the selection of each request, when set.
	told chan []string
}

func (a *roomsAPI) tell(switchedOff []string) {
	if a.told != nil {
		a.told <- switchedOff
	}
}

func (a *roomsAPI) Connect(_ context.Context, req apiclient.ConnectRequest) (apiclient.Connection, error) {
	a.connects.Add(1)
	a.tell(req.SwitchedOff)
	return apiclient.Connection{
		ID:           "c1",
		Networks:     apiclient.Networks{Addresses: []string{"10.20.7.1/32"}, Routes: []string{"10.20.7.0/24"}},
		ServerPubKey: "bXlzZXJ2ZXJwdWJsaWNrZXl0aGF0aXMzMmJ5dGVzISE=",
		Endpoint:     "203.0.113.1:51822",
		TTLSeconds:   180,
	}, nil
}
func (a *roomsAPI) Renew(_ context.Context, req apiclient.RenewRequest) (apiclient.Renewal, error) {
	a.tell(req.SwitchedOff)
	return apiclient.Renewal{}, nil
}
func (a *roomsAPI) Rooms(context.Context) ([]apiclient.Room, error) { return nil, nil }
func (a *roomsAPI) CloseConnection(context.Context, string) error   { a.closed.Add(1); return nil }
func (a *roomsAPI) Events(ctx context.Context, _ func(string, []byte)) error {
	<-ctx.Done()
	return ctx.Err()
}

type roomsIface struct{ down chan struct{} }

func (i roomsIface) Apply(rooms.Config) error               { return nil }
func (i roomsIface) Closed() <-chan struct{}                { return i.down }
func (i roomsIface) Close()                                 {}
func (i roomsIface) Probe(netip.Addr, rooms.Probe)          {}
func (i roomsIface) Heard() map[netip.Addr]rooms.Heard      { return nil }
func (i roomsIface) Handshakes() map[string]rooms.Handshake { return nil }
func (i roomsIface) SetDirectory(rooms.Directory)           {}
func (i roomsIface) ListenPort() int                        { return 0 }

func nextRooms(t *testing.T, conn *control.Conn, want roomsupervisor.State) control.RoomsStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var ev control.Event
		if err := conn.Receive(&ev); err != nil {
			t.Fatalf("receive: %v", err)
		}
		if ev.Rooms != nil && ev.Rooms.State == want {
			return *ev.Rooms
		}
	}
	t.Fatalf("no rooms state %d", want)
	return control.RoomsStatus{}
}

func TestServiceHoldsTheRoomInterface(t *testing.T) {
	t.Setenv("SUDO_USER", "")
	t.Setenv("SUDO_UID", "")
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "control.sock")
	api := &roomsAPI{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _ = Run(ctx, Options{
			User: me.Username, Version: "v2.0.0", Socket: socket,
			RoomsAPI: func(_, session string) roomsupervisor.API {
				api.session = session
				return api
			},
			OpenRooms: func() (roomsupervisor.Interface, error) { return roomsIface{down: make(chan struct{})}, nil },
		})
	}()

	conn := dialWhenUp(t, socket)
	if err := conn.Send(control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{Server: "x", Session: "gvs_a", Label: "pc"}}); err != nil {
		t.Fatal(err)
	}
	st := nextRooms(t, conn, roomsupervisor.StateConnected)
	if len(st.Addresses) != 1 || st.Addresses[0] != "10.20.7.1/24" || api.session != "gvs_a" {
		t.Fatalf("status %+v, session %q", st, api.session)
	}
	_ = conn.Close()

	// The interface outlives the client, and a later one catches up.
	late := dialWhenUp(t, socket)
	nextRooms(t, late, roomsupervisor.StateConnected)
	if err := late.Send(control.Request{Op: control.OpRoomsDown}); err != nil {
		t.Fatal(err)
	}
	nextRooms(t, late, roomsupervisor.StateStopped)
	if api.closed.Load() != 1 {
		t.Fatalf("connection closed %d times, want 1", api.closed.Load())
	}
}

func TestServiceTurnsRoomsOffWithoutTakingTheInterfaceDown(t *testing.T) {
	t.Setenv("SUDO_USER", "")
	t.Setenv("SUDO_UID", "")
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "control.sock")
	api := &roomsAPI{told: make(chan []string, 16)}
	var opened atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _ = Run(ctx, Options{
			User: me.Username, Version: "v2.0.0", Socket: socket,
			RoomsAPI: func(string, string) roomsupervisor.API { return api },
			OpenRooms: func() (roomsupervisor.Interface, error) {
				opened.Add(1)
				return roomsIface{down: make(chan struct{})}, nil
			},
		})
	}()
	conn := dialWhenUp(t, socket)
	send := func(req control.Request) {
		t.Helper()
		if err := conn.Send(req); err != nil {
			t.Fatal(err)
		}
	}
	session := &control.AccountSession{Server: "x", Session: "gvs_a", Label: "pc"}

	// With no rooms up there is nothing to select for.
	send(control.Request{Op: control.OpRoomsSelect, SwitchedOff: []string{"other"}})
	send(control.Request{Op: control.OpRoomsUp, Rooms: session, SwitchedOff: []string{"x"}})
	if got := <-api.told; !slices.Equal(got, []string{"x"}) {
		t.Fatalf("connected with %v off", got)
	}
	if st := nextRooms(t, conn, roomsupervisor.StateConnected); !slices.Equal(st.SwitchedOff, []string{"x"}) {
		t.Fatalf("status = %+v", st)
	}
	for _, off := range [][]string{{"x", "y"}, {}} {
		send(control.Request{Op: control.OpRoomsSelect, SwitchedOff: off})
		if got := <-api.told; got == nil || !slices.Equal(got, off) {
			t.Fatalf("renewed with %#v off, want %v", got, off)
		}
		for !slices.Equal(nextRooms(t, conn, roomsupervisor.StateConnected).SwitchedOff, off) {
			continue
		}
	}
	if opened.Load() != 1 || api.connects.Load() != 1 {
		t.Errorf("%d interfaces and %d connections, want one of each", opened.Load(), api.connects.Load())
	}

	// A window from before the switches sends no selection: every room on.
	send(control.Request{Op: control.OpRoomsUp, Rooms: session})
	if got := <-api.told; len(got) != 0 {
		t.Errorf("connected with %v off", got)
	}
}

// recordingIface keeps what the supervisor applied.
type recordingIface struct {
	roomsIface
	mu      sync.Mutex
	configs []rooms.Config
}

func (i *recordingIface) Apply(c rooms.Config) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.configs = append(i.configs, c)
	return nil
}

func (i *recordingIface) hasPeer(key string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.configs) == 0 {
		return false
	}
	for _, p := range i.configs[len(i.configs)-1].Peers {
		if p.PublicKey == key {
			return true
		}
	}
	return false
}

func TestPairsLastWhileTheClientThatSetThemStaysConnected(t *testing.T) {
	t.Setenv("SUDO_USER", "")
	t.Setenv("SUDO_UID", "")
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "control.sock")
	iface := &recordingIface{roomsIface: roomsIface{down: make(chan struct{})}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_, _ = Run(ctx, Options{
			User: me.Username, Version: "v2.0.0", Socket: socket,
			RoomsAPI:  func(string, string) roomsupervisor.API { return &roomsAPI{} },
			OpenRooms: func() (roomsupervisor.Interface, error) { return iface, nil },
		})
	}()
	conn := dialWhenUp(t, socket)
	if err := conn.Send(control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{Server: "x", Session: "gvs_a", Label: "pc"}}); err != nil {
		t.Fatal(err)
	}
	nextRooms(t, conn, roomsupervisor.StateConnected)

	const key = "c3Yd8Ze0Ag2Bh4Ci6Dj8Ek0Fl2Gm4Hn6Io8Jp0Kq2L="
	const other = "b2Xc7Yd9Zf1Ag3Bh5Cj7Dk9El1Fm3Gn5Ho7Ip9Jq1K="
	pair := func(id, key, peer string) *roomsupervisor.Pair {
		return &roomsupervisor.Pair{
			ID: id, PublicKey: key, Endpoints: []string{"198.51.100.9:40000"},
			Address: netip.MustParseAddr(peer).Next(), PeerAddress: netip.MustParseAddr(peer),
		}
	}
	sender := dialWhenUp(t, socket)
	// A pair pointing at a room address would take a room-mate's traffic away from the relay.
	if err := sender.Send(control.Request{Op: control.OpPairSet, Pair: pair("t0", other, "10.20.7.3")}); err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(control.Request{Op: control.OpPairSet, Pair: pair("t1", key, "10.20.0.3")}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return iface.hasPeer(key) })
	if iface.hasPeer(other) {
		t.Error("a pair outside the pair range was applied")
	}

	// Another client can't take the pair away.
	if err := conn.Send(control.Request{Op: control.OpPairRemove, PairID: "t1"}); err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(control.Request{Op: control.OpPairSet, Pair: pair("t2", other, "10.20.0.13")}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return iface.hasPeer(other) })
	if !iface.hasPeer(key) {
		t.Error("another client removed the pair")
	}

	if err := sender.Send(control.Request{Op: control.OpPairRemove, PairID: "t2"}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return !iface.hasPeer(other) })

	_ = sender.Close()
	waitUntil(t, func() bool { return !iface.hasPeer(key) })
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
