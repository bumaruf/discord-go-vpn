//go:build (linux && !android) || windows

package rooms

import (
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// The member reaches this PC by a way that is closed from here, and knocks there again and again.
func TestAMemberKnockingFromOneSideDoesntKeepThisPCQuiet(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 10 s")
	}
	t.Parallel()
	const (
		aRouted, aLAN = "10.30.1.2:1", "192.168.77.1:1"
		bRouted, bLAN = "10.30.2.2:1", "192.168.77.2:1"
	)
	network := wires{}
	a := newRoomMate(t, "10.20.1.1", 1, network.bind(aRouted, aLAN))
	b := newRoomMate(t, "10.20.1.2", 1, network.bind(bRouted, bLAN))
	network[netip.MustParseAddrPort(aRouted)].blocked = true

	know := func(m, other *roomMate, spread time.Duration, endpoints ...string) {
		_, relay, err := wg.NewKeyPair()
		if err != nil {
			t.Fatal(err)
		}
		m.relay = Peer{PublicKey: relay, Endpoint: "203.0.113.1:51822", AllowedIPs: prefixes("10.20.1.0/24")}
		m.paths = NewPaths(func(netip.Addr) bool { return true })
		m.paths.spread = func() time.Duration { return spread }
		m.paths.SetMembers([]Member{{PublicKey: other.pub, Addresses: []netip.Addr{other.self}, Endpoints: endpoints}}, time.Now())
		m.supervise(t)
	}
	know(a, b, 0, bRouted, bLAN)
	// b's handshakes come 2 s and 7 s after a's first: 4 s before a's next turn, which starts at
	// 6 s, and after it.
	time.Sleep(2 * time.Second)
	know(b, a, time.Second, aRouted)
	took := eventually(t, "the way that works", 12*time.Second, func() bool { return a.direct() && b.direct() })
	t.Logf("direct after %s", took)
}

// wires joins devices in memory by their addresses, each with one on the routed 10.30.0.0/16 and
// one on the LAN.
type wires map[netip.AddrPort]*plug

type plug struct {
	*wiredBind
	addr    netip.AddrPort
	blocked bool // what leaves by it is lost
}

func (w wires) bind(addrs ...string) *wiredBind {
	b := &wiredBind{wires: w, in: make(chan wiredPacket, 64)}
	for _, a := range addrs {
		p := &plug{wiredBind: b, addr: netip.MustParseAddrPort(a)}
		b.plugs = append(b.plugs, p)
		w[p.addr] = p
	}
	return b
}

type wiredPacket struct {
	data []byte
	from netip.AddrPort
}

type wiredBind struct {
	wires  wires
	plugs  []*plug
	in     chan wiredPacket
	mu     sync.Mutex
	closed chan struct{}
}

func (b *wiredBind) Open(uint16) ([]conn.ReceiveFunc, uint16, error) {
	closed := make(chan struct{})
	b.mu.Lock()
	b.closed = closed
	b.mu.Unlock()
	receive := func(bufs [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case <-closed:
			return 0, net.ErrClosed
		case p := <-b.in:
			sizes[0], eps[0] = copy(bufs[0], p.data), wiredEndpoint(p.from)
			return 1, nil
		}
	}
	return []conn.ReceiveFunc{receive}, 1, nil
}

func (b *wiredBind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed != nil {
		close(b.closed)
		b.closed = nil
	}
	return nil
}

func (b *wiredBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	to, ok := b.wires[netip.AddrPort(ep.(wiredEndpoint))]
	if !ok {
		return nil
	}
	i := slices.IndexFunc(b.plugs, func(p *plug) bool { return p.addr.Addr().As4()[0] == to.addr.Addr().As4()[0] })
	if b.plugs[i].blocked {
		return nil
	}
	for _, buf := range bufs {
		select {
		case to.in <- wiredPacket{slices.Clone(buf), b.plugs[i].addr}:
		default:
		}
	}
	return nil
}

func (b *wiredBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	a, err := netip.ParseAddrPort(s)
	return wiredEndpoint(a), err
}
func (b *wiredBind) SetMark(uint32) error { return nil }
func (b *wiredBind) BatchSize() int       { return 1 }

type wiredEndpoint netip.AddrPort

func (e wiredEndpoint) ClearSrc()           {}
func (e wiredEndpoint) SrcToString() string { return "" }
func (e wiredEndpoint) DstToString() string { return netip.AddrPort(e).String() }
func (e wiredEndpoint) DstToBytes() []byte  { b, _ := netip.AddrPort(e).MarshalBinary(); return b }
func (e wiredEndpoint) DstIP() netip.Addr   { return netip.AddrPort(e).Addr() }
func (e wiredEndpoint) SrcIP() netip.Addr   { return netip.Addr{} }
