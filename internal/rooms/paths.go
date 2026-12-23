package rooms

import (
	"math/rand/v2"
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
	// PathInternet is direct any other way.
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
	// Received counts the bytes that came from it, WireGuard's own included.
	Received uint64
}

const (
	// candidateTime is how long one endpoint gets to answer: the handshake its turn starts with,
	// and wireguard-go's retry 5 to 5.33 s later, whose jitter parts two devices whose first
	// handshakes crossed.
	candidateTime = 6 * time.Second
	// candidateSpread is what a turn may last more, at random: two devices that change turns
	// together would have every handshake of theirs cross.
	candidateSpread = 2 * time.Second
	// unprovenAfter is how long a session on a path that never worked has to bring an answer or
	// show a v1 client, before it is taken for one the member doesn't have.
	unprovenAfter = 30 * time.Second
	// directFor is how long a handshake keeps a session. Keepalives make
	// wireguard-go handshake again every 2 minutes; past 3 minutes it is gone.
	directFor = 3 * time.Minute
	// tryingFor goes a few times around the usual two candidates: networks that let a direct path
	// through do it by then.
	tryingFor = 30 * time.Second

	// probeEvery is the pace of the probes while there is traffic, or a path to prove.
	probeEvery = time.Second
	// probeIdleEvery is the pace on a path nobody uses, which has nothing to lose.
	probeIdleEvery = 5 * time.Second
	// idleAfter is how long without traffic makes a path one nobody uses.
	idleAfter = 10 * time.Second
	// lostAfter is how long probes go unanswered on a dead path. They go out at every Update
	// meanwhile, four or so, so that a lossy path isn't taken for a dead one.
	lostAfter = 2 * time.Second
	// provenAfter is how long a path that failed must keep answering before traffic goes back
	// to it. It doubles with each failure, up to provenAfterMax, and starts over once the
	// path lasts steadyFor.
	provenAfter    = 5 * time.Second
	provenAfterMax = 5 * time.Minute
	steadyFor      = 5 * time.Minute
	// judgeEvery is how often the network of an unchanged address is looked at again: asking the
	// system for this PC's networks costs more than all the rest of an Update.
	judgeEvery = 30 * time.Second
	// speakAfter is how long a member that does send has to send a probe, before it is taken for
	// a v1 client, which has none.
	speakAfter = 3 * time.Second
	// stalledAfter without an Update means this PC slept: what went unanswered says nothing.
	stalledAfter = 3 * time.Second
)

// Paths decides, for each member, whether what this device sends goes straight to its device
// or through the relay; the member's decides for the other way, and each takes what comes by
// either (see directSource). Every member gets a direct peer that keeps trying its candidates.
// Traffic goes to it once the member answers a probe there, which proves both ways, and leaves
// it when the answers stop.
type Paths struct {
	members map[string]*path
	onLAN   func(netip.Addr) bool
	updated time.Time
	spread  func() time.Duration
}

type path struct {
	Member
	candidate int
	tried     time.Time
	spread    time.Duration
	// restarts counts the turns that started the handshake over.
	restarts int
	direct   bool
	// since is when the path last became direct or stopped being, or the member appeared.
	since time.Time
	kind  PathKind
	// judged is when the kind of the direct path through endpoint was last told.
	judged   time.Time
	endpoint string
	// session says WireGuard has one, without which a probe would only wait.
	session bool
	// worked says the path was direct once: it is worth asking even without a session.
	worked bool
	// v1 says the member's client moves its room addresses to the direct peer at the handshake,
	// and takes them from there alone (docs/legacy.md); probing, that it asked or answered once,
	// so it isn't one. spoke is when it first sent more than a handshake in this session, zero
	// before; rx, what it had sent.
	v1, probing bool
	spoke       time.Time
	rx          uint64

	heard Heard
	// received is when anything last came directly; asked, the member's last probe; active, the
	// last traffic either way.
	received, asked, active time.Time
	// answered is when an answer last came.
	answered time.Time

	lastProbe uint64
	probedAt  time.Time
	// unanswered are the probes since the last one answered, oldest first.
	unanswered []sentProbe
	// answering is since when the probes are answered, on a path not in use; zero when none is.
	answering time.Time
	// proof is how long that has to last.
	proof time.Duration
}

