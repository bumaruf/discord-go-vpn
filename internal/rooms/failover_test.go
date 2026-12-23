//go:build (linux && !android) || windows

package rooms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/tuntest"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// room is two members and the server on this PC's loopback: real devices, with their hooks, but
// packets from the test instead of the system's.
type room struct {
	a, b *roomMate
	// cut drops what a device sends to the other's port, by the sender.
	cut struct{ a, b atomic.Bool }
}

type roomMate struct {
	dev   *Device
	tun   *tuntest.ChannelTUN
	self  netip.Addr
	pub   string
	priv  string
	relay Peer

	mu      sync.Mutex
	paths   *Paths
	arrived map[uint32][]byte
}

type cutBind struct {
	conn.Bind
	to  string
	cut *atomic.Bool
}

func (c *cutBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	if c.cut.Load() && ep.DstToString() == c.to {
		return nil
	}
	return c.Bind.Send(bufs, ep)
}

func newRoom(t *testing.T) *room {
	t.Helper()
	r := &room{}
	portA, portB, portR := freePort(t), freePort(t), freePort(t)
	r.a = newRoomMate(t, "10.20.1.1", portA, &cutBind{conn.NewDefaultBind(), local(portB), &r.cut.a})
	r.b = newRoomMate(t, "10.20.1.2", portB, &cutBind{conn.NewDefaultBind(), local(portA), &r.cut.b})

	priv, pub, err := wg.NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	server := tuntest.NewChannelTUN()
	relay := device.NewDevice(server.TUN(), conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(relay.Close)
	uapi := fmt.Sprintf("private_key=%s\nlisten_port=%d\n", hexOf(t, priv), portR)
	for _, m := range []*roomMate{r.a, r.b} {
		uapi += fmt.Sprintf("public_key=%s\nallowed_ip=%s/32\n", hexOf(t, m.pub), m.self)
		m.relay = Peer{PublicKey: pub, Endpoint: local(portR), AllowedIPs: prefixes("10.20.1.0/24")}
	}
	if err := relay.IpcSet(uapi); err != nil {
		t.Fatal(err)
	}
	if err := relay.Up(); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			select {
			case pkt := <-server.Inbound:
				select {
				case server.Outbound <- pkt:
				case <-stop:
					return
				}
			case <-stop:
				return
			}
		}
	}()

	for m, other := range map[*roomMate]*roomMate{r.a: r.b, r.b: r.a} {
		port := portA
		if other == r.b {
			port = portB
		}
		m.paths = NewPaths(func(netip.Addr) bool { return true })
		m.paths.SetMembers([]Member{{
			PublicKey: other.pub, Addresses: []netip.Addr{other.self}, Endpoints: []string{local(port)}, LANEndpoints: []string{local(port)},
		}}, time.Now())
		go m.collect(stop)
	}
	return r
}

func newRoomMate(t *testing.T, addr string, port int, bind conn.Bind) *roomMate {
	t.Helper()
	priv, pub, err := wg.NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	m := &roomMate{tun: tuntest.NewChannelTUN(), self: netip.MustParseAddr(addr), pub: pub, priv: priv, arrived: map[uint32][]byte{}}
	hooks := newHookedTUN(m.tun.TUN())
	dev := device.NewDevice(hooks, bind, device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(dev.Close)
	if err := dev.IpcSet(fmt.Sprintf("listen_port=%d\n", port)); err != nil {
		t.Fatal(err)
	}
	if err := dev.Up(); err != nil {
		t.Fatal(err)
	}
	// With its address applied already, Apply asks nothing of the system.
	m.dev = &Device{hooks: hooks, dev: dev, applied: Config{Addresses: m.addresses()}}
	return m
}

func (m *roomMate) addresses() []netip.Prefix {
	return []netip.Prefix{netip.PrefixFrom(m.self, roomBits)}
}

func freePort(t *testing.T) int {
	t.Helper()
	port, err := freeUDPPort()
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func local(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

func hexOf(t *testing.T, key string) string {
	t.Helper()
	h, err := wg.HexKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// configure puts the relay and the paths' peers on the device, direct when set.
func (m *roomMate) configure(t *testing.T, direct bool) {
	t.Helper()
	peers := append([]Peer{m.relay}, m.paths.Peers()...)
	peers[1].Direct = direct
	if err := m.dev.Apply(Config{PrivateKey: m.priv, Addresses: m.addresses(), Peers: peers}); err != nil {
		t.Fatal(err)
	}
}

// supervise does what roomsupervisor does at each tick, until the test ends.
func (m *roomMate) supervise(t *testing.T) {
	t.Helper()
	m.configure(t, false)
	stop := make(chan struct{})
	done := make(chan struct{})
	t.Cleanup(func() { close(stop); <-done })
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(500 * time.Millisecond):
			}
			m.mu.Lock()
			if m.paths.Update(m.dev.Handshakes(), m.dev.Heard(), time.Now()) {
				peers := append([]Peer{m.relay}, m.paths.Peers()...)
				if err := m.dev.Apply(Config{PrivateKey: m.priv, Addresses: m.addresses(), Peers: peers}); err != nil {
					t.Error(err)
				}
			}
			for _, p := range m.paths.Probes(time.Now()) {
				m.dev.Probe(m.self, p)
			}
			m.mu.Unlock()
		}
	}()
}

func (m *roomMate) direct() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paths.Peers()[0].Direct
}

