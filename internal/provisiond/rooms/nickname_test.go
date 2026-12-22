package rooms_test

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms/roomstest"
)

func TestARoomNameIsWhoseArrivedFirst(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	room, err := f.svc.Create(ctx, otavio, "Sexta", 0)
	if err != nil {
		t.Fatal(err)
	}
	join := func(a rooms.Account) []rooms.Member {
		t.Helper()
		f.now = f.now.Add(time.Minute)
		joined, err := f.svc.Join(ctx, a, room.Code)
		if err != nil {
			t.Fatal(err)
		}
		return joined.Members
	}
	rafa, rafael, noName := rooms.Account{ID: "r1", Nickname: "Rafa"}, rooms.Account{ID: "r2", Nickname: "ráfa"}, rooms.Account{ID: "n", Nickname: "!!"}
	join(lucas)
	join(noName)
	if taken := rooms.NamesTaken(join(rafa)); len(taken) != 0 {
		t.Errorf("taken = %v before anyone shares a name", taken)
	}
	// The newcomer gets the address lucas left, below the first Rafa's.
	if err := f.svc.Leave(ctx, lucas.ID, room.ID); err != nil {
		t.Fatal(err)
	}
	members := join(rafael)
	if got := slices.Collect(maps.Keys(rooms.NamesTaken(members))); !slices.Equal(got, []string{rafael.ID}) {
		t.Errorf("without their name = %v, want only the newcomer", got)
	}

	if err := f.svc.Leave(ctx, rafa.ID, room.ID); err != nil {
		t.Fatal(err)
	}
	left, err := f.svc.Get(ctx, rafael.ID, room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taken := rooms.NamesTaken(left.Members); len(taken) != 0 {
		t.Errorf("taken = %v once the first one left", taken)
	}
}

func TestNobodyRenamesIntoANameInTheirRooms(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	room, err := f.svc.Create(ctx, otavio, "Sexta", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, lucas, room.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, bia, "Outra", 0); err != nil {
		t.Fatal(err)
	}

	var taken *rooms.NameTakenError
	if err := f.svc.CheckNickname(ctx, lucas.ID, "Otávio"); !errors.As(err, &taken) || taken.Room != "Sexta" || taken.Name != "otavio.shade" {
		t.Errorf("a room-mate's name = %v, want it refused, naming the room", err)
	}
	for _, free := range []string{"Bia", "Lucas!", "novo"} {
		if err := f.svc.CheckNickname(ctx, lucas.ID, free); err != nil {
			t.Errorf("CheckNickname(%q) = %v, want it free", free, err)
		}
	}
}

func TestRenameReachesEveryRoomAndItsActivity(t *testing.T) {
	ctx := context.Background()
	broker := rooms.NewBroker()
	svc := rooms.New(rooms.Options{Store: roomstest.New(), Broker: broker, Now: time.Now, Random: rand.Reader})
	for _, name := range []string{"Sexta", "Domingo"} {
		room, err := svc.Create(ctx, otavio, name, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Join(ctx, lucas, room.Code); err != nil {
			t.Fatal(err)
		}
		if err := svc.Kick(ctx, otavio.ID, room.ID, lucas.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Join(ctx, lucas, room.Code); err != nil {
			t.Fatal(err)
		}
	}
	own, stop := broker.Subscribe(lucas.ID)
	defer stop()
	mate, stopMate := broker.Subscribe(otavio.ID)
	defer stopMate()
	stranger, stopStranger := broker.Subscribe(bia.ID)
	defer stopStranger()

	if err := svc.Rename(ctx, lucas.ID, "Luke"); err != nil {
		t.Fatal(err)
	}

	list, err := svc.List(ctx, otavio.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %+v, %v", list, err)
	}
	for _, room := range list {
		if room.Members[0].Nickname != "otavio" || room.Members[1].Nickname != "Luke" {
			t.Errorf("members of %s = %+v", room.Name, room.Members)
		}
	}
	activity, err := svc.Activity(ctx, otavio.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range activity {
		if (e.ActorID == lucas.ID && e.ActorNickname != "Luke") || (e.TargetID == lucas.ID && e.TargetNickname != "Luke") ||
			(e.ActorID == otavio.ID && e.ActorNickname != "otavio") {
			t.Errorf("activity line = %+v", e)
		}
	}
	if got := own.Take(); got != rooms.SignalAccount|rooms.SignalRooms {
		t.Errorf("the account's own signals = %b", got)
	}
	if got := mate.Take(); got != rooms.SignalRooms {
		t.Errorf("a room-mate's signals = %b", got)
	}
	if got := stranger.Take(); got != 0 {
		t.Errorf("a stranger's signals = %b", got)
	}
}
