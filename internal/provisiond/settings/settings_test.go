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
	reads   atomic.Int32
}

func (s *slow) Settings(ctx context.Context) (*settings.Settings, error) {
	if s.reads.Add(1) == 1 {
		return &s.saved, nil
	}
	select {
	case <-s.release:
		return nil, errors.New("down")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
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
	store := &memory{saved: &settings.Settings{RoomCreation: settings.RoomCreationAdmins, RoomsPerAccount: 3, DefaultMaxMembers: 4, AccountMaxLeases: 2}}
	svc := settings.New(store, time.Now)
	if svc.Current(context.Background()).RoomCreation != settings.RoomCreationAdmins {
		t.Error("the first caller got the defaults instead of the saved settings")
	}
}

func TestAFailedReadIsNotRetriedOnEveryCall(t *testing.T) {
	now := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	store := &memory{err: errors.New("down")}
	svc := settings.New(store, func() time.Time { return now })
	svc.Current(context.Background())
	svc.Current(context.Background())
	if store.reads != 1 {
		t.Errorf("reads = %d after two calls with the database down, want 1", store.reads)
	}
	now = now.Add(time.Minute)
	svc.Current(context.Background())
	if store.reads != 2 {
		t.Errorf("reads = %d after the cache time, want 2", store.reads)
	}
}