type sentProbe struct {
	id uint64
	at time.Time
}

// Probe is one to send to a member's address.
type Probe struct {
	To netip.Addr
	ID uint64
}

// NewPaths takes what says whether an address is on a network this PC is on: nil means OnLAN.
func NewPaths(onLAN func(netip.Addr) bool) *Paths {
	if onLAN == nil {
		onLAN = OnLAN
	}
	return &Paths{members: map[string]*path{}, onLAN: onLAN, spread: func() time.Duration { return rand.N(candidateSpread) }}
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
			current := old.Endpoints[old.candidate]
			if old.direct && !slices.Contains(m.Endpoints, current) {
				// The endpoint that answered stays, even off the list: traffic is on it.
				m.Endpoints = append(slices.Clone(m.Endpoints), current)
			}
			// One still listed stays too: its answer may have just come.
			if old.candidate = slices.Index(m.Endpoints, current); old.candidate < 0 {
				old.startTurn(0, p.spread(), !old.session, now)
			}
			old.Member = m
			next[m.PublicKey] = old
			continue
		}
		next[m.PublicKey] = &path{Member: m, tried: now, spread: p.spread(), since: now, kind: PathTrying}
	}
	p.members = next
}

// Update reads the device's handshakes and what it heard by address, moving members without a
// direct path to their next candidate and changing the way of those whose path was proven or
// lost. It says whether the peers or their kinds changed.
func (p *Paths) Update(handshakes map[string]Handshake, heard map[netip.Addr]Heard, now time.Time) bool {
	slept := !p.updated.IsZero() && now.Sub(p.updated) > stalledAfter
	p.updated = now
	changed := false
	for key, m := range p.members {
		last, ok := handshakes[key]
		m.listen(heard, now)
		// An answer is as good as a handshake, whose time a clock put right makes old.
		session := ok && (now.Sub(last.At) < directFor || now.Sub(m.answered) < 2*probeIdleEvery)
		if session && !m.session {
			// The candidate that just shook hands gets its time to answer a probe.
			m.tried = now
		}
		m.session = session
		if !session {
			m.unanswered, m.answering = nil, time.Time{}
		}
		if wasV1 := m.v1; m.tellV1(last, now) != wasV1 {
			changed = true
		}
		if slept {
			m.unanswered, m.probedAt = nil, time.Time{}
		}
		switch {
		case m.direct && !m.session:
			// It expired, as while a PC sleeps, which says nothing against the path.
			m.direct, m.since, changed = false, now, true
		case m.direct && !m.v1 && m.lost(now):
			m.fail(now)
			changed = true
		case !m.direct && (m.v1 || m.proven(now)):
			m.direct, m.worked, m.since, changed = true, true, now, true
		}
		if kind := p.judge(m, last.Endpoint, now); kind != m.kind {
			m.kind, changed = kind, true
		}
		if m.direct || !m.answering.IsZero() {
			m.tried = now
		} else if now.Sub(m.tried) >= candidateTime+m.spread {
			doubted := !m.worked && now.Sub(last.At) >= unprovenAfter
			m.startTurn((m.candidate+1)%len(m.Endpoints), p.spread(), !m.session || doubted, now)
			changed = true
		}
	}
	return changed
}

func (m *path) startTurn(candidate int, spread time.Duration, restart bool, now time.Time) {
	m.candidate, m.tried, m.spread = candidate, now, spread
	if restart {
		m.restarts++
	}
}

// listen takes note of what changed since the last Update.
func (m *path) listen(heard map[netip.Addr]Heard, now time.Time) {
	var h Heard
	for _, a := range m.Addresses {
		one := heard[a]
		// An answer to a probe not sent yet proves nothing.
		if one.Answered <= m.lastProbe {
			h.Answered = max(h.Answered, one.Answered)
		}
		h.Asked += one.Asked
		h.Received += one.Received
		h.Sent += one.Sent
	}
	if h.Asked != m.heard.Asked {
		m.asked, m.received = now, now
	}
	if h.Received != m.heard.Received {
		m.received, m.active = now, now
	}
	if h.Sent != m.heard.Sent {
		m.active = now
	}
	if h.Answered > m.heard.Answered {
		m.received, m.answered = now, now
		if m.answering.IsZero() {
			m.answering = now
		}
		m.unanswered = slices.DeleteFunc(m.unanswered, func(p sentProbe) bool { return p.id <= h.Answered })
	}
	m.heard = h
	if m.silent(now) {
		m.answering = time.Time{}
	}
}

