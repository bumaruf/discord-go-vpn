package rooms

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"
)

var (
	rafaAddr = netip.MustParseAddr("10.20.7.1")
	biaAddr  = netip.MustParseAddr("10.20.7.3")
)

// configOf has both devices' addresses, so one config serves the tests as either.
func configOf(direct ...netip.Addr) Config {
	return Config{Addresses: []netip.Prefix{netip.PrefixFrom(rafaAddr, roomBits), netip.PrefixFrom(biaAddr, roomBits)}, Peers: []Peer{
		{PublicKey: key(1), Members: []netip.Addr{rafaAddr}, Direct: slices.Contains(direct, rafaAddr)},
		{PublicKey: key(2), Members: []netip.Addr{biaAddr}, Direct: slices.Contains(direct, biaAddr)},
	}}
}

func linked(send ...netip.Addr) *directLinks {
	l := &directLinks{}
	l.set(configOf(send...))
	return l
}

// tcpSegment is a TCP segment with both checksums right.
func tcpSegment(src, dst netip.Addr) []byte {
	pkt := buildUDP(netip.AddrPortFrom(src, 1), netip.AddrPortFrom(dst, 2), make([]byte, 32))
	pkt[9] = 6
	binary.BigEndian.PutUint16(pkt[10:12], 0)
	binary.BigEndian.PutUint16(pkt[10:12], checksum(pkt[:ipv4MinHeader], 0))
	tcp := pkt[ipv4MinHeader:]
	binary.BigEndian.PutUint16(tcp[16:18], 0)
	binary.BigEndian.PutUint16(tcp[16:18], checksum(tcp, pseudoHeader(pkt)))
	return pkt
}

func pseudoHeader(pkt []byte) uint32 {
	sum := uint32(pkt[9]) + uint32(len(pkt)-ipv4MinHeader)
	for i := 12; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(pkt[i:]))
	}
	return sum
}

func TestDirectAddressesKeepEveryChecksum(t *testing.T) {
	pkt := tcpSegment(rafaAddr, biaAddr)
	original := bytes.Clone(pkt)
	linked(biaAddr).outgoing(pkt)
	p := ipv4(pkt)
	if p.src().String() != "10.21.7.1" || p.dst().String() != "10.19.7.3" {
		t.Fatalf("goes from %s to %s", p.src(), p.dst())
	}
	if checksum(pkt[:ipv4MinHeader], 0) != 0 || checksum(p.payload(), pseudoHeader(pkt)) != 0 {
		t.Error("a checksum broke")
	}
	l := linked()
	if keep, answer := l.incoming(pkt); !keep || answer != nil || !bytes.Equal(pkt, original) {
		t.Errorf("arrived as %x (kept: %v), want %x", pkt, keep, original)
	}
	if got := l.heard()[rafaAddr]; got.Received != 1 {
		t.Errorf("heard = %+v", got)
	}
}

func TestOnlyTrafficOfAMemberReachedDirectlyLeavesTheRelay(t *testing.T) {
	l := linked()
	pkt := tcpSegment(rafaAddr, biaAddr)
	want := bytes.Clone(pkt)
	if l.outgoing(pkt); !bytes.Equal(pkt, want) {
		t.Error("readdressed for a member the relay carries")
	}
	if l.heard()[biaAddr].Sent != 1 {
		t.Error("what the relay carries doesn't count as traffic")
	}
	if keep, _ := l.incoming(pkt); !keep || !bytes.Equal(pkt, want) {
		t.Error("what came through the relay changed")
	}
}

func TestAProbeIsAnsweredToWhoAsked(t *testing.T) {
	rafa, bia := linked(), linked()
	ask := buildProbe(probeAsk, directSource(rafaAddr), directDestination(biaAddr), 7)
	keep, answer := bia.incoming(bytes.Clone(ask))
	if keep || len(answer) != len(ask) {
		t.Fatalf("kept: %v, answer of %d bytes to one of %d", keep, len(answer), len(ask))
	}
	if keep, more := rafa.incoming(answer); keep || more != nil {
		t.Errorf("an answer was kept (%v) or answered (%x)", keep, more)
	}
	if rafa.heard()[biaAddr].Answered != 7 || bia.heard()[rafaAddr].Asked != 1 {
		t.Errorf("rafa heard %+v, bia %+v", rafa.heard(), bia.heard())
	}
	if h := rafa.heard()[biaAddr]; h.Received != 0 {
		t.Error("a probe counts as traffic")
	}
}

