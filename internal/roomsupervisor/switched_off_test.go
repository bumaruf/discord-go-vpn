package roomsupervisor

import (
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
)

// twoRooms is an account in X (10.20.7.0/24) and Y (10.20.9.0/24), at .1 in both, with bia at .3.
func twoRooms() *fakeAPI {
	api := newFakeAPI()
	for id, prefix := range map[string]string{"x": "10.20.7.", "y": "10.20.9."} {
		api.rooms = append(api.rooms, apiclient.Room{ID: id, Subnet: prefix + "0/24", Members: []apiclient.Member{
			{Nickname: "eu", Address: prefix + "1"}, {Nickname: "bia", Address: prefix + "3"},
		}})
	}
	slices.SortFunc(api.rooms, func(a, b apiclient.Room) int {
		return netip.MustParsePrefix(a.Subnet).Compare(netip.MustParsePrefix(b.Subnet))
	})
	return api
}

const biaInBothRooms = `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3","10.20.9.3"],"endpoint":"198.51.100.7:40000"}]}`

// waitAddresses waits until the interface holds exactly these addresses in rooms.
func (h *harness) waitAddresses(t *testing.T, want ...string) {
	t.Helper()
	h.waitStatus(t, func(st Status) bool {
		got := []string{}
		for _, a := range st.Addresses {
			got = append(got, a.String())
		}
		return st.State == StateConnected && slices.Equal(got, want)
	})
}

// touches says whether anything of cfg is in the network.
func touches(cfg rooms.Config, network string) bool {
	prefix := netip.MustParsePrefix(network)
	all := slices.Clone(cfg.Addresses)
	for _, p := range cfg.Peers {
		if p.PublicKey == serverKey {
			all = append(all, p.AllowedIPs...)
		}
		for _, a := range p.Members {
			all = append(all, netip.PrefixFrom(a, a.BitLen()))
		}
	}
	return slices.ContainsFunc(all, prefix.Overlaps)
}

// everTouched says whether any config the interface got had anything in the network.
func (i *fakeIface) everTouched(network string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return slices.ContainsFunc(i.configs, func(c rooms.Config) bool { return touches(c, network) })
}

func (i *fakeIface) directory() rooms.Directory {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.dir
}

func (h *harness) shakeHands(iface *fakeIface, keys ...string) {
	iface.mu.Lock()
	iface.handshakes = map[string]rooms.Handshake{}
	for _, key := range keys {
		iface.handshakes[key] = rooms.Handshake{At: time.Now()}
	}
	iface.mu.Unlock()
	h.tick(2)
}

// tick has the paths looked at that many times. Reading a member's answer takes two: the first asks.
func (h *harness) tick(times int) {
	for range times {
		h.ticks <- time.Time{}
	}
}

