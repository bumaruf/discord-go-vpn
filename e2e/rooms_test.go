//go:build e2e

package e2e

import (
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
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
	// Their private addresses are on two networks with a router between them.
	for _, st := range []control.RoomsStatus{statusA, statusB} {
		if kind := onlyPath(t, st); kind != rooms.PathInternet {
			t.Errorf("the path between two networks is %q, want %q", kind, rooms.PathInternet)
		}
	}

	reach(t, pcA, pcB, roomAddress(t, statusB))
	reach(t, pcB, pcA, roomAddress(t, statusA))
}

// TestRoomMembersOnOneNetworkReadAsLocal joins the pcs by a cable too, with only it left for UDP
// between them.
func TestRoomMembersOnOneNetworkReadAsLocal(t *testing.T) {
	lara, noel := signUp(t, "lara@e2e.test"), signUp(t, "noel@e2e.test")
	joinRoom(t, lara, noel)

	pcA, pcB := startPC(t, 1), startPC(t, 2)
	cable(t, pcA, pcB)
	blockDirect(t, pcA)
	appA, appB := pcA.roomsUp(t, lara.sessionToken(t)), pcB.roomsUp(t, noel.sessionToken(t))
	statusA, statusB := appA.waitDirect(t, 1), appB.waitDirect(t, 1)
	for _, st := range []control.RoomsStatus{statusA, statusB} {
		if kind := onlyPath(t, st); kind != rooms.PathLAN {
			t.Errorf("the path over the cable is %q, want %q", kind, rooms.PathLAN)
		}
	}
	reach(t, pcA, pcB, roomAddress(t, statusB))
	reach(t, pcB, pcA, roomAddress(t, statusA))
}

var silence = regexp.MustCompile(`silence (\d+) ms, (\d+) lost`)

// TestADeadDirectPathFallsBackToTheRelayInSeconds cuts the direct path under a game's traffic, and
// then lets it through again.
func TestADeadDirectPathFallsBackToTheRelayInSeconds(t *testing.T) {
	olga, raul := signUp(t, "olga@e2e.test"), signUp(t, "raul@e2e.test")
	joinRoom(t, olga, raul)
	pcA, pcB := startPC(t, 1), startPC(t, 2)
	appA, appB := pcA.roomsUp(t, olga.sessionToken(t)), pcB.roomsUp(t, raul.sessionToken(t))
	statusA, statusB := appA.waitDirect(t, 1), appB.waitDirect(t, 1)

	probe := filepath.Join(env.bin, "probe")
	heard := map[string]*syncBuffer{}
	var pours []*exec.Cmd
	for _, leg := range []struct {
		name     string
		from, to *pc
		addr     string
	}{{"b", pcA, pcB, roomAddress(t, statusB)}, {"a", pcB, pcA, roomAddress(t, statusA)}} {
		_, out := leg.to.start(t, probe, "gaps", leg.addr+":7001")
		if err := waitFor(func() bool { return strings.Contains(out.String(), "listening") }); err != nil {
			t.Fatal(err)
		}
		pour, _ := leg.from.start(t, probe, "pour", leg.addr+":7001")
		pours = append(pours, pour)
		if err := waitFor(func() bool { return strings.Contains(out.String(), "started") }); err != nil {
			t.Fatalf("%s heard nothing: %v", leg.name, err)
		}
		heard[leg.name] = out
	}
	time.Sleep(3 * time.Second)

	silences := func(name string) [][]string { return silence.FindAllStringSubmatch(heard[name].String(), -1) }
	for _, cut := range []struct {
		name   string
		from   []*pc
		silent []string
	}{
		{"both ways", []*pc{pcA, pcB}, []string{"a", "b"}},
		{"only what a sends", []*pc{pcA}, []string{"b"}},
	} {
		before := map[string]int{"a": len(silences("a")), "b": len(silences("b"))}
		var unblock []func()
		for _, p := range cut.from {
			unblock = append(unblock, blockDirect(t, p))
		}
		for _, app := range []*controlClient{appA, appB} {
			app.waitEvent(t, "the server carrying it", func(e control.Event) bool {
				return e.Rooms != nil && slices.Contains(slices.Collect(maps.Values(e.Rooms.Paths)), rooms.PathTrying)
			})
		}
		for _, name := range cut.silent {
			before[name]++
			if err := waitFor(func() bool { return len(silences(name)) == before[name] }); err != nil {
				t.Fatalf("%s: %s didn't hear again after one silence:\n%s", cut.name, name, heard[name].String())
			}
			m := silences(name)[before[name]-1]
			t.Logf("%s: %s heard nothing for %s ms, %s packets lost", cut.name, name, m[1], m[2])
			if ms, _ := strconv.Atoi(m[1]); ms > 5000 {
				t.Errorf("%s: %s heard nothing for %d ms", cut.name, name, ms)
			}
		}

		for _, open := range unblock {
			open()
		}
		start := time.Now()
		appA.waitDirect(t, 1)
		appB.waitDirect(t, 1)
		t.Logf("%s: direct again after %s", cut.name, time.Since(start).Round(100*time.Millisecond))
		time.Sleep(2 * time.Second)
		for name, want := range before {
			if got := len(silences(name)); got != want {
				t.Errorf("%s: %s had %d silences by the return, want %d:\n%s", cut.name, name, got, want, heard[name].String())
			}
		}
	}

	// What a quiet direct path costs, for the log.
	for _, pour := range pours {
		_ = pour.Process.Kill()
	}
	time.Sleep(12 * time.Second)
	const watch = 20 * time.Second
	cpu, packets := pcA.serviceCPU(t), vethPackets(t, pcA)
	time.Sleep(watch)
	t.Logf("a quiet direct path: %.2f%% of a core, %.1f packets a second in all on the pc's network",
		100*(pcA.serviceCPU(t)-cpu).Seconds()/watch.Seconds(), float64(vethPackets(t, pcA)-packets)/watch.Seconds())
}

