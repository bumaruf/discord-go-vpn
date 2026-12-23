package sharelink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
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
	// lastWords is how long what the page said as it left may still take to be read.
	lastWords  = 300 * time.Millisecond
	maxMessage = 4 << 10
	maxBrowser = 60
)

// Outcome is how a visit ended.
type Outcome string

const (
	OutcomeDone Outcome = "done"
	// OutcomeCancelled: the sender closed the link. OutcomeRefused: whoever opened it cancelled.
	OutcomeCancelled Outcome = "cancelled"
	OutcomeRefused   Outcome = "refused"
	// OutcomeLeft: the page closed, or the link was opened again, before any download.
	OutcomeLeft    Outcome = "left"
	OutcomeNoPath  Outcome = "no_path"
	OutcomeDropped Outcome = "dropped"
	// OutcomeStalled: the browser was there, but the download barely advanced.
	OutcomeStalled     Outcome = "stalled"
	OutcomeFileChanged Outcome = "file_changed"
	OutcomeDisk        Outcome = "disk"
	OutcomeTooLarge    Outcome = "too_large"
)

// Result is how a visit went. Only Changed names anything of who or what, and it stays in the window.
type Result struct {
	Outcome    Outcome
	Bytes      int64
	Duration   time.Duration
	Connection Connection
	// Browser is the page's word for it.
	Browser string
	// PublicAddress says this PC learned its public address, without which only a LAN connects.
	PublicAddress bool
	// Changed is the file of an OutcomeFileChanged.
	Changed string
}

var (
	errNoPath     = errors.New("no direct path to the browser")
	errDropped    = errors.New("the connection to the browser dropped")
	errStalled    = errors.New("the download barely advanced")
	errRefused    = errors.New("the page stopped the download")
	errDisk       = errors.New("the page could not write the file")
	errTooLarge   = errors.New("the page can't hold a file this large")
	errReplaced   = errors.New("the link was opened again")
	errBadMessage = errors.New("unexpected message from the page")
)