func TestTurningARoomOffIsLocalFirst(t *testing.T) {
	api := twoRooms()
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	iface := <-h.ifaces
	waitFor(t, func() bool { return len(iface.directory().Rooms) == 2 })
	api.events <- event{name: apiclient.EventPeers, data: biaInBothRooms}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.sup.SetPair(pairFor(pairKey))
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), pairKey); return ok })
	h.shakeHands(iface, biaKey, pairKey)
	waitFor(t, func() bool { p, _ := peerOf(iface.last(), pairKey); return p.Direct })
	pairBefore, _ := peerOf(iface.last(), pairKey)

	// A renewal the server is slow to answer doesn't hold the cut either.
	gate := make(chan struct{})
	api.mu.Lock()
	api.renewGate = gate
	api.mu.Unlock()
	h.sup.Refresh()
	<-api.renewSeen
	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")

	cfg := iface.last()
	if touches(cfg, "10.20.7.0/24") {
		t.Errorf("the interface still has something in the room turned off: %+v", cfg)
	}
	relay, _ := peerOf(cfg, serverKey)
	direct, _ := peerOf(cfg, biaKey)
	if !slices.Equal(relay.AllowedIPs, []netip.Prefix{netip.MustParsePrefix("10.20.9.0/24")}) ||
		!direct.Direct || !slices.Equal(direct.Members, []netip.Addr{netip.MustParseAddr("10.20.9.3")}) {
		t.Errorf("the other room's peers = %+v and %+v", relay, direct)
	}
	if pair, _ := peerOf(cfg, pairKey); !slices.Equal(pair.Members, pairBefore.Members) || pair.Endpoint != pairBefore.Endpoint ||
		!slices.Contains(cfg.Addresses, netip.MustParsePrefix("10.20.0.2/32")) {
		t.Errorf("the transfer's pair changed: %+v in %v", pair, cfg.Addresses)
	}
	waitFor(t, func() bool {
		d := iface.directory()
		return len(d.Rooms) == 1 && d.Rooms[0].Self.String() == "10.20.9.1"
	})
	if st := h.sup.current(); !slices.Equal(st.SwitchedOff, []string{"x"}) {
		t.Errorf("status says %v is off", st.SwitchedOff)
	}

	// The slow answer brings the room back; it stays off, and the server is told right after.
	close(gate)
	if req := <-api.renewSeen; !slices.Equal(req.SwitchedOff, []string{"x"}) {
		t.Errorf("the server was told %v", req.SwitchedOff)
	}
	if touches(iface.last(), "10.20.7.0/24") {
		t.Error("a late answer turned the room back on")
	}

	h.sup.SelectRooms(nil)
	if req := <-api.renewSeen; req.SwitchedOff == nil || len(req.SwitchedOff) != 0 {
		t.Errorf("turning every room on sent %#v, want an empty list", req.SwitchedOff)
	}
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })
	if len(h.ifaces) != 0 || api.connects != 1 {
		t.Errorf("%d interfaces more and %d connections, want the same ones", len(h.ifaces), api.connects)
	}
}

func TestARoomMateOnlyInTheRoomTurnedOffLosesItsPeer(t *testing.T) {
	api := twoRooms()
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	iface := <-h.ifaces
	waitFor(t, func() bool { return len(iface.directory().Rooms) == 2 })
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })

	h.sup.SelectRooms([]string{"x"})
	st := h.waitStatus(t, func(st Status) bool { return len(st.Addresses) == 1 })
	if _, ok := peerOf(iface.last(), biaKey); ok || len(st.Paths) != 0 {
		t.Errorf("bia is still a peer (%v) or direct (%v)", ok, st.Paths)
	}
}

func TestAPairOutlivesTheRoomItSharesAPeerWith(t *testing.T) {
	api := twoRooms()
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	iface := <-h.ifaces
	waitFor(t, func() bool { return len(iface.directory().Rooms) == 2 })
	api.events <- event{name: apiclient.EventPeers, data: `{"peers":[{"account_id":"bia","pubkey":"` + biaKey + `","addresses":["10.20.7.3"],"endpoint":"198.51.100.7:40000"}]}`}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.sup.SetPair(pairFor(biaKey))
	waitFor(t, func() bool { p, _ := peerOf(iface.last(), biaKey); return p.Direct && len(p.Members) == 2 })

	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")
	p, _ := peerOf(iface.last(), biaKey)
	if p.Endpoint != "198.51.100.7:40000" || !slices.Equal(p.Members, []netip.Addr{netip.MustParseAddr("10.20.0.3")}) {
		t.Errorf("the pair's peer = %+v", p)
	}
}

// The first read of the rooms failed, so the list has to be read again to tell them apart.
func TestTurningARoomOffWithoutTheListKeepsTheOther(t *testing.T) {
	api := twoRooms()
	api.roomsErr = errors.New("sem resposta")
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	waitFor(t, func() bool { return api.listsRead() > 0 })
	api.mu.Lock()
	api.roomsErr = nil
	api.renewErr = &apiclient.Error{Status: http.StatusServiceUnavailable}
	api.mu.Unlock()
	go func() {
		for range api.renewSeen {
			continue
		}
	}()
	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")
}

