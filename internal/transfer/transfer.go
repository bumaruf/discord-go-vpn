// Package transfer moves files between two devices over one TCP connection, which the
// caller opens over the devices' direct path. The sender listens; the receiver dials,
// proves it holds the transfer's secret, then reads a manifest and each file followed by
// its SHA-256, and answers once with how it went. Every message is a big-endian uint32
// length and JSON; file bytes and hashes go raw between them.
package transfer

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

// Port is where the sender listens, on its pair address. Pair addresses are unique to a
// transfer on both devices, so one port serves them all.
const Port = 51830

// DefaultStallTimeout cancels a transfer that made no progress for this long.
const DefaultStallTimeout = 60 * time.Second

const (
	maxFrame     = 4 << 20
	maxHelloSize = 1 << 10
	chunk        = 256 << 10
)

var (
	ErrCorrupt        = errors.New("um arquivo chegou diferente do que saiu, e a transferência foi cancelada")
	ErrStalled        = errors.New("a transferência ficou parada tempo demais e foi cancelada")
	ErrPeerGone       = errors.New("o outro lado cancelou ou saiu da transferência")
	ErrReceiverFailed = errors.New("o outro lado não conseguiu salvar os arquivos")
)

type Options struct {
	// StallTimeout defaults to DefaultStallTimeout.
	StallTimeout time.Duration
	Progress     func(Progress)
	// Connected is Serve's: called once the receiver proved the secret, before the files move.
	Connected func()
	// Content is Receive's: what the sender listed, before the files move.
	Content func(Content)
}

// Progress is reported after each chunk: File counts from 1.
type Progress struct {
	Path               string
	File, Files        int
	FileDone, FileSize int64
	Done, Total        int64
}

// Item is a file of the manifest: its slash-separated path under the receiver's folder.
type Item struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type hello struct {
	Secret string `json:"secret"`
}

type manifest struct {
	Items []Item `json:"items"`
}

// Problems a receiver answers with instead of OK.
const (
	problemCorrupt = "corrupt"
	problemFailed  = "failed"
)

type finished struct {
	OK      bool   `json:"ok"`
	Problem string `json:"problem,omitempty"`
}

func (o Options) stall() time.Duration {
	if o.StallTimeout > 0 {
		return o.StallTimeout
	}
	return DefaultStallTimeout
}

// tracker turns bytes moved into Progress reports.
type tracker struct {
	opt   Options
	items []Item
	total int64
	done  int64
}

func newTracker(items []Item, opt Options) *tracker {
	t := &tracker{opt: opt, items: items}
	for _, item := range items {
		t.total += item.Size
	}
	return t
}

// file returns the callback for the i-th item's chunks.
func (t *tracker) file(i int) func(int64) {
	var fileDone int64
	return func(n int64) {
		fileDone += n
		t.done += n
		if t.opt.Progress != nil {
			t.opt.Progress(Progress{
				Path: t.items[i].Path, File: i + 1, Files: len(t.items),
				FileDone: fileDone, FileSize: t.items[i].Size, Done: t.done, Total: t.total,
			})
		}
	}
}

// Serve waits on ln for the receiver holding secret, sends it the bundle and returns,
// closing ln. Connections without the secret are closed, and the wait goes on.
func Serve(ctx context.Context, ln net.Listener, secret string, bundle Bundle, opt Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()

	receiver := make(chan net.Conn)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				// Ends the handshake when Serve returns.
				stop := context.AfterFunc(ctx, func() { c.Close() })
				if knowsSecret(c, secret, opt.stall()) {
					select {
					case receiver <- c:
						stop()
						return
					case <-ctx.Done():
					}
				}
				stop()
				c.Close()
			}()
		}
	}()
	var conn net.Conn
	select {
	case <-ctx.Done():
		return ctx.Err()
	case conn = <-receiver:
	}
	ln.Close()
	if opt.Connected != nil {
		opt.Connected()
	}
	c := newStallConn(ctx, conn, opt.stall())
	defer c.Close()
	return send(c, bundle, opt)
}

func knowsSecret(c net.Conn, secret string, timeout time.Duration) bool {
	_ = c.SetDeadline(time.Now().Add(timeout))
	var h hello
	if err := readFrame(c, &h, maxHelloSize); err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(h.Secret), []byte(secret)) == 1
}

