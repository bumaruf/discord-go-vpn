package rooms_test

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms/roomstest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

// flakySource answers Addresses with err while it is set, and holds an answer it already read
// while hold is set.
type flakySource struct {
	rooms.AddressSource
	mu   sync.Mutex
	err  error
	hold func()
}

func (s *flakySource) set(err error, hold func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err, s.hold = err, hold
}

func (s *flakySource) Addresses(ctx context.Context, accountID string) ([]rooms.Membership, error) {
	s.mu.Lock()
	err, hold := s.err, s.hold
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out, err := s.AddressSource.Addresses(ctx, accountID)
	if hold != nil {
		hold()
	}
	return out, err
}

// setupNotifier refreshes in the test's goroutine until ready, so no refresh from the setup is
// still running when the test starts.
type setupNotifier struct {
	*rooms.Connections
	ready bool
}

func (n *setupNotifier) Joined(accountID, roomID string) {
	if !n.ready {
		n.Refresh(accountID)
		return
	}
	n.Connections.Joined(accountID, roomID)
}

// connectedMember is lucas connected to otavio's room, with the real notifier from then on.
func connectedMember(t *testing.T) (*fixture, *flakySource, rooms.RoomWithMembers) {
	t.Helper()
	ctx := context.Background()
	var notifier *setupNotifier
	f := newFixtureWith(t, func(c *rooms.Connections) rooms.Notifier {
		notifier = &setupNotifier{Connections: c}
		return notifier
	})
	source := &flakySource{AddressSource: f.svc}
	f.conns.SetSource(source)
	x, err := f.svc.Create(ctx, otavio, "X", 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c1", AccountID: lucas.ID, PubKey: "key-lucas"}); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "before the kick", "key-lucas", "10.20.1.2/32")
	notifier.ready = true
	return f, source, x
}

func TestKickClosesTheRoomWithTheDatabaseFailing(t *testing.T) {
	ctx := context.Background()
	f, source, x := connectedMember(t)
	source.set(errors.New("database down"), nil)
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	f.assertAllowed(t, "right after the kick", "key-lucas")
	if renewed, err := f.conns.Renew(rooms.RenewRequest{ID: "c1", AccountID: lucas.ID}); err != nil || len(renewed.Memberships) != 0 {
		t.Errorf("Renew after the kick = %+v, %v; want no rooms", renewed.Memberships, err)
	}
}

func TestAKickedMemberCannotComeBackWithTheCodeTheyKnow(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, bia.ID); !errors.Is(err, rooms.ErrNotMember) {
		t.Errorf("kicking a stranger = %v, want ErrNotMember", err)
	}
	if got, _ := f.svc.Get(ctx, otavio.ID, x.ID); got.Code != x.Code {
		t.Error("kicking nobody changed the code")
	}
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, x.Code); !errors.Is(err, rooms.ErrNotFound) {
		t.Errorf("joining again with the old code = %v, want ErrNotFound", err)
	}
}

func TestALateRefreshDoesNotUndoAKick(t *testing.T) {
	ctx := context.Background()
	f, source, x := connectedMember(t)
	read, release := make(chan struct{}), make(chan struct{})
	source.set(nil, func() { close(read); <-release })
	done := make(chan struct{})
	go func() { defer close(done); f.conns.Refresh(lucas.ID) }()
	<-read
	source.set(nil, nil)
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	f.assertAllowed(t, "after the late refresh", "key-lucas")
}