func TestStrangeProbesGetNoAnswer(t *testing.T) {
	stranger := netip.MustParseAddr("10.20.9.9")
	short := buildProbe(probeAsk, directSource(rafaAddr), directDestination(biaAddr), 1)
	short = short[:len(short)-1]
	binary.BigEndian.PutUint16(short[2:4], uint16(len(short)))
	for name, pkt := range map[string][]byte{
		"from nobody in the rooms": buildProbe(probeAsk, directSource(stranger), directDestination(biaAddr), 1),
		"as a destination":         buildProbe(probeAsk, directDestination(rafaAddr), directDestination(biaAddr), 1),
		"to an address of its own": buildProbe(probeAsk, directSource(rafaAddr), biaAddr, 1),
		"cut short":                short,
		"of another kind":          buildProbe(9, directSource(rafaAddr), directDestination(biaAddr), 1),
	} {
		if keep, answer := linked().incoming(pkt); keep || answer != nil {
			t.Errorf("%s: kept %v, answered %x", name, keep, answer)
		}
	}
}

func TestAnAddressThatPassesToAnotherDeviceStartsItsOwnCount(t *testing.T) {
	l := linked()
	l.incoming(buildProbe(probeAnswer, directSource(biaAddr), directDestination(rafaAddr), 3600))
	l.set(configOf(biaAddr))
	if got := l.heard()[biaAddr].Answered; got != 3600 {
		t.Errorf("the same device's answers = %d", got)
	}
	cfg := configOf()
	cfg.Peers[1].PublicKey = key(3)
	l.set(cfg)
	if got := l.heard()[biaAddr]; got != (Heard{}) {
		t.Errorf("the new device starts at %+v", got)
	}
}

func TestAFloodOfProbesGetsFewAnswers(t *testing.T) {
	l := linked()
	flood := func() (answers int) {
		for id := range uint64(1000) {
			if _, answer := l.incoming(buildProbe(probeAsk, directSource(rafaAddr), directDestination(biaAddr), id)); answer != nil {
				answers++
			}
		}
		return answers
	}
	for range 2 {
		if got := flood(); got != maxAnswers {
			t.Errorf("%d answers, want %d", got, maxAnswers)
		}
		l.heard()
	}
}

func TestAMemberReachesOnlyThisDeviceInTheirRoom(t *testing.T) {
	l := &directLinks{}
	other := netip.MustParseAddr("10.20.9.4")
	l.set(Config{
		Addresses: []netip.Prefix{netip.PrefixFrom(rafaAddr, roomBits), netip.PrefixFrom(other, roomBits)},
		Peers:     []Peer{{PublicKey: key(2), Members: []netip.Addr{biaAddr}}},
	})
	docker := netip.MustParseAddr("172.17.0.1")
	for name, c := range map[string]struct {
		src, dst netip.Addr
		keep     bool
	}{
		"to this device":                                {directSource(biaAddr), directDestination(rafaAddr), true},
		"to this device in another room":                {directSource(biaAddr), directDestination(other), false},
		"to someone else":                               {directSource(biaAddr), directDestination(netip.MustParseAddr("10.20.7.9")), false},
		"by the relay, to this device":                  {biaAddr, rafaAddr, true},
		"by the relay, to this device in another room":  {biaAddr, other, false},
		"by the relay, to a network only this PC is on": {biaAddr, docker, false},
	} {
		if keep, _ := l.incoming(tcpSegment(c.src, c.dst)); keep != c.keep {
			t.Errorf("%s: kept %v, want %v", name, keep, c.keep)
		}
	}
}

func TestTheTunnelNeverGoesThroughItself(t *testing.T) {
	const port = 51900
	l := linked(biaAddr)
	l.port = port
	mine := buildUDP(netip.AddrPortFrom(rafaAddr, port), netip.AddrPortFrom(biaAddr, 40000), make([]byte, 148))
	if l.outgoing(mine) {
		t.Error("the tunnel's own datagram was sent into the tunnel")
	}
	theirs := buildUDP(netip.AddrPortFrom(biaAddr, 40000), netip.AddrPortFrom(rafaAddr, port), make([]byte, 148))
	if keep, _ := l.incoming(theirs); keep {
		t.Error("a datagram for the tunnel's port arrived from inside it, and would move the peer's endpoint there")
	}
	game := buildUDP(netip.AddrPortFrom(rafaAddr, 27015), netip.AddrPortFrom(biaAddr, 27015), make([]byte, 148))
	if !l.outgoing(game) {
		t.Error("a game's packet was dropped")
	}
}
