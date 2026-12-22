package rooms

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"testing"
)

var (
	rafaAddr = netip.MustParseAddr("10.20.7.1")
	biaAddr  = netip.MustParseAddr("10.20.7.3")
)

func linked(send ...netip.Addr) *directLinks {
	l := &directLinks{}
	l.set([]netip.Addr{rafaAddr, biaAddr}, send)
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
		"to an address of its own": buildProbe(probeAsk, directSource(rafaAddr), biaAddr, 1),
		"cut short":                short,
		"of another kind":          buildProbe(9, directSource(rafaAddr), directDestination(biaAddr), 1),
	} {
		if keep, answer := linked().incoming(pkt); keep || answer != nil {
			t.Errorf("%s: kept %v, answered %x", name, keep, answer)
		}
	}
}
