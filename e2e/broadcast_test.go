//go:build e2e

package e2e

import (
	"fmt"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// shoutTimeout is how long one broadcast has to arrive before another is sent.
const shoutTimeout = 2 * time.Second

// TestBroadcastsLeaveTheLANOnlyWhileARoomIsOn follows a game's LAN discovery from pc A: it reaches
// A's own LAN (the root namespace, across the veth) with no room on, and the room-mate with one on.
func TestBroadcastsLeaveTheLANOnlyWhileARoomIsOn(t *testing.T) {
	hugo, iris := signUpOn(t, roomsAPI, "hugo@e2e.test"), signUpOn(t, roomsAPI, "iris@e2e.test")
	pcA, pcB := startPC(t, 1), startPC(t, 2)
	lan := startCmd(t, exec.Command(filepath.Join(env.bin, "probe"), "hear", "0.0.0.0:7001"))
	_, mate := pcB.start(t, filepath.Join(env.bin, "probe"), "hear", "0.0.0.0:7001")
	for name, out := range map[string]*syncBuffer{"the LAN": lan, "pc 2": mate} {
		if err := waitFor(func() bool { return strings.Contains(out.String(), "listening") }); err != nil {
			t.Fatalf("%s never listened: %s", name, out.String())
		}
	}

	shouts := 0
	// arrives shouts until want hears one, and checks that not even an earlier one got to other.
	arrives := func(when string, want, other *syncBuffer) {
		t.Helper()
		first := shouts + 1
		if err := waitFor(func() bool {
			shouts++
			text := fmt.Sprintf("shout-%d.", shouts)
			runCmd(t, "ip", "netns", "exec", pcA.netns, filepath.Join(env.bin, "probe"), "shout", "255.255.255.255:7001", text)
			return waitUntil(shoutTimeout, func() bool { return strings.Contains(want.String(), text) }) == nil
		}); err != nil {
			t.Fatalf("%s: the broadcast never arrived", when)
		}
		for n := first; n <= shouts; n++ {
			if strings.Contains(other.String(), fmt.Sprintf("shout-%d.", n)) {
				t.Fatalf("%s: the broadcast went to the wrong network", when)
			}
		}
	}

	appA, appB := pcA.roomsUp(t, hugo.sessionToken(t)), pcB.roomsUp(t, iris.sessionToken(t))
	appA.waitConnected(t, 0)
	appB.waitConnected(t, 0)
	arrives("an account without rooms", lan, mate)

	joinRoom(t, hugo, iris)
	for _, app := range []*controlClient{appA, appB} {
		app.send(t, control.Request{Op: control.OpRoomsRefresh})
	}
	var id string
	for id = range addressesByRoom(t, appA.waitConnected(t, 1)) {
	}
	appB.waitConnected(t, 1)
	arrives("a room on", mate, lan)

	appA.send(t, control.Request{Op: control.OpRoomsSelect, SwitchedOff: []string{id}})
	appA.waitConnected(t, 0)
	arrives("the room off", lan, mate)

	pair := roomsupervisor.Pair{
		ID: "e2e", PublicKey: newPublicKey(t), Endpoints: []string{pcAddr(2) + ":9"},
		Address: netip.MustParseAddr("10.20.0.2"), PeerAddress: netip.MustParseAddr("10.20.0.3"),
	}
	appA.send(t, control.Request{Op: control.OpPairSet, Pair: &pair})
	if err := waitFor(func() bool {
		return strings.Contains(pcA.ip(t, "addr", "show", "dev", "shade0"), "10.20.0.2/32")
	}); err != nil {
		t.Fatal("the pair never got on the interface")
	}
	arrives("a transfer with the room off", lan, mate)
	// Its last address went with the room, and the kernel takes the routes along.
	if route := pcA.ip(t, "route", "get", "10.20.0.3"); !strings.Contains(route, "dev shade0") {
		t.Errorf("the transfer's peer is routed by %s", route)
	}

	appA.send(t, control.Request{Op: control.OpRoomsSelect})
	appA.waitConnected(t, 1)
	arrives("the room on again", mate, lan)

	pcA.stopService()
	arrives("the service stopped", lan, mate)
}

func newPublicKey(t *testing.T) string {
	t.Helper()
	_, pub, err := wg.NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	return pub
}