func TestASelectionTheServerDidNotTakeIsSentAgainSoon(t *testing.T) {
	api := twoRooms()
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	api.mu.Lock()
	api.renewErr = &apiclient.Error{Status: http.StatusServiceUnavailable}
	api.mu.Unlock()
	h.sup.SelectRooms([]string{"x"})
	for range 2 {
		if req := <-api.renewSeen; !slices.Equal(req.SwitchedOff, []string{"x"}) {
			t.Fatalf("the server was told %v", req.SwitchedOff)
		}
	}
	h.mu.Lock()
	if slices.Max(h.short) > 5*time.Second {
		t.Errorf("waited %v to tell the server again", h.short)
	}
	h.mu.Unlock()
	api.mu.Lock()
	api.renewErr = nil
	api.mu.Unlock()
	waitFor(t, func() bool {
		for len(api.renewSeen) > 0 {
			<-api.renewSeen
		}
		api.mu.Lock()
		defer api.mu.Unlock()
		return slices.Equal(api.selection, []string{"x"})
	})
	h.waitAddresses(t, "10.20.9.1/24")
}

// The server may have taken a selection whose answer never came, so going back to the one before
// has to be told too.
func TestASelectionUndoneWhileItsAnswerIsLostIsTold(t *testing.T) {
	api := twoRooms()
	h := start(t, api)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	gate := make(chan struct{})
	api.mu.Lock()
	api.renewGate = gate
	api.renewErr = errors.New("sem resposta")
	api.mu.Unlock()
	h.sup.SelectRooms([]string{"x"})
	<-api.renewSeen
	h.sup.SelectRooms(nil)
	h.waitAddresses(t, "10.20.7.1/24", "10.20.9.1/24")
	close(gate)
	select {
	case req := <-api.renewSeen:
		if len(req.SwitchedOff) != 0 {
			t.Errorf("the server was told %v", req.SwitchedOff)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server was never told the room is on again")
	}
}

func TestTheSelectionOutlivesAReconnection(t *testing.T) {
	api := twoRooms()
	h := start(t, api, "y")
	h.waitAddresses(t, "10.20.7.1/24")
	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")

	close((<-h.ifaces).down)
	second := <-h.ifaces
	waitFor(t, func() bool { return second.everTouched("10.20.9.0/24") })
	if second.everTouched("10.20.7.0/24") {
		t.Error("the new interface had the room turned off for a moment")
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.connected) != 2 || !slices.Equal(api.connected[0], []string{"y"}) || !slices.Equal(api.connected[1], []string{"x"}) {
		t.Errorf("connected with %v", api.connected)
	}
}

func TestAServerThatIgnoresTheSelectionNeverPutsTheRoomOn(t *testing.T) {
	api := twoRooms()
	api.ignoresSelection = true
	api.roomsErr = errors.New("sem resposta")
	h := start(t, api, "x")
	iface := <-h.ifaces
	h.waitState(t, StateConnected)
	// Until the list says which addresses are of the room turned off, neither goes on.
	h.waitAddresses(t)
	api.mu.Lock()
	api.roomsErr = nil
	api.mu.Unlock()
	h.waitAddresses(t, "10.20.9.1/24")

	api.events <- event{name: apiclient.EventPeers, data: biaInBothRooms}
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), biaKey); return ok })
	h.shakeHands(iface, biaKey)
	h.waitStatus(t, func(st Status) bool { return st.Paths["bia"].Direct() })
	h.elapse(t, renewEvery)
	<-api.renewSeen
	h.sup.SelectRooms([]string{"x", "y"})
	h.waitAddresses(t)
	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")
	if iface.everTouched("10.20.7.0/24") {
		t.Error("the room turned off reached the interface")
	}
}

// displace makes the server say another device took the connection.
func displace(t *testing.T, h *harness) {
	t.Helper()
	h.api.mu.Lock()
	h.api.renewErr = &apiclient.Error{Status: http.StatusGone}
	h.api.mu.Unlock()
	h.api.events <- event{name: apiclient.EventRooms, data: "{}"}
	<-h.api.renewSeen
	h.waitState(t, StateRetrying)
	h.api.mu.Lock()
	h.api.renewErr = nil
	h.api.mu.Unlock()
}

