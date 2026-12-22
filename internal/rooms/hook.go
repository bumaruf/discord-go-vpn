//go:build (linux && !android) || windows

package rooms

import (
	"sync"

	"golang.zx2c4.com/wireguard/tun"
)

// maxPending bounds the replicas waiting for wireguard-go, so a broadcast
// storm drops copies instead of growing memory.
const maxPending = 512

// hookedTUN sits between the system and wireguard-go: it answers .shade
// queries and turns broadcasts into one copy per member before encryption.
type hookedTUN struct {
	tun.Device
	lan *lan

	mu      sync.Mutex
	pending [][]byte
}

func (h *hookedTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	for {
		if n := h.takePending(bufs, sizes, offset); n > 0 {
			return n, nil
		}
		n, err := h.Device.Read(bufs, sizes, offset)
		kept := 0
		for i := range n {
			pkt := bufs[i][offset : offset+sizes[i]]
			out := h.lan.inspect(pkt)
			switch {
			case out.pass:
				if kept != i {
					copy(bufs[kept][offset:], pkt)
					sizes[kept] = sizes[i]
				}
				kept++
			case out.reply != nil:
				h.writeBack(out.reply, offset)
			case len(out.replicas) > 0:
				h.queue(out.replicas)
			}
		}
		if kept > 0 || err != nil || n == 0 {
			return kept, err
		}
	}
}

func (h *hookedTUN) takePending(bufs [][]byte, sizes []int, offset int) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for n < len(bufs) && len(h.pending) > 0 {
		pkt := h.pending[0]
		h.pending = h.pending[1:]
		if len(bufs[n])-offset < len(pkt) {
			continue
		}
		sizes[n] = copy(bufs[n][offset:], pkt)
		n++
	}
	return n
}

func (h *hookedTUN) queue(pkts [][]byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room := maxPending - len(h.pending)
	if room <= 0 {
		return
	}
	h.pending = append(h.pending, pkts[:min(len(pkts), room)]...)
}

// writeBack hands pkt to the system as if it arrived from the network; the
// device wants the same headroom before the packet as on reads.
func (h *hookedTUN) writeBack(pkt []byte, offset int) {
	buf := make([]byte, offset+len(pkt))
	copy(buf[offset:], pkt)
	_, _ = h.Write([][]byte{buf}, offset)
}
