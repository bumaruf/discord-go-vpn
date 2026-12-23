// Package roomstest is an in-memory rooms.Store for tests.
package roomstest

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

type Store struct {
	mu      sync.Mutex
	next    int
	rooms   map[string]*rooms.Room
	members []rooms.Member
	events  []rooms.Event
}

func New() *Store {
	return &Store{rooms: make(map[string]*rooms.Room)}
}

func (s *Store) UsedIndexes(context.Context) ([]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var used []int
	for _, r := range s.rooms {
		used = append(used, r.Index)
	}
	return used, nil
}

func (s *Store) InsertRoom(_ context.Context, r rooms.Room) (rooms.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.rooms {
		if other.Index == r.Index || other.Code == r.Code {
			return rooms.Room{}, rooms.ErrConflict
		}
	}
	s.next++
	r.ID = "room" + strconv.Itoa(s.next)
	s.rooms[r.ID] = &r
	return r, nil
}

func (s *Store) FindRoom(_ context.Context, id string) (*rooms.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rooms[id]; ok {
		c := *r
		return &c, nil
	}
	return nil, nil
}

func (s *Store) FindRoomByCode(_ context.Context, code string) (*rooms.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rooms {
		if r.Code == code {
			c := *r
			return &c, nil
		}
	}
	return nil, nil
}

func (s *Store) UpdateRoom(_ context.Context, r rooms.Room) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rooms[r.ID]; ok {
		s.rooms[r.ID] = &r
	}
	return nil
}

func (s *Store) DeleteRoom(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rooms, id)
	s.members = slices.DeleteFunc(s.members, func(m rooms.Member) bool { return m.RoomID == id })
	s.events = slices.DeleteFunc(s.events, func(e rooms.Event) bool { return e.RoomID == id })
	return nil
}

func (s *Store) CountOwnedRooms(_ context.Context, accountID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.rooms {
		if r.OwnerID == accountID {
			n++
		}
	}
	return n, nil
}

func (s *Store) Members(_ context.Context, roomIDs ...string) ([]rooms.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rooms.Member
	for _, m := range s.members {
		if slices.Contains(roomIDs, m.RoomID) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b rooms.Member) int { return a.Host - b.Host })
	return out, nil
}

func (s *Store) InsertMember(_ context.Context, m rooms.Member) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.members {
		if o.RoomID == m.RoomID && (o.Host == m.Host || o.AccountID == m.AccountID) {
			return rooms.ErrConflict
		}
	}
	s.members = append(s.members, m)
	return nil
}

func (s *Store) DeleteMember(_ context.Context, roomID, accountID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := len(s.members)
	s.members = slices.DeleteFunc(s.members, func(m rooms.Member) bool { return m.RoomID == roomID && m.AccountID == accountID })
	return len(s.members) < before, nil
}

func (s *Store) RenameMember(_ context.Context, accountID, nickname string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.members {
		if s.members[i].AccountID == accountID {
			s.members[i].Nickname = nickname
		}
	}
	for i := range s.events {
		if s.events[i].ActorID == accountID {
			s.events[i].ActorNickname = nickname
		}
		if s.events[i].TargetID == accountID {
			s.events[i].TargetNickname = nickname
		}
	}
	return nil
}

func (s *Store) RoomsOf(_ context.Context, accountID string) ([]rooms.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rooms.Room
	for _, m := range s.members {
		if m.AccountID == accountID {
			out = append(out, *s.rooms[m.RoomID])
		}
	}
	slices.SortFunc(out, func(a, b rooms.Room) int { return a.Index - b.Index })
	return out, nil
}

func (s *Store) HostsOf(_ context.Context, accountID string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts := map[string]int{}
	for _, m := range s.members {
		if m.AccountID == accountID {
			hosts[m.RoomID] = m.Host
		}
	}
	return hosts, nil
}

func (s *Store) AddEvent(_ context.Context, e rooms.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	e.ID = "e" + strconv.Itoa(s.next)
	s.events = append(s.events, e)
	return nil
}

func (s *Store) RecentEvents(_ context.Context, roomIDs []string, limit int) ([]rooms.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []rooms.Event{}
	for i := len(s.events) - 1; i >= 0 && len(out) < limit; i-- {
		if slices.Contains(roomIDs, s.events[i].RoomID) {
			out = append(out, s.events[i])
		}
	}
	return out, nil
}

func (s *Store) AllRooms(context.Context) ([]rooms.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []rooms.Room{}
	for _, r := range s.rooms {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b rooms.Room) int { return a.Index - b.Index })
	return out, nil
}
