package rooms

import (
	"errors"
	"net"
	"net/netip"
	"runtime"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"golang.zx2c4.com/wireguard/conn"
)

func TestAClosedPortDoesNotEndReceiving(t *testing.T) {
	bind := newBind()
	receive, port, err := bind.Open(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bind.Close() })

	closed, err := bind.ParseEndpoint(closedPort(t))
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := bind.Send([][]byte{[]byte("anyone?")}, closed); err != nil {
			t.Logf("sending to the closed port: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	relay, err := net.Dial("udp4", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port).String())
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	if _, err := relay.Write([]byte("relay")); err != nil {
		t.Fatal(err)
	}

	got := make(chan error, 1)
	go func() {
		text, err := receiveOne(receive[0], bind.BatchSize())
		if err == nil && text != "relay" {
			err = errors.New("received " + text)
		}
		got <- err
	}()
	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("receiving after a closed port answered: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the packet never came")
	}
}

func closedPort(t *testing.T) string {
	t.Helper()
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().String()
}

func receiveOne(receive conn.ReceiveFunc, batch int) (string, error) {
	bufs, sizes, eps := make([][]byte, batch), make([]int, batch), make([]conn.Endpoint, batch)
	for i := range bufs {
		bufs[i] = make([]byte, maxPacket)
	}
	n, err := receive(bufs, sizes, eps)
	if err != nil || n == 0 {
		return "", err
	}
	return string(bufs[0][:sizes[0]]), nil
}

func TestReceivingGoesOnUntilTheBindCloses(t *testing.T) {
	answers := []error{syscall.ECONNRESET, syscall.EHOSTUNREACH, nil, net.ErrClosed}
	calls := 0
	receive := keepReceiving(func([][]byte, []int, []conn.Endpoint) (int, error) {
		err := answers[calls]
		calls++
		if err != nil {
			return 0, err
		}
		return 1, nil
	})
	if n, err := receive(nil, nil, nil); n != 1 || err != nil {
		t.Fatalf("after two failed reads = %d, %v; want the packet", n, err)
	}
	if _, err := receive(nil, nil, nil); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("on a closed bind = %v, want net.ErrClosed", err)
	}
}

func TestABurstOfErrorsHardlyDelaysTheNextPacket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		left := 300
		receive := keepReceiving(func([][]byte, []int, []conn.Endpoint) (int, error) {
			if left--; left >= 0 {
				return 0, syscall.ECONNRESET
			}
			return 1, nil
		})
		start := time.Now()
		if _, err := receive(nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if late := time.Since(start); late > time.Second {
			t.Errorf("the packet after 300 errors came %v late", late)
		}
	})
}

func TestOnlyWindowsWrapsTheBind(t *testing.T) {
	if _, wrapped := newBind().(lastingBind); wrapped != (runtime.GOOS == "windows") {
		t.Errorf("wrapped = %v on %s", wrapped, runtime.GOOS)
	}
}
