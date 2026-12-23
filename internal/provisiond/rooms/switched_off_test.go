package rooms_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

func prefixes(addresses ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(addresses))
	for i, a := range addresses {
		out[i] = netip.MustParsePrefix(a)
	}
	return out
}

func (f *fixture) assertAllowed(t *testing.T, when, key string, want ...string) {
	t.Helper()
	if got := f.allowed(t, key); !equal(got, prefixes(want...)) {
		t.Errorf("%s: allowed = %v, want %v", when, got, want)
	}
}

func TestWg1AcceptsOnlyTheRoomsTurnedOn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	y, _ := f.svc.Create(ctx, otavio, "Y", 5)
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, y.Code); err != nil {
		t.Fatal(err)
	}
	const key = "key-lucas"
	renew := func(off []string) {
		t.Helper()
		if _, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: lucas.ID, SwitchedOff: off}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: lucas.ID, PubKey: key, SwitchedOff: []string{x.ID}}); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "connected with x off", key, "10.20.2.2/32")

	z, _ := f.svc.Create(ctx, lucas, "Z", 5)
	f.assertAllowed(t, "a new room starts on, and x stays off", key, "10.20.2.2/32", "10.20.3.1/32")
	if err := f.svc.Leave(ctx, lucas.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "left y, and x stays off", key, "10.20.3.1/32")

	renew([]string{x.ID, z.ID})
	f.assertAllowed(t, "everything off", key)
	renew([]string{})
	f.assertAllowed(t, "everything on", key, "10.20.1.2/32", "10.20.3.1/32")

	renew([]string{x.ID})
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	kicked, err := f.svc.Get(ctx, otavio.ID, x.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, kicked.Code); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "joined x again after being kicked", key, "10.20.1.2/32", "10.20.3.1/32")
}

type heldNotifier struct{}

func (heldNotifier) Joined(string, string) {}
func (heldNotifier) Left(string, string)   {}

func TestRenewSwitchesOffARoomTheRefreshHasNotSeen(t *testing.T) {
	ctx := context.Background()
	f := newFixtureWith(t, func(*rooms.Connections) rooms.Notifier { return heldNotifier{} })
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio"}); err != nil {
		t.Fatal(err)
	}
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	if _, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: otavio.ID, SwitchedOff: []string{x.ID}}); err != nil {
		t.Fatal(err)
	}
	f.conns.Refresh(otavio.ID)
	f.assertAllowed(t, "after the refresh", "key-otavio")
	if _, off := f.conns.Presence(otavio.ID, x.ID); !off {
		t.Error("the room turned off before the refresh came back on")
	}
}

func TestJoiningAgainStartsOnEvenWhenTheRefreshFails(t *testing.T) {
	ctx := context.Background()
	var notifier *setupNotifier
	f := newFixtureWith(t, func(c *rooms.Connections) rooms.Notifier {
		notifier = &setupNotifier{Connections: c}
		return notifier
	})
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: lucas.ID, PubKey: "key-lucas", SwitchedOff: []string{x.ID}}); err != nil {
		t.Fatal(err)
	}
	notifier.ready = true
	f.wg.AddErr = errors.New("wg failed")
	if err := f.svc.Leave(ctx, lucas.ID, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	if online, off := f.conns.Presence(lucas.ID, x.ID); !online || off {
		t.Errorf("after joining again: online %v, switched off %v; want the room on", online, off)
	}
}

func TestStatusSignalsWhenAConnectionEndsByItself(t *testing.T) {
	ctx := context.Background()
	for name, end := range map[string]func(f *fixture){
		"expired":   func(f *fixture) { f.now = f.now.Add(rooms.ConnectionTTL); f.conns.ExpireStale() },
		"suspended": func(f *fixture) { f.conns.DisconnectAccount(otavio.ID) },
		"replaced by one that failed": func(f *fixture) {
			f.wg.AddErr = errors.New("wg failed")
			if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c2", AccountID: otavio.ID, PubKey: "key-notebook"}); err == nil {
				t.Error("Connect worked with wg failing")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			broker := rooms.NewBroker()
			f.conns.SetBroker(broker)
			x, _ := f.svc.Create(ctx, otavio, "X", 5)
			if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
				t.Fatal(err)
			}
			if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio"}); err != nil {
				t.Fatal(err)
			}
			sub, unsubscribe := broker.Subscribe(lucas.ID)
			defer unsubscribe()
			end(f)
			if sub.Take()&rooms.SignalRooms == 0 {
				t.Error("the other member wasn't told")
			}
		})
	}
}

func TestRestartKeepsRoomsSwitchedOff(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	if _, err := f.svc.Create(ctx, otavio, "Y", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio", SwitchedOff: []string{x.ID}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "rooms.json")
	if err := f.conns.Save(path); err != nil {
		t.Fatal(err)
	}
	f.wg.Stats = map[string]wireguard.PeerStat{"key-otavio": {PubKey: "key-otavio"}}

	restart := func() *rooms.Connections {
		t.Helper()
		restarted := rooms.NewConnections(f.wg, func() time.Time { return f.now })
		restarted.SetSource(f.svc)
		if n, err := restarted.Restore(path); err != nil || n != 1 {
			t.Fatalf("Restore = %d, %v, want 1", n, err)
		}
		return restarted
	}
	restarted := restart()
	restarted.Refresh(otavio.ID)
	f.assertAllowed(t, "after the restart", "key-otavio", "10.20.2.1/32")

	old := map[string]any{
		"id": "c1", "account_id": otavio.ID, "pubkey": "key-otavio", "expires_at": f.now.Add(time.Minute),
		"memberships": []map[string]string{{"room_id": x.ID, "address": "10.20.1.1", "subnet": "10.20.1.0/24"}},
	}
	data, _ := json.Marshal([]any{old})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if online, off := restart().Presence(otavio.ID, x.ID); !online || off {
		t.Errorf("from a file without switched_off: online %v, switched off %v; want every room on", online, off)
	}
}

// A renewal asked for right after joining can be answered before the refresh, with the old addresses.
func TestTheRefreshTellsTheAccountItsRoomsChanged(t *testing.T) {
	ctx := context.Background()
	f := newFixtureWith(t, func(*rooms.Connections) rooms.Notifier { return heldNotifier{} })
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: otavio.ID, PubKey: "key-otavio"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, otavio, "X", 5); err != nil {
		t.Fatal(err)
	}
	broker := rooms.NewBroker()
	f.conns.SetBroker(broker)
	sub, unsubscribe := broker.Subscribe(otavio.ID)
	defer unsubscribe()
	f.conns.Refresh(otavio.ID)
	if sub.Take()&rooms.SignalRooms == 0 {
		t.Error("the account isn't told to renew for its new address")
	}
	f.conns.Refresh(otavio.ID)
	if sub.Take()&rooms.SignalRooms != 0 {
		t.Error("a refresh that changed nothing told the account to renew")
	}
}
