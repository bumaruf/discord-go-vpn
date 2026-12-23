package rooms

import (
	"net/netip"
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)

func bia() Member {
	return Member{
		PublicKey:    key(2),
		Addresses:    []netip.Addr{netip.MustParseAddr("10.20.7.3"), netip.MustParseAddr("10.20.9.2")},
		Endpoints:    []string{"192.168.0.11:40000", "198.51.100.7:40000"},
		LANEndpoints: []string{"192.168.0.11:40000"},
	}
}

// atHome is a PC on 192.168.0.0/24 alone.
func atHome(a netip.Addr) bool { return netip.MustParsePrefix("192.168.0.0/24").Contains(a) }

// friend is bia's device as this one sees it, on a clock the test moves.
type friend struct {
	t   *testing.T
	p   *Paths
	now time.Time
	// endpoint is where it answers from; empty before any handshake.
	endpoint  string
	shookAt   time.Time
	heard     Heard
	probes    int
	inFlight  []Probe
	mute      bool // our packets don't reach it, or it never learned to answer
	asks      bool // its own probes arrive
	sends     bool // its traffic arrives
	receives  bool // we have traffic for it
	oneProbeN int  // it answers one probe in so many, when set
	bytes     uint64
}

const tick = 500 * time.Millisecond

func meet(t *testing.T) *friend {
	f := &friend{t: t, p: NewPaths(atHome), now: t0}
	f.p.spread = func() time.Duration { return 0 }
	f.p.SetMembers([]Member{bia()}, t0)
	return f
}

func (f *friend) shake(endpoint string) { f.endpoint, f.shookAt = endpoint, f.now }

// tick is what the supervisor does at each one, and the answers that come before the next.
func (f *friend) tick() {
	if f.asks {
		f.heard.Asked++
	}
	if f.sends {
		f.heard.Received++
	}
	if f.receives {
		f.heard.Sent++
	}
	for _, p := range f.inFlight {
		if !f.mute && (f.oneProbeN == 0 || p.ID%uint64(f.oneProbeN) == 0) {
			f.heard.Answered = p.ID
		}
	}
	var handshakes map[string]Handshake
	if f.endpoint != "" {
		handshakes = map[string]Handshake{key(2): {At: f.shookAt, Endpoint: f.endpoint, Received: f.bytes}}
	}
	f.p.Update(handshakes, map[netip.Addr]Heard{bia().Addresses[0]: f.heard}, f.now)
	f.inFlight = f.p.Probes(f.now)
	f.probes += len(f.inFlight)
	f.now = f.now.Add(tick)
}

func (f *friend) run(d time.Duration) {
	for end := f.now.Add(d); f.now.Before(end); {
		f.tick()
		// A live session shakes hands again every 2 minutes.
		if f.endpoint != "" && !f.mute && f.now.Sub(f.shookAt) >= 2*time.Minute {
			f.shookAt = f.now
		}
	}
}

func (f *friend) direct() bool { return f.p.Peers()[0].Direct }

// until runs up to limit for the path to be direct or not, and says how long it took.
func (f *friend) until(direct bool, limit time.Duration) time.Duration {
	f.t.Helper()
	start := f.now
	for f.direct() != direct {
		if f.now.Sub(start) > limit {
			f.t.Fatalf("direct = %v after %s", !direct, limit)
		}
		f.run(tick)
	}
	return f.now.Sub(start)
}

// meetDirect is a friend already reached directly at its public address.
func meetDirect(t *testing.T) *friend {
	f := meet(t)
	f.shake("198.51.100.7:40000")
	f.until(true, 2*time.Second)
	return f
}

func TestUndecidedMembersCycleTheirCandidates(t *testing.T) {
	f := meet(t)
	candidate := func() string { return f.p.Peers()[0].Endpoint }
	f.tick()
	if got := f.p.Peers(); len(got) != 1 || got[0].Endpoint != "192.168.0.11:40000" || got[0].Direct {
		t.Fatalf("first peers = %+v", got)
	}
	f.run(candidateTime - tick)
	if candidate() != "192.168.0.11:40000" {
		t.Fatal("moved on before the candidate had its time")
	}
	f.tick()
	if candidate() != "198.51.100.7:40000" {
		t.Fatalf("second candidate = %+v", candidate())
	}
	f.run(candidateTime)
	if candidate() != "192.168.0.11:40000" {
		t.Fatal("candidates don't wrap around")
	}
	if f.probes != 0 {
		t.Errorf("%d probes to a member with no session", f.probes)
	}
}