func (m *roomMate) collect(stop chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case pkt := <-m.tun.Inbound:
			if p, ok := parseIPv4(pkt); ok && len(p.payload()) >= 12 {
				m.mu.Lock()
				m.arrived[binary.BigEndian.Uint32(p.payload()[8:])] = pkt
				m.mu.Unlock()
			}
		}
	}
}

func (m *roomMate) got(n uint32) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.arrived[n]
}

// send has m's system send a numbered datagram to the other, and returns it.
func (m *roomMate) send(to *roomMate, n uint32) []byte {
	pkt := buildUDP(netip.AddrPortFrom(m.self, 27015), netip.AddrPortFrom(to.self, 27015), binary.BigEndian.AppendUint32(nil, n))
	m.tun.Outbound <- pkt
	return pkt
}

func eventually(t *testing.T, what string, limit time.Duration, ok func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for !ok() {
		if time.Since(start) > limit {
			t.Fatalf("%s: not in %s", what, limit)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return time.Since(start)
}

func TestPacketsArriveWholeWhicheverWayEachSideSends(t *testing.T) {
	r := newRoom(t)
	n := uint32(0)
	for _, ways := range [][2]bool{{false, false}, {true, false}, {true, true}, {false, true}} {
		r.a.configure(t, ways[0])
		r.b.configure(t, ways[1])
		for _, leg := range [][2]*roomMate{{r.a, r.b}, {r.b, r.a}} {
			from, to := leg[0], leg[1]
			for range 20 {
				n++
				want := from.send(to, n)
				eventually(t, fmt.Sprintf("packet %d, with a and b direct = %v", n, ways), 8*time.Second, func() bool { return to.got(n) != nil })
				if got := to.got(n); !bytes.Equal(got, want) {
					t.Fatalf("with a and b direct = %v, arrived\n%x, want\n%x", ways, got, want)
				}
			}
		}
	}
}

// b is configured as v1's client does after a handshake: a's address moves to its direct peer.
func TestAV1ClientIsStillReached(t *testing.T) {
	r := newRoom(t)
	old := r.b.paths.Peers()[0]
	old.AllowedIPs, old.Members = []netip.Prefix{netip.PrefixFrom(r.a.self, 32)}, nil
	if err := r.b.dev.Apply(Config{PrivateKey: r.b.priv, Addresses: r.b.addresses(), Peers: []Peer{r.b.relay, old}}); err != nil {
		t.Fatal(err)
	}
	r.a.supervise(t)
	n := uint32(0)
	eventually(t, "v1's path", 20*time.Second, func() bool { n++; r.b.send(r.a, n); time.Sleep(50 * time.Millisecond); return r.a.direct() })
	eventually(t, "a packet from v1", 2*time.Second, func() bool { n++; r.b.send(r.a, n); time.Sleep(50 * time.Millisecond); return r.a.got(n) != nil })
	eventually(t, "a packet to v1", 2*time.Second, func() bool { n++; r.a.send(r.b, n); time.Sleep(50 * time.Millisecond); return r.b.got(n) != nil })
}

func TestABroadcastStormLeavesRoomForProbes(t *testing.T) {
	h := &hookedTUN{direct: linked(), wake: make(chan struct{}, 1)}
	for range 2 * maxPending {
		h.queue(make([]byte, 20))
	}
	probe := buildProbe(probeAsk, rafaAddr, biaAddr, 1)
	h.queueProbe(probe)
	buf, sizes := [][]byte{make([]byte, 100)}, []int{0}
	if h.takePending(buf, sizes, 0); !bytes.Equal(buf[0][:sizes[0]], probe) {
		t.Error("the probe didn't go first")
	}
}

func TestClosingLetsGoOfARead(t *testing.T) {
	h := newHookedTUN(tuntest.NewChannelTUN().TUN())
	read := make(chan error)
	go func() {
		_, err := h.Read([][]byte{make([]byte, 2000)}, []int{0}, 0)
		read <- err
	}()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-read:
		if !errors.Is(err, os.ErrClosed) {
			t.Errorf("Read = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Read outlived Close")
	}
}

// The gap in a stream of packets when the direct path dies, whole or one way, and its return.
func TestADeadDirectPathCostsAFewSeconds(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 20 s")
	}
	for name, cut := range map[string]func(*room, bool){
		"both ways":      func(r *room, on bool) { r.cut.a.Store(on); r.cut.b.Store(on) },
		"only a's":       func(r *room, on bool) { r.cut.a.Store(on) },
		"only b's sends": func(r *room, on bool) { r.cut.b.Store(on) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRoom(t)
			r.a.supervise(t)
			r.b.supervise(t)
			both := func(direct bool) func() bool {
				return func() bool { return r.a.direct() == direct && r.b.direct() == direct }
			}
			took := eventually(t, "the first direct path", 15*time.Second, both(true))
			t.Logf("direct after %s", took)

			// 50 packets a second each way, as a game does.
			var last atomic.Uint32
			stop, stopped := make(chan struct{}), make(chan struct{})
			sentAt := sync.Map{}
			go func() {
				defer close(stopped)
				for n := uint32(1); ; n++ {
					select {
					case <-stop:
						return
					case <-time.After(20 * time.Millisecond):
					}
					sentAt.Store(n, time.Now())
					r.a.send(r.b, n)
					r.b.send(r.a, n)
					last.Store(n)
				}
			}()
			longestGap := func(m *roomMate, from, to uint32) (gap time.Duration, lost int) {
				at := func(n uint32) time.Time { v, _ := sentAt.Load(n); return v.(time.Time) }
				good := at(from)
				for n := from; n <= to; n++ {
					if m.got(n) == nil {
						lost++
						continue
					}
					gap, good = max(gap, at(n).Sub(good)), at(n)
				}
				return gap, lost
			}

			time.Sleep(2 * time.Second)
			from := last.Load()
			cut(r, true)
			eventually(t, "the relay", 6*time.Second, both(false))
			time.Sleep(time.Second)
			to := last.Load()
			for side, m := range map[string]*roomMate{"a": r.a, "b": r.b} {
				gap, lost := longestGap(m, from, to)
				t.Logf("%s heard nothing for %s, %d packets lost", side, gap.Round(10*time.Millisecond), lost)
				if gap > 4*time.Second {
					t.Errorf("%s heard nothing for %s", side, gap)
				}
			}

			cut(r, false)
			from = last.Load()
			back := eventually(t, "the direct path again", 20*time.Second, both(true))
			t.Logf("direct again after %s", back.Round(10*time.Millisecond))
			time.Sleep(500 * time.Millisecond)
			to = last.Load()
			time.Sleep(200 * time.Millisecond)
			close(stop)
			<-stopped
			for side, m := range map[string]*roomMate{"a": r.a, "b": r.b} {
				if _, lost := longestGap(m, from, to); lost > 0 {
					t.Errorf("going back to the direct path lost %d packets to %s", lost, side)
				}
			}
		})
	}
}