// tellV1 decides whether the member runs a v1 client: its packets come, and no probe with them.
func (m *path) tellV1(last Handshake, now time.Time) bool {
	m.probing = m.probing || m.heard.Asked > 0 || m.heard.Answered > 0
	if m.probing || !m.session {
		m.v1, m.spoke = false, time.Time{}
	} else if m.spoke.IsZero() && last.Received > m.rx && !onlyHandshakes(last.Received-m.rx) {
		m.spoke = now
	}
	m.rx = last.Received
	m.v1 = m.v1 || !m.spoke.IsZero() && now.Sub(m.spoke) >= speakAfter
	return m.v1
}

// maxHandshakes is more bytes of them than fit between two Updates. Without it any large multiple
// of 4 would pass, and WireGuard's counts all are.
const maxHandshakes = 8 * 148

// onlyHandshakes says whether some handshakes, of 148 bytes and answers of 92, add up to n.
func onlyHandshakes(n uint64) bool {
	if n > maxHandshakes {
		return false
	}
	for ; ; n -= 148 {
		if n%92 == 0 {
			return true
		}
		if n < 148 {
			return false
		}
	}
}

// silent says probes go unanswered for too long.
func (m *path) silent(now time.Time) bool {
	return len(m.unanswered) > 0 && now.Sub(m.unanswered[0].at) >= lostAfter
}

// lost says what this device sends no longer arrives. A member that never asks nor answers but
// whose traffic keeps coming gets the benefit of the doubt: silence alone isn't proof.
func (m *path) lost(now time.Time) bool {
	return m.silent(now) && (now.Sub(m.asked) < lostAfter || now.Sub(m.received) >= lostAfter)
}

func (m *path) proven(now time.Time) bool {
	return m.session && !m.answering.IsZero() && now.Sub(m.answering) >= m.proof
}

func (m *path) fail(now time.Time) {
	if now.Sub(m.since) >= steadyFor {
		m.proof = 0
	}
	m.proof = min(max(2*m.proof, provenAfter), provenAfterMax)
	m.direct, m.since = false, now
	m.unanswered, m.answering = nil, time.Time{}
}

// Probes are the ones to send now. They go only where WireGuard has a session with the member, or
// had a path that worked, for the probe to bring it back.
func (p *Paths) Probes(now time.Time) []Probe {
	var out []Probe
	for _, key := range p.keys() {
		m := p.members[key]
		every := probeEvery
		switch {
		case !m.session && !m.worked:
			continue
		case !m.session:
			every = probeIdleEvery
		case len(m.unanswered) > 0 && (m.direct || !m.answering.IsZero()):
			every = 0
		case m.direct && now.Sub(m.active) >= idleAfter:
			every = probeIdleEvery
		}
		if now.Sub(m.probedAt) < every {
			continue
		}
		if m.silent(now) {
			// It says no more than it did, on a path that is out of use or in doubt.
			m.unanswered = nil
		}
		m.lastProbe++
		m.probedAt = now
		m.unanswered = append(m.unanswered, sentProbe{m.lastProbe, now})
		out = append(out, Probe{To: m.Addresses[0], ID: m.lastProbe})
	}
	return out
}

func (p *Paths) judge(m *path, endpoint string, now time.Time) PathKind {
	switch {
	case m.direct && m.kind.Direct() && endpoint == m.endpoint && now.Sub(m.judged) < judgeEvery:
		return m.kind
	case m.direct:
		m.endpoint, m.judged = endpoint, now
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
		peer := Peer{
			PublicKey: key, Endpoint: m.Endpoints[m.candidate], AllowedIPs: directIPs(m.Addresses),
			Members: m.Addresses, Direct: m.direct, Plain: m.direct && m.v1, Restarts: m.restarts,
		}
		if peer.Plain {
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
