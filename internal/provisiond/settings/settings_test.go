package settings_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
)

type memory struct {
	saved *settings.Settings
	err   error
	reads int
}

func (m *memory) Settings(context.Context) (*settings.Settings, error) {
	m.reads++
	return m.saved, m.err
}

func (m *memory) SaveSettings(_ context.Context, s settings.Settings) error {
	m.saved = &s
	return nil
}

func TestCurrent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	store := &memory{}
	svc := settings.New(store, func() time.Time { return now })

	if got := svc.Current(ctx); got != settings.Defaults() {
		t.Errorf("nothing saved = %+v", got)
	}
	store.saved = &settings.Settings{RoomCreation: settings.RoomCreationAdmins, RoomsPerAccount: 3, DefaultMaxMembers: 4, AccountMaxLeases: 2}
	if svc.Current(ctx).RoomsPerAccount != 10 || store.reads != 1 {
		t.Error("read again inside the cache")
	}
	now = now.Add(time.Minute)
	if svc.Current(ctx).RoomsPerAccount != 3 {
		t.Error("the saved settings weren't read after the cache")
	}
	store.err = errors.New("down")
	now = now.Add(time.Minute)
	if svc.Current(ctx).RoomsPerAccount != 3 {
		t.Error("an outage dropped the last settings")
	}

	bad := settings.Defaults()
	bad.DefaultMaxMembers = 300
	if err := svc.Save(ctx, bad); !errors.Is(err, settings.ErrInvalid) {
		t.Errorf("Save(invalid) = %v", err)
	}
	good := settings.Defaults()
	good.AccountMaxLeases = 7
	if err := svc.Save(ctx, good); err != nil || svc.Current(ctx).AccountMaxLeases != 7 {
		t.Errorf("Save = %v, current %+v", err, svc.Current(ctx))
	}
}

func TestWithoutDatabase(t *testing.T) {
	svc := settings.New(nil, time.Now)
	if svc.Current(context.Background()) != settings.Defaults() {
		t.Error("no database should mean defaults")
	}
}

// slow blocks every read until released, like an Atlas that stopped answering.
type slow struct {
	saved   settings.Settings
	release chan struct{}
	first   chan struct{} // nil answers the first read at once
	stale   bool          // released reads answer saved instead of failing
	reads   atomic.Int32
}

func (s *slow) Settings(ctx context.Context) (*settings.Settings, error) {
	if s.reads.Add(1) == 1 {
		if s.first != nil {
			<-s.first
		}
		return &s.saved, nil
	}
	<-s.release
	if s.stale {
		return &s.saved, nil
	}
	return nil, errors.New("down")
}

func (s *slow) SaveSettings(context.Context, settings.Settings) error { return nil }

func TestASlowDatabaseHoldsOnlyOneCaller(t *testing.T) {
	var now atomic.Int64
	now.Store(time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC).UnixNano())
	store := &slow{saved: settings.Defaults(), release: make(chan struct{})}
	store.saved.RoomsPerAccount = 3
	svc := settings.New(store, func() time.Time { return time.Unix(0, now.Load()) })
	ctx := context.Background()
	svc.Current(ctx)

	now.Add(int64(time.Minute))
	go svc.Current(ctx) // stuck on the database
	for store.reads.Load() < 2 {
		time.Sleep(time.Millisecond)
	}

	done := make(chan settings.Settings)
	go func() { done <- svc.Current(ctx) }()
	select {
	case got := <-done:
		if got.RoomsPerAccount != 3 {
			t.Errorf("while the database is slow = %+v, want the last settings read", got)
		}
	case <-time.After(time.Second):
		t.Fatal("a second caller waited for the slow read")
	}
	if n := store.reads.Load(); n != 2 {
		t.Errorf("reads = %d, want 2: only one caller goes to the database", n)
	}
	close(store.release)
}

