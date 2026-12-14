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
	readAt  time.Time     // of the last read that answered, or Save; a failure after one also counts
	tried   bool          // a first read ended, answered or not
	saves   uint64        // so a read that started before a Save doesn't undo it
	reading chan struct{} // open while one caller reads the database
}

func New(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now, current: Defaults()}
}

// Current returns the settings, keeping the last ones read when the database doesn't answer.
// Only one caller reads the database at a time; the others get the last settings at once,
// except during the very first read, which they wait for. A nil service holds the defaults.
func (s *Service) Current(ctx context.Context) Settings {
	if s == nil {
		return Defaults()
	}
	s.mu.Lock()
	if s.store == nil || (!s.readAt.IsZero() && s.now().Sub(s.readAt) < cacheTTL) {
		defer s.mu.Unlock()
		return s.current
	}
	if reading := s.reading; reading != nil {
		current, tried := s.current, s.tried
		s.mu.Unlock()
		if tried {
			return current
		}
		select {
		case <-reading:
		case <-ctx.Done():
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.current
	}
	s.refresh(ctx)
	defer s.mu.Unlock()
	return s.current
}

// refresh reads the database without the lock, which it takes again before returning.
func (s *Service) refresh(ctx context.Context) {
	reading := make(chan struct{})
	s.reading = reading
	saves := s.saves
	s.mu.Unlock()

	var saved *Settings
	err := errors.New("reading settings panicked")
	defer func() {
		s.mu.Lock()
		s.reading, s.tried = nil, true
		close(reading)
		switch {
		case s.saves != saves:
		case err != nil:
			log.Printf("settings: reading (keeping the last ones): %v", err)
			if !s.readAt.IsZero() {
				s.readAt = s.now()
			}
		default:
			s.current = Defaults()
			if saved != nil && saved.Validate() == nil {
				s.current = *saved
			}
			s.readAt = s.now()
		}
	}()
	// One client hanging up isn't the database failing: the store has its own timeout.
	saved, err = s.store.Settings(context.WithoutCancel(ctx))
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
	s.saves++
	s.mu.Unlock()
	return nil
}