func TestAKickWhileConnectingIsNotLost(t *testing.T) {
	ctx := context.Background()
	f, source, x := connectedMember(t)
	source.set(nil, func() {
		source.set(nil, nil)
		if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
			t.Error(err)
		}
	})
	if _, err := f.conns.Connect(ctx, rooms.ConnectRequest{ID: "c2", AccountID: lucas.ID, PubKey: "key-lucas"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.allowed(t, "key-lucas")) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the kicked member kept the room's address")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestAFailedRefreshIsTriedAgain(t *testing.T) {
	ctx := context.Background()
	f, source, _ := connectedMember(t)
	y, _ := f.svc.Create(ctx, bia, "Y", 5)
	source.set(errors.New("database down"), nil)
	if _, err := f.svc.Join(ctx, lucas, y.Code); err != nil {
		t.Fatal(err)
	}
	f.conns.Refresh(lucas.ID)
	f.assertAllowed(t, "with the database down", "key-lucas", "10.20.1.2/32")
	source.set(nil, nil)
	f.conns.RetryRefreshes()
	f.assertAllowed(t, "after the retry", "key-lucas", "10.20.1.2/32", "10.20.2.2/32")
}

// A peer no connection holds (a crash before the save, or a failed removal) would keep its rooms
// for whoever has its key, through any kick or suspension.
func TestPeersNoConnectionHoldsLeaveWg1(t *testing.T) {
	f, _, _ := connectedMember(t)
	if err := f.wg.SetPeer("key-orphan", prefixes("10.20.1.9/32")); err != nil {
		t.Fatal(err)
	}
	f.wg.Stats = map[string]wireguard.PeerStat{"key-lucas": {PubKey: "key-lucas"}, "key-orphan": {PubKey: "key-orphan"}}

	f.conns.RemoveOrphans()
	if _, ok := f.wg.AllowedIPs("key-orphan"); !ok {
		t.Error("removed before its app had the time to connect again")
	}
	f.now = f.now.Add(rooms.ConnectionTTL)
	f.conns.RemoveOrphans()
	if _, ok := f.wg.AllowedIPs("key-orphan"); ok {
		t.Error("the peer of no connection stayed on wg1")
	}
	if _, ok := f.wg.AllowedIPs("key-lucas"); !ok {
		t.Error("a connected peer was removed")
	}
}

// The room may be in the memberships already when the join is told, read by a refresh in between.
func TestJoiningNeverClosesTheRoom(t *testing.T) {
	f, source, x := connectedMember(t)
	source.set(errors.New("database down"), nil)
	f.conns.Joined(lucas.ID, x.ID)
	f.assertAllowed(t, "after the join was told", "key-lucas", "10.20.1.2/32")
}

func TestAReconnectionThatFailsLeavesNoPeer(t *testing.T) {
	f, _, _ := connectedMember(t)
	f.wg.AddErr = errors.New("wg failed")
	if _, err := f.conns.Connect(context.Background(), rooms.ConnectRequest{ID: "c2", AccountID: lucas.ID, PubKey: "key-lucas"}); err == nil {
		t.Fatal("Connect worked with wg failing")
	}
	if _, ok := f.wg.AllowedIPs("key-lucas"); ok {
		t.Error("the peer of the dropped connection stayed on wg1")
	}
}

func TestARestartChecksTheSavedRooms(t *testing.T) {
	ctx := context.Background()
	f, _, x := connectedMember(t)
	path := filepath.Join(t.TempDir(), "rooms.json")
	if err := f.conns.Save(path); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Kick(ctx, otavio.ID, x.ID, lucas.ID); err != nil {
		t.Fatal(err)
	}
	f.wg.Stats = map[string]wireguard.PeerStat{"key-lucas": {PubKey: "key-lucas"}}
	restarted := rooms.NewConnections(f.wg, func() time.Time { return f.now })
	restarted.SetSource(f.svc)
	if n, err := restarted.Restore(path); err != nil || n != 1 {
		t.Fatalf("Restore = %d, %v, want 1", n, err)
	}
	restarted.RetryRefreshes()
	if conn, _ := restarted.Get(lucas.ID); len(conn.Memberships) != 0 {
		t.Errorf("rooms after the restart = %+v, want none", conn.Memberships)
	}
}

// slowStore widens the gap between reading and writing a room.
type slowStore struct{ *roomstest.Store }

func (s slowStore) FindRoom(ctx context.Context, id string) (*rooms.Room, error) {
	r, err := s.Store.FindRoom(ctx, id)
	time.Sleep(5 * time.Millisecond)
	return r, err
}

