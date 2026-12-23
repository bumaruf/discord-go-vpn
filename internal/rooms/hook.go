//go:build (linux && !android) || windows

package rooms

import (
	"os"
	"sync"
	"sync/atomic"

	"golang.zx2c4.com/wireguard/tun"
)

const (
	// maxPending bounds the packets of its own waiting for wireguard-go, so a broadcast
	// storm drops copies instead of growing memory.
	maxPending = 512
	maxProbes  = 64
	maxPacket  = 1<<16 - 1
)

// hookedTUN sits between the system and wireguard-go: it answers .shade
// queries, turns broadcasts into one copy per member before encryption, and
// picks between the relay and the direct peer for each packet.
type hookedTUN struct {
	tun.Device
	lan    *lan
	direct *directLinks
	// packets counts what the system and the members sent each other.
	packets atomic.Uint64

	mu      sync.Mutex
	pending [][]byte
	// probes go first, and a broadcast storm doesn't take their place.
	probes [][]byte
	// wake tells Read that something is pending while the system sends nothing.
	wake chan struct{}

	// The system's packets, read apart because nothing interrupts that read. bufs and sizes are
	// Read's between arrived and taken, and the reader's otherwise.
	bufs    [][]byte
	sizes   []int
	arrived chan arrival
	taken   chan struct{}
	closing sync.Once
	closed  chan struct{}
}

type arrival struct {
	n   int
	err error
}

func newHookedTUN(dev tun.Device) *hookedTUN {
	h := &hookedTUN{
		Device: dev, lan: &lan{}, direct: &directLinks{},
		wake: make(chan struct{}, 1), arrived: make(chan arrival), taken: make(chan struct{}), closed: make(chan struct{}),
		bufs: make([][]byte, dev.BatchSize()), sizes: make([]int, dev.BatchSize()),
	}
	for i := range h.bufs {
		h.bufs[i] = make([]byte, maxPacket)
	}
	go h.readSystem()
	return h
}

func (h *hookedTUN) readSystem() {
	for {
		n, err := h.Device.Read(h.bufs, h.sizes, 0)
		select {
		case h.arrived <- arrival{n, err}:
		case <-h.closed:
			return
		}
		select {
		case <-h.taken:
		case <-h.closed:
			return
		}
	}
}

func (h *hookedTUN) Close() error {
	h.closing.Do(func() { close(h.closed) })
	return h.Device.Close()
}

func (h *hookedTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	for {
		if n := h.takePending(bufs, sizes, offset); n > 0 {
			return n, nil
		}
		select {
		case <-h.wake:
		case got := <-h.arrived:
			kept := h.takeArrived(got.n, bufs, sizes, offset)
			select {
			case h.taken <- struct{}{}:
			case <-h.closed:
			}
			if kept > 0 || got.err != nil || got.n == 0 {
				return kept, got.err
			}
		case <-h.closed:
			return 0, os.ErrClosed
		}
	}
}

func (h *hookedTUN) takeArrived(n int, bufs [][]byte, sizes []int, offset int) int {
	kept := 0
	for i := range n {
		pkt := h.bufs[i][:h.sizes[i]]
		out := h.lan.inspect(pkt)
		switch {
		case out.pass:
			if !h.direct.outgoing(pkt) {
				continue
			}
			sizes[kept] = copy(bufs[kept][offset:], pkt)
			kept++
			h.packets.Add(1)
		case out.reply != nil:
			h.writeBack(out.reply, offset)
		case len(out.replicas) > 0:
			for _, replica := range out.replicas {
				h.direct.outgoing(replica)
			}
			h.queue(out.replicas...)
		}
	}
	return kept
}

func (h *hookedTUN) takePending(bufs [][]byte, sizes []int, offset int) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, queue := range []*[][]byte{&h.probes, &h.pending} {
		for n < len(bufs) && len(*queue) > 0 {
			pkt := (*queue)[0]
			*queue = (*queue)[1:]
			if len(bufs[n])-offset < len(pkt) {
				continue
			}
			sizes[n] = copy(bufs[n][offset:], pkt)
			n++
		}
	}
	return n
}

// queue hands pkts, readdressed already, to wireguard-go.
func (h *hookedTUN) queue(pkts ...[]byte) {
	h.mu.Lock()
	room := max(maxPending-len(h.pending), 0)
	h.pending = append(h.pending, pkts[:min(len(pkts), room)]...)
	h.mu.Unlock()
	h.wakeRead()
}

func (h *hookedTUN) queueProbe(pkt []byte) {
	h.mu.Lock()
	if len(h.probes) < maxProbes {
		h.probes = append(h.probes, pkt)
	}
	h.mu.Unlock()
	h.wakeRead()
}

func (h *hookedTUN) wakeRead() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

// Write takes what wireguard-go received. Its caller doesn't use bufs' order again.
func (h *hookedTUN) Write(bufs [][]byte, offset int) (int, error) {
	kept := bufs[:0]
	for _, buf := range bufs {
		keep, answer := h.direct.incoming(buf[offset:])
		if answer != nil {
			h.queueProbe(answer)
		}
		if keep {
			kept = append(kept, buf)
		}
	}
	if len(kept) == 0 {
		return len(bufs), nil
	}
	h.packets.Add(uint64(len(kept)))
	return h.Device.Write(kept, offset)
}

// writeBack hands pkt to the system as if it arrived from the network; the
// device wants the same headroom before the packet as on reads.
func (h *hookedTUN) writeBack(pkt []byte, offset int) {
	buf := make([]byte, offset+len(pkt))
	copy(buf[offset:], pkt)
	_, _ = h.Device.Write([][]byte{buf}, offset)
}
