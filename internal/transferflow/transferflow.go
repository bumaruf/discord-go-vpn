// Package transferflow runs one file transfer from either side: the server's rendezvous
// (apiclient), the pair on the room interface (through the service) and the protocol
// (internal/transfer). The CLI and the desktop app both drive it.
package transferflow

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
)

// DirectTimeout is how long, after the receiver accepts, the two devices have to reach each
// other directly before the transfer fails: it never falls back to the relay.
const DirectTimeout = 30 * time.Second

var (
	ErrNoDirectPath = errors.New("não deu para conectar direto com o outro PC em 30 segundos: a rede de um dos dois não deixou a conexão direta, e os arquivos nunca passam pelo servidor. Tentem de novo, de preferência com os dois na mesma rede")
	ErrEnded        = errors.New("a transferência acabou antes de começar")
	ErrExpired      = errors.New("o código expirou sem ninguém usar. Gere outro e tente de novo")
	ErrVoided       = errors.New("o código foi anulado depois de tentativas erradas demais. Gere outro e tente de novo")
	ErrDeclined     = errors.New("quem ia receber recusou ou desistiu. Gere outro código para tentar de novo")
	ErrNoPairing    = errors.New("o servidor não mandou como alcançar o outro PC")
)

// API is the server's side of a transfer, as apiclient.Client has it.
type API interface {
	CreateTransfer(ctx context.Context, files int, bytes int64) (apiclient.Transfer, error)
	ClaimTransfer(ctx context.Context, code string) (apiclient.Transfer, error)
	AcceptTransfer(ctx context.Context, id string) (apiclient.Transfer, error)
	Transfer(ctx context.Context, id string) (apiclient.Transfer, error)
	CloseTransfer(ctx context.Context, id, outcome string) (apiclient.Transfer, error)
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
	Offered func(apiclient.Transfer)
	Claimed func(apiclient.Transfer)
	// Connecting: accepted, looking for the direct path.
	Connecting func()
	Connected  func()
	Progress   func(transfer.Progress)
}

type Flow struct {
	API   API
	Pairs Pairs
	// Poll is how often a waiting side asks the server; KeepAlive how often a side that is
	// transferring does, which also keeps the transfer from idling out on the server.
	Poll, KeepAlive time.Duration
	DirectTimeout   time.Duration
	StallTimeout    time.Duration
	Events          Events

	// Listen and Dial reach the pair addresses; tests replace them.
	Listen func(addr netip.AddrPort) (net.Listener, error)
	Dial   func(ctx context.Context, local, remote netip.AddrPort) (net.Conn, error)
}

func (f *Flow) poll() time.Duration      { return orDefault(f.Poll, time.Second) }
func (f *Flow) keepAlive() time.Duration { return orDefault(f.KeepAlive, 30*time.Second) }
func (f *Flow) direct() time.Duration    { return orDefault(f.DirectTimeout, DirectTimeout) }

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

func (f *Flow) options() transfer.Options {
	return transfer.Options{StallTimeout: f.StallTimeout, Progress: f.Events.Progress}
}

// Send offers bundle and sends it to whoever claims the code and accepts.
func (f *Flow) Send(ctx context.Context, bundle transfer.Bundle) (err error) {
	t, err := f.API.CreateTransfer(ctx, bundle.Files(), bundle.Bytes())
	if err != nil {
		return err
	}
	defer func() { f.close(t.ID, err) }()
	emit(f.Events.Offered, t)

	// A quick receiver may claim and accept between two polls: Claimed still says who.
	claimed := false
	t, err = f.await(ctx, t.ID, func(t apiclient.Transfer) bool {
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
	ctx, stop := f.watch(ctx, t.ID)
	defer stop()
	return f.peerGone(ctx, transfer.Serve(ctx, ln, t.Pairing.Secret, bundle, f.options()))
}

// Claim spends code, and returns the offer for the person to accept or decline.
func (f *Flow) Claim(ctx context.Context, code string) (apiclient.Transfer, error) {
	return f.API.ClaimTransfer(ctx, code)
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

	ctx, stop := f.watch(ctx, t.ID)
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
	saved, err = transfer.Receive(ctx, conn, t.Pairing.Secret, dir, f.options())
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

// await polls the transfer until done accepts it, failing once it ended.
func (f *Flow) await(ctx context.Context, id string, done func(apiclient.Transfer) bool) (apiclient.Transfer, error) {
	tick := time.NewTicker(f.poll())
	defer tick.Stop()
	for {
		t, err := f.API.Transfer(ctx, id)
		if err != nil {
			return t, err
		}
		if done(t) {
			return t, nil
		}
		if t.State == apiclient.TransferCancelled {
			return t, ErrDeclined
		}
		if err := endedErr(t.State); err != nil {
			return t, err
		}
		select {
		case <-ctx.Done():
			return t, ctx.Err()
		case <-tick.C:
		}
	}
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

// watch asks the server every KeepAlive while the files move, and cancels the returned ctx
// when the other side ended the transfer.
func (f *Flow) watch(ctx context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		tick := time.NewTicker(f.keepAlive())
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			t, err := f.API.Transfer(ctx, id)
			if err == nil && t.State != apiclient.TransferDone && endedErr(t.State) != nil {
				cancel(errPeerEnded)
				return
			}
		}
	}()
	return ctx, func() { cancel(nil) }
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
