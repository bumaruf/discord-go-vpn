package rooms_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms/roomstest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

var (
	otavio = rooms.Account{ID: "a1", Nickname: "otavio"}
	lucas  = rooms.Account{ID: "a2", Nickname: "lucas"}
	bia    = rooms.Account{ID: "a3", Nickname: "bia"}
)

type fixture struct {
	svc   *rooms.Service
	conns *rooms.Connections
	wg    *wireguardtest.Fake
	now   time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureWith(t, func(c *rooms.Connections) rooms.Notifier { return syncNotifier{c} })
}

func newFixtureWith(t *testing.T, notifier func(*rooms.Connections) rooms.Notifier) *fixture {
	t.Helper()
	f := &fixture{wg: wireguardtest.NewFake(), now: time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return f.now }
	f.conns = rooms.NewConnections(f.wg, clock)
	f.svc = rooms.New(rooms.Options{Store: roomstest.New(), Notifier: notifier(f.conns), Now: clock, Random: rand.Reader})
	f.conns.SetSource(f.svc)
	return f
}

// syncNotifier refreshes in the test's goroutine, so the assertions don't race the refresh.
type syncNotifier struct{ c *rooms.Connections }

func (n syncNotifier) Joined(accountID, _ string) { n.c.Refresh(accountID) }
func (n syncNotifier) Left(accountID, _ string)   { n.c.Refresh(accountID) }

func TestCreateAndJoin(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	room, err := f.svc.Create(ctx, otavio, "  Sexta do Valheim ", 5)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if room.Name != "Sexta do Valheim" || room.Index != 1 || room.Subnet().String() != "10.20.1.0/24" || len(room.Code) != 6 {
		t.Errorf("room = %+v", room.Room)
	}
	if room.Members[0].Host != 1 || room.OwnerID != otavio.ID {
		t.Errorf("owner membership = %+v", room.Members)
	}

	joined, err := f.svc.Join(ctx, lucas, rooms.FormatCode(room.Code))
	if err != nil {
		t.Fatalf("Join: %v", err)
	}
	if len(joined.Members) != 2 || joined.Members[1].Host != 2 {
		t.Errorf("members after join = %+v", joined.Members)
	}
	again, err := f.svc.Join(ctx, lucas, room.Code)
	if err != nil || len(again.Members) != 2 {
		t.Errorf("joining twice = %+v, %v", again.Members, err)
	}

	second, err := f.svc.Create(ctx, lucas, "Mine", 0)
	if err != nil || second.Index != 2 || second.MaxMembers != rooms.DefaultMaxMembers {
		t.Errorf("second room = %+v, %v", second.Room, err)
	}

	preview, err := f.svc.Preview(ctx, "  "+room.Code[:3]+"-"+room.Code[3:]+" ")
	if err != nil || preview.OwnerNickname != "otavio" || preview.MemberCount != 2 {
		t.Errorf("Preview = %+v, %v", preview, err)
	}
}

func TestRoomLimitsAndPermissions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	room, err := f.svc.Create(ctx, otavio, "Dupla", 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, room.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, bia, room.Code); !errors.Is(err, rooms.ErrFull) {
		t.Errorf("join a full room = %v, want ErrFull", err)
	}
	if err := f.svc.Kick(ctx, lucas.ID, room.ID, otavio.ID); !errors.Is(err, rooms.ErrNotOwner) {
		t.Errorf("kick by a member = %v, want ErrNotOwner", err)
	}
	if err := f.svc.Leave(ctx, otavio.ID, room.ID); !errors.Is(err, rooms.ErrOwnerCantLeave) {
		t.Errorf("owner leaving = %v, want ErrOwnerCantLeave", err)
	}
	if _, err := f.svc.Get(ctx, bia.ID, room.ID); !errors.Is(err, rooms.ErrNotFound) {
		t.Errorf("a stranger reading the room = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Update(ctx, otavio.ID, room.ID, "", 1); !errors.Is(err, rooms.ErrInvalidLimit) {
		t.Errorf("limit below the members = %v, want ErrInvalidLimit", err)
	}
	if _, err := f.svc.Create(ctx, otavio, "", 5); !errors.Is(err, rooms.ErrInvalidName) {
		t.Errorf("empty name = %v, want ErrInvalidName", err)
	}

	old := room.Code
	rotated, err := f.svc.RotateCode(ctx, otavio.ID, room.ID)
	if err != nil || rotated.Code == old {
		t.Fatalf("RotateCode = %+v, %v", rotated, err)
	}
	if _, err := f.svc.Preview(ctx, old); !errors.Is(err, rooms.ErrNotFound) {
		t.Errorf("the old code still works: %v", err)
	}

	if _, err := f.svc.Transfer(ctx, otavio.ID, room.ID, lucas.ID); err != nil {
		t.Fatalf("Transfer: %v", err)
	}
	if err := f.svc.Leave(ctx, otavio.ID, room.ID); err != nil {
		t.Errorf("former owner leaving = %v", err)
	}
	if err := f.svc.Delete(ctx, lucas.ID, room.ID); err != nil {
		t.Errorf("Delete: %v", err)
	}
	if list, _ := f.svc.List(ctx, lucas.ID); len(list) != 0 {
		t.Errorf("rooms after delete = %+v", list)
	}
}

