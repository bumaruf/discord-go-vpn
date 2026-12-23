package rooms

import (
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// DNSAddress answers name.shade inside the client: packets to it never leave
// the interface. It sits outside every room's /24.
var DNSAddress = netip.MustParseAddr("10.20.255.53")

// limitedBroadcast is what most games send their LAN discovery to.
var limitedBroadcast = netip.MustParseAddr("255.255.255.255")

var multicast = netip.MustParsePrefix("224.0.0.0/4")

// Directory is who is in each of this device's rooms, which broadcast
// replication and the .shade names need.
type Directory struct {
	Rooms []DirectoryRoom
}

type DirectoryRoom struct {
	Network netip.Prefix
	// Self is this device's address in the room.
	Self    netip.Addr
	Members []DirectoryMember
}

// DirectoryMember includes this device's own account, so its name resolves too.
type DirectoryMember struct {
	Nickname string
	Address  netip.Addr
	// NameTaken: the room name of this nickname is another member's.
	NameTaken bool
}

// lan holds the directory for the packet hooks, which run on wireguard-go's
// read goroutine while the supervisor replaces it.
type lan struct {
	mu    sync.RWMutex
	rooms []DirectoryRoom
	names map[string][]netip.Addr
}

func (l *lan) set(d Directory) {
	names := map[string][]netip.Addr{}
	for _, r := range d.Rooms {
		for _, m := range r.Members {
			if label := roomname.Label(m.Nickname); label != "" && !m.NameTaken {
				names[label] = append(names[label], m.Address)
			}
		}
	}
	l.mu.Lock()
	l.rooms, l.names = d.Rooms, names
	l.mu.Unlock()
}

// outcome is what happens to a packet the system sent into the interface.
type outcome struct {
	// pass sends it on to wireguard-go unchanged.
	pass bool
	// replicas go to wireguard-go instead, one per member it was meant for.
	replicas [][]byte
	// reply goes back to the system, as if it came from the network.
	reply []byte
}

// inspect decides about one outgoing packet.
func (l *lan) inspect(pkt []byte) outcome {
	p, ok := parseIPv4(pkt)
	if !ok {
		return outcome{pass: true}
	}
	dst := p.dst()
	switch {
	case dst == DNSAddress:
		return outcome{reply: l.answerDNS(p)}
	case dst == limitedBroadcast || multicast.Contains(dst):
		// Every fragment goes, not only the first, which alone has the ports.
		if p.proto() != ipProtoUDP {
			return outcome{}
		}
		return outcome{replicas: l.replicate(p, nil)}
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, r := range l.rooms {
		if dst == broadcastOf(r.Network) {
			return outcome{replicas: l.replicateLocked(p, &r)}
		}
	}
	return outcome{pass: true}
}

func (l *lan) replicate(p ipv4, only *DirectoryRoom) [][]byte {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.replicateLocked(p, only)
}

// replicateLocked copies a broadcast to each member as unicast, from this
// device's address in that member's room so replies come back the right way.
// Members receive it on their own address, which sockets bound to 0.0.0.0, as
// game servers' are, take like the broadcast.
func (l *lan) replicateLocked(p ipv4, only *DirectoryRoom) [][]byte {
	var out [][]byte
	for _, r := range l.rooms {
		if only != nil && r.Network != only.Network {
			continue
		}
		for _, m := range r.Members {
			if m.Address == r.Self {
				continue
			}
			out = append(out, p.readdress(r.Self, m.Address))
		}
	}
	return out
}

func broadcastOf(network netip.Prefix) netip.Addr {
	a := network.Masked().Addr().As4()
	bits := network.Bits()
	for i := bits; i < 32; i++ {
		a[i/8] |= 1 << (7 - i%8)
	}
	return netip.AddrFrom4(a)
}

const dnsTTL = 10

// answerDNS answers a query to DNSAddress: A records for name.shade, and an
// empty answer or NXDOMAIN for anything else.
func (l *lan) answerDNS(p ipv4) []byte {
	udp, ok := p.udp()
	if !ok || udp[2] != 0 || udp[3] != 53 {
		return nil
	}
	var parser dnsmessage.Parser
	header, err := parser.Start(udp[udpHeader:])
	if err != nil || header.Response {
		return nil
	}
	question, err := parser.Question()
	if err != nil {
		return nil
	}

	resp := dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true, RecursionDesired: header.RecursionDesired}
	name := strings.ToLower(strings.TrimSuffix(question.Name.String(), "."))
	label, inDomain := strings.CutSuffix(name, "."+roomname.Domain)
	l.mu.RLock()
	addrs, known := l.names[label]
	l.mu.RUnlock()
	if !inDomain || !known || strings.Contains(label, ".") {
		resp.RCode = dnsmessage.RCodeNameError
	}

	b := dnsmessage.NewBuilder(nil, resp)
	b.EnableCompression()
	_ = b.StartQuestions()
	_ = b.Question(question)
	_ = b.StartAnswers()
	if resp.RCode == dnsmessage.RCodeSuccess && question.Type == dnsmessage.TypeA {
		for _, a := range addrs {
			rh := dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: dnsTTL}
			_ = b.AResource(rh, dnsmessage.AResource{A: a.As4()})
		}
	}
	msg, err := b.Finish()
	if err != nil {
		return nil
	}
	srcPort := uint16(udp[0])<<8 | uint16(udp[1])
	return buildUDP(netip.AddrPortFrom(DNSAddress, 53), netip.AddrPortFrom(p.src(), srcPort), msg)
}
