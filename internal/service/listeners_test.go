package service

import (
	"errors"
	"net"
	"testing"
	"time"
)

func tcpListener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestJoinedListenersAcceptFromEach(t *testing.T) {
	a, b := tcpListener(t), tcpListener(t)
	ln := joinListeners([]net.Listener{a, b})
	defer ln.Close()
	for _, addr := range []net.Addr{a.Addr(), b.Addr()} {
		c, err := net.Dial("tcp", addr.String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		got, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		if got.LocalAddr().String() != addr.String() {
			t.Fatalf("accepted on %s, dialed %s", got.LocalAddr(), addr)
		}
		_ = got.Close()
	}
}

func TestClosingJoinedListenersClosesEach(t *testing.T) {
	a, b := tcpListener(t), tcpListener(t)
	ln := joinListeners([]net.Listener{a, b})
	done := make(chan error, 1)
	go func() { _, err := ln.Accept(); done <- err }()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Accept after Close = %v", err)
	}
	for _, l := range []net.Listener{a, b} {
		if _, err := net.Dial("tcp", l.Addr().String()); err == nil {
			t.Fatalf("%s still accepts", l.Addr())
		}
	}
}

func TestJoiningOneListenerReturnsIt(t *testing.T) {
	a := tcpListener(t)
	defer a.Close()
	if ln := joinListeners([]net.Listener{a}); ln != a {
		t.Fatal("wrapped a single listener")
	}
}

func TestRetryingListenerOpensOnceFree(t *testing.T) {
	busy := true
	var opened net.Listener
	ln := retryListen(func() (net.Listener, error) {
		if busy {
			busy = false
			return nil, errors.New("pipe busy")
		}
		opened = tcpListener(t)
		return opened, nil
	}, time.Millisecond)
	defer ln.Close()
	accepted := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			_ = c.Close()
		}
		accepted <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if l := ln.(*retrying).current(); l != nil {
			c, err := net.Dial("tcp", l.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never opened")
		}
		time.Sleep(time.Millisecond)
	}
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
}

func TestClosingARetryingListenerStopsIt(t *testing.T) {
	ln := retryListen(func() (net.Listener, error) { return nil, errors.New("pipe busy") }, time.Millisecond)
	done := make(chan error, 1)
	go func() { _, err := ln.Accept(); done <- err }()
	_ = ln.Close()
	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Accept = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Accept kept retrying after Close")
	}
}

type failingListener struct {
	net.Listener
	err error
}

func (f failingListener) Accept() (net.Conn, error) { return nil, f.err }

func TestJoinedListenersReportAFailure(t *testing.T) {
	broken := errors.New("socket gone")
	a, b := tcpListener(t), tcpListener(t)
	ln := joinListeners([]net.Listener{failingListener{a, broken}, b})
	defer ln.Close()
	if _, err := ln.Accept(); !errors.Is(err, broken) {
		t.Fatalf("Accept = %v, want %v", err, broken)
	}
}
