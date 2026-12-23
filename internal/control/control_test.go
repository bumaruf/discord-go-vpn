package control

import (
	"encoding/json"
	"errors"
	"net"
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

func TestAMessageWithoutEndIsRefused(t *testing.T) {
	service, client := net.Pipe()
	defer service.Close()
	go func() {
		defer client.Close()
		_, _ = client.Write([]byte(`{"op":"`))
		for chunk := make([]byte, 1<<16); ; {
			for i := range chunk {
				chunk[i] = 'a'
			}
			if _, err := client.Write(chunk); err != nil {
				return
			}
		}
	}()
	var req Request
	if err := NewConn(service).Receive(&req); !errors.Is(err, errMessageTooLong) {
		t.Errorf("Receive = %v, want errMessageTooLong", err)
	}
}