func TestATurnWithoutASessionStartsTheHandshakeOver(t *testing.T) {
	restarts := func(f *friend) int { return f.p.Peers()[0].Restarts }
	f := meet(t)
	// WireGuard's own retry comes up to 5.33 s after the first.
	f.run(5500 * time.Millisecond)
	if got := restarts(f); got != 0 {
		t.Fatal("started over before WireGuard's retry")
	}
	f.run(3*candidateTime + tick - 5500*time.Millisecond)
	if got := restarts(f); got != 3 {
		t.Errorf("%d handshakes started over in 3 turns", got)
	}

	// An only candidate has turns too: its handshakes may have crossed the member's.
	only := meet(t)
	alone := bia()
	alone.Endpoints = alone.Endpoints[1:]
	only.p.SetMembers([]Member{alone}, t0)
	before := restarts(only)
	only.run(3*candidateTime + tick)
	if got := restarts(only) - before; got != 3 {
		t.Errorf("%d handshakes started over in 3 turns of an only candidate", got)
	}

	// One that leaves the list hands its turn to another, with a handshake too.
	f = meet(t)
	moved := bia()
	moved.Endpoints = []string{"192.168.0.99:40000", "198.51.100.7:40000"}
	f.p.SetMembers([]Member{moved}, f.now)
	if got := restarts(f); got != 1 {
		t.Errorf("%d handshakes started over for a new address", got)
	}

	// The member may not have the session this device sees, but a quiet v1 client shows only with
	// its keepalive, every 25 s.
	f = meet(t)
	f.mute = true
	f.shake("198.51.100.7:40000")
	f.run(keepaliveSeconds*time.Second + speakAfter)
	if got := restarts(f); got != 0 {
		t.Errorf("a young session started over %d times", got)
	}
	f.run(2 * candidateTime)
	if restarts(f) == 0 {
		t.Error("a session that never brought an answer was kept")
	}
}

func TestALostPathKeepsItsSession(t *testing.T) {
	f := meetDirect(t)
	f.mute = true
	f.until(false, 10*time.Second)
	f.run(time.Minute)
	if got := f.p.Peers()[0].Restarts; got != 0 {
		t.Errorf("the handshake started over %d times on a path that comes back by itself", got)
	}
}

func TestEachTurnLastsSomethingElse(t *testing.T) {
	p := NewPaths(atHome)
	drawn := map[time.Duration]bool{}
	for range 100 {
		d := p.spread()
		if d < 0 || d >= candidateSpread {
			t.Fatalf("a turn lasts %s more", d)
		}
		drawn[d] = true
	}
	if len(drawn) < 2 {
		t.Error("every turn lasts the same")
	}
}

func TestAnAnsweredProbeMakesThePathDirect(t *testing.T) {
	f := meet(t)
	f.mute = true
	f.shake("192.168.0.11:40000")
	f.run(4 * time.Second)
	if f.direct() {
		t.Fatal("a handshake alone made the path direct")
	}
	f.mute = false
	f.until(true, 2*tick)
	peer := f.p.Peers()[0]
	want := []string{"10.21.7.3/32", "10.19.7.3/32", "10.21.9.2/32", "10.19.9.2/32"}
	for i, ip := range peer.AllowedIPs {
		if ip.String() != want[i] {
			t.Errorf("allowed IPs = %v, want %v", peer.AllowedIPs, want)
			break
		}
	}
	if d := f.p.Direct(); len(d) != 1 || d[0] != key(2) || len(peer.Members) != 2 {
		t.Fatalf("Direct = %v, peer = %+v", d, peer)
	}
}

func TestADeadPathGoesToTheRelayInSeconds(t *testing.T) {
	for name, c := range map[string]struct {
		traffic, asks bool
		before, limit time.Duration
	}{
		"in the middle of a game":                     {true, false, 20 * time.Second, 3500 * time.Millisecond},
		"when only our side stops arriving":           {true, true, 20 * time.Second, 3500 * time.Millisecond},
		"right after a quiet time, with a new packet": {false, false, time.Minute, 7500 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			// Whenever between two probes it dies.
			for phase := range 10 {
				f := meetDirect(t)
				f.receives, f.sends = c.traffic, c.traffic
				f.run(c.before + time.Duration(phase)*tick)
				f.mute, f.sends = true, c.traffic && c.asks
				f.asks = c.asks
				if took := f.until(false, time.Minute); took > c.limit {
					t.Errorf("took %s, want up to %s", took, c.limit)
				}
				if kind := f.p.Kinds()[key(2)]; kind != PathTrying {
					t.Errorf("kind = %q, want %q", kind, PathTrying)
				}
			}
		})
	}
}

