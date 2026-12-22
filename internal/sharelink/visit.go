package sharelink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pion/webrtc/v4"
)

const (
	chunkSize = 16 << 10
	// window is how much the page may hold without having written it: a data channel doesn't slow
	// down for a slow disk, so without it a large file would fill the tab's memory.
	window = 16 << 20
	// sendBuffer is how much waits in this process for the network.
	sendBuffer = 1 << 20
	// flushTimeout is how long a stop message may take to leave before the connection closes.
	flushTimeout = 3 * time.Second
	maxMessage   = 4 << 10
	maxBrowser   = 60
)

// Outcome is how a visit ended.
type Outcome string

const (
	OutcomeDone Outcome = "done"
	// OutcomeCancelled: the sender closed the link. OutcomeRefused: whoever opened it cancelled.
	OutcomeCancelled Outcome = "cancelled"
	OutcomeRefused   Outcome = "refused"
	// OutcomeLeft: the page closed, or the link was opened again, before any download.
	OutcomeLeft        Outcome = "left"
	OutcomeNoPath      Outcome = "no_path"
	OutcomeDropped     Outcome = "dropped"
	OutcomeFileChanged Outcome = "file_changed"
	OutcomeDisk        Outcome = "disk"
)

// Result is how a visit went, with nothing that names a person, a file or an address.
type Result struct {
	Outcome    Outcome
	Bytes      int64
	Duration   time.Duration
	Connection Connection
	// Browser is the page's word for it.
	Browser string
	// PublicAddress says this PC learned its public address, without which only a LAN connects.
	PublicAddress bool
}

var (
	errNoPath     = errors.New("no direct path to the browser")
	errDropped    = errors.New("the connection to the browser dropped")
	errRefused    = errors.New("the page stopped the download")
	errDisk       = errors.New("the page could not write the file")
	errReplaced   = errors.New("the link was opened again")
	errBadMessage = errors.New("unexpected message from the page")
)

// visit is one browser on the link, from its offer to its end.
type visit struct {
	file   File
	limits limits
	pc     *webrtc.PeerConnection

	opened chan *webrtc.DataChannel
	// inbox and lost carry what the connection says to run.
	inbox chan message
	lost  chan struct{}
	lose  sync.Once
	// ended lets the connection's callbacks go once nobody reads inbox.
	ended chan struct{}

	onOpened   func()
	onStarted  func()
	onProgress func(sent int64)

	result  Result
	started time.Time
}

// limits are the waits of a visit; tests shorten them.
type limits struct {
	// connect is how long the answer may take to become a connection; with the gathering before
	// it, both sides know within 30 seconds.
	connect time.Duration
	// stall ends a download whose page stopped writing.
	stall time.Duration
}

var defaultLimits = limits{connect: 20 * time.Second, stall: time.Minute}

func newVisit(file File, l limits, engine webrtc.SettingEngine, stun []string) (*visit, error) {
	config := webrtc.Configuration{}
	if len(stun) > 0 {
		config.ICEServers = []webrtc.ICEServer{{URLs: stun}}
	}
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(engine)).NewPeerConnection(config)
	if err != nil {
		return nil, err
	}
	v := &visit{
		file: file, limits: l, pc: pc,
		opened: make(chan *webrtc.DataChannel, 1), inbox: make(chan message, 16),
		lost: make(chan struct{}), ended: make(chan struct{}),
		onOpened: func() {}, onStarted: func() {}, onProgress: func(int64) {},
	}
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			v.connectionLost()
		}
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(v.receive)
		dc.OnClose(v.connectionLost)
		dc.OnOpen(func() {
			select {
			case v.opened <- dc:
			default: // The page has one channel; another is ignored.
			}
		})
	})
	return v, nil
}

func (v *visit) connectionLost() { v.lose.Do(func() { close(v.lost) }) }

func (v *visit) receive(m webrtc.DataChannelMessage) {
	var got message
	if !m.IsString || len(m.Data) > maxMessage || json.Unmarshal(m.Data, &got) != nil {
		got = message{}
	}
	select {
	case v.inbox <- got:
	case <-v.ended:
	}
}

// answer takes the browser's offer and returns the session description to answer it with.
func (v *visit) answer(ctx context.Context, offer string) (string, error) {
	if err := v.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return "", err
	}
	answer, err := v.pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(v.pc)
	if err := v.pc.SetLocalDescription(answer); err != nil {
		return "", err
	}
	select {
	case <-gathered:
	case <-time.After(gatherTimeout):
	case <-ctx.Done():
		return "", context.Cause(ctx)
	}
	sdp := v.pc.LocalDescription().SDP
	v.result.PublicAddress = strings.Contains(sdp, " typ srflx")
	return sdp, nil
}

// run waits for the connection and sends the file when the page asks. ctx's cause says why the
// sender ends it.
func (v *visit) run(ctx context.Context) Result {
	defer func() {
		close(v.ended)
		_ = v.pc.Close()
	}()
	dc, err := v.connected(ctx)
	if err == nil {
		v.result.Connection = connectionOf(v.pc)
		err = v.serve(ctx, dc)
	}
	if !v.started.IsZero() {
		v.result.Duration = time.Since(v.started)
	}
	v.result.Outcome = v.outcome(err)
	if dc != nil {
		sayStop(dc, err)
	}
	return v.result
}

