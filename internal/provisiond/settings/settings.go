// Package settings holds the limits the panel's Configurações page edits: one document read
// through a short cache, so a change reaches every request within a minute without a restart.
package settings

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

const cacheTTL = 30 * time.Second

// Who can create rooms.
const (
	RoomCreationEveryone = "everyone"
	RoomCreationAdmins   = "admins"
)

type Settings struct {
	RoomCreation      string `json:"room_creation"`
	RoomsPerAccount   int    `json:"rooms_per_account"`
	DefaultMaxMembers int    `json:"default_max_members"`
	// AccountMaxLeases caps an account's simultaneous Discord tunnels.
	AccountMaxLeases int `json:"account_max_leases"`
}

func Defaults() Settings {
	return Settings{RoomCreation: RoomCreationEveryone, RoomsPerAccount: 10, DefaultMaxMembers: 8, AccountMaxLeases: 5}
}

var ErrInvalid = errors.New("invalid settings")

// Validate checks the limits against what the rooms network can hold.
func (s Settings) Validate() error {
	switch {
	case s.RoomCreation != RoomCreationEveryone && s.RoomCreation != RoomCreationAdmins,
		s.RoomsPerAccount < 1 || s.RoomsPerAccount > 254,
		s.DefaultMaxMembers < 2 || s.DefaultMaxMembers > 253,
		s.AccountMaxLeases < 1 || s.AccountMaxLeases > 50:
		return ErrInvalid
	}
	return nil
}

type Store interface {
	// Settings returns nil, nil while nothing was saved.
	Settings(ctx context.Context) (*Settings, error)
	SaveSettings(ctx context.Context, s Settings) error
}

type Service struct {
	store Store // nil without a database: the defaults hold
	now   func() time.Time

	mu      sync.Mutex
	current Settings
	readAt  time.Time
}

func New(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now, current: Defaults()}
}

// Current returns the settings, keeping the last ones read when the database doesn't answer.
// A nil service holds the defaults.
func (s *Service) Current(ctx context.Context) Settings {
	if s == nil {
		return Defaults()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil || (!s.readAt.IsZero() && s.now().Sub(s.readAt) < cacheTTL) {
		return s.current
	}
	saved, err := s.store.Settings(ctx)
	if err != nil {
		log.Printf("settings: reading (keeping the last ones): %v", err)
		return s.current
	}
	s.current = Defaults()
	if saved != nil && saved.Validate() == nil {
		s.current = *saved
	}
	s.readAt = s.now()
	return s.current
}

// RoomPolicy is the rooms' part of the settings.
func (s *Service) RoomPolicy(ctx context.Context) rooms.Policy {
	c := s.Current(ctx)
	return rooms.Policy{RoomsPerAccount: c.RoomsPerAccount, DefaultMaxMembers: c.DefaultMaxMembers, AdminsOnly: c.RoomCreation == RoomCreationAdmins}
}

func (s *Service) Save(ctx context.Context, next Settings) error {
	if err := next.Validate(); err != nil {
		return err
	}
	if s == nil || s.store == nil {
		return errors.New("no database")
	}
	if err := s.store.SaveSettings(ctx, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.current, s.readAt = next, s.now()
	s.mu.Unlock()
	return nil
}