func TestTheHookDropsTheTunnelsOwnDatagrams(t *testing.T) {
	h := newHookedTUN(tuntest.NewChannelTUN().TUN())
	defer h.Close()
	h.direct.port = 51900
	mine := buildUDP(netip.AddrPortFrom(rafaAddr, 51900), netip.AddrPortFrom(biaAddr, 4000), []byte("x"))
	h.sizes[0] = copy(h.bufs[0], mine)
	if kept := h.takeArrived(1, [][]byte{make([]byte, maxPacket)}, make([]int, 1), 0); kept != 0 {
		t.Error("the tunnel's own datagram went into the tunnel")
	}
}

func TestTheHookCountsOnlyWhatMembersAndThisPCSendEachOther(t *testing.T) {
	h := newHookedTUN(discardTUN{tuntest.NewChannelTUN().TUN()})
	defer h.Close()
	h.direct.set(configOf(rafaAddr, biaAddr))
	h.lan.set(Directory{Rooms: []DirectoryRoom{{
		Network: netip.MustParsePrefix("10.20.7.0/24"), Self: rafaAddr, Members: []DirectoryMember{{Address: biaAddr}},
	}}})
	send := func(pkt []byte) {
		h.sizes[0] = copy(h.bufs[0], pkt)
		h.takeArrived(1, [][]byte{make([]byte, maxPacket)}, make([]int, 1), 0)
	}
	receive := func(pkt []byte) {
		if _, err := h.Write([][]byte{pkt}, 0); err != nil {
			t.Fatal(err)
		}
	}
	send(buildUDP(netip.AddrPortFrom(rafaAddr, 137), netip.AddrPortFrom(limitedBroadcast, 137), []byte("x")))
	send(buildUDP(netip.AddrPortFrom(rafaAddr, 4000), netip.AddrPortFrom(DNSAddress, 53), []byte("x")))
	receive(buildProbe(probeAsk, directSource(biaAddr), directDestination(rafaAddr), 1))
	if got := h.packets.Load(); got != 0 {
		t.Errorf("%d packets counted with nobody at it", got)
	}
	send(tcpSegment(rafaAddr, biaAddr))
	receive(tcpSegment(biaAddr, rafaAddr))
	if got := h.packets.Load(); got != 2 {
		t.Errorf("%d packets counted, want 2", got)
	}
}

// discardTUN takes what is written to the system.
type discardTUN struct{ tun.Device }

func (discardTUN) Write(bufs [][]byte, _ int) (int, error) { return len(bufs), nil }
