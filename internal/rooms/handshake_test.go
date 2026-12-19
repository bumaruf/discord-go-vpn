//go:build (linux && !android) || windows

package rooms

import (
	"fmt"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/tuntest"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

// When two members open their direct peers at once, a device can get the other's initiation
// and the response to its own together; wireguard-go before 2631ce9 then built a session whose
// receiving index was gone: it sent, and dropped every reply, while both sides showed the
// handshake Paths promotes on. Its handshake workers race only with GOMAXPROCS above 1.
func TestAHandshakeAfterCrossedInitiationsCarriesTrafficBothWays(t *testing.T) {
	a, b := newDevicePair(t)
	a.initiate(t, b)
	if !a.reaches(b) || !b.reaches(a) {
		t.Fatal("a plain handshake carries no traffic")
	}
	a.close()
	b.close()

	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			a, b := newDevicePair(t)
			defer a.close()
			defer b.close()
			crossHandshakes(t, a, b)
			// Crossed initiations may both fail, more than once; wireguard-go retries every 5 s or so.
			if !a.handshaken(20 * time.Second) {
				t.Fatal("the crossed handshakes never converged")
			}
			if !a.reaches(b) || !b.reaches(a) {
				t.Fatal("the handshake left a session that doesn't carry traffic both ways")
			}
		})
	}
}

// memberDevice is one member's room interface, its wireguard-go device in memory.
type memberDevice struct {
	dev  *device.Device
	tun  *tuntest.ChannelTUN
	bind *pipeBind
	pub  string
	addr netip.Addr
}

func newDevicePair(t *testing.T) (*memberDevice, *memberDevice) {
	t.Helper()
	bindA, bindB := newPipeBinds()
	a := newMemberDevice(t, bindA, netip.MustParseAddr("10.20.1.1"))
	b := newMemberDevice(t, bindB, netip.MustParseAddr("10.20.1.2"))
	a.addPeer(t, b)
	b.addPeer(t, a)
	for _, m := range []*memberDevice{a, b} {
		if err := m.dev.Up(); err != nil {
			t.Fatal(err)
		}
	}
	return a, b
}

func newMemberDevice(t *testing.T, bind *pipeBind, addr netip.Addr) *memberDevice {
	t.Helper()
	priv, pub, err := wg.NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	key, err := wg.HexKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	m := &memberDevice{tun: tuntest.NewChannelTUN(), bind: bind, pub: pub, addr: addr}
	m.dev = device.NewDevice(m.tun.TUN(), bind, device.NewLogger(device.LogLevelSilent, ""))
	if err := m.dev.IpcSet("private_key=" + key + "\n"); err != nil {
		t.Fatal(err)
	}
	return m
}

// addPeer leaves the keepalive off, unlike Apply, so that nothing initiates before the test does.
func (m *memberDevice) addPeer(t *testing.T, other *memberDevice) {
	t.Helper()
	m.setPeer(t, other, fmt.Sprintf("endpoint=pipe\nallowed_ip=%s/32\n", other.addr))
}

func (m *memberDevice) initiate(t *testing.T, other *memberDevice) {
	t.Helper()
	m.setPeer(t, other, fmt.Sprintf("persistent_keepalive_interval=%d\n", keepaliveSeconds))
}

func (m *memberDevice) setPeer(t *testing.T, other *memberDevice, uapi string) {
	t.Helper()
	key, err := wg.HexKey(other.pub)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.dev.IpcSet("public_key=" + key + "\n" + uapi); err != nil {
		t.Fatal(err)
	}
}

// crossHandshakes has both members initiate, b first, and hands a b's initiation and b's
// response to a's together.
func crossHandshakes(t *testing.T, a, b *memberDevice) {
	t.Helper()
	a.bind.hold()
	b.initiate(t, a)
	a.initiate(t, b)
	if !a.bind.release(2, time.Second) {
		t.Fatal("b sent a neither its initiation nor its response")
	}
}