// visit is one browser on the link, from its offer to its end.
type visit struct {
	content Content
	limits  limits
	pc      *webrtc.PeerConnection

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

// limits are the waits of a visit; tests shorten them. Without a path, both sides know after answer
// and connect, which add up to under 30 seconds.
type limits struct {
	// answer is how long answering the offer may take, within what the server has the browser wait.
	answer time.Duration
	// connect is how long the answer may take to become a connection.
	connect time.Duration
	// stall is how long a download may take to advance leastAdvance.
	stall time.Duration
}

var defaultLimits = limits{answer: 8 * time.Second, connect: 20 * time.Second, stall: 3 * time.Minute}

func newVisit(content Content, l limits, engine webrtc.SettingEngine, stun []string) (*visit, error) {
	config := webrtc.Configuration{}
	if len(stun) > 0 {
		config.ICEServers = []webrtc.ICEServer{{URLs: stun}}
	}
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(engine)).NewPeerConnection(config)
	if err != nil {
		return nil, err
	}
	v := &visit{
		content: content, limits: l, pc: pc,
		opened: make(chan *webrtc.DataChannel, 1), inbox: make(chan message, 16),
		lost: make(chan struct{}), ended: make(chan struct{}),
		onOpened: func() {}, onStarted: func() {}, onProgress: func(int64) {},
	}
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			v.connectionLost()
		}
	})
	var first sync.Once // the page has one channel; another is ignored
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		first.Do(func() {
			dc.OnMessage(v.receive)
			dc.OnClose(v.connectionLost)
			dc.OnOpen(func() { v.opened <- dc })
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
	var changed changedError
	if errors.As(err, &changed) {
		v.result.Changed = changed.name
	}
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
	case errors.As(err, new(changedError)):
		return OutcomeFileChanged
	case errors.Is(err, context.Canceled):
		return OutcomeCancelled
	case errors.Is(err, errDisk):
		return OutcomeDisk
	case errors.Is(err, errStalled):
		return OutcomeStalled
	case errors.Is(err, errTooLarge):
		return OutcomeTooLarge
	case v.started.IsZero():
		return OutcomeLeft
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
	case errors.Is(err, errStalled):
		reason = stopStalled
	case errors.As(err, new(changedError)):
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
	if err := say(dc, message{
		Type: msgFile, Name: v.content.Name, Size: &v.content.Size, Files: v.content.Files, Connection: v.result.Connection,
	}); err != nil {
		return errDropped
	}
	v.onOpened()
	start, err := v.next(ctx)
	v.result.Browser = cleanBrowser(start.Browser)
	if err != nil {
		return err
	}
	if start.Type != msgStart {
		return errBadMessage
	}
	data, err := v.content.open()
	if err != nil {
		return err
	}
	defer data.Close()
	v.started = time.Now()
	v.onStarted()
	return v.send(ctx, dc, data)
}

// next waits for a message of the page, as long as the page stays.
func (v *visit) next(ctx context.Context) (message, error) {
	select {
	case m := <-v.inbox:
		return m, stopError(m)
	case <-ctx.Done():
		return message{}, context.Cause(ctx)
	case <-v.lost:
		return v.last()
	}
}

// last reads what the page said as it left, which may arrive after the news that it did.
func (v *visit) last() (message, error) {
	select {
	case m := <-v.inbox:
		return m, stopError(m)
	case <-time.After(lastWords):
		return message{}, errDropped
	}
}

func stopError(m message) error {
	switch {
	case m.Type != msgStop:
		return nil
	case m.Reason == stopDisk:
		return errDisk
	case m.Reason == stopTooLarge:
		return errTooLarge
	}
	return errRefused
}

func (v *visit) send(ctx context.Context, dc *webrtc.DataChannel, data io.Reader) error {
	d := newDelivery(v, dc)
	defer d.tick.Stop()
	hash := sha256.New()
	chunk := make([]byte, chunkSize)
	for d.sent < v.content.Size {
		n, err := io.ReadFull(data, chunk[:min(chunkSize, v.content.Size-d.sent)])
		if err != nil {
			return err
		}
		for d.sent+int64(n)-d.written > window || dc.BufferedAmount() > sendBuffer {
			if err := d.wait(ctx); err != nil {
				return err
			}
		}
		hash.Write(chunk[:n])
		if err := dc.Send(chunk[:n]); err != nil {
			return errDropped
		}
		d.sent += int64(n)
	}
	// The end is where a file that changed while it was being read shows.
	if _, err := io.Copy(io.Discard, data); err != nil {
		return err
	}
	if err := say(dc, message{Type: msgEnd, SHA256: hex.EncodeToString(hash.Sum(nil))}); err != nil {
		return errDropped
	}
	d.ended = true
	for !d.done {
		if err := d.wait(ctx); err != nil {
			return err
		}
	}
	return nil
}

// delivery follows how much of the file left and how much the page wrote.
type delivery struct {
	v       *visit
	dc      *webrtc.DataChannel
	drained chan struct{}
	tick    *time.Ticker

	sent, written int64
	ended, done   bool
	pace          *pace
}

func newDelivery(v *visit, dc *webrtc.DataChannel) *delivery {
	d := &delivery{
		v: v, dc: dc, drained: make(chan struct{}, 1), tick: time.NewTicker(v.limits.stall / 20),
		pace: newPace(v.content.Size, v.limits.stall, time.Now()),
	}
	dc.SetBufferedAmountLowThreshold(sendBuffer / 2)
	dc.OnBufferedAmountLow(func() {
		select {
		case d.drained <- struct{}{}:
		default:
		}
	})
	return d
}

// wait waits for the page or the network to do something, and fails once the visit is over.
func (d *delivery) wait(ctx context.Context) error {
	var err error
	select {
	case m := <-d.v.inbox:
		err = d.heard(m, stopError(m))
	case <-d.v.lost:
		err = d.heard(d.v.last())
	case <-d.drained:
	case <-d.tick.C:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	if err != nil {
		return err
	}
	if delivered := max(d.sent-int64(d.dc.BufferedAmount()), d.written); delivered > d.v.result.Bytes {
		d.v.result.Bytes = delivered
		d.v.onProgress(delivered)
	}
	now := time.Now()
	d.pace.advanced(d.v.result.Bytes, d.written, now)
	if !d.done && d.pace.stalled(now) {
		return errStalled
	}
	return nil
}

func (d *delivery) heard(m message, err error) error {
	switch {
	case err != nil:
		return err
	case m.Type == msgDone && d.ended:
		d.done, d.written = true, d.sent
		return nil
	case m.Type == msgAck && m.Bytes > d.written && m.Bytes <= d.sent:
		d.written = m.Bytes
		return nil
	}
	return errBadMessage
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
