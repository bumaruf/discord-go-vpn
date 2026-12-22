// Package transferflow runs one file transfer from either side: the server's rendezvous
// (apiclient), the pair on the room interface (through the service) and the protocol
// (internal/transfer).
package transferflow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
)

// DirectTimeout is how long, after the receiver accepts, the two devices have to reach each
// other directly before the transfer fails: it never falls back to the relay.
const DirectTimeout = 30 * time.Second

var (
	ErrNoDirectPath = fmt.Errorf("não deu para conectar direto com o outro PC em %.0f segundos: a rede de um dos dois não deixou a conexão direta, e os arquivos nunca passam pelo servidor. Tentem de novo, de preferência com os dois na mesma rede", DirectTimeout.Seconds())
	ErrEnded        = errors.New("a transferência acabou antes de começar")
	ErrExpired      = errors.New("o código expirou sem ninguém usar. Gere outro e tente de novo")
	ErrVoided       = errors.New("o código foi anulado depois de tentativas erradas demais. Gere outro e tente de novo")
	ErrDeclined     = errors.New("quem ia receber recusou ou desistiu. Gere outro código para tentar de novo")
	// ErrOfferCancelled and ErrOfferExpired end a claimed offer while its receiver decides.
	ErrOfferCancelled = errors.New("quem ia enviar cancelou antes de você aceitar")
	ErrOfferExpired   = errors.New("a oferta expirou antes de você aceitar. Peça um código novo a quem envia")
	ErrNoPairing      = errors.New("o servidor não mandou como alcançar o outro PC")
	// ErrServiceGone: the service drops the pairs with the connection that set them.
	ErrServiceGone = errors.New("o serviço do Shade fechou a conexão, e a transferência parou")
)

// SaveDir is where a receiver saves by default, under home.
func SaveDir(home string) string { return filepath.Join(home, "Downloads", "Shade") }

// API is the server's side of a transfer, as apiclient.Client has it.
type API interface {
	CreateTransfer(ctx context.Context, files int, bytes int64) (apiclient.Transfer, error)
	ClaimTransfer(ctx context.Context, code string) (apiclient.Transfer, error)
	AcceptTransfer(ctx context.Context, id string) (apiclient.Transfer, error)
	Transfer(ctx context.Context, id string) (apiclient.Transfer, error)
	CloseTransfer(ctx context.Context, id, outcome string) (apiclient.Transfer, error)
	// Events follows the account's GET /v2/events until it ends.
	Events(ctx context.Context, fn func(name string, data []byte)) error
}

// Pairs is the room interface, held by the service.
type Pairs interface {
	Set(pair roomsupervisor.Pair) error
	Remove(id string)
	// WaitDirect returns once the pair is reached directly, or with ctx's error.
	WaitDirect(ctx context.Context, id string) error
}

// Events tells the person how the transfer goes; any of them may be nil.
type Events struct {
	Claimed func(apiclient.Transfer)
	// Connecting: accepted, looking for the direct path.
	Connecting func()
	Connected  func()
	// Content tells a receiver what is coming, which it learns only once connected.
	Content  func(transfer.Content)
	Progress func(transfer.Progress)
}

type Flow struct {
	API   API
	Pairs Pairs
	// EventsRetry is how long a waiting sender takes to reopen a dropped event stream;
	// KeepAlive how often a side that is transferring asks the server, which also keeps the
	// transfer from idling out there.
	EventsRetry, KeepAlive time.Duration
	DirectTimeout          time.Duration
	StallTimeout           time.Duration
	Events                 Events

	// Listen and Dial reach the pair addresses; tests replace them.
	Listen func(addr netip.AddrPort) (net.Listener, error)
	Dial   func(ctx context.Context, local, remote netip.AddrPort) (net.Conn, error)
}

func (f *Flow) eventsRetry() time.Duration { return orDefault(f.EventsRetry, 2*time.Second) }
func (f *Flow) keepAlive() time.Duration   { return orDefault(f.KeepAlive, 30*time.Second) }
func (f *Flow) direct() time.Duration      { return orDefault(f.DirectTimeout, DirectTimeout) }

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func (f *Flow) listen(addr netip.AddrPort) (net.Listener, error) {
	if f.Listen != nil {
		return f.Listen(addr)
	}
	return net.Listen("tcp", addr.String())
}

func (f *Flow) dial(ctx context.Context, local, remote netip.AddrPort) (net.Conn, error) {
	if f.Dial != nil {
		return f.Dial(ctx, local, remote)
	}
	// The pair address as the source: with several pairs up, the route alone can't tell which.
	d := net.Dialer{LocalAddr: net.TCPAddrFromAddrPort(local), Timeout: 3 * time.Second}
	return d.DialContext(ctx, "tcp", remote.String())
}

func (f *Flow) options(connected *atomic.Bool) transfer.Options {
	return transfer.Options{
		StallTimeout: f.StallTimeout, Progress: f.Events.Progress, Content: f.Events.Content,
		Connected: func() { connected.Store(true) },
	}
}

