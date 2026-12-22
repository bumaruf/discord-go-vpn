package rooms

import (
	"net/netip"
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

// answered is bia's device answering from endpoint.
func answered(at time.Time, endpoint string) map[string]Handshake {
	return map[string]Handshake{key(2): {At: at, Endpoint: endpoint}}
}

func TestUndecidedMembersCycleTheirCandidates(t *testing.T) {
	p := NewPaths(atHome)
	p.SetMembers([]Member{bia()}, t0)
	if got := p.Peers(); len(got) != 1 || got[0].Endpoint != "192.168.0.11:40000" || len(got[0].AllowedIPs) != 0 {
		t.Fatalf("first peers = %+v", got)
	}
	if p.Update(nil, t0.Add(time.Second)) {
		t.Fatal("moved on before the candidate had its time")
	}
	if !p.Update(nil, t0.Add(candidateTime)) || p.Peers()[0].Endpoint != "198.51.100.7:40000" {
		t.Fatalf("second candidate = %+v", p.Peers())
	}
	p.Update(nil, t0.Add(2*candidateTime))
	if p.Peers()[0].Endpoint != "192.168.0.11:40000" {
		t.Fatal("candidates don't wrap around")
	}
}

func TestHandshakePromotesAndStaleHandshakeDemotes(t *testing.T) {
	p := NewPaths(atHome)
	p.SetMembers([]Member{bia()}, t0)
	now := t0.Add(2 * time.Second)
	if !p.Update(answered(now, ""), now) {
		t.Fatal("a handshake didn't change anything")
	}
	peer := p.Peers()[0]
	if len(peer.AllowedIPs) != 2 || peer.AllowedIPs[0].String() != "10.20.7.3/32" || peer.Endpoint != "192.168.0.11:40000" {
		t.Fatalf("promoted peer = %+v", peer)
	}
	if d := p.Direct(); len(d) != 1 || d[0] != key(2) {
		t.Fatalf("Direct = %v", d)
	}
	// A direct member stays on its endpoint, however long.
	if p.Update(answered(now, ""), now.Add(time.Minute)) {
		t.Fatal("a fresh direct path changed")
	}
	if !p.Update(answered(now, ""), now.Add(directFor)) || len(p.Peers()[0].AllowedIPs) != 0 || len(p.Direct()) != 0 {
		t.Fatalf("stale path still direct: %+v", p.Peers())
	}
}

func TestADirectMemberKeepsItsEndpointWhenTheCandidatesChange(t *testing.T) {
	p := NewPaths(atHome)
	m := bia()
	p.SetMembers([]Member{m}, t0)
	p.Update(nil, t0.Add(candidateTime))
	now := t0.Add(candidateTime + time.Second)
	p.Update(answered(now, ""), now)

	for _, endpoints := range [][]string{{"192.168.0.11:40000"}, {"198.51.100.7:40000", "192.168.0.11:40000"}} {
		m.Endpoints = endpoints
		p.SetMembers([]Member{m}, now)
		if got := p.Peers()[0]; got.Endpoint != "198.51.100.7:40000" || len(got.AllowedIPs) != 2 {
			t.Errorf("with the candidates %v, the direct peer = %+v", endpoints, got)
		}
	}
}

func TestACandidateStillListedKeepsItsTurnWhenTheOthersChange(t *testing.T) {
	p := NewPaths(atHome)
	m := bia()
	p.SetMembers([]Member{m}, t0)
	p.Update(nil, t0.Add(candidateTime))
	now := t0.Add(candidateTime)
	m.Endpoints = []string{"192.168.0.99:40000", "198.51.100.7:40000"}
	p.SetMembers([]Member{m}, now)
	if got := p.Peers()[0].Endpoint; got != "198.51.100.7:40000" {
		t.Errorf("moved to %s before the public address had its time", got)
	}
	m.Endpoints = []string{"192.168.0.99:40000", "198.51.100.8:40000"}
	p.SetMembers([]Member{m}, now)
	if got := p.Peers()[0].Endpoint; got != "192.168.0.99:40000" {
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
	p := NewPaths(atHome)
	p.SetMembers([]Member{bia()}, t0)
	p.Update(answered(t0, ""), t0)
	p.SetMembers([]Member{bia()}, t0.Add(time.Second))
	if len(p.Direct()) != 1 {
		t.Fatal("refreshing the list dropped a direct path")
	}
	p.SetMembers(nil, t0)
	if len(p.Peers()) != 0 {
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
		"no address":                                   {"", atHome, PathInternet},
	} {
		t.Run(name, func(t *testing.T) {
			p := NewPaths(c.onLAN)
			p.SetMembers([]Member{bia()}, t0)
			p.Update(answered(t0, c.endpoint), t0)
			if got := p.Kinds()[key(2)]; got != c.want {
				t.Errorf("kind = %q, want %q", got, c.want)
			}
		})
	}
}

func TestThePathKindFollowsThePath(t *testing.T) {
	p := NewPaths(atHome)
	p.SetMembers([]Member{bia()}, t0)
	now := t0
	step := func(name string, handshakes map[string]Handshake, want PathKind) {
		t.Helper()
		before := p.Kinds()[key(2)]
		changed := p.Update(handshakes, now)
		if got := p.Kinds()[key(2)]; got != want || got != before && !changed {
			t.Errorf("%s: kind = %q (changed: %v), want %q", name, got, changed, want)
		}
	}
	step("just met", nil, PathTrying)
	now = now.Add(tryingFor)
	step("nothing answered", nil, PathServer)
	last := now
	step("the public address answered", answered(last, "198.51.100.7:40000"), PathInternet)
	step("it moved to the same network", answered(last, "192.168.0.11:40000"), PathLAN)
	now = now.Add(directFor)
	step("it stopped answering", answered(last, "192.168.0.11:40000"), PathTrying)
	now = now.Add(tryingFor)
	step("for long", answered(last, "192.168.0.11:40000"), PathServer)
}
