package rooms

import (
	"encoding/binary"
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func ap(s string) netip.AddrPort { return netip.MustParseAddrPort(s) }
func addr(s string) netip.Addr   { return netip.MustParseAddr(s) }

func testLAN() *lan {
	l := &lan{}
	l.set(Directory{Rooms: []DirectoryRoom{
		{Network: netip.MustParsePrefix("10.20.7.0/24"), Self: addr("10.20.7.1"), Members: []DirectoryMember{
			{Nickname: "Otávio", Address: addr("10.20.7.1")},
			{Nickname: "Bia Souza", Address: addr("10.20.7.3")},
			{Nickname: "lucas", Address: addr("10.20.7.4")},
		}},
		{Network: netip.MustParsePrefix("10.20.9.0/24"), Self: addr("10.20.9.2"), Members: []DirectoryMember{
			{Nickname: "Otávio", Address: addr("10.20.9.2")},
			{Nickname: "bia souza", Address: addr("10.20.9.5")},
		}},
	}})
	return l
}

// valid recomputes both checksums from scratch.
func valid(t *testing.T, pkt []byte) {
	t.Helper()
	p, ok := parseIPv4(pkt)
	if !ok {
		t.Fatal("not IPv4")
	}
	if checksum(p[:p.headerLen()], 0) != 0 {
		t.Error("bad IPv4 checksum")
	}
	udp, ok := p.udp()
	if !ok {
		return
	}
	s, d := p.src().As4(), p.dst().As4()
	pseudo := uint32(binary.BigEndian.Uint16(s[0:2])) + uint32(binary.BigEndian.Uint16(s[2:4])) +
		uint32(binary.BigEndian.Uint16(d[0:2])) + uint32(binary.BigEndian.Uint16(d[2:4])) + ipProtoUDP + uint32(len(udp))
	if checksum(udp, pseudo) != 0 {
		t.Error("bad UDP checksum")
	}
}

func query(t *testing.T, name string, qtype dnsmessage.Type) []byte {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 77, RecursionDesired: true})
	_ = b.StartQuestions()
	_ = b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(name), Type: qtype, Class: dnsmessage.ClassINET})
	msg, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return buildUDP(ap("10.20.7.1:40001"), netip.AddrPortFrom(DNSAddress, 53), msg)
}

func answer(t *testing.T, reply []byte) (dnsmessage.Message, ipv4) {
	t.Helper()
	if reply == nil {
		t.Fatal("no reply")
	}
	valid(t, reply)
	p, _ := parseIPv4(reply)
	udp, _ := p.udp()
	var m dnsmessage.Message
	if err := m.Unpack(udp[udpHeader:]); err != nil {
		t.Fatal(err)
	}
	return m, p
}

func TestDNSAnswersRoomNames(t *testing.T) {
	out := testLAN().inspect(query(t, "Bia-Souza.shade.", dnsmessage.TypeA))
	if out.pass || len(out.replicas) != 0 {
		t.Fatalf("outcome = %+v", out)
	}
	m, p := answer(t, out.reply)
	if p.src() != DNSAddress || p.dst() != addr("10.20.7.1") || m.ID != 77 || !m.Response || m.RCode != dnsmessage.RCodeSuccess {
		t.Fatalf("reply %v→%v %+v", p.src(), p.dst(), m.Header)
	}
	if udp, _ := p.udp(); binary.BigEndian.Uint16(udp[2:4]) != 40001 {
		t.Fatal("reply to the wrong port")
	}
	if len(m.Answers) != 2 {
		t.Fatalf("answers = %v", m.Answers)
	}
	if a := m.Answers[0].Body.(*dnsmessage.AResource).A; netip.AddrFrom4(a) != addr("10.20.7.3") {
		t.Fatalf("first answer %v", a)
	}
}

func TestDNSAnswersATakenNameForItsOwnerOnly(t *testing.T) {
	var l lan
	l.set(Directory{Rooms: []DirectoryRoom{{Network: netip.MustParsePrefix("10.20.7.0/24"), Self: addr("10.20.7.1"), Members: []DirectoryMember{
		{Nickname: "Ráfa", Address: addr("10.20.7.2"), NameTaken: true},
		{Nickname: "Rafa", Address: addr("10.20.7.3")},
	}}}})
	m, _ := answer(t, l.inspect(query(t, "rafa.shade.", dnsmessage.TypeA)).reply)
	if len(m.Answers) != 1 || netip.AddrFrom4(m.Answers[0].Body.(*dnsmessage.AResource).A) != addr("10.20.7.3") {
		t.Errorf("answers = %v, want only the owner's", m.Answers)
	}
}

func TestDNSRefusesUnknownNames(t *testing.T) {
	for _, name := range []string{"ninguem.shade.", "example.com.", "a.bia-souza.shade."} {
		m, _ := answer(t, testLAN().inspect(query(t, name, dnsmessage.TypeA)).reply)
		if m.RCode != dnsmessage.RCodeNameError || len(m.Answers) != 0 {
			t.Errorf("%s: %+v", name, m)
		}
	}
	m, _ := answer(t, testLAN().inspect(query(t, "lucas.shade.", dnsmessage.TypeAAAA)).reply)
	if m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 0 {
		t.Errorf("AAAA: %+v", m)
	}
}

func TestRoomBroadcastGoesToEachMember(t *testing.T) {
	pkt := buildUDP(ap("10.20.7.1:27036"), ap("10.20.7.255:27036"), []byte("descoberta"))
	out := testLAN().inspect(pkt)
	if out.pass || len(out.replicas) != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	for i, want := range []string{"10.20.7.3", "10.20.7.4"} {
		valid(t, out.replicas[i])
		p, _ := parseIPv4(out.replicas[i])
		if p.dst() != addr(want) || p.src() != addr("10.20.7.1") {
			t.Errorf("replica %d: %v→%v", i, p.src(), p.dst())
		}
	}
}

func TestLimitedBroadcastReachesEveryRoomFromTheRightAddress(t *testing.T) {
	pkt := buildUDP(ap("10.20.7.1:27036"), ap("255.255.255.255:27036"), []byte("x"))
	out := testLAN().inspect(pkt)
	if len(out.replicas) != 3 {
		t.Fatalf("replicas = %d", len(out.replicas))
	}
	p, _ := parseIPv4(out.replicas[2])
	valid(t, out.replicas[2])
	if p.src() != addr("10.20.9.2") || p.dst() != addr("10.20.9.5") {
		t.Fatalf("other room replica %v→%v", p.src(), p.dst())
	}
}

func TestEveryFragmentOfABroadcastIsReplicated(t *testing.T) {
	pkt := buildUDP(ap("10.20.7.1:27036"), ap("255.255.255.255:27036"), []byte("x"))
	pkt[7] = 100 // the offset of a later fragment
	if out := testLAN().inspect(pkt); len(out.replicas) != 3 {
		t.Errorf("replicas = %d, want 3", len(out.replicas))
	}
}

func TestOrdinaryPacketsPass(t *testing.T) {
	if !testLAN().inspect(buildUDP(ap("10.20.7.1:1"), ap("10.20.7.3:2"), nil)).pass {
		t.Fatal("unicast didn't pass")
	}
	if !testLAN().inspect([]byte{0x60, 0, 0, 0}).pass {
		t.Fatal("non-IPv4 didn't pass")
	}
}

func TestBroadcastOf(t *testing.T) {
	if got := broadcastOf(netip.MustParsePrefix("10.20.7.0/24")); got != addr("10.20.7.255") {
		t.Fatal(got)
	}
}