func TestTheFirstReadIsWaitedFor(t *testing.T) {
	store := &slow{saved: settings.Defaults(), release: make(chan struct{}), first: make(chan struct{})}
	store.saved.RoomCreation = settings.RoomCreationAdmins
	svc := settings.New(store, time.Now)
	go svc.Current(context.Background())
	for store.reads.Load() < 1 {
		time.Sleep(time.Millisecond)
	}

	done := make(chan settings.Settings)
	go func() { done <- svc.Current(context.Background()) }()
	select {
	case got := <-done:
		t.Fatalf("a second caller got %+v before the first read ended", got)
	case <-time.After(50 * time.Millisecond):
	}
	close(store.first)
	if got := <-done; got.RoomCreation != settings.RoomCreationAdmins {
		t.Errorf("after the first read = %+v, want the saved settings", got)
	}
	close(store.release)
}

func TestAFailedFirstReadIsRetried(t *testing.T) {
	store := &memory{err: errors.New("down")}
	svc := settings.New(store, time.Now)
	ctx := context.Background()
	if svc.Current(ctx) != settings.Defaults() {
		t.Error("with the database down from the start, want the defaults")
	}
	store.err = nil
	store.saved = &settings.Settings{RoomCreation: settings.RoomCreationAdmins, RoomsPerAccount: 3, DefaultMaxMembers: 4, AccountMaxLeases: 2}
	if svc.Current(ctx).RoomCreation != settings.RoomCreationAdmins {
		t.Error("the defaults stuck after a failed first read")
	}
}

func TestAClientHangingUpIsNotADatabaseFailure(t *testing.T) {
	store := &memory{saved: &settings.Settings{RoomCreation: settings.RoomCreationAdmins, RoomsPerAccount: 3, DefaultMaxMembers: 4, AccountMaxLeases: 2}}
	svc := settings.New(&ctxStore{store}, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if svc.Current(ctx).RoomCreation != settings.RoomCreationAdmins {
		t.Error("a cancelled request made the read fail")
	}
}

// ctxStore fails like the driver does on a cancelled context.
type ctxStore struct{ *memory }

func (c *ctxStore) Settings(ctx context.Context) (*settings.Settings, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.memory.Settings(ctx)
}

func TestASaveDuringAReadWins(t *testing.T) {
	var now atomic.Int64
	now.Store(time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC).UnixNano())
	store := &slow{saved: settings.Defaults(), release: make(chan struct{}), stale: true}
	svc := settings.New(store, func() time.Time { return time.Unix(0, now.Load()) })
	ctx := context.Background()
	svc.Current(ctx)

	now.Add(int64(time.Minute))
	read := make(chan struct{})
	go func() { svc.Current(ctx); close(read) }()
	for store.reads.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	next := settings.Defaults()
	next.AccountMaxLeases = 7
	if err := svc.Save(ctx, next); err != nil {
		t.Fatal(err)
	}
	close(store.release)
	<-read
	if got := svc.Current(ctx).AccountMaxLeases; got != 7 {
		t.Errorf("after a read that started before Save = %d, want the saved 7", got)
	}
}

func TestAFailedReadIsNotRetriedOnEveryCall(t *testing.T) {
	now := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	store := &memory{saved: &settings.Settings{RoomCreation: settings.RoomCreationAdmins, RoomsPerAccount: 3, DefaultMaxMembers: 4, AccountMaxLeases: 2}}
	svc := settings.New(store, func() time.Time { return now })
	svc.Current(context.Background())

	store.err = errors.New("down")
	now = now.Add(time.Minute)
	svc.Current(context.Background())
	if got := svc.Current(context.Background()); store.reads != 2 || got.RoomsPerAccount != 3 {
		t.Errorf("reads = %d, settings %+v after two calls with the database down; want 2 and the last ones", store.reads, got)
	}
	now = now.Add(time.Minute)
	svc.Current(context.Background())
	if store.reads != 3 {
		t.Errorf("reads = %d after the cache time, want 3", store.reads)
	}
}
