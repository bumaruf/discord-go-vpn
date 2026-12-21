package rooms_test

import (
	"context"
	"encoding/json"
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
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "joined x again after being kicked", key, "10.20.1.2/32", "10.20.3.1/32")
}

type heldNotifier struct{}

func (heldNotifier) MembershipChanged(string) {}

func TestRenewSwitchesOffARoomTheRefreshHasNotSeen(t *testing.T) {
	ctx := context.Background()
	f := newFixtureWith(t, heldNotifier{})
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