func (v *visit) connected(ctx context.Context) (*webrtc.DataChannel, error) {
	timeout := time.NewTimer(v.limits.connect)
	defer timeout.Stop()
	select {
	case dc := <-v.opened:
		return dc, nil
	case <-v.lost:
		return nil, errNoPath
	case <-timeout.C:
		return nil, errNoPath
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func (v *visit) outcome(err error) Outcome {
	switch {
	case err == nil:
		return OutcomeDone
	case errors.Is(err, errNoPath):
		return OutcomeNoPath
	case errors.Is(err, errFileChanged):
		return OutcomeFileChanged
	case errors.Is(err, context.Canceled):
		return OutcomeCancelled
	case v.started.IsZero():
		return OutcomeLeft
	case errors.Is(err, errDisk):
		return OutcomeDisk
	case errors.Is(err, errRefused):
		return OutcomeRefused
	}
	return OutcomeDropped
}

// sayStop tells the page why this side ended the visit, when the page doesn't know it yet.
func sayStop(dc *webrtc.DataChannel, err error) {
	var reason string
	switch {
	case errors.Is(err, context.Canceled):
		reason = stopCancelled
	case errors.Is(err, errReplaced):
		reason = stopReplaced
	case errors.Is(err, errFileChanged):
		reason = stopFileChanged
	default:
		return
	}
	if say(dc, message{Type: msgStop, Reason: reason}) != nil {
		return
	}
	for deadline := time.Now().Add(flushTimeout); dc.BufferedAmount() > 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
}

func say(dc *webrtc.DataChannel, m message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return dc.SendText(string(data))
}

func (v *visit) serve(ctx context.Context, dc *webrtc.DataChannel) error {
	if err := say(dc, message{Type: msgFile, Name: v.file.Name, Size: &v.file.Size, Connection: v.result.Connection}); err != nil {
		return errDropped
	}
	v.onOpened()
	start, err := v.next(ctx, nil)
	if err != nil {
		return err
	}
	if start.Type != msgStart {
		return errBadMessage
	}
	v.result.Browser = cleanBrowser(start.Browser)
	file, err := v.file.open()
	if err != nil {
		return err
	}
	defer file.Close()
	v.started = time.Now()
	v.onStarted()
	return v.send(ctx, dc, file)
}

// next waits for a message of the page; a nil timeout waits as long as the page stays.
func (v *visit) next(ctx context.Context, timeout <-chan time.Time) (message, error) {
	select {
	case m := <-v.inbox:
		return m, stopError(m)
	case <-ctx.Done():
		return message{}, context.Cause(ctx)
	case <-timeout:
		return message{}, errDropped
	case <-v.lost:
		// What the page said last comes before its leaving.
		select {
		case m := <-v.inbox:
			return m, stopError(m)
		default:
			return message{}, errDropped
		}
	}
}

func stopError(m message) error {
	switch {
	case m.Type != msgStop:
		return nil
	case m.Reason == stopDisk:
		return errDisk
	}
	return errRefused
}

func (v *visit) send(ctx context.Context, dc *webrtc.DataChannel, file *os.File) error {
	drained := make(chan struct{}, 1)
	dc.SetBufferedAmountLowThreshold(sendBuffer / 2)
	dc.OnBufferedAmountLow(func() {
		select {
		case drained <- struct{}{}:
		default:
		}
	})
	stall := time.NewTimer(v.limits.stall)
	defer stall.Stop()

	hash := sha256.New()
	chunk := make([]byte, chunkSize)
	var sent, written int64

	// heard takes a message in; only the page's acks may come before the end.
	heard := func(m message, err error) error {
		if err != nil {
			return err
		}
		if m.Type != msgAck || m.Bytes <= written || m.Bytes > sent {
			return errBadMessage
		}
		written = m.Bytes
		stall.Reset(v.limits.stall)
		return nil
	}
	report := func() {
		v.result.Bytes = max(sent-int64(dc.BufferedAmount()), written)
		v.onProgress(v.result.Bytes)
	}

	for sent < v.file.Size {
		n, err := io.ReadFull(file, chunk[:min(chunkSize, v.file.Size-sent)])
		if err != nil {
			return errFileChanged
		}
		for sent+int64(n)-written > window {
			if err := heard(v.next(ctx, stall.C)); err != nil {
				return err
			}
			report()
		}
		for dc.BufferedAmount() > sendBuffer {
			select {
			case <-drained:
				stall.Reset(v.limits.stall)
				report()
			case m := <-v.inbox:
				if err := heard(m, stopError(m)); err != nil {
					return err
				}
			case <-stall.C:
				return errDropped
			case <-v.lost:
				return errDropped
			case <-ctx.Done():
				return context.Cause(ctx)
			}
		}
		hash.Write(chunk[:n])
		if err := dc.Send(chunk[:n]); err != nil {
			return errDropped
		}
		sent += int64(n)
	}
	// Written to while it was being read, what went is neither the old file nor the new one.
	if err := v.file.unchanged(file); err != nil {
		return err
	}
	if err := say(dc, message{Type: msgEnd, SHA256: hex.EncodeToString(hash.Sum(nil))}); err != nil {
		return errDropped
	}
	for {
		m, err := v.next(ctx, stall.C)
		if err == nil && m.Type == msgDone {
			v.result.Bytes = v.file.Size
			v.onProgress(v.file.Size)
			return nil
		}
		if err := heard(m, err); err != nil {
			return err
		}
		report()
	}
}

// cleanBrowser keeps what the page says short and printable: it goes into the sender's report.
func cleanBrowser(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" .,", r) {
			return r
		}
		return -1
	}, name)
	if runes := []rune(name); len(runes) > maxBrowser {
		name = string(runes[:maxBrowser])
	}
	return strings.TrimSpace(name)
}

func (r Result) String() string {
	return fmt.Sprintf("%s after %d bytes in %s over %q", r.Outcome, r.Bytes, r.Duration.Round(time.Millisecond), r.Connection)
}
