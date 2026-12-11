//go:build linux || windows

package rooms

import (
	"errors"
	"os"
	"sync"

	"golang.zx2c4.com/wireguard/tun"
)

var errSwapClosed = errors.New("a interface das salas foi fechada")

// SwapTUN is a TUN whose underlying device can be replaced while wireguard-go
// runs on it: Android changes a VPN's addresses only by establishing a new
// interface. Reads wait until the first device arrives, and a read cut short
// by a swap continues on the new device instead of failing.
type SwapTUN struct {
	mtu    int
	events chan tun.Event

	mu      sync.Mutex
	cur     tun.Device
	gen     int
	changed chan struct{}
	closed  bool
}

func NewSwapTUN(mtu int) *SwapTUN {
	s := &SwapTUN{mtu: mtu, events: make(chan tun.Event, 1), changed: make(chan struct{})}
	s.events <- tun.EventUp
	return s
}

// Swap makes next the device and closes the previous one.
func (s *SwapTUN) Swap(next tun.Device) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = next.Close()
		return
	}
	prev := s.cur
	s.cur = next
	s.gen++
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
	if prev != nil {
		_ = prev.Close()
	}
}

// current returns the device, waiting for one, with its generation.
func (s *SwapTUN) current() (tun.Device, int, error) {
	for {
		s.mu.Lock()
		cur, gen, changed, closed := s.cur, s.gen, s.changed, s.closed
		s.mu.Unlock()
		if closed {
			return nil, 0, errSwapClosed
		}
		if cur != nil {
			return cur, gen, nil
		}
		<-changed
	}
}

func (s *SwapTUN) swappedSince(gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen != gen && !s.closed
}

func (s *SwapTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	for {
		cur, gen, err := s.current()
		if err != nil {
			return 0, err
		}
		n, err := cur.Read(bufs, sizes, offset)
		if err != nil && s.swappedSince(gen) {
			continue
		}
		return n, err
	}
}

// Write drops packets while no device is up, as a link that is down would.
func (s *SwapTUN) Write(bufs [][]byte, offset int) (int, error) {
	s.mu.Lock()
	cur, gen, closed := s.cur, s.gen, s.closed
	s.mu.Unlock()
	if closed {
		return 0, errSwapClosed
	}
	if cur == nil {
		return len(bufs), nil
	}
	n, err := cur.Write(bufs, offset)
	if err != nil && s.swappedSince(gen) {
		return len(bufs), nil
	}
	return n, err
}

func (s *SwapTUN) File() *os.File           { return nil }
func (s *SwapTUN) MTU() (int, error)        { return s.mtu, nil }
func (s *SwapTUN) Name() (string, error)    { return InterfaceName, nil }
func (s *SwapTUN) Events() <-chan tun.Event { return s.events }
func (s *SwapTUN) BatchSize() int           { return 1 }

func (s *SwapTUN) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	cur := s.cur
	s.cur = nil
	close(s.changed)
	close(s.events)
	s.mu.Unlock()
	if cur != nil {
		return cur.Close()
	}
	return nil
}