// serviceCPU is the processor time the pc's service used so far.
func (p *pc) serviceCPU(t *testing.T) time.Duration {
	t.Helper()
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p.service.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	// The name before the last parenthesis may have spaces; utime and stime are fields 14 and 15.
	fields := strings.Fields(string(raw[strings.LastIndex(string(raw), ")")+1:]))
	var ticks int
	for _, f := range fields[11:13] {
		n, _ := strconv.Atoi(f)
		ticks += n
	}
	return time.Duration(ticks) * 10 * time.Millisecond
}

func vethPackets(t *testing.T, p *pc) int {
	t.Helper()
	total := 0
	for _, way := range []string{"rx", "tx"} {
		raw, err := os.ReadFile("/sys/class/net/" + pcVeth(p.n) + "/statistics/" + way + "_packets")
		if err != nil {
			t.Fatal(err)
		}
		n, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
		total += n
	}
	return total
}

// onlyPath is how the pc reaches its one room-mate.
func onlyPath(t *testing.T, s control.RoomsStatus) rooms.PathKind {
	t.Helper()
	if len(s.Paths) != 1 {
		t.Fatalf("paths %v, want one", s.Paths)
	}
	for _, kind := range s.Paths {
		return kind
	}
	return ""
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

// TestARoomTurnedOffStaysOff has two people in two rooms, X and Y. One turns X off in the app and
// stays reachable in Y, also after the app and then the service restart, until X is on again.
func TestARoomTurnedOffStaysOff(t *testing.T) {
	for name, direct := range map[string]bool{"directly": true, "through the relay": false} {
		t.Run(name, func(t *testing.T) {
			user := strings.ReplaceAll(name, " ", "-")
			eva, gil := signUpOn(t, roomsAPI, "eva-"+user+"@e2e.test"), signUpOn(t, roomsAPI, "gil-"+user+"@e2e.test")
			joinRoom(t, eva, gil)
			joinRoom(t, eva, gil)

			pcA, pcB := startPC(t, 1), startPC(t, 2)
			if !direct {
				blockDirect(t, pcA)
			}
			for _, app := range []*client{pcA.app(t, eva, "open"), pcB.app(t, gil, "open")} {
				app.waitOutput(t, "open")
				// The service keeps the rooms up, and one person has one app at a time.
				app.close()
			}
			if direct {
				pcA.dial(t).waitDirect(t, 1)
				pcB.dial(t).waitDirect(t, 1)
			}
			roomsOfA := addressesByRoom(t, pcA.dial(t).waitConnected(t, 2))
			roomsOfB := addressesByRoom(t, pcB.dial(t).waitConnected(t, 2))
			ids := slices.Sorted(maps.Keys(roomsOfA))
			x, y := ids[0], ids[1]

			everywhere := func() {
				t.Helper()
				for _, id := range ids {
					waitReach(t, pcA, pcB, roomsOfB[id])
					waitReach(t, pcB, pcA, roomsOfA[id])
				}
			}
			onlyY := func() {
				t.Helper()
				if got := addressesByRoom(t, pcA.dial(t).waitConnected(t, 1)); got[y] != roomsOfA[y] {
					t.Fatalf("with %s off the pc holds %v, want only %s", x, got, roomsOfA[y])
				}
				for range 2 {
					noReach(t, pcA, pcB, roomsOfB[x])
					noReach(t, pcB, pcA, roomsOfA[x])
					waitReach(t, pcA, pcB, roomsOfB[y])
					waitReach(t, pcB, pcA, roomsOfA[y])
					// Again once the other app shows it, when the server took the selection.
					pcB.waitStatuses(t, gil, "eva-"+user, map[string]string{x: "switched off", y: "online"})
				}
			}
			everywhere()

			pcA.click(t, eva, "room-off", x)
			onlyY()

			// Another account's app may have left the service with other rooms off.
			service := pcA.dial(t)
			service.send(t, control.Request{Op: control.OpRoomsSelect})
			service.waitConnected(t, 2)
			app := pcA.app(t, eva, "open")
			app.waitOutput(t, "open")
			service.waitConnected(t, 1)
			onlyY()

			pcA.stopService()
			pcA.startService(t)
			onlyY()
			app.close()

			pcA.click(t, eva, "room-off", y)
			pcA.dial(t).waitConnected(t, 0)
			pcB.waitStatuses(t, gil, "eva-"+user, map[string]string{x: "switched off", y: "switched off"})

			pcA.click(t, eva, "room-on", x)
			pcA.click(t, eva, "room-on", y)
			everywhere()
			pcB.waitStatuses(t, gil, "eva-"+user, map[string]string{x: "online", y: "online"})
		})
	}
}

// waitStatuses waits until account's app shows the member with nickname in each room, by id, with
// the status in want.
func (p *pc) waitStatuses(t *testing.T, account *client, nickname string, want map[string]string) {
	t.Helper()
	var shown string
	if err := waitFor(func() bool {
		shown = p.click(t, account, "rooms").out.String()
		for id, status := range want {
			if !strings.Contains(shown, id+" "+nickname+" "+status+"\n") {
				return false
			}
		}
		return true
	}); err != nil {
		t.Fatalf("pc %d never saw %s as %v:\n%s", p.n, nickname, want, shown)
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
