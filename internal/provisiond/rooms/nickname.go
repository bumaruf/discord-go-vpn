package rooms

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// A room name answers for one member of a room: the first who joined among those whose nicknames
// give the same one. Nobody renames into a name already in one of their rooms, so only joining
// leaves a member without theirs, which the app tells them.

// NameTakenError refuses a nickname whose room name is another member's in Room.
type NameTakenError struct {
	Room, Name string
}

func (e *NameTakenError) Error() string {
	return fmt.Sprintf("%s is taken in room %q", e.Name, e.Room)
}

// NamesTaken returns the accounts whose room name in the room is another member's.
func NamesTaken(members []Member) map[string]bool {
	byArrival := slices.Clone(members)
	slices.SortStableFunc(byArrival, func(a, b Member) int {
		return cmp.Or(a.JoinedAt.Compare(b.JoinedAt), cmp.Compare(a.Host, b.Host))
	})
	held, taken := map[string]bool{}, map[string]bool{}
	for _, m := range byArrival {
		label := roomname.Label(m.Nickname)
		if label == "" {
			continue
		}
		if held[label] {
			taken[m.AccountID] = true
		}
		held[label] = true
	}
	return taken
}

// CheckNickname returns a NameTakenError when the nickname's room name is someone else's in one
// of the account's rooms. A nickname that keeps the account's room name passes.
func (s *Service) CheckNickname(ctx context.Context, accountID, nickname string) error {
	label := roomname.Label(nickname)
	if label == "" {
		return nil
	}
	list, err := s.List(ctx, accountID)
	if err != nil {
		return err
	}
	for _, room := range list {
		if roomname.Label(nicknameOf(room.Members, accountID)) == label {
			continue
		}
		if slices.ContainsFunc(room.Members, func(m Member) bool { return roomname.Label(m.Nickname) == label }) {
			return &NameTakenError{Room: room.Name, Name: roomname.Of(nickname)}
		}
	}
	return nil
}

// Rename carries the account's new nickname to its rooms and tells their members' apps, and the
// account's own.
func (s *Service) Rename(ctx context.Context, accountID, nickname string) error {
	if err := s.store.RenameMember(ctx, accountID, nickname); err != nil {
		return err
	}
	s.broker.Notify(SignalAccount, accountID)
	list, err := s.List(ctx, accountID)
	if err != nil {
		return err
	}
	for _, room := range list {
		s.signal(room.Members)
	}
	return nil
}
