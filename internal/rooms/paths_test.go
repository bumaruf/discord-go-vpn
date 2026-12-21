package rooms

import (
	"net/netip"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)

func bia() Member {
	return Member{
		PublicKey: key(2),
		Addresses: []netip.Addr{netip.MustParseAddr("10.20.7.3"), netip.MustParseAddr("10.20.9.2")},
		Endpoints: []string{"192.168.0.11:40000", "198.51.100.7:40000"},
	}
}

func TestUndecidedMembersCycleTheirCandidates(t *testing.T) {
	p := NewPaths()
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
	p := NewPaths()
	p.SetMembers([]Member{bia()}, t0)
	now := t0.Add(2 * time.Second)
	if !p.Update(map[string]time.Time{key(2): now}, now) {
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
	if p.Update(map[string]time.Time{key(2): now}, now.Add(time.Minute)) {
		t.Fatal("a fresh direct path changed")
	}
	if !p.Update(map[string]time.Time{key(2): now}, now.Add(directFor)) || len(p.Peers()[0].AllowedIPs) != 0 || len(p.Direct()) != 0 {
		t.Fatalf("stale path still direct: %+v", p.Peers())
	}
}

func TestADirectMemberKeepsItsEndpointWhenTheCandidatesChange(t *testing.T) {
	p := NewPaths()
	m := bia()
	p.SetMembers([]Member{m}, t0)
	p.Update(nil, t0.Add(candidateTime))
	now := t0.Add(candidateTime + time.Second)
	p.Update(map[string]time.Time{key(2): now}, now)

	for _, endpoints := range [][]string{{"192.168.0.11:40000"}, {"198.51.100.7:40000", "192.168.0.11:40000"}} {
		m.Endpoints = endpoints
		p.SetMembers([]Member{m}, now)
		if got := p.Peers()[0]; got.Endpoint != "198.51.100.7:40000" || len(got.AllowedIPs) != 2 {
			t.Errorf("with the candidates %v, the direct peer = %+v", endpoints, got)
		}
	}
}

func TestMembersWithoutEndpointsGetNoPeer(t *testing.T) {
	p := NewPaths()
	m := bia()
	m.Endpoints = nil
	p.SetMembers([]Member{m}, t0)
	if len(p.Peers()) != 0 {
		t.Fatal("a member with no endpoint got a direct peer")
	}
}

func TestSetMembersKeepsState(t *testing.T) {
	p := NewPaths()
	p.SetMembers([]Member{bia()}, t0)
	p.Update(map[string]time.Time{key(2): t0}, t0)
	p.SetMembers([]Member{bia()}, t0.Add(time.Second))
	if len(p.Direct()) != 1 {
		t.Fatal("refreshing the list dropped a direct path")
	}
	p.SetMembers(nil, t0)
	if len(p.Peers()) != 0 {
		t.Fatal("a member that left kept its peer")
	}
}
