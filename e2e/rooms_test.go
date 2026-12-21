//go:build e2e

package e2e

import (
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
)

var roomCode = regexp.MustCompile(`room code (\S+)`)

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

// TestTurningARoomOffCutsOnlyThatRoom has two people in two rooms: one turns the first off through
// the service's socket, stays reachable in the second, and turns the first on again.
func TestTurningARoomOffCutsOnlyThatRoom(t *testing.T) {
	for name, direct := range map[string]bool{"directly": true, "through the relay": false} {
		t.Run(name, func(t *testing.T) {
			user := strings.ReplaceAll(name, " ", "-")
			eva, gil := signUp(t, "eva-"+user+"@e2e.test"), signUp(t, "gil-"+user+"@e2e.test")
			joinRoom(t, eva, gil)
			joinRoom(t, eva, gil)

			pcA, pcB := startPC(t, 1), startPC(t, 2)
			if !direct {
				blockDirect(t, pcA)
			}
			appA, appB := pcA.roomsUp(t, eva.sessionToken(t)), pcB.roomsUp(t, gil.sessionToken(t))
			roomsOfB := addressesByRoom(t, appB.waitConnected(t, 2))
			roomsOfA := addressesByRoom(t, appA.waitConnected(t, 2))
			ids := slices.Sorted(maps.Keys(roomsOfA))
			x, y := ids[0], ids[1]
			if direct {
				appA.waitDirect(t, 1)
				appB.waitDirect(t, 1)
			}
			everywhere := func() {
				t.Helper()
				for _, id := range ids {
					waitReach(t, pcA, pcB, roomsOfB[id])
					waitReach(t, pcB, pcA, roomsOfA[id])
				}
			}
			everywhere()

			appA.send(t, control.Request{Op: control.OpRoomsSelect, SwitchedOff: []string{x}})
			if got := addressesByRoom(t, appA.waitConnected(t, 1)); got[y] != roomsOfA[y] {
				t.Fatalf("with %s off the pc holds %v, want only %s", x, got, roomsOfA[y])
			}
			for range 2 {
				noReach(t, pcA, pcB, roomsOfB[x])
				noReach(t, pcB, pcA, roomsOfA[x])
				waitReach(t, pcA, pcB, roomsOfB[y])
				waitReach(t, pcB, pcA, roomsOfA[y])
				// Again once the server took the selection.
				if err := waitFor(func() bool { return switchedOff(t, x, roomsOfA[x]) }); err != nil {
					t.Fatal("the server never showed the member as switched off")
				}
			}
			if switchedOff(t, y, roomsOfA[y]) {
				t.Error("the server shows the other room as switched off too")
			}

			appA.send(t, control.Request{Op: control.OpRoomsSelect})
			appA.waitConnected(t, 2)
			everywhere()
		})
	}
}

func allRooms(t *testing.T) []apiclient.Room {
	t.Helper()
	var list struct{ Rooms []apiclient.Room }
	admin(t, http.MethodGet, "/admin/rooms", nil, &list)
	return list.Rooms
}

// addressesByRoom maps room ids to the pc's address in each.
func addressesByRoom(t *testing.T, s control.RoomsStatus) map[string]string {
	t.Helper()
	list, out := allRooms(t), map[string]string{}
	for _, address := range s.Addresses {
		prefix, err := netip.ParsePrefix(address)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list, func(r apiclient.Room) bool { return r.Subnet == prefix.Masked().String() })
		if i < 0 {
			t.Fatalf("%s is in no room of %+v", address, list)
		}
		out[list[i].ID] = prefix.Addr().String()
	}
	return out
}

// switchedOff says whether the server shows the member with address as having the room off.
func switchedOff(t *testing.T, roomID, address string) bool {
	t.Helper()
	for _, room := range allRooms(t) {
		for _, m := range room.Members {
			if room.ID == roomID && m.Address == address {
				return m.SwitchedOff && !m.Online
			}
		}
	}
	t.Fatalf("no member at %s in room %s", address, roomID)
	return false
}

// joinRoom has owner create a room and the others join it by its code, in the app.
func joinRoom(t *testing.T, owner *client, others ...*client) {
	t.Helper()

	create := owner.next(t, "create-room", "Jogo")
	if code := create.exitCode(t); code != 0 {
		t.Fatalf("creating the room exited %d:\n%s", code, create.out.String())
	}
	m := roomCode.FindStringSubmatch(create.out.String())
	if m == nil {
		t.Fatalf("creating the room printed no code:\n%s", create.out.String())
	}
	for _, c := range others {
		join := c.next(t, "join-room", m[1])
		if code := join.exitCode(t); code != 0 {
			t.Fatalf("joining the room exited %d:\n%s", code, join.out.String())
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