// Offer opens the offer of bundle, whose code the receiver claims. Send must follow, as it
// is what ends the offer.
func (f *Flow) Offer(ctx context.Context, bundle transfer.Bundle) (apiclient.Transfer, error) {
	return f.API.CreateTransfer(ctx, bundle.Files(), bundle.Bytes())
}

// Send waits for the receiver to claim and accept the offer, and sends it bundle.
func (f *Flow) Send(ctx context.Context, offer apiclient.Transfer, bundle transfer.Bundle) (err error) {
	defer func() { f.close(offer.ID, err) }()

	// A quick receiver may claim and accept before the sender reads: Claimed still says who.
	claimed := false
	t, err := f.await(ctx, offer.ID, senderEnded, func(t apiclient.Transfer) bool {
		if (t.State == apiclient.TransferClaimed || t.State == apiclient.TransferAccepted) && !claimed {
			claimed = true
			emit(f.Events.Claimed, t)
		}
		return t.State == apiclient.TransferAccepted
	})
	if err != nil {
		return err
	}

	pair, err := f.connect(ctx, t)
	if err != nil {
		return err
	}
	defer f.Pairs.Remove(t.ID)

	ln, err := f.listen(netip.AddrPortFrom(pair.Address, transfer.Port))
	if err != nil {
		return err
	}
	var connected atomic.Bool
	ctx, stop := f.watch(ctx, t.ID, &connected)
	defer stop()
	return f.peerGone(ctx, transfer.Serve(ctx, ln, t.Pairing.Secret, bundle, f.options(&connected)))
}

// Claim spends code, and returns the offer for the person to accept or decline.
func (f *Flow) Claim(ctx context.Context, code string) (apiclient.Transfer, error) {
	return f.API.ClaimTransfer(ctx, code)
}

// WatchOffer follows a claimed offer while the person decides: it returns nil once the offer
// is accepted, or why the server ended it first.
func (f *Flow) WatchOffer(ctx context.Context, id string) error {
	_, err := f.await(ctx, id, receiverEnded, func(t apiclient.Transfer) bool {
		return t.State == apiclient.TransferAccepted
	})
	return err
}

// Decline turns down a claimed offer.
func (f *Flow) Decline(ctx context.Context, id string) error {
	_, err := f.API.CloseTransfer(ctx, id, apiclient.TransferCancelled)
	return err
}

// Receive accepts a claimed offer and saves its files under dir, returning their paths.
func (f *Flow) Receive(ctx context.Context, id, dir string) (saved []string, err error) {
	defer func() { f.close(id, err) }()
	t, err := f.API.AcceptTransfer(ctx, id)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	pair, err := f.connect(ctx, t)
	if err != nil {
		return nil, err
	}
	defer f.Pairs.Remove(t.ID)

	var connected atomic.Bool
	ctx, stop := f.watch(ctx, t.ID, &connected)
	defer stop()
	// The sender may still be opening its listener: retry within what is left of the window.
	dialCtx, cancel := context.WithTimeout(ctx, max(f.direct()-time.Since(start), time.Second))
	defer cancel()
	local := netip.AddrPortFrom(pair.Address, 0)
	remote := netip.AddrPortFrom(pair.PeerAddress, transfer.Port)
	var conn net.Conn
	for {
		if conn, err = f.dial(dialCtx, local, remote); err == nil {
			break
		}
		select {
		case <-dialCtx.Done():
			if ctx.Err() != nil {
				return nil, f.peerGone(ctx, ctx.Err())
			}
			return nil, ErrNoDirectPath
		case <-time.After(200 * time.Millisecond):
		}
	}
	connected.Store(true)
	saved, err = transfer.Receive(ctx, conn, t.Pairing.Secret, dir, f.options(&connected))
	return saved, f.peerGone(ctx, err)
}

// connect puts the pair on the room interface and waits for the direct path.
func (f *Flow) connect(ctx context.Context, t apiclient.Transfer) (roomsupervisor.Pair, error) {
	pair, err := pairOf(t)
	if err != nil {
		return pair, err
	}
	emitNow(f.Events.Connecting)
	if err := f.Pairs.Set(pair); err != nil {
		return pair, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, f.direct())
	defer cancel()
	if err := f.Pairs.WaitDirect(waitCtx, t.ID); err != nil {
		f.Pairs.Remove(t.ID)
		if ctx.Err() != nil {
			return pair, ctx.Err()
		}
		return pair, ErrNoDirectPath
	}
	emitNow(f.Events.Connected)
	return pair, nil
}

func pairOf(t apiclient.Transfer) (roomsupervisor.Pair, error) {
	p := t.Pairing
	if p == nil || p.PubKey == "" || p.Secret == "" {
		return roomsupervisor.Pair{}, ErrNoPairing
	}
	address, err1 := netip.ParseAddr(p.Address)
	peer, err2 := netip.ParseAddr(p.PeerAddress)
	if err1 != nil || err2 != nil {
		return roomsupervisor.Pair{}, ErrNoPairing
	}
	endpoints := append([]string(nil), p.LANEndpoints...)
	if p.Endpoint != "" {
		endpoints = append(endpoints, p.Endpoint)
	}
	pair := roomsupervisor.Pair{ID: t.ID, PublicKey: p.PubKey, Endpoints: endpoints, Address: address, PeerAddress: peer}
	if !pair.Valid() {
		return pair, ErrNoPairing
	}
	return pair, nil
}

