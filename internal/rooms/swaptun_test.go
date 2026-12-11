//go:build linux || windows

package rooms

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

// fakeTUN reads what is sent on in and fails once closed.
type fakeTUN struct {
	in     chan []byte
	closed chan struct{}
	wrote  [][]byte
}

func newFakeTUN() *fakeTUN { return &fakeTUN{in: make(chan []byte, 4), closed: make(chan struct{})} }

func (f *fakeTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case p := <-f.in:
		sizes[0] = copy(bufs[0][offset:], p)
		return 1, nil
	case <-f.closed:
		return 0, os.ErrClosed
	}
}

func (f *fakeTUN) Write(bufs [][]byte, offset int) (int, error) {
	select {
	case <-f.closed:
		return 0, os.ErrClosed
	default:
	}
	for _, b := range bufs {
		f.wrote = append(f.wrote, b[offset:])
	}
	return len(bufs), nil
}

func (f *fakeTUN) File() *os.File           { return nil }
func (f *fakeTUN) MTU() (int, error)        { return 1280, nil }
func (f *fakeTUN) Name() (string, error)    { return "fake", nil }
func (f *fakeTUN) Events() <-chan tun.Event { return nil }
func (f *fakeTUN) BatchSize() int           { return 1 }
func (f *fakeTUN) Close() error             { close(f.closed); return nil }

func readOne(t *testing.T, s *SwapTUN) (string, error) {
	t.Helper()
	got := make(chan string, 1)
	errs := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		sizes := make([]int, 1)
		if _, err := s.Read([][]byte{buf}, sizes, 0); err != nil {
			errs <- err
			return
		}
		got <- string(buf[:sizes[0]])
	}()
	select {
	case p := <-got:
		return p, nil
	case err := <-errs:
		return "", err
	case <-time.After(5 * time.Second):
		t.Fatal("read never returned")
		return "", nil
	}
}

func TestSwapTUNReadsFromWhicheverDeviceIsCurrent(t *testing.T) {
	s := NewSwapTUN(1280)
	if ev := <-s.Events(); ev != tun.EventUp {
		t.Fatalf("first event = %v", ev)
	}
	// Writes before any device are dropped, not failed.
	if n, err := s.Write([][]byte{[]byte("x")}, 0); n != 1 || err != nil {
		t.Fatalf("Write before a device = %d, %v", n, err)
	}

	first := newFakeTUN()
	first.in <- []byte("one")
	s.Swap(first)
	if p, err := readOne(t, s); p != "one" || err != nil {
		t.Fatalf("read = %q, %v", p, err)
	}

	// A read waiting on the first device moves to the second when it is swapped in.
	second := newFakeTUN()
	result := make(chan string, 1)
	go func() {
		p, _ := readOne(t, s)
		result <- p
	}()
	time.Sleep(50 * time.Millisecond)
	second.in <- []byte("two")
	s.Swap(second)
	if p := <-result; p != "two" {
		t.Fatalf("read after swap = %q", p)
	}
	select {
	case <-first.closed:
	default:
		t.Fatal("the replaced device was left open")
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readOne(t, s); !errors.Is(err, errSwapClosed) {
		t.Fatalf("read after Close = %v", err)
	}
}
