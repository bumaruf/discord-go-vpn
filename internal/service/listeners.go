package service

import (
	"errors"
	"net"
	"sync"
	"time"
)

// joinListeners accepts from every listener as one, so the service can listen
// under its current name and the old ones.
func joinListeners(lns []net.Listener) net.Listener {
	if len(lns) == 1 {
		return lns[0]
	}
	j := &joined{lns: lns, conns: make(chan net.Conn), errs: make(chan error, len(lns)), done: make(chan struct{})}
	for _, ln := range lns {
		go j.accept(ln)
	}
	return j
}

type joined struct {
	lns   []net.Listener
	conns chan net.Conn
	errs  chan error
	done  chan struct{}
	once  sync.Once
}

func (j *joined) accept(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			j.errs <- err
			return
		}
		select {
		case j.conns <- c:
		case <-j.done:
			_ = c.Close()
			return
		}
	}
}

func (j *joined) Accept() (net.Conn, error) {
	select {
	case c := <-j.conns:
		return c, nil
	case err := <-j.errs:
		return nil, err
	case <-j.done:
		return nil, net.ErrClosed
	}
}

func (j *joined) Close() error {
	var errs []error
	j.once.Do(func() {
		close(j.done)
		for _, ln := range j.lns {
			errs = append(errs, ln.Close())
		}
	})
	return errors.Join(errs...)
}

func (j *joined) Addr() net.Addr { return j.lns[0].Addr() }

// retryListen is a listener for a name another process may still hold, as
// the service from before the rename holds the old pipe until it leaves: it
// tries open every wait until it succeeds or the listener closes.
func retryListen(open func() (net.Listener, error), wait time.Duration) net.Listener {
	return &retrying{open: open, wait: wait, done: make(chan struct{})}
}

type retrying struct {
	open func() (net.Listener, error)
	wait time.Duration
	done chan struct{}
	once sync.Once

	mu sync.Mutex
	ln net.Listener
}

func (r *retrying) current() net.Listener {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ln
}

func (r *retrying) Accept() (net.Conn, error) {
	for {
		if ln := r.current(); ln != nil {
			return ln.Accept()
		}
		if ln, err := r.open(); err == nil {
			r.mu.Lock()
			select {
			case <-r.done:
				r.mu.Unlock()
				_ = ln.Close()
				return nil, net.ErrClosed
			default:
			}
			r.ln = ln
			r.mu.Unlock()
			continue
		}
		select {
		case <-r.done:
			return nil, net.ErrClosed
		case <-time.After(r.wait):
		}
	}
}

func (r *retrying) Close() error {
	var err error
	r.once.Do(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		close(r.done)
		if r.ln != nil {
			err = r.ln.Close()
		}
	})
	return err
}

func (r *retrying) Addr() net.Addr {
	if ln := r.current(); ln != nil {
		return ln.Addr()
	}
	return retryingAddr{}
}

type retryingAddr struct{}

func (retryingAddr) Network() string { return "pending" }
func (retryingAddr) String() string  { return "pending" }
