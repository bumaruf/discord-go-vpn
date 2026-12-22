package rooms

import (
	"context"
	"log"
	"strconv"
	"time"
)

// EventKind is what happened in a room, stored as is and translated by the app.
type EventKind string

const (
	EventCreated     EventKind = "created"
	EventJoined      EventKind = "joined"
	EventLeft        EventKind = "left"
	EventKicked      EventKind = "kicked"
	EventRenamed     EventKind = "renamed"
	EventLimit       EventKind = "limit_changed"
	EventCodeRotated EventKind = "code_rotated"
	EventTransferred EventKind = "transferred"
)

// DefaultActivity is how many events the activity route answers with when asked for no number.
const DefaultActivity = 30

// Event is one line of the activity feed. Nicknames are copied in, so a line still reads
// right after the person leaves; Rename updates the copies.
type Event struct {
	ID             string
	RoomID         string
	RoomName       string // filled in when read
	Kind           EventKind
	ActorID        string
	ActorNickname  string
	TargetID       string
	TargetNickname string
	// Detail is the new name for EventRenamed and the new limit for EventLimit.
	Detail string
	At     time.Time
}

// Activity returns the latest events of the account's rooms, newest first.
func (s *Service) Activity(ctx context.Context, accountID string, limit int) ([]Event, error) {
	rooms, err := s.store.RoomsOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if len(rooms) == 0 {
		return []Event{}, nil
	}
	names := make(map[string]string, len(rooms))
	ids := make([]string, len(rooms))
	for i, r := range rooms {
		names[r.ID] = r.Name
		ids[i] = r.ID
	}
	events, err := s.store.RecentEvents(ctx, ids, limit)
	if err != nil {
		return nil, err
	}
	for i := range events {
		events[i].RoomName = names[events[i].RoomID]
	}
	return events, nil
}

// record stores the event and tells the members' apps the room changed. The change already
// happened, so a failed write is only logged.
func (s *Service) record(ctx context.Context, e Event, members []Member, also ...string) {
	e.At = s.now()
	if err := s.store.AddEvent(ctx, e); err != nil {
		log.Printf("rooms: recording %s in %s: %v", e.Kind, e.RoomID, err)
	}
	s.signal(members, also...)
}

func (s *Service) signal(members []Member, also ...string) {
	ids := also
	for _, m := range members {
		ids = append(ids, m.AccountID)
	}
	s.broker.Notify(SignalRooms, ids...)
}

func nicknameOf(members []Member, accountID string) string {
	for _, m := range members {
		if m.AccountID == accountID {
			return m.Nickname
		}
	}
	return ""
}

func limitDetail(n int) string { return strconv.Itoa(n) }