func TestTrafficOnAQuietDeadPathFindsOutFast(t *testing.T) {
	f := meetDirect(t)
	f.run(time.Minute)
	f.mute, f.receives = true, true
	if took := f.until(false, time.Minute); took > 3500*time.Millisecond {
		t.Errorf("took %s from the first packet", took)
	}
}

func TestAPathThatWorksStaysDirect(t *testing.T) {
	for name, set := range map[string]func(*friend){
		"idle":                         func(*friend) {},
		"in use":                       func(f *friend) { f.sends, f.receives = true, true },
		"losing two probes in three":   func(f *friend) { f.sends, f.receives, f.oneProbeN = true, true, 3 },
		"never answering, but sending": func(f *friend) { f.sends, f.receives, f.mute = true, true, true },
	} {
		t.Run(name, func(t *testing.T) {
			f := meetDirect(t)
			set(f)
			for range 2 * 60 * 2 {
				f.tick()
				if !f.direct() {
					t.Fatalf("left the direct path after %s", f.now.Sub(t0))
				}
			}
		})
	}
}

func TestADirectPathComesBackOnceProvenAndWaitsLongerEachTime(t *testing.T) {
	f := meetDirect(t)
	f.sends, f.receives = true, true
	for _, want := range []time.Duration{5, 10, 20, 40, 80, 160, 300, 300} {
		want *= time.Second
		f.mute, f.sends = true, false
		f.until(false, 5*time.Second)
		f.run(20 * time.Second)
		if f.direct() {
			t.Fatal("came back while dead")
		}
		f.mute, f.sends = false, true
		f.shake(f.endpoint)
		if took := f.until(true, 6*time.Minute); took < want || took > want+3*time.Second {
			t.Errorf("came back after %s, want about %s", took, want)
		}
	}
	f.run(steadyFor)
	f.mute, f.sends = true, false
	f.until(false, 5*time.Second)
	f.mute, f.sends = false, true
	if took := f.until(true, time.Minute); took > provenAfter+3*time.Second {
		t.Errorf("after lasting, came back only in %s", took)
	}
}

func TestAPathThatStopsAnsweringWhileProvenStartsOver(t *testing.T) {
	f := meetDirect(t)
	f.mute = true
	f.until(false, 10*time.Second)
	f.mute = false
	f.run(provenAfter - 2*time.Second)
	f.mute = true
	f.run(lostAfter + time.Second)
	f.mute = false
	if took := f.until(true, time.Minute); took < provenAfter {
		t.Errorf("came back %s after the interruption, want the whole wait again", took)
	}
}

func TestWakingUpDoesNotCountAsAFailure(t *testing.T) {
	f := meetDirect(t)
	f.receives = true
	f.run(3 * time.Second)
	f.mute = true
	f.tick() // a probe nobody answered before the lid closed
	f.mute = false
	f.now = f.now.Add(2 * time.Minute)
	f.run(5 * time.Second)
	if !f.direct() {
		t.Fatal("waking up took the path away")
	}
	f.now = f.now.Add(2 * time.Minute)
	f.mute = true
	if took := f.until(false, time.Minute); took > 3*time.Second {
		t.Errorf("a path that died meanwhile took %s", took)
	}
}

// Linux's clock stops while the PC sleeps, but not the time of WireGuard's handshake.
func TestALongSleepIsNoFailureOfThePath(t *testing.T) {
	f := meetDirect(t)
	f.shookAt = f.shookAt.Add(-time.Hour)
	f.run(2*probeIdleEvery + tick)
	if !f.direct() {
		t.Fatal("a path that answers was dropped for an old handshake")
	}
	f.mute = true
	f.run(20 * time.Second)
	if f.direct() {
		t.Fatal("no session, no answers, yet direct")
	}
	f = meetDirect(t)
	f.now = f.now.Add(time.Hour)
	f.mute = true
	f.tick()
	if f.direct() {
		t.Fatal("direct with no session")
	}
	f.probes = 0
	f.run(probeIdleEvery + tick)
	if f.probes == 0 {
		t.Fatal("no probe to bring the session back")
	}
	f.mute = false
	f.shake(f.endpoint)
	if took := f.until(true, 10*time.Second); took > 2*time.Second {
		t.Errorf("back after %s, want no wait", took)
	}
}

