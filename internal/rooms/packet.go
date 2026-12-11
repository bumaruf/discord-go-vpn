package rooms

import (
	"encoding/binary"
	"net/netip"
)

// IPv4 header offsets.
const (
	ipv4MinHeader = 20
	ipProtoUDP    = 17
	udpHeader     = 8
)

type ipv4 []byte

func parseIPv4(pkt []byte) (ipv4, bool) {
	if len(pkt) < ipv4MinHeader || pkt[0]>>4 != 4 {
		return nil, false
	}
	ihl := int(pkt[0]&0x0f) * 4
	total := int(binary.BigEndian.Uint16(pkt[2:4]))
	if ihl < ipv4MinHeader || total < ihl || total > len(pkt) {
		return nil, false
	}
	return ipv4(pkt[:total]), true
}

func (p ipv4) headerLen() int        { return int(p[0]&0x0f) * 4 }
func (p ipv4) proto() byte           { return p[9] }
func (p ipv4) src() netip.Addr       { return netip.AddrFrom4([4]byte(p[12:16])) }
func (p ipv4) dst() netip.Addr       { return netip.AddrFrom4([4]byte(p[16:20])) }
func (p ipv4) fragOffset() int       { return int(binary.BigEndian.Uint16(p[6:8]) & 0x1fff) }
func (p ipv4) payload() []byte       { return p[p.headerLen():] }
func (p ipv4) isFirstFragment() bool { return p.fragOffset() == 0 }

// udp returns the UDP header and payload, when this packet carries them.
func (p ipv4) udp() ([]byte, bool) {
	if p.proto() != ipProtoUDP || !p.isFirstFragment() || len(p.payload()) < udpHeader {
		return nil, false
	}
	return p.payload(), true
}

// readdress returns a copy of p from src to dst, with both checksums adjusted
// for the change alone, which also works for the first fragment of a datagram
// whose UDP checksum covers bytes not in this packet.
func (p ipv4) readdress(src, dst netip.Addr) []byte {
	out := make([]byte, len(p))
	copy(out, p)
	q := ipv4(out)
	oldAddrs := append(append([]byte(nil), q[12:16]...), q[16:20]...)
	s, d := src.As4(), dst.As4()
	copy(q[12:16], s[:])
	copy(q[16:20], d[:])
	newAddrs := append(append([]byte(nil), s[:]...), d[:]...)

	binary.BigEndian.PutUint16(q[10:12], adjustChecksum(binary.BigEndian.Uint16(q[10:12]), oldAddrs, newAddrs))
	if udp, ok := q.udp(); ok {
		// Zero means the sender didn't compute one, which IPv4 allows.
		if sum := binary.BigEndian.Uint16(udp[6:8]); sum != 0 {
			sum = adjustChecksum(sum, oldAddrs, newAddrs)
			if sum == 0 {
				sum = 0xffff
			}
			binary.BigEndian.PutUint16(udp[6:8], sum)
		}
	}
	return out
}

// adjustChecksum updates an Internet checksum for bytes old replaced by new
// (RFC 1624, eqn. 3); both have the same even length.
func adjustChecksum(sum uint16, old, new []byte) uint16 {
	acc := uint32(^sum)
	for i := 0; i+1 < len(old); i += 2 {
		acc += uint32(^binary.BigEndian.Uint16(old[i:]))
		acc += uint32(binary.BigEndian.Uint16(new[i:]))
	}
	for acc>>16 != 0 {
		acc = acc&0xffff + acc>>16
	}
	return ^uint16(acc)
}

// checksum is the Internet checksum of b, seeded with initial.
func checksum(b []byte, initial uint32) uint16 {
	acc := initial
	for i := 0; i+1 < len(b); i += 2 {
		acc += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		acc += uint32(b[len(b)-1]) << 8
	}
	for acc>>16 != 0 {
		acc = acc&0xffff + acc>>16
	}
	return ^uint16(acc)
}

// buildUDP writes a whole IPv4 UDP packet.
func buildUDP(src, dst netip.AddrPort, payload []byte) []byte {
	total := ipv4MinHeader + udpHeader + len(payload)
	pkt := make([]byte, total)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
	pkt[8] = 64
	pkt[9] = ipProtoUDP
	s, d := src.Addr().As4(), dst.Addr().As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	binary.BigEndian.PutUint16(pkt[10:12], checksum(pkt[:ipv4MinHeader], 0))

	udp := pkt[ipv4MinHeader:]
	binary.BigEndian.PutUint16(udp[0:2], src.Port())
	binary.BigEndian.PutUint16(udp[2:4], dst.Port())
	binary.BigEndian.PutUint16(udp[4:6], uint16(udpHeader+len(payload)))
	copy(udp[udpHeader:], payload)
	pseudo := uint32(binary.BigEndian.Uint16(s[0:2])) + uint32(binary.BigEndian.Uint16(s[2:4])) +
		uint32(binary.BigEndian.Uint16(d[0:2])) + uint32(binary.BigEndian.Uint16(d[2:4])) +
		ipProtoUDP + uint32(udpHeader+len(payload))
	sum := checksum(udp, pseudo)
	if sum == 0 {
		sum = 0xffff
	}
	binary.BigEndian.PutUint16(udp[6:8], sum)
	return pkt
}
