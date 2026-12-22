package rooms

import (
	"encoding/binary"
	"net/netip"
	"sync/atomic"
)

// WireGuard ties an address to one peer, for sending and for receiving, so a member's room
// address can't be both the relay's and its direct peer's. The relay keeps the room addresses,
// and inside a direct peer packets carry other ones: 10.20.x.y goes as 10.21.x.y in the source
// and 10.19.x.y in the destination. Each device then picks the way of what it sends, and takes
// what comes by either, so no packet is lost while the two sides disagree. One step up and one
// down leave every checksum as it was. Neither address ever reaches the system.
const (
	roomOctet       = 20
	directSrcOctet  = roomOctet + 1
	directDestOctet = roomOctet - 1
)

func directSource(a netip.Addr) netip.Addr      { return withOctet(a, directSrcOctet) }
func directDestination(a netip.Addr) netip.Addr { return withOctet(a, directDestOctet) }

func withOctet(a netip.Addr, octet byte) netip.Addr {
	b := a.As4()
	b[1] = octet
	return netip.AddrFrom4(b)
}

// directIPs are the allowed IPs of the direct peer of the member with these addresses.
func directIPs(addresses []netip.Addr) []netip.Prefix {
	out := make([]netip.Prefix, 0, 2*len(addresses))
	for _, a := range addresses {
		out = append(out, netip.PrefixFrom(directSource(a), 32), netip.PrefixFrom(directDestination(a), 32))
	}
	return out
}

// A probe asks a member's client, inside its direct peer, whether what this device sends there
// arrives. Only a room-mate's device can ask, as WireGuard authenticates it, and an answer is no
// bigger than the question.
const (
	// ipProtoProbe is one of the numbers kept for experiments (RFC 3692).
	ipProtoProbe = 253
	probeAsk     = 1
	probeAnswer  = 2
	probeLen     = 1 + 8
	// maxAnswers is how many of a member's probes are answered between two looks at what it
	// said, which come twice a second: it asks once or twice.
	maxAnswers = 8
)

func buildProbe(kind byte, src, dst netip.Addr, id uint64) []byte {
	pkt := make([]byte, ipv4MinHeader+probeLen)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	pkt[8] = 1
	pkt[9] = ipProtoProbe
	s, d := src.As4(), dst.As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	binary.BigEndian.PutUint16(pkt[10:12], checksum(pkt[:ipv4MinHeader], 0))
	pkt[ipv4MinHeader] = kind
	binary.BigEndian.PutUint64(pkt[ipv4MinHeader+1:], id)
	return pkt
}

// Heard counts what passed between this device and a member's address.
type Heard struct {
	// Answered is the newest probe answered.
	Answered uint64
	// Asked counts the member's own probes; Received, its other packets that came directly.
	Asked, Received uint64
	// Sent counts the packets to it, whichever way they went.
	Sent uint64
}

type tally struct {
	// key is whose they are: an address may pass to another device, which starts its own.
	key                             string
	answered, asked, received, sent atomic.Uint64
	answers                         atomic.Int64 // since the last look
}

// directTable is who the hooks know of, replaced whole as they run on wireguard-go's goroutines.
type directTable struct {
	tallies map[netip.Addr]*tally
	// send holds the addresses whose packets go directly.
	send map[netip.Addr]bool
}

type directLinks struct{ table atomic.Pointer[directTable] }

func (l *directLinks) current() *directTable {
	if t := l.table.Load(); t != nil {
		return t
	}
	return &directTable{}
}

// set takes the members' peers. Its caller has no other set running.
func (l *directLinks) set(peers []Peer) {
	old := l.current()
	next := &directTable{tallies: map[netip.Addr]*tally{}, send: map[netip.Addr]bool{}}
	for _, p := range peers {
		for _, a := range p.Members {
			t := old.tallies[a]
			if t == nil || t.key != p.PublicKey {
				t = &tally{key: p.PublicKey}
			}
			next.tallies[a] = t
			// A transfer's pair has no relay to go to: what is lost meanwhile, TCP sends again.
			next.send[a] = !p.Plain && (p.Direct || PairRange.Contains(a))
		}
	}
	l.table.Store(next)
}

func (l *directLinks) heard() map[netip.Addr]Heard {
	out := map[netip.Addr]Heard{}
	for a, t := range l.current().tallies {
		t.answers.Store(0)
		out[a] = Heard{Answered: t.answered.Load(), Asked: t.asked.Load(), Received: t.received.Load(), Sent: t.sent.Load()}
	}
	return out
}

// outgoing readdresses pkt, in place, when it goes to a member directly.
func (l *directLinks) outgoing(pkt []byte) {
	p, ok := parseIPv4(pkt)
	if !ok {
		return
	}
	table := l.current()
	to := p.dst()
	t := table.tallies[to]
	if t == nil {
		return
	}
	t.sent.Add(1)
	if table.send[to] && roomsRange.Contains(p.src()) {
		p[13], p[17] = directSrcOctet, directDestOctet
	}
}

// incoming gives pkt, when it came through a direct peer, its room addresses back, in place. It
// says whether the system gets it, and returns what answers a member's probe.
func (l *directLinks) incoming(pkt []byte) (keep bool, answer []byte) {
	p, ok := parseIPv4(pkt)
	if !ok || p[12] != 10 || p[13] != directSrcOctet && p[13] != directDestOctet {
		return true, nil
	}
	if p[13] != directSrcOctet || p[16] != 10 || p[17] != directDestOctet {
		return false, nil
	}
	p[13], p[17] = roomOctet, roomOctet
	t := l.current().tallies[p.src()]
	if p.proto() != ipProtoProbe {
		if t != nil {
			t.received.Add(1)
		}
		return true, nil
	}
	body := p.payload()
	if t == nil || len(body) != probeLen {
		return false, nil
	}
	id := binary.BigEndian.Uint64(body[1:])
	switch body[0] {
	case probeAsk:
		t.asked.Add(1)
		if t.answers.Add(1) > maxAnswers {
			return false, nil
		}
		return false, buildProbe(probeAnswer, directSource(p.dst()), directDestination(p.src()), id)
	case probeAnswer:
		if id > t.answered.Load() {
			t.answered.Store(id)
		}
	}
	return false, nil
}
