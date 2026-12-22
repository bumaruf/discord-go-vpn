package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

// TestNicknameWithDatabase changes a nickname in a real Mongo:
//
//	MONGODB_INTEGRATION=1 MONGODB_URI=mongodb://localhost:27017 go test ./internal/provisiond/store/ -run TestNicknameWithDatabase
//
// It drops the database vpn_nickname_test on whatever cluster the URI points to.
func TestNicknameWithDatabase(t *testing.T) {
	if os.Getenv("MONGODB_INTEGRATION") != "1" || os.Getenv("MONGODB_URI") == "" {
		t.Skip("set MONGODB_INTEGRATION=1 and MONGODB_URI to change a nickname in a real database")
	}
	t.Setenv("MONGODB_DB", "vpn_nickname_test")
	ctx := context.Background()
	m, err := Open(ctx, config.Load())
	if err != nil || m == nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer m.Close(ctx)
	if err := m.db.Drop(ctx); err != nil {
		t.Fatalf("dropping the database: %v", err)
	}

	now := time.Now()
	a, err := m.CreateAccount(ctx, account.NewAccount{Email: "bia@exemplo.com", Nickname: "bia", Role: account.RoleUser, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	for i, member := range []rooms.Member{{AccountID: a.ID, Nickname: "bia"}, {AccountID: "other", Nickname: "otavio"}} {
		member.RoomID, member.Host, member.JoinedAt = "r1", i+1, now
		if err := m.InsertMember(ctx, member); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.AddEvent(ctx, rooms.Event{RoomID: "r1", Kind: rooms.EventLeft, ActorID: a.ID, ActorNickname: "bia", At: now}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEvent(ctx, rooms.Event{
		RoomID: "r1", Kind: rooms.EventKicked, ActorID: "other", ActorNickname: "otavio", TargetID: a.ID, TargetNickname: "bia", At: now.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	if err := m.SetNickname(ctx, a.ID, "Bia Souza"); err != nil {
		t.Fatal(err)
	}
	if err := m.RenameMember(ctx, a.ID, "Bia Souza"); err != nil {
		t.Fatal(err)
	}

	if got, err := m.FindAccount(ctx, a.ID); err != nil || got.Nickname != "Bia Souza" {
		t.Errorf("account = %+v, %v", got, err)
	}
	if members, err := m.Members(ctx, "r1"); err != nil || members[0].Nickname != "Bia Souza" || members[1].Nickname != "otavio" {
		t.Errorf("members = %+v, %v", members, err)
	}
	events, err := m.RecentEvents(ctx, []string{"r1"}, 10)
	if err != nil || len(events) != 2 {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if events[0].TargetNickname != "Bia Souza" || events[0].ActorNickname != "otavio" || events[1].ActorNickname != "Bia Souza" {
		t.Errorf("events = %+v", events)
	}
}