func TestProofIsLostWithTheSession(t *testing.T) {
	f := meetDirect(t)
	f.mute = true
	f.until(false, 10*time.Second)
	f.mute = false
	f.run(2 * time.Second)
	f.mute = true
	f.now = f.now.Add(time.Hour)
	first := f.p.Peers()[0].Endpoint
	f.tick()
	if f.p.Peers()[0].Endpoint == first {
		t.Error("stuck on the candidate it was proving")
	}
	f.shake(f.endpoint)
	f.run(4 * tick)
	if f.direct() {
		t.Error("direct with no answer in the new session")
	}
}

func TestAMemberOnV1IsReachedAsItExpects(t *testing.T) {
	f := meet(t)
	f.mute = true
	f.shake("198.51.100.7:40000")
	f.bytes = 148 + 92
	f.run(4 * time.Second)
	if f.direct() {
		t.Fatal("a handshake alone made it a v1 client")
	}
	f.bytes += 32 // a keepalive
	f.until(true, speakAfter+2*tick)
	peer := f.p.Peers()[0]
	if !peer.Plain || !slices.Contains(peer.AllowedIPs, netip.MustParsePrefix("10.20.7.3/32")) {
		t.Errorf("peer = %+v, want its room addresses on it", peer)
	}
	f.run(time.Minute)
	if !f.direct() {
		t.Error("left v1's path for its silence")
	}
	f.now = f.now.Add(directFor)
	f.tick()
	if peer := f.p.Peers()[0]; peer.Direct || peer.Plain {
		t.Errorf("with the handshake too old, peer = %+v", peer)
	}

	// The same bytes from a client that probes.
	f = meet(t)
	f.mute, f.asks = true, true
	f.shake("198.51.100.7:40000")
	for range 60 {
		f.bytes += 32
		f.tick()
	}
	if f.direct() {
		t.Error("took a v2 client that can't hear us for v1")
	}
}

func TestOnlyHandshakes(t *testing.T) {
	for n, want := range map[uint64]bool{92: true, 148: true, 240: true, 332: true, 32: false, 124: false, 180: false, 1452: false, 92 * 400: false} {
		if got := onlyHandshakes(n); got != want {
			t.Errorf("onlyHandshakes(%d) = %v", n, got)
		}
	}
}

func TestProbesAreFewAndRarerWhenIdle(t *testing.T) {
	f := meetDirect(t)
	f.receives = true
	f.run(5 * time.Second)
	f.probes = 0
	f.run(time.Minute)
	if f.probes < 55 || f.probes > 62 {
		t.Errorf("%d probes in a minute of traffic, want one a second", f.probes)
	}
	f.receives = false
	f.run(idleAfter + probeIdleEvery)
	f.probes = 0
	f.run(time.Minute)
	if f.probes < 11 || f.probes > 13 {
		t.Errorf("%d probes in an idle minute, want one every 5 s", f.probes)
	}
	f.mute = true
	f.until(false, 10*time.Second)
	f.shake(f.endpoint)
	f.probes = 0
	f.run(time.Minute)
	if f.probes > 62 {
		t.Errorf("%d probes in a minute on a dead path, want one a second", f.probes)
	}
}

func TestADirectMemberKeepsItsEndpointWhenTheCandidatesChange(t *testing.T) {
	f := meet(t)
	m := bia()
	f.run(candidateTime + tick)
	f.shake("198.51.100.7:40000")
	f.until(true, 2*time.Second)

	for _, endpoints := range [][]string{{"192.168.0.11:40000"}, {"198.51.100.7:40000", "192.168.0.11:40000"}} {
		m.Endpoints = endpoints
		f.p.SetMembers([]Member{m}, f.now)
		if got := f.p.Peers()[0]; got.Endpoint != "198.51.100.7:40000" || !got.Direct {
			t.Errorf("with the candidates %v, the direct peer = %+v", endpoints, got)
		}
	}
}

func TestACandidateStillListedKeepsItsTurnWhenTheOthersChange(t *testing.T) {
	f := meet(t)
	m := bia()
	f.run(candidateTime + tick)
	m.Endpoints = []string{"192.168.0.99:40000", "198.51.100.7:40000"}
	f.p.SetMembers([]Member{m}, f.now)
	if got := f.p.Peers()[0].Endpoint; got != "198.51.100.7:40000" {
		t.Errorf("moved to %s before the public address had its time", got)
	}
	m.Endpoints = []string{"192.168.0.99:40000", "198.51.100.8:40000"}
	f.p.SetMembers([]Member{m}, f.now)
	if got := f.p.Peers()[0].Endpoint; got != "192.168.0.99:40000" {
		t.Errorf("with its candidate gone, tries %s, want the first of the new ones", got)
	}
}