func (s slowStore) CountOwnedRooms(ctx context.Context, accountID string) (int, error) {
	n, err := s.Store.CountOwnedRooms(ctx, accountID)
	time.Sleep(5 * time.Millisecond)
	return n, err
}

func newSlowService() *rooms.Service {
	return rooms.New(rooms.Options{Store: slowStore{roomstest.New()}, Now: time.Now, Random: rand.Reader})
}

func TestChangesAtOnceKeepEachOther(t *testing.T) {
	ctx := context.Background()
	svc := newSlowService()
	x, err := svc.Create(ctx, otavio, "X", 5)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := svc.RotateCode(ctx, otavio.ID, x.ID); err != nil {
			t.Error(err)
		}
	})
	wg.Go(func() {
		if _, err := svc.Update(ctx, otavio.ID, x.ID, "Sexta", 0); err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	got, err := svc.Get(ctx, otavio.ID, x.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Code == x.Code || got.Name != "Sexta" {
		t.Errorf("name %q, code changed %v; want both changes kept", got.Name, got.Code != x.Code)
	}
}

// lateStore holds Members once, between a join finding the room and adding the member.
type lateStore struct {
	*roomstest.Store
	mu   sync.Mutex
	hold func()
}

func (s *lateStore) Members(ctx context.Context, roomIDs ...string) ([]rooms.Member, error) {
	s.mu.Lock()
	hold := s.hold
	s.hold = nil
	s.mu.Unlock()
	if hold != nil {
		hold()
	}
	return s.Store.Members(ctx, roomIDs...)
}

func TestAJoinUnderWayDoesNotOutliveAKick(t *testing.T) {
	ctx := context.Background()
	store := &lateStore{Store: roomstest.New()}
	svc := rooms.New(rooms.Options{Store: store, Now: time.Now, Random: rand.Reader})
	x, err := svc.Create(ctx, otavio, "X", 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	kicked := make(chan error, 1)
	store.hold = func() {
		go func() { kicked <- svc.Kick(ctx, otavio.ID, x.ID, lucas.ID) }()
		time.Sleep(50 * time.Millisecond)
	}
	_, _ = svc.Join(ctx, lucas, x.Code)
	if err := <-kicked; err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, otavio.ID, x.ID); len(got.Members) != 1 {
		t.Errorf("members after the kick = %+v, want only the owner", got.Members)
	}
}

func TestRoomLimitHoldsForCreationsAtOnce(t *testing.T) {
	ctx := context.Background()
	svc := newSlowService()
	var wg sync.WaitGroup
	for range 2 * rooms.DefaultRoomsPerAccount {
		wg.Go(func() { _, _ = svc.Create(ctx, otavio, "sala", 2) })
	}
	wg.Wait()
	list, err := svc.List(ctx, otavio.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != rooms.DefaultRoomsPerAccount {
		t.Errorf("%d rooms, want %d", len(list), rooms.DefaultRoomsPerAccount)
	}
}

func TestTransferRespectsTheNewOwnersLimit(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	x, _ := f.svc.Create(ctx, otavio, "X", 5)
	if _, err := f.svc.Join(ctx, lucas, x.Code); err != nil {
		t.Fatal(err)
	}
	for range rooms.DefaultRoomsPerAccount {
		if _, err := f.svc.Create(ctx, lucas, "sala", 2); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Transfer(ctx, otavio.ID, x.ID, lucas.ID); !errors.Is(err, rooms.ErrNewOwnerTooManyRooms) {
		t.Errorf("Transfer to a full account = %v, want ErrNewOwnerTooManyRooms", err)
	}
	got, err := f.svc.Get(ctx, otavio.ID, x.ID)
	if err != nil || got.OwnerID != otavio.ID || !slices.ContainsFunc(got.Members, func(m rooms.Member) bool { return m.AccountID == lucas.ID }) {
		t.Errorf("room after the refusal = %+v, %v", got, err)
	}
}
