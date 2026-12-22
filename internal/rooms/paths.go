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
	// LANEndpoints are the ones of Endpoints that are on the device's own networks.
	LANEndpoints []string
}

// PathKind is how traffic reaches a member's device.
type PathKind string

const (
	// PathLAN is direct, without leaving a network this PC is on.
	PathLAN PathKind = "lan"
	// PathInternet is direct, between the two routers.
	PathInternet PathKind = "internet"
	// PathTrying goes through the relay while a direct path is young enough to be expected.
	PathTrying PathKind = "trying"
	// PathServer goes through the relay. Candidates are still tried.
	PathServer PathKind = "server"
)

// Direct says the traffic doesn't pass through the server.
func (k PathKind) Direct() bool { return k == PathLAN || k == PathInternet }

// Handshake is a peer's last handshake and the address its device answers from now, which
// WireGuard moves by itself.
type Handshake struct {
	At       time.Time
	Endpoint string
}

const (
	// candidateTime is how long one endpoint gets to answer: wireguard-go
	// retries a handshake every 5 s.
	candidateTime = 5 * time.Second
	// directFor is how long a handshake keeps a path direct. Keepalives make
	// wireguard-go handshake again every 2 minutes; past 3 minutes the session
	// is gone and traffic must fall back to the relay.
	directFor = 3 * time.Minute
	// tryingFor goes a few times around the candidates: networks that let a direct path
	// through do it by then.
	tryingFor = 30 * time.Second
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
	onLAN   func(netip.Addr) bool
}

type path struct {
	Member
	candidate int
	tried     time.Time
	direct    bool
	// since is when the member last lost the direct path, or appeared without one.
	since time.Time
	kind  PathKind
	// endpoint is the one kind was told from.
	endpoint string
}

// NewPaths takes what says whether an address is on a network this PC is on: nil means OnLAN.
func NewPaths(onLAN func(netip.Addr) bool) *Paths {
	if onLAN == nil {
		onLAN = OnLAN
	}
	return &Paths{members: map[string]*path{}, onLAN: onLAN}
}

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
		next[m.PublicKey] = &path{Member: m, tried: now, since: now, kind: PathTrying}
	}
	p.members = next
}

// Update reads the device's handshakes, moving undecided members to their next
// candidate and promoting or demoting members. It says whether the peers or their kinds changed.
func (p *Paths) Update(handshakes map[string]Handshake, now time.Time) bool {
	changed := false
	for key, m := range p.members {
		last, ok := handshakes[key]
		fresh := ok && now.Sub(last.At) < directFor
		if fresh != m.direct {
			m.direct, changed = fresh, true
			m.tried, m.since, m.endpoint = now, now, ""
		}
		if kind := p.kindOf(m, last.Endpoint, now); kind != m.kind {
			m.kind, changed = kind, true
		}
		if !m.direct && len(m.Endpoints) > 1 && now.Sub(m.tried) >= candidateTime {
			m.candidate = (m.candidate + 1) % len(m.Endpoints)
			m.tried = now
			changed = true
		}
	}
	return changed
}

func (p *Paths) kindOf(m *path, endpoint string, now time.Time) PathKind {
	switch {
	case m.direct && m.kind.Direct() && endpoint == m.endpoint:
		return m.kind
	case m.direct:
		m.endpoint = endpoint
		if p.lan(m, endpoint) {
			return PathLAN
		}
		return PathInternet
	case now.Sub(m.since) < tryingFor:
		return PathTrying
	}
	return PathServer
}

// lan says whether the address that answered is one the device has on a network this PC is on
// too. A private address alone doesn't tell: a VPN or a carrier's NAT leads to them as well, and
// two PCs behind one router may meet through its public address, or through the router's own.
func (p *Paths) lan(m *path, endpoint string) bool {
	won, err := netip.ParseAddrPort(endpoint)
	if err != nil {
		return false
	}
	won = netip.AddrPortFrom(won.Addr().Unmap(), won.Port())
	return slices.Contains(m.LANEndpoints, won.String()) && p.onLAN(won.Addr())
}

// Kinds says how each member with a peer is reached, by public key.
func (p *Paths) Kinds() map[string]PathKind {
	out := map[string]PathKind{}
	for key, m := range p.members {
		out[key] = m.kind
	}
	return out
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
