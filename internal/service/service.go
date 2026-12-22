//go:build (linux && !android) || windows

// Package service holds the tunnels with the privileges they need, as root
// under systemd or as a Windows service, so the person runs nothing elevated.
// It stays idle until a client, the app, asks to connect, and streams what
// happens to every client on the control channel.
package service

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/signin"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transport"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

type Options struct {
	// User owns the desktop Discord runs in, on Linux. Only they and root may
	// use the socket, and Discord is opened as them.
	User        string
	DiscordPath string
	Mode        routing.Mode
	Version     string

	// Socket, on Linux, defaults to the unit's RuntimeDirectory, else
	// control.SocketPath.
	Socket string
	// InstallUpdate is update.Install; nil never updates.
	InstallUpdate func(context.Context, update.Channel, update.Progress) (*update.Installed, error)

	// As in supervisor.Options; nil keeps the real ones.
	NewTransport   func(mode routing.Mode, report transport.Reporter) (transport.Transport, error)
	RestartDiscord func(explicit string) (string, error)

	// Tests replace the room interface's server and device; nil keeps the real ones.
	RoomsAPI  func(server, session string) roomsupervisor.API
	OpenRooms func() (roomsupervisor.Interface, error)
}

const (
	readingEvery = time.Second
	clientQueue  = 256
)

type Service struct {
	opts Options
	gate gate

	ctx         context.Context
	quit        chan struct{} // closed to stop serving, for a restart
	stopServing sync.Once

	// announcing orders what tells the clients the update channel, so the last word is the
	// saved one. It is taken before mu.
	announcing sync.Mutex

	mu      sync.Mutex
	clients map[*client]struct{}
	phase   string
	cancel  context.CancelFunc // ends the current start or tunnel
	done    chan struct{}      // closed when it has ended
	sup     *supervisor.Supervisor
	restart *update.Installed

	rooms       *roomsRun
	roomsStatus *control.RoomsStatus
	// pairs are the transfers' pairs, by transfer id, with the client that set them.
	pairs map[string]ownedPair

	// What a client connecting midway needs to catch up.
	session *control.Session
	status  *control.Status
}

type client struct {
	conn *control.Conn
	out  chan control.Event
}

// Run serves until ctx ends or a start installs a newer release, which it
// returns for the caller to relaunch once the tunnel is down.
func Run(ctx context.Context, opts Options) (*update.Installed, error) {
	ln, gate, err := listen(&opts)
	if err != nil {
		return nil, err
	}

	s := &Service{
		opts: opts, gate: gate, ctx: ctx, quit: make(chan struct{}),
		clients: map[*client]struct{}{}, phase: control.PhaseIdle, pairs: map[string]ownedPair{},
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-s.quit:
		}
		_ = ln.Close()
	}()

	for {
		c, err := ln.Accept()
		if err != nil {
			break
		}
		if !gate.acceptable(c) {
			_ = c.Close()
			continue
		}
		go s.serve(control.NewConn(c))
	}

	s.disconnect()
	s.roomsDown()
	gate.cleanup()
	return s.restart, nil
}

// gate is the platform's half of the control channel.
type gate interface {
	// acceptable says whether a connected client may use the service.
	acceptable(net.Conn) bool
	// useSession takes the desktop session a client sent with OpConnect.
	useSession(env map[string]string)
	cleanup()
}

func (s *Service) serve(conn *control.Conn) {
	cl := &client{conn: conn, out: make(chan control.Event, clientQueue)}
	s.mu.Lock()
	cl.out <- s.hello(s.phase)
	for _, ev := range s.replay() {
		cl.out <- ev
	}
	s.clients[cl] = struct{}{}
	s.mu.Unlock()

	go func() {
		for ev := range cl.out {
			if conn.Send(ev) != nil {
				break
			}
		}
		_ = conn.Close()
	}()

	for {
		var req control.Request
		if err := conn.Receive(&req); err != nil {
			break
		}
		s.handle(cl, req)
	}

	s.mu.Lock()
	delete(s.clients, cl)
	close(cl.out)
	s.mu.Unlock()
	s.dropPairsOf(cl)
}

func (s *Service) hello(phase string) control.Event {
	return control.Event{Hello: &control.Hello{
		Version: s.opts.Version, Phase: phase, SavedConnectionToken: connectiontoken.Saved() != "",
		UpdateChannel: update.SavedChannel(),
	}}
}

func (s *Service) broadcastHello(phase string) {
	s.announcing.Lock()
	defer s.announcing.Unlock()
	s.broadcast(s.hello(phase))
}

// replay is what has happened in the current phase. Callers hold mu.
func (s *Service) replay() []control.Event {
	var out []control.Event
	if s.session != nil {
		out = append(out, control.Event{Session: s.session})
	}
	if s.status != nil {
		out = append(out, control.Event{Status: s.status})
	}
	if s.roomsStatus != nil {
		out = append(out, control.Event{Rooms: s.roomsStatus})
	}
	return out
}

// broadcast drops the event for a client too slow to take it: the next status
// carries the whole state.
func (s *Service) broadcast(ev control.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for cl := range s.clients {
		select {
		case cl.out <- ev:
		default:
		}
	}
}

