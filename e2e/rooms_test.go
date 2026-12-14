//go:build e2e

package e2e

import (
	"net/netip"
	"regexp"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

var roomCode = regexp.MustCompile(`código (\S+) para`)

// TestRoomMembersReachEachOtherDirectly is two people in one room, each on a pc of their own:
// both services come up, reach the other without the relay, and carry TCP between them.
func TestRoomMembersReachEachOtherDirectly(t *testing.T) {
	ana, bia := signUp(t, "ana@e2e.test"), signUp(t, "bia@e2e.test")
	joinRoom(t, ana, bia)

	pcA, pcB := startPC(t, 1), startPC(t, 2)
	appA, appB := pcA.roomsUp(t, ana.sessionToken(t)), pcB.roomsUp(t, bia.sessionToken(t))
	statusA, statusB := appA.waitDirect(t, 1), appB.waitDirect(t, 1)

	reach(t, pcA, pcB, roomAddress(t, statusB))
	reach(t, pcB, pcA, roomAddress(t, statusA))
}

// TestRoomMembersMeetThroughTheRelayWithoutADirectPath blocks the UDP between the pcs, as a
// strict NAT does: the room still works, through the server.
func TestRoomMembersMeetThroughTheRelayWithoutADirectPath(t *testing.T) {
	caio, davi := signUp(t, "caio@e2e.test"), signUp(t, "davi@e2e.test")
	joinRoom(t, caio, davi)

	pcA, pcB := startPC(t, 1), startPC(t, 2)
	blockDirect(t, pcA)
	appA, appB := pcA.roomsUp(t, caio.sessionToken(t)), pcB.roomsUp(t, davi.sessionToken(t))
	statusA, statusB := appA.waitConnected(t, 1), appB.waitConnected(t, 1)

	// With the UDP between the pcs dropped, the relay is the only way across.
	reach(t, pcA, pcB, roomAddress(t, statusB))
	reach(t, pcB, pcA, roomAddress(t, statusA))
}

// joinRoom has owner create a room and the others join it by its code, with the CLI.
func joinRoom(t *testing.T, owner *client, others ...*client) {
	t.Helper()

	create := owner.next(t, "rooms", "create", "Jogo")
	if code := create.exitCode(t); code != 0 {
		t.Fatalf("shade rooms create exited %d:\n%s", code, create.out.String())
	}
	m := roomCode.FindStringSubmatch(create.out.String())
	if m == nil {
		t.Fatalf("shade rooms create printed no code:\n%s", create.out.String())
	}
	for _, c := range others {
		join := c.next(t, "rooms", "join", m[1])
		if code := join.exitCode(t); code != 0 {
			t.Fatalf("shade rooms join exited %d:\n%s", code, join.out.String())
		}
	}
}

// roomAddress is the pc's one room address, without its prefix length.
func roomAddress(t *testing.T, s control.RoomsStatus) string {
	t.Helper()
	if len(s.Addresses) != 1 {
		t.Fatalf("room addresses %q, want one", s.Addresses)
	}
	prefix, err := netip.ParsePrefix(s.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	return prefix.Addr().String()
}