func TestTooManyRooms(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	for range rooms.DefaultRoomsPerAccount {
		if _, err := f.svc.Create(ctx, otavio, "sala", 2); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Create(ctx, otavio, "sala", 2); !errors.Is(err, rooms.ErrTooManyRooms) {
		t.Errorf("Create past the limit = %v, want ErrTooManyRooms", err)
	}
}

func TestConnectionsFollowMemberships(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	room, _ := f.svc.Create(ctx, otavio, "Sexta", 5)

	conn, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, Label: "pc", PubKey: "key-otavio"})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if want := []netip.Prefix{netip.MustParsePrefix("10.20.1.1/32")}; !equal(f.allowed(t, "key-otavio"), want) || len(conn.Memberships) != 1 {
		t.Errorf("allowed = %v, want %v", f.allowed(t, "key-otavio"), want)
	}

	second, _ := f.svc.Create(ctx, lucas, "Mine", 5)
	if _, err := f.svc.Join(ctx, otavio, second.Code); err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.20.1.1/32"), netip.MustParsePrefix("10.20.2.2/32")}
	if got := f.allowed(t, "key-otavio"); !equal(got, want) {
		t.Errorf("allowed after joining = %v, want %v", got, want)
	}
	renewed, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: otavio.ID})
	if err != nil || len(renewed.Memberships) != 2 {
		t.Errorf("Renew = %+v, %v", renewed, err)
	}

	if err := f.svc.Delete(ctx, otavio.ID, room.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.allowed(t, "key-otavio"); !equal(got, want[1:]) {
		t.Errorf("allowed after deleting a room = %v, want %v", got, want[1:])
	}

	// A second device takes over the account's addresses.
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c2", AccountID: otavio.ID, Label: "notebook", PubKey: "key-notebook"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.wg.AllowedIPs("key-otavio"); ok {
		t.Error("the first device's peer is still on wg1")
	}
	if _, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: otavio.ID}); !errors.Is(err, rooms.ErrConnectionGone) {
		t.Errorf("renewing the replaced connection = %v, want ErrConnectionGone", err)
	}
	if _, err := f.conns.Renew(rooms.RenewRequest{ID: "c2", AccountID: lucas.ID}); !errors.Is(err, rooms.ErrConnectionGone) {
		t.Errorf("renewing another account's connection = %v, want ErrConnectionGone", err)
	}

	f.now = f.now.Add(rooms.ConnectionTTL)
	f.conns.ExpireStale()
	if _, ok := f.wg.AllowedIPs("key-notebook"); ok || len(f.conns.All()) != 0 {
		t.Error("an expired connection stayed")
	}
}

func TestConnectRefusesAnotherAccountsKey(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	room, _ := f.svc.Create(ctx, otavio, "Sexta", 5)
	if _, err := f.svc.Join(ctx, lucas, room.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio"}); err != nil {
		t.Fatal(err)
	}
	before, _ := f.wg.AllowedIPs("key-otavio")

	// Room-mates see each other's public keys, so one could ask for the other's.
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c2", AccountID: lucas.ID, PubKey: "key-otavio"}); !errors.Is(err, rooms.ErrKeyTaken) {
		t.Fatalf("Connect with a room-mate's key = %v, want ErrKeyTaken", err)
	}
	if got, _ := f.wg.AllowedIPs("key-otavio"); !equal(got, before) {
		t.Errorf("the owner's allowed IPs changed to %v, want %v", got, before)
	}
	if _, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: otavio.ID}); err != nil {
		t.Errorf("the owner's connection was dropped: %v", err)
	}
	if conn, ok := f.conns.Get(lucas.ID); ok {
		t.Errorf("the refused account got a connection: %+v", conn)
	}

	// The same account reconnecting with its own key is fine.
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c3", AccountID: otavio.ID, PubKey: "key-otavio"}); err != nil {
		t.Errorf("reconnecting with the account's own key = %v", err)
	}
}