func (s *Service) handle(cl *client, req control.Request) {
	switch req.Op {
	case control.OpConnect:
		s.connect(req.Env, req.Account)
	case control.OpDisconnect:
		s.disconnect()
	case control.OpRoomsUp:
		s.roomsUp(req.Rooms, req.SwitchedOff)
	case control.OpRoomsDown:
		s.roomsDown()
	case control.OpRoomsRefresh:
		s.roomsRefresh()
	case control.OpRoomsSelect:
		s.roomsSelect(req.SwitchedOff)
	case control.OpPairSet:
		s.setPair(cl, req.Pair)
	case control.OpPairRemove:
		s.removePair(cl, req.PairID)
	case control.OpUpdateChannel:
		s.setUpdateChannel(req.UpdateChannel)
	case control.OpInvitePass:
		// Off the loop, which the server could hold: the client may ask for something else.
		go s.invitePass(cl, req.Email)
	}
}

// passTimeout leaves the window time to say why, and to finish its login: both fit in
// desktop.requestTimeout.
const passTimeout = 10 * time.Second

func (s *Service) invitePass(cl *client, email string) {
	ctx, cancel := context.WithTimeout(s.ctx, passTimeout)
	defer cancel()
	answer := &control.InvitePass{Email: email}
	pass := signin.SavedPass()
	if pass == nil {
		answer.Error = "este PC não tem mais o acesso da versão antiga"
	} else if key, err := pass(ctx, email); err != nil {
		answer.Error = errtext.Translate(err)
	} else {
		answer.Key = key
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, here := s.clients[cl]; !here {
		return
	}
	select {
	case cl.out <- control.Event{InvitePass: answer}:
	default:
	}
}

// setUpdateChannel only saves the choice: the next start from idle updates.
func (s *Service) setUpdateChannel(channel update.Channel) {
	s.announcing.Lock()
	defer s.announcing.Unlock()
	err := update.SaveChannel(update.ParseChannel(string(channel)))
	s.broadcast(control.Event{UpdateChannel: &control.UpdateChannel{
		Channel: update.SavedChannel(), Error: errtext.Translate(err),
	}})
}

func (s *Service) connect(env map[string]string, account *control.AccountSession) {
	s.mu.Lock()
	if s.phase != control.PhaseIdle {
		s.mu.Unlock()
		return
	}
	s.gate.useSession(env)
	ctx, cancel := context.WithCancel(s.ctx)
	s.phase, s.cancel, s.done = control.PhaseStarting, cancel, make(chan struct{})
	s.session, s.status = nil, nil
	done := s.done
	s.mu.Unlock()

	s.broadcastHello(control.PhaseStarting)
	go func() {
		defer close(done)
		s.run(ctx, account.Provisioning())
		s.mu.Lock()
		s.phase, s.sup, s.cancel = control.PhaseIdle, nil, nil
		s.session, s.status = nil, nil
		s.mu.Unlock()
		s.broadcastHello(control.PhaseIdle)
	}()
}

// run is one start: the update, the access, then the tunnel until ctx ends.
func (s *Service) run(ctx context.Context, account profile.Provisioning) {
	if installed := s.checkUpdate(ctx); installed != nil {
		s.endStart(&control.Session{Restart: installed.Version})
		s.mu.Lock()
		s.restart = installed
		s.mu.Unlock()
		s.stopServing.Do(func() { close(s.quit) })
		return
	}
	source, err := openAccess(account)
	switch {
	case err != nil:
		s.endStart(&control.Session{Error: errtext.Translate(err)})
		return
	case ctx.Err() != nil:
		if source != nil {
			source.Close()
		}
		return
	}

	sup := supervisor.New(supervisor.Options{
		DiscordPath:    s.opts.DiscordPath,
		Mode:           s.opts.Mode,
		Provision:      account,
		Source:         source,
		NewTransport:   s.opts.NewTransport,
		RestartDiscord: s.opts.RestartDiscord,
	})
	s.mu.Lock()
	s.sup, s.phase = sup, control.PhaseRunning
	s.mu.Unlock()
	s.endStart(&control.Session{Profile: profile.LeaseOrigin})

	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		for st := range sup.Updates() {
			if st.State == supervisor.StateHealthy {
				// The account carries Discord now: the connection token only kept the window's
				// sign-in notice alive, which must not come back after a logout.
				connectiontoken.Forget()
			}
			status := control.StatusFrom(st)
			s.mu.Lock()
			s.status = &status
			s.mu.Unlock()
			s.broadcast(control.Event{Status: &status})
		}
	}()
	readings, stopReadings := context.WithCancel(ctx)
	go func() {
		t := time.NewTicker(readingEvery)
		defer t.Stop()
		for {
			select {
			case <-readings.Done():
				return
			case <-t.C:
				r := sup.Reading()
				s.broadcast(control.Event{Reading: &r})
			}
		}
	}()

	sup.Run(ctx)
	stopReadings()
	<-forwarded
}

// checkUpdate installs a newer release before the tunnel exists, so updating never
// drops a call; a failure only means running this version.
func (s *Service) checkUpdate(ctx context.Context) *update.Installed {
	if s.opts.InstallUpdate == nil {
		return nil
	}
	installed, err := s.opts.InstallUpdate(ctx, update.SavedChannel(), nil)
	if err != nil {
		return nil
	}
	return installed
}

func (s *Service) endStart(sess *control.Session) {
	s.mu.Lock()
	s.session = sess
	s.mu.Unlock()
	s.broadcast(control.Event{Session: sess})
}

// disconnect ends the current start or tunnel and waits for Discord to be back
// on the normal network.
func (s *Service) disconnect() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}
