package control

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

// The app tells a service that can't turn rooms off by the missing list.
func TestRoomsStatusSaysNoRoomIsOff(t *testing.T) {
	raw, err := json.Marshal(RoomsStatusFrom(roomsupervisor.Status{SwitchedOff: []string{}}))
	if err != nil {
		t.Fatal(err)
	}
	var got RoomsStatus
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.SwitchedOff == nil {
		t.Errorf("%s reads as a service without the switches", raw)
	}
}

func TestRoomsStatusCarriesTheDirectPairs(t *testing.T) {
	st := RoomsStatusFrom(roomsupervisor.Status{State: roomsupervisor.StateConnected, DirectPairs: []string{"t1"}})
	raw, err := json.Marshal(Event{Rooms: &st})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"direct_pairs":["t1"]`) {
		t.Errorf("event = %s", raw)
	}
	var back Event
	if err := json.Unmarshal(raw, &back); err != nil || !slices.Equal(back.Rooms.DirectPairs, []string{"t1"}) {
		t.Errorf("decoded %+v, %v", back.Rooms, err)
	}
}
