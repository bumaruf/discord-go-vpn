package control

import (
	"encoding/json"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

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