func TestMembersWithoutEndpointsGetNoPeer(t *testing.T) {
	p := NewPaths(atHome)
	m := bia()
	m.Endpoints = nil
	p.SetMembers([]Member{m}, t0)
	if len(p.Peers()) != 0 {
		t.Fatal("a member with no endpoint got a direct peer")
	}
}

func TestSetMembersKeepsState(t *testing.T) {
	f := meetDirect(t)
	f.p.SetMembers([]Member{bia()}, f.now)
	if len(f.p.Direct()) != 1 {
		t.Fatal("refreshing the list dropped a direct path")
	}
	f.p.SetMembers(nil, f.now)
	if len(f.p.Peers()) != 0 {
		t.Fatal("a member that left kept its peer")
	}
}

func TestADirectPathIsLocalOnlyWhenItStaysOnANetworkOfBoth(t *testing.T) {
	away := func(netip.Addr) bool { return false }
	for name, c := range map[string]struct {
		endpoint string
		onLAN    func(netip.Addr) bool
		want     PathKind
	}{
		"its address at home":                          {"192.168.0.11:40000", atHome, PathLAN},
		"its public address":                           {"198.51.100.7:40000", atHome, PathInternet},
		"our router's public address, both behind it":  {"203.0.113.9:40000", atHome, PathInternet},
		"our router's own address, coming back in":     {"192.168.0.1:40000", atHome, PathInternet},
		"its private address, through a VPN or router": {"192.168.0.11:40000", away, PathInternet},
		"another port of its address":                  {"192.168.0.11:51111", atHome, PathInternet},
		"a carrier's shared address":                   {"100.64.3.7:40000", atHome, PathInternet},
		"a unique local IPv6 address":                  {"[fd00::7]:40000", atHome, PathInternet},
		"a link-local IPv6 address":                    {"[fe80::7%eth0]:40000", atHome, PathInternet},
	} {
		t.Run(name, func(t *testing.T) {
			f := meet(t)
			f.p.onLAN = c.onLAN
			f.shake(c.endpoint)
			f.until(true, 2*time.Second)
			if got := f.p.Kinds()[key(2)]; got != c.want {
				t.Errorf("kind = %q, want %q", got, c.want)
			}
		})
	}
}

func TestThePathKindFollowsThisPCsNetworks(t *testing.T) {
	f := meet(t)
	home, asked := true, 0
	f.p.onLAN = func(netip.Addr) bool { asked++; return home }
	f.shake("192.168.0.11:40000")
	f.until(true, 2*time.Second)
	f.run(judgeEvery / 2)
	if asked != 1 {
		t.Errorf("looked at the networks %d times for one address", asked)
	}
	home = false
	f.run(judgeEvery)
	if got := f.p.Kinds()[key(2)]; got != PathInternet {
		t.Errorf("kind = %q after this PC left the network", got)
	}
}

func TestThePathKindFollowsThePath(t *testing.T) {
	f := meet(t)
	is := func(step string, want PathKind) {
		t.Helper()
		if got := f.p.Kinds()[key(2)]; got != want {
			t.Errorf("%s: kind = %q, want %q", step, got, want)
		}
	}
	f.tick()
	is("just met", PathTrying)
	f.run(tryingFor)
	is("nothing answered", PathServer)
	f.shake("198.51.100.7:40000")
	f.until(true, 2*time.Second)
	is("the public address answered", PathInternet)
	f.shake("192.168.0.11:40000")
	f.tick()
	is("it moved to the same network", PathLAN)
	f.mute = true
	f.until(false, 10*time.Second)
	is("it stopped answering", PathTrying)
	f.run(tryingFor)
	is("for long", PathServer)
}

func TestAnAnswerToAProbeNotSentProvesNothing(t *testing.T) {
	now := time.Unix(1000, 0)
	p := NewPaths(func(netip.Addr) bool { return false })
	p.SetMembers([]Member{{PublicKey: "k", Addresses: []netip.Addr{biaAddr}, Endpoints: []string{"203.0.113.9:4000"}}}, now)
	for range 20 {
		now = now.Add(500 * time.Millisecond)
		p.Update(map[string]Handshake{"k": {At: now}}, map[netip.Addr]Heard{biaAddr: {Answered: 1 << 40}}, now)
		p.Probes(now)
	}
	if p.Peers()[0].Direct {
		t.Error("an answer made up opened the direct path")
	}
}
