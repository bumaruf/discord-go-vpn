package rooms

import (
	"cmp"
	"context"
	"slices"

	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// Accounts have a room name each (account.ErrNicknameTaken). A room still says whose it is when two
// members have the same, as accounts from before that rule do until they choose another nickname:
// the first who joined.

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

// Rename carries the account's new nickname to its rooms and tells their members' apps.
func (s *Service) Rename(ctx context.Context, accountID, nickname string) error {
	list, err := s.List(ctx, accountID)
	if err != nil {
		return err
	}
	if err := s.store.RenameMember(ctx, accountID, nickname); err != nil {
		return err
	}
	for _, room := range list {
		s.signal(room.Members)
	}
	return nil
}