// await reads the transfer whenever the account's event stream opens or says the transfers
// changed, and after each stream that ended, until done accepts it, failing with what ended
// says once it ended. A read that fails on the network ends the stream, to be tried again.
func (f *Flow) await(ctx context.Context, id string, ended func(state string) error, done func(apiclient.Transfer) bool) (apiclient.Transfer, error) {
	var t apiclient.Transfer
	var result error
	finished := false
	read := func(ctx context.Context) bool {
		got, err := f.API.Transfer(ctx, id)
		switch {
		case apiclient.IsSignedOut(err), apiclient.IsNotFound(err):
			result, finished = err, true
		case err != nil:
			return false
		case done(got):
			t, finished = got, true
		default:
			t, result = got, ended(got.State)
			finished = result != nil
		}
		return true
	}
	for {
		streamCtx, stopStream := context.WithCancel(ctx)
		err := f.API.Events(streamCtx, func(name string, _ []byte) {
			if finished || (name != apiclient.EventOpen && name != apiclient.EventTransfers) {
				return
			}
			if !read(streamCtx) || finished {
				stopStream()
			}
		})
		stopStream()
		switch {
		case finished:
			return t, result
		case ctx.Err() != nil:
			return t, ctx.Err()
		case apiclient.IsSignedOut(err):
			return t, err
		}
		// A stream the server keeps refusing would hide the end, such as the code expiring.
		if read(ctx); finished {
			return t, result
		}
		select {
		case <-ctx.Done():
			return t, ctx.Err()
		case <-time.After(f.eventsRetry()):
		}
	}
}

// senderEnded and receiverEnded say why an offer ended before the transfer began.
func senderEnded(state string) error {
	if state == apiclient.TransferCancelled {
		return ErrDeclined
	}
	return endedErr(state)
}

func receiverEnded(state string) error {
	switch state {
	case apiclient.TransferCancelled, apiclient.TransferFailed:
		return ErrOfferCancelled
	case apiclient.TransferExpired, apiclient.TransferVoided:
		return ErrOfferExpired
	}
	return endedErr(state)
}

func endedErr(state string) error {
	switch state {
	case apiclient.TransferExpired:
		return ErrExpired
	case apiclient.TransferVoided:
		return ErrVoided
	case apiclient.TransferCancelled, apiclient.TransferFailed:
		return transfer.ErrPeerGone
	case apiclient.TransferDone:
		return ErrEnded
	}
	return nil
}

// errPeerEnded marks a ctx the watcher cancelled because the other side ended the transfer.
var errPeerEnded = errors.New("peer ended the transfer")

// watch asks the server every KeepAlive while the files move, and whenever its events say the
// transfers changed, and cancels the returned ctx when the other side cancelled the transfer or
// the server dropped it. Once connected, a side that failed is left alone: it stops sending,
// and this side's own stall then says why, as when the direct path is cut and either side may
// stall first.
func (f *Flow) watch(ctx context.Context, id string, connected *atomic.Bool) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	changed := make(chan struct{}, 1)
	go f.followChanges(ctx, changed)
	go func() {
		tick := time.NewTicker(f.keepAlive())
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			case <-changed:
			}
			t, err := f.API.Transfer(ctx, id)
			failed := t.State == apiclient.TransferFailed && !connected.Load()
			if err == nil && (t.State == apiclient.TransferCancelled || t.State == apiclient.TransferExpired || failed) {
				cancel(errPeerEnded)
				return
			}
		}
	}()
	return ctx, func() { cancel(nil) }
}

// followChanges signals changed whenever the event stream opens or says the transfers changed,
// until ctx ends.
func (f *Flow) followChanges(ctx context.Context, changed chan<- struct{}) {
	for {
		_ = f.API.Events(ctx, func(name string, _ []byte) {
			if name != apiclient.EventOpen && name != apiclient.EventTransfers {
				return
			}
			select {
			case changed <- struct{}{}:
			default:
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.eventsRetry()):
		}
	}
}

// peerGone tells a transfer the other side ended apart from one this side cancelled.
func (f *Flow) peerGone(ctx context.Context, err error) error {
	if err != nil && errors.Is(context.Cause(ctx), errPeerEnded) {
		return transfer.ErrPeerGone
	}
	return err
}

// close tells the server how the transfer ended, even when ctx was cancelled.
func (f *Flow) close(id string, err error) {
	outcome := apiclient.TransferDone
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		outcome = apiclient.TransferCancelled
	default:
		outcome = apiclient.TransferFailed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = f.API.CloseTransfer(ctx, id, outcome)
}

func emit(fn func(apiclient.Transfer), t apiclient.Transfer) {
	if fn != nil {
		fn(t)
	}
}

func emitNow(fn func()) {
	if fn != nil {
		fn()
	}
}
