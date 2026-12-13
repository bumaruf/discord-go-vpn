package settings_test

import (
	"context"
	"errors"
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