func send(conn *stallConn, bundle Bundle, opt Options) error {
	// The receiver answers once: at the end, or as soon as a file fails, which then stops
	// the files still going out.
	answer := make(chan error, 1)
	go func() {
		var f finished
		err := readFrame(conn, &f, maxFrame)
		switch {
		case err != nil:
			err = conn.fail(err)
		case f.Problem == problemCorrupt:
			err = ErrCorrupt
		case !f.OK:
			err = ErrReceiverFailed
		}
		if err != nil {
			conn.Close()
		}
		answer <- err
	}()

	items := bundle.items()
	err := writeFrame(conn, manifest{Items: items})
	progress := newTracker(items, opt)
	for i, e := range bundle.entries {
		if err != nil {
			break
		}
		err = sendFile(conn, e, progress.file(i))
	}
	if err != nil {
		conn.Close()
		if answered := <-answer; answered != nil && answered != ErrPeerGone {
			return answered
		}
		return conn.fail(err)
	}
	return <-answer
}

func sendFile(conn io.Writer, e entry, progress func(int64)) error {
	f, err := os.Open(e.source)
	if err != nil {
		return fmt.Errorf("abrindo %s: %w", e.source, err)
	}
	defer f.Close()
	sum := sha256.New()
	n, err := copyChunks(io.MultiWriter(conn, sum), f, e.Size, progress)
	if err != nil {
		return err
	}
	if n < e.Size {
		return fmt.Errorf("%s mudou durante o envio", e.source)
	}
	_, err = conn.Write(sum.Sum(nil))
	return err
}

// copyChunks copies exactly size bytes, or fewer when src ends first, reporting each chunk.
func copyChunks(dst io.Writer, src io.Reader, size int64, progress func(int64)) (int64, error) {
	buf := make([]byte, chunk)
	var copied int64
	for copied < size {
		n, err := io.ReadFull(src, buf[:min(int64(len(buf)), size-copied)])
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return copied, werr
			}
			copied += int64(n)
			progress(int64(n))
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return copied, nil
		}
		if err != nil {
			return copied, err
		}
	}
	return copied, nil
}

func writeFrame(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	frame := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(frame, uint32(len(body)))
	copy(frame[4:], body)
	_, err = w.Write(frame)
	return err
}

func readFrame(r io.Reader, v any, limit int) error {
	var n [4]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(n[:])
	if size > uint32(limit) {
		return errors.New("mensagem grande demais na transferência")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// stallConn gives every read and write the stall timeout and tells why the connection
// failed: the caller's cancel, a stall, or the other side gone.
type stallConn struct {
	net.Conn
	ctx     context.Context
	timeout time.Duration
	stop    func() bool
	once    sync.Once
}

func newStallConn(ctx context.Context, c net.Conn, timeout time.Duration) *stallConn {
	return &stallConn{Conn: c, ctx: ctx, timeout: timeout, stop: context.AfterFunc(ctx, func() { c.Close() })}
}

func (c *stallConn) Read(p []byte) (int, error) {
	_ = c.SetReadDeadline(time.Now().Add(c.timeout))
	n, err := c.Conn.Read(p)
	return n, c.wrap(err)
}

func (c *stallConn) Write(p []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(c.timeout))
	n, err := c.Conn.Write(p)
	return n, c.wrap(err)
}

func (c *stallConn) Close() error {
	var err error
	c.once.Do(func() {
		c.stop()
		err = c.Conn.Close()
	})
	return err
}

// netErr marks an error of the connection itself, apart from a file's.
type netErr struct{ error }

func (e netErr) Unwrap() error { return e.error }

func (c *stallConn) wrap(err error) error {
	if err == nil || err == io.EOF {
		return err
	}
	return netErr{err}
}

// fail turns an error met during the transfer into what a person reads.
func (c *stallConn) fail(err error) error {
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	var ne net.Error
	var conn netErr
	switch {
	case errors.As(err, &ne) && ne.Timeout():
		return ErrStalled
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &conn):
		return ErrPeerGone
	}
	return err
}