// handshaken says whether m's peer shows a handshake within timeout, as Paths reads it.
func (m *memberDevice) handshaken(timeout time.Duration) bool {
	for end := time.Now().Add(timeout); time.Now().Before(end); time.Sleep(time.Millisecond) {
		uapi, err := m.dev.IpcGet()
		if err == nil && len(parseHandshakes(uapi)) > 0 {
			return true
		}
	}
	return false
}

// reaches says whether a packet from m arrives at other.
func (m *memberDevice) reaches(other *memberDevice) bool {
	select {
	case m.tun.Outbound <- tuntest.Ping(other.addr, m.addr):
	case <-time.After(200 * time.Millisecond):
		return false
	}
	select {
	case <-other.tun.Inbound:
		return true
	case <-time.After(200 * time.Millisecond):
		return false
	}
}

func (m *memberDevice) close() { m.dev.Close() }

// pipeBind joins two devices in memory. While held, what reaches it waits, so the test can
// hand the device several packets in one batch.
type pipeBind struct {
	other *pipeBind
	in    chan []byte

	mu      sync.Mutex
	held    [][]byte
	holding bool
	closed  chan struct{}
}

func newPipeBinds() (*pipeBind, *pipeBind) {
	a := &pipeBind{in: make(chan []byte, 64)}
	b := &pipeBind{in: make(chan []byte, 64), other: a}
	a.other = b
	return a, b
}

func (p *pipeBind) hold() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.holding = true
}

// release waits up to timeout for n held packets, then lets them all in at once.
func (p *pipeBind) release(n int, timeout time.Duration) bool {
	for end := time.Now().Add(timeout); ; time.Sleep(time.Millisecond) {
		p.mu.Lock()
		if len(p.held) >= n || time.Now().After(end) {
			got := len(p.held) >= n
			for _, pkt := range p.held {
				p.in <- pkt
			}
			p.held, p.holding = nil, false
			p.mu.Unlock()
			return got
		}
		p.mu.Unlock()
	}
}

func (p *pipeBind) deliver(pkt []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.holding {
		p.held = append(p.held, pkt)
		return
	}
	select {
	case p.in <- pkt:
	default:
	}
}

func (p *pipeBind) Open(uint16) ([]conn.ReceiveFunc, uint16, error) {
	closed := make(chan struct{})
	p.mu.Lock()
	p.closed = closed
	p.mu.Unlock()
	receive := func(bufs [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case <-closed:
			return 0, net.ErrClosed
		case pkt := <-p.in:
			n := 0
			for {
				sizes[n] = copy(bufs[n], pkt)
				eps[n] = pipeEndpoint{}
				n++
				if n == len(bufs) {
					return n, nil
				}
				select {
				case pkt = <-p.in:
				default:
					return n, nil
				}
			}
		}
	}
	return []conn.ReceiveFunc{receive}, 1, nil
}

func (p *pipeBind) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed != nil {
		close(p.closed)
		p.closed = nil
	}
	return nil
}

func (p *pipeBind) Send(bufs [][]byte, _ conn.Endpoint) error {
	for _, b := range bufs {
		p.other.deliver(append([]byte(nil), b...))
	}
	return nil
}

func (p *pipeBind) ParseEndpoint(string) (conn.Endpoint, error) { return pipeEndpoint{}, nil }
func (p *pipeBind) SetMark(uint32) error                        { return nil }
func (p *pipeBind) BatchSize() int                              { return 8 }

type pipeEndpoint struct{}

func (pipeEndpoint) ClearSrc()           {}
func (pipeEndpoint) SrcToString() string { return "" }
func (pipeEndpoint) DstToString() string { return "pipe" }
func (pipeEndpoint) DstToBytes() []byte  { return []byte("pipe") }
func (pipeEndpoint) DstIP() netip.Addr   { return netip.AddrFrom4([4]byte{127, 0, 0, 1}) }
func (pipeEndpoint) SrcIP() netip.Addr   { return netip.Addr{} }
