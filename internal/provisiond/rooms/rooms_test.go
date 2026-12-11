package rooms_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/netip"
	"path/filepath"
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
	f := &fixture{wg: wireguardtest.NewFake(), now: time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return f.now }
	f.conns = rooms.NewConnections(f.wg, clock)
	f.svc = rooms.New(rooms.Options{Store: roomstest.New(), Notifier: syncNotifier{f.conns}, Now: clock, Random: rand.Reader})
	f.conns.SetSource(f.svc)
	return f
}

// syncNotifier refreshes in the test's goroutine, so the assertions don't race the refresh.
type syncNotifier struct{ c *rooms.Connections }

func (n syncNotifier) MembershipChanged(accountID string) { n.c.Refresh(accountID) }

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

	conn, err := f.conns.Connect(ctx, "c1", otavio.ID, "pc", "key-otavio")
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
	renewed, err := f.conns.Renew("c1", otavio.ID)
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
	if _, err := f.conns.Connect(ctx, "c2", otavio.ID, "notebook", "key-notebook"); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.wg.AllowedIPs("key-otavio"); ok {
		t.Error("the first device's peer is still on wg1")
	}
	if _, err := f.conns.Renew("c1", otavio.ID); !errors.Is(err, rooms.ErrConnectionGone) {
		t.Errorf("renewing the replaced connection = %v, want ErrConnectionGone", err)
	}
	if _, err := f.conns.Renew("c2", lucas.ID); !errors.Is(err, rooms.ErrConnectionGone) {
		t.Errorf("renewing another account's connection = %v, want ErrConnectionGone", err)
	}

	f.now = f.now.Add(rooms.ConnectionTTL)
	f.conns.ExpireStale()
	if _, ok := f.wg.AllowedIPs("key-notebook"); ok || len(f.conns.All()) != 0 {
		t.Error("an expired connection stayed")
	}
}

func TestConnectionsSurviveRestart(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.svc.Create(ctx, otavio, "Sexta", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, "c1", otavio.ID, "pc", "key-otavio"); err != nil {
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
	if _, err := restarted.Renew("c1", otavio.ID); err != nil {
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