func TestRestoreSkipsAKeyAnotherAccountHolds(t *testing.T) {
	f := newFixture(t)
	// A snapshot written before keys were checked can hold one key twice.
	saved := []rooms.Connection{
		{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio", ExpiresAt: f.now.Add(time.Minute)},
		{ID: "c2", AccountID: lucas.ID, PubKey: "key-otavio", ExpiresAt: f.now.Add(time.Minute)},
	}
	data, _ := json.Marshal(saved)
	path := filepath.Join(t.TempDir(), "rooms.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f.wg.Stats = map[string]wireguard.PeerStat{"key-otavio": {PubKey: "key-otavio"}}

	restarted := rooms.NewConnections(f.wg, func() time.Time { return f.now })
	if n, err := restarted.Restore(path); err != nil || n != 1 {
		t.Fatalf("Restore = %d, %v, want 1", n, err)
	}
	if _, ok := restarted.Get(otavio.ID); !ok {
		t.Error("the first holder of the key was not adopted")
	}
	if _, ok := restarted.Get(lucas.ID); ok {
		t.Error("a second account with the same key was adopted")
	}
}

func TestConnectionsSurviveRestart(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.Create(ctx, otavio, "Sexta", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, Label: "pc", PubKey: "key-otavio"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "rooms.json")
	if err := f.conns.Save(path); err != nil {
		t.Fatal(err)
	}

	f.wg.Stats = map[string]wireguard.PeerStat{"key-otavio": {PubKey: "key-otavio"}}
	restarted := rooms.NewConnections(f.wg, func() time.Time { return f.now })
	n, err := restarted.Restore(path)
	if err != nil || n != 1 {
		t.Fatalf("Restore = %d, %v", n, err)
	}
	if _, err := restarted.Renew(rooms.RenewRequest{ID: "c1", AccountID: otavio.ID}); err != nil {
		t.Errorf("Renew after restore: %v", err)
	}
	if n, _ := restarted.Restore(path); n != 0 {
		t.Error("the snapshot was read twice")
	}
}

func TestNormalizeCode(t *testing.T) {
	for raw, want := range map[string]string{"k7q-4mx": "K7Q4MX", " K7Q 4MX ": "K7Q4MX"} {
		if got := rooms.NormalizeCode(raw); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := rooms.FormatCode("K7Q4MX"); got != "K7Q-4MX" {
		t.Errorf("FormatCode = %q", got)
	}
}

func (f *fixture) allowed(t *testing.T, key string) []netip.Prefix {
	t.Helper()
	a, ok := f.wg.AllowedIPs(key)
	if !ok {
		t.Fatalf("no peer %s on wg1", key)
	}
	return a
}

func equal(a, b []netip.Prefix) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPeersAndEndpoints(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	broker := rooms.NewBroker()
	f.conns.SetBroker(broker)
	room, _ := f.svc.Create(ctx, otavio, "Sexta", 5)
	if _, err := f.svc.Join(ctx, lucas, room.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, bia, "Outra", 5); err != nil {
		t.Fatal(err)
	}
	sub, unsubscribe := broker.Subscribe(otavio.ID)
	defer unsubscribe()

	connect := func(a rooms.Account, p2p bool, lan ...string) {
		t.Helper()
		if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c-" + a.ID, AccountID: a.ID, PubKey: "key-" + a.Nickname, P2P: p2p, LANEndpoints: lan}); err != nil {
			t.Fatal(err)
		}
	}
	connect(otavio, true)
	sub.Take()
	connect(bia, true)
	if sig := sub.Take(); sig != 0 {
		t.Errorf("a stranger connecting signalled %v", sig)
	}
	connect(lucas, true, "192.168.0.10:51900", "8.8.8.8:51900", "10.20.1.2:51900", "nonsense", "192.168.0.10:51900")
	if sig := sub.Take(); sig&rooms.SignalPeers == 0 {
		t.Error("a room-mate connecting didn't signal peers")
	}

	peers, err := f.conns.Peers(ctx, otavio.ID)
	if err != nil || len(peers) != 1 {
		t.Fatalf("Peers = %+v, %v", peers, err)
	}
	if p := peers[0]; p.PubKey != "key-lucas" || p.Addresses[0].String() != "10.20.1.2" || len(p.LANEndpoints) != 1 || p.LANEndpoints[0] != "192.168.0.10:51900" {
		t.Errorf("peer = %+v", p)
	}

	f.wg.Stats = map[string]wireguard.PeerStat{"key-lucas": {Endpoint: "198.51.100.7:40000"}, "key-otavio": {Endpoint: "(none)"}}
	f.conns.UpdateEndpoints()
	if sub.Take()&rooms.SignalPeers == 0 {
		t.Error("a moved endpoint didn't signal peers")
	}
	if peers, _ := f.conns.Peers(ctx, otavio.ID); peers[0].Endpoint != "198.51.100.7:40000" {
		t.Errorf("endpoint = %q", peers[0].Endpoint)
	}

	connect(lucas, false)
	if peers, _ := f.conns.Peers(ctx, otavio.ID); peers[0].Endpoint != "" || peers[0].LANEndpoints != nil {
		t.Errorf("a peer without P2P showed its endpoints: %+v", peers[0])
	}

	renewed, err := f.conns.Renew(rooms.RenewRequest{ID: "c-" + otavio.ID, AccountID: otavio.ID, Direct: []string{"key-lucas", "key-bia", "key-lucas"}})
	if err != nil || len(renewed.Direct) != 1 || renewed.Direct[0] != "key-lucas" {
		t.Errorf("Direct = %v, %v", renewed.Direct, err)
	}
	if conns, direct := f.conns.Stats(); conns != 3 || direct != 1 {
		t.Errorf("Stats = %d, %d", conns, direct)
	}

	f.conns.Disconnect("c-"+lucas.ID, lucas.ID)
	if sub.Take()&rooms.SignalPeers == 0 {
		t.Error("a room-mate leaving didn't signal peers")
	}
	if peers, _ := f.conns.Peers(ctx, otavio.ID); len(peers) != 0 {
		t.Errorf("peers after disconnect = %+v", peers)
	}
}

func TestActivity(t *testing.T) {
	ctx := context.Background()
	store := roomstest.New()
	broker := rooms.NewBroker()
	now := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	svc := rooms.New(rooms.Options{Store: store, Broker: broker, Now: func() time.Time { now = now.Add(time.Second); return now }, Random: rand.Reader})

	room, _ := svc.Create(ctx, otavio, "Sexta", 5)
	sub, unsubscribe := broker.Subscribe(lucas.ID)
	defer unsubscribe()
	if _, err := svc.Join(ctx, lucas, room.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, otavio.ID, room.ID, "Sexta do Valheim", 6); err != nil {
		t.Fatal(err)
	}
	if sub.Take()&rooms.SignalRooms == 0 {
		t.Error("the member wasn't told the room changed")
	}
	if err := svc.Kick(ctx, otavio.ID, room.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	if sub.Take()&rooms.SignalRooms == 0 {
		t.Error("the kicked member wasn't told")
	}

	events, err := svc.Activity(ctx, otavio.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []rooms.EventKind
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	want := []rooms.EventKind{rooms.EventKicked, rooms.EventLimit, rooms.EventRenamed, rooms.EventJoined, rooms.EventCreated}
	if !slices.Equal(kinds, want) {
		t.Errorf("kinds = %v, want %v", kinds, want)
	}
	if e := events[0]; e.TargetNickname != "lucas" || e.ActorNickname != "otavio" || e.RoomName != "Sexta do Valheim" {
		t.Errorf("kick event = %+v", e)
	}
	if events[1].Detail != "6" || events[2].Detail != "Sexta do Valheim" {
		t.Errorf("details = %q, %q", events[1].Detail, events[2].Detail)
	}
	if events, _ := svc.Activity(ctx, lucas.ID, 10); len(events) != 0 {
		t.Errorf("a former member sees %d events", len(events))
	}
}

func TestBrokerMergesSignals(t *testing.T) {
	b := rooms.NewBroker()
	sub, unsubscribe := b.Subscribe("a")
	b.Notify(rooms.SignalRooms, "a", "b")
	b.Notify(rooms.SignalPeers, "a")
	<-sub.Ready
	if sig := sub.Take(); sig != rooms.SignalRooms|rooms.SignalPeers {
		t.Errorf("signals = %v", sig)
	}
	unsubscribe()
	if _, open := <-sub.Ready; open {
		t.Error("Ready stayed open after unsubscribing")
	}
	b.Close()
	late, _ := b.Subscribe("a")
	if _, open := <-late.Ready; open {
		t.Error("a subscription after Close is open")
	}
}

func TestForceDeleteOfAMissingRoomSaysSo(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.ForceDelete(context.Background(), "65f1a2b3c4d5e6f7a8b9c0d9"); !errors.Is(err, rooms.ErrNotFound) {
		t.Errorf("ForceDelete of a missing room = %v, want ErrNotFound", err)
	}
}