func (f *fakeAPI) listsRead() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lists
}

func (f *fakeAPI) connections() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connects
}

func TestADisplacedDeviceWaitsBeforeTakingTheConnectionBack(t *testing.T) {
	for name, end := range map[string]func(h *harness){
		"the wait ends":          func(h *harness) { h.elapse(t, takenOverWait) },
		"the person selects":     func(h *harness) { h.sup.SelectRooms([]string{"x"}) },
		"the person asks for it": func(h *harness) { h.sup.Refresh() },
	} {
		t.Run(name, func(t *testing.T) {
			h := start(t, twoRooms())
			h.waitState(t, StateConnected)
			displace(t, h)
			time.Sleep(50 * time.Millisecond)
			if n := h.api.connections(); n != 1 {
				t.Fatalf("connected %d times without waiting", n)
			}
			end(h)
			waitFor(t, func() bool { return h.api.connections() == 2 })
		})
	}
}

func TestAConnectionThatExpiredWhileAsleepComesBackAtOnce(t *testing.T) {
	h := start(t, twoRooms())
	// The session reads the list once it has noted when it connected.
	waitFor(t, func() bool { return h.api.listsRead() > 0 })
	h.mu.Lock()
	h.asleep = time.Hour
	h.mu.Unlock()
	h.api.mu.Lock()
	h.api.renewErr = &apiclient.Error{Status: http.StatusGone}
	h.api.mu.Unlock()
	h.elapse(t, renewEvery)
	waitFor(t, func() bool { return h.api.connections() == 2 })
}

func TestTheLANKeepsItsBroadcastsUnlessARoomIsOn(t *testing.T) {
	api := twoRooms()
	h := start(t, api, "x", "y")
	h.waitAddresses(t)
	iface := <-h.ifaces
	takes := func(want bool, when string) {
		t.Helper()
		if got := iface.last().TakesBroadcasts(); got != want {
			t.Errorf("%s: takes the broadcasts = %v", when, got)
		}
	}
	takes(false, "every room off")

	h.sup.SetPair(pairFor(pairKey))
	waitFor(t, func() bool { _, ok := peerOf(iface.last(), pairKey); return ok })
	takes(false, "a transfer with every room off")

	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")
	takes(true, "one room on")

	h.sup.SelectRooms([]string{"x", "y"})
	h.waitAddresses(t)
	takes(false, "every room off again")
	if len(h.ifaces) != 0 || api.connections() != 1 {
		t.Errorf("%d interfaces more and %d connections, want the same ones", len(h.ifaces), api.connections())
	}

	close(iface.down)
	iface = <-h.ifaces
	waitFor(t, func() bool {
		iface.mu.Lock()
		defer iface.mu.Unlock()
		return len(iface.configs) > 0
	})
	takes(false, "reconnected with every room off")

	h.sup.SelectRooms([]string{"x"})
	h.waitAddresses(t, "10.20.9.1/24")
	close(iface.down)
	iface = <-h.ifaces
	waitFor(t, func() bool { return iface.everTouched("10.20.9.0/24") })
	takes(true, "reconnected with a room on")
}

func TestAnAccountWithoutRoomsLeavesTheLANItsBroadcasts(t *testing.T) {
	api := newFakeAPI()
	api.rooms = []apiclient.Room{}
	h := start(t, api)
	h.waitAddresses(t)
	if (<-h.ifaces).last().TakesBroadcasts() {
		t.Error("takes the broadcasts with no room")
	}
}

func TestTheDirectoryKeepsWhoseNameIsTaken(t *testing.T) {
	list := []apiclient.Room{{ID: "x", Subnet: "10.20.7.0/24", Members: []apiclient.Member{
		{Nickname: "Rafa", Address: "10.20.7.1"}, {Nickname: "rafa", Address: "10.20.7.2", NameTaken: true},
	}}}
	d := directory(list, []netip.Prefix{netip.MustParsePrefix("10.20.7.1/24")})
	if members := d.Rooms[0].Members; members[0].NameTaken || !members[1].NameTaken {
		t.Errorf("members = %+v", members)
	}
}
