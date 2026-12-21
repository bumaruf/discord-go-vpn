package rooms

import (
	"net/netip"
	"slices"
	"sort"
	"time"
)

// Member is another member's device as the server describes it: its addresses
// in the rooms shared with this device and where it may be reached directly.
type Member struct {
	PublicKey string
	Addresses []netip.Addr
	// Endpoints are the candidates to try, LAN addresses first, then the public
	// address the server sees.
	Endpoints []string
}

const (
	// candidateTime is how long one endpoint gets to answer: wireguard-go
	// retries a handshake every 5 s.
	candidateTime = 5 * time.Second
	// directFor is how long a handshake keeps a path direct. Keepalives make
	// wireguard-go handshake again every 2 minutes; past 3 minutes the session
	// is gone and traffic must fall back to the relay.
	directFor = 3 * time.Minute
)

// Paths decides, for each member, whether traffic goes straight to its device
// or through the relay. Every member gets a direct peer that keeps trying its
// candidates; a handshake on it promotes the member's /32s to that peer, which
// wins over the relay's /24 because the more specific prefix does, and a stale
// handshake demotes them again. The /32 also filters what comes in, so packets
// from a promoted member that still arrive through the relay are dropped: this
// relies on a handshake being seen by both sides within the same couple of seconds.
type Paths struct {
	members map[string]*path
}

type path struct {
	Member
	candidate int
	tried     time.Time
	direct    bool
}

func NewPaths() *Paths { return &Paths{members: map[string]*path{}} }

// SetMembers replaces the member list, keeping the state of those that stay.
// Members without endpoints can't be reached directly and get no peer.
func (p *Paths) SetMembers(members []Member, now time.Time) {
	next := map[string]*path{}
	for _, m := range members {
		if len(m.Endpoints) == 0 || len(m.Addresses) == 0 {
			continue
		}
		if old, ok := p.members[m.PublicKey]; ok {
			switch {
			case slices.Equal(old.Endpoints, m.Endpoints):
			case old.direct:
				// The endpoint that answered stays, even off the list: traffic is on it.
				current := old.Endpoints[old.candidate]
				if !slices.Contains(m.Endpoints, current) {
					m.Endpoints = append(slices.Clone(m.Endpoints), current)
				}
				old.candidate = slices.Index(m.Endpoints, current)
			default:
				old.candidate, old.tried = 0, now
			}
			old.Member = m
			next[m.PublicKey] = old
			continue
		}
		next[m.PublicKey] = &path{Member: m, tried: now}
	}
	p.members = next
}

// Update reads the device's handshakes, moving undecided members to their next
// candidate and promoting or demoting members. It says whether the peers changed.
func (p *Paths) Update(handshakes map[string]time.Time, now time.Time) bool {
	changed := false
	for key, m := range p.members {
		last, ok := handshakes[key]
		fresh := ok && now.Sub(last) < directFor
		if fresh != m.direct {
			m.direct, changed = fresh, true
			m.tried = now
		}
		if !m.direct && len(m.Endpoints) > 1 && now.Sub(m.tried) >= candidateTime {
			m.candidate = (m.candidate + 1) % len(m.Endpoints)
			m.tried = now
			changed = true
		}
	}
	return changed
}

// Peers are the direct peers to configure, besides the relay.
func (p *Paths) Peers() []Peer {
	out := make([]Peer, 0, len(p.members))
	for _, key := range p.keys() {
		m := p.members[key]
		peer := Peer{PublicKey: key, Endpoint: m.Endpoints[m.candidate]}
		if m.direct {
			for _, a := range m.Addresses {
				peer.AllowedIPs = append(peer.AllowedIPs, netip.PrefixFrom(a, a.BitLen()))
			}
		}
		out = append(out, peer)
	}
	return out
}

// Direct lists the public keys reached without the relay, for the server.
func (p *Paths) Direct() []string {
	out := []string{}
	for _, key := range p.keys() {
		if p.members[key].direct {
			out = append(out, key)
		}
	}
	return out
}

func (p *Paths) keys() []string {
	keys := make([]string, 0, len(p.members))
	for k := range p.members {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
