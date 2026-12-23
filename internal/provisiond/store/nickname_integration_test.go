package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	if hosts, err := m.HostsOf(ctx, a.ID); err != nil || len(hosts) != 1 || hosts["r1"] != 1 {
		t.Errorf("hosts = %v, %v, want 1 in r1", hosts, err)
	}
	if members, err := m.Members(ctx, "r1", "r2"); err != nil || len(members) != 2 {
		t.Errorf("members of both rooms = %+v, %v", members, err)
	}
	events, err := m.RecentEvents(ctx, []string{"r1"}, 10)
	if err != nil || len(events) != 2 {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if events[0].TargetNickname != "Bia Souza" || events[0].ActorNickname != "otavio" || events[1].ActorNickname != "Bia Souza" {
		t.Errorf("events = %+v", events)
	}
}

// TestRoomNamesAreClaimedOnceWithDatabase runs as TestNicknameWithDatabase does, on the same database.
func TestRoomNamesAreClaimedOnceWithDatabase(t *testing.T) {
	if os.Getenv("MONGODB_INTEGRATION") != "1" || os.Getenv("MONGODB_URI") == "" {
		t.Skip("set MONGODB_INTEGRATION=1 and MONGODB_URI to claim room names in a real database")
	}
	t.Setenv("MONGODB_DB", "vpn_nickname_test")
	ctx := context.Background()
	m, err := Open(ctx, config.Load())
	if err != nil || m == nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer m.Close(ctx)
	if err := m.db.Drop(ctx); err != nil {
		t.Fatal(err)
	}
	accounts := m.db.Collection(accountsCollection)
	if _, err := accounts.InsertOne(ctx, bson.M{fieldEmail: "z@exemplo.com", fieldNickname: "Zeca", fieldCreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ClaimRoomNames(ctx); !errors.Is(err, errNoRoomNameIndex) {
		t.Fatalf("claiming without the index = %v, want errNoRoomNameIndex", err)
	}
	// As panel/lib/indexes.ts creates it.
	if _, err := accounts.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: fieldRoomName, Value: 1}},
		Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{fieldRoomName: bson.M{"$exists": true}}),
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, nickname := range []string{"Rafa", "ráfa", "", ""} {
		if _, err := accounts.InsertOne(ctx, bson.M{fieldEmail: string(rune('a'+i)) + "@exemplo.com", fieldNickname: nickname, fieldCreatedAt: now.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	rafa, _ := m.FindAccountByEmail(ctx, "b@exemplo.com")
	if err := m.InsertMember(ctx, rooms.Member{RoomID: "r1", AccountID: rafa.ID, Nickname: "ráfa", Host: 1, JoinedAt: now}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := m.ClaimRoomNames(ctx); err != nil {
			t.Fatal(err)
		}
	}
	first, _ := m.FindAccountByEmail(ctx, "a@exemplo.com")
	second, _ := m.FindAccountByEmail(ctx, "b@exemplo.com")
	if first.Nickname != "Rafa" || second.Nickname != "" {
		t.Errorf("nicknames %q and %q, want the older account's kept and the other's cleared", first.Nickname, second.Nickname)
	}
	if members, err := m.Members(ctx, "r1"); err != nil || len(members) != 1 || members[0].Nickname != noNickname {
		t.Errorf("the cleared account shows in its room as %+v, %v", members, err)
	}
	if err := m.SetNickname(ctx, second.ID, "RAFA"); !errors.Is(err, account.ErrNicknameTaken) {
		t.Errorf("taking the name again = %v, want ErrNicknameTaken", err)
	}
	if _, err := m.CreateAccount(ctx, account.NewAccount{Email: "e@exemplo.com", Nickname: "rafa", CreatedAt: now}); !errors.Is(err, account.ErrNicknameTaken) {
		t.Errorf("signing up with the name = %v, want ErrNicknameTaken", err)
	}
}
