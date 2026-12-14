//go:build (linux && !android) || windows

// Package service holds the tunnels with the privileges they need, as root
// under systemd or as a Windows service, so the person runs nothing elevated.
// It stays idle until a client, the tray, the screen or the app, asks to
// connect, and streams what happens to every client on the control channel.
package service

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/startup"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transport"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

type Options struct {
	// User owns the desktop Discord runs in, on Linux. Only they and root may
	// use the socket, and Discord is opened as them.
	User        string
	ConfigPath  string
	DiscordPath string
	Mode        routing.Mode
	Version     string

	// Socket, on Linux, defaults to the unit's RuntimeDirectory, else
	// control.SocketPath; CheckUpdate is off in tests.
	Socket      string
	CheckUpdate bool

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

	mu      sync.Mutex
	clients map[*client]struct{}
	phase   string
	cancel  context.CancelFunc // ends the current start or tunnel
	done    chan struct{}      // closed when it has ended
	sup     *supervisor.Supervisor
	leasing bool
	answers chan string // tokens typed while startup asks
	asking  bool
	restart *update.Installed

	rooms       *roomsRun
	roomsStatus *control.RoomsStatus
	// pairs are the transfers' pairs, by transfer id, with the client that set them.
	pairs map[string]ownedPair

	// What a client connecting midway needs to catch up.
	steps   [2]*control.Step
	tell    string
	session *control.Session
	status  *control.Status
}

type client struct {
	conn *control.Conn
	out  chan control.Event
}

// Run serves until ctx ends or startup installs a newer release, which it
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
	cl.out <- control.Event{Hello: &control.Hello{Version: s.opts.Version, Phase: s.phase}}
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

// replay is what has happened in the current phase. Callers hold mu.
func (s *Service) replay() []control.Event {
	var out []control.Event
	for _, st := range s.steps {
		if st != nil {
			out = append(out, control.Event{Step: st})
		}
	}
	if s.tell != "" {
		out = append(out, control.Event{Tell: s.tell})
	}
	if s.asking {
		out = append(out, control.Event{Ask: true})
	}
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
		s.connect(req.Env, req.Account, req.Token)
	case control.OpDisconnect:
		s.disconnect()
	case control.OpReconnect:
		s.mu.Lock()
		sup := s.sup
		s.mu.Unlock()
		if sup != nil {
			sup.Reconnect()
		}
	case control.OpToken:
		s.useToken(req.Token)
	case control.OpRoomsUp:
		s.roomsUp(req.Rooms)
	case control.OpRoomsDown:
		s.roomsDown()
	case control.OpRoomsRefresh:
		s.roomsRefresh()
	case control.OpPairSet:
		s.setPair(cl, req.Pair)
	case control.OpPairRemove:
		s.removePair(cl, req.PairID)
	}
}

func (s *Service) useToken(typed string) {
	s.mu.Lock()
	asking, answers, sup, leasing := s.asking, s.answers, s.sup, s.leasing
	s.mu.Unlock()

	switch {
	case asking:
		select {
		case answers <- typed:
		default:
		}
	case sup != nil && leasing:
		token, err := connectiontoken.Parse(typed)
		if err != nil {
			s.broadcast(control.Event{Tell: errtext.Translate(err)})
			return
		}
		connectiontoken.Save(token)
		sup.UseToken(token.Provisioning())
	}
}

func (s *Service) connect(env map[string]string, account *control.AccountSession, token string) {
	s.mu.Lock()
	if s.phase != control.PhaseIdle {
		s.mu.Unlock()
		return
	}
	s.gate.useSession(env)
	ctx, cancel := context.WithCancel(s.ctx)
	s.phase, s.cancel, s.done = control.PhaseStarting, cancel, make(chan struct{})
	s.steps, s.tell, s.session, s.status = [2]*control.Step{}, "", nil, nil
	s.answers = make(chan string, 1)
	done := s.done
	s.mu.Unlock()

	s.broadcast(control.Event{Hello: &control.Hello{Version: s.opts.Version, Phase: control.PhaseStarting}})
	go func() {
		defer close(done)
		s.run(ctx, account.Provisioning(), token)
		s.mu.Lock()
		s.phase, s.sup, s.cancel = control.PhaseIdle, nil, nil
		s.mu.Unlock()
		s.broadcast(control.Event{Hello: &control.Hello{Version: s.opts.Version, Phase: control.PhaseIdle}})
	}()
}

// run is one start: startup, then the tunnel until ctx ends.
func (s *Service) run(ctx context.Context, account profile.Provisioning, token string) {
	res, err := startup.Run(ctx, startup.Options{
		ConfigPath: s.opts.ConfigPath, CheckUpdate: s.opts.CheckUpdate, Account: account, TokenFlag: token,
	}, reporter{s, ctx})
	switch {
	case err != nil:
		s.endStart(&control.Session{Error: errtext.Translate(err)})
		return
	case res.Restart != nil:
		s.endStart(&control.Session{Restart: res.Restart.Version})
		s.mu.Lock()
		s.restart = res.Restart
		s.mu.Unlock()
		s.stopServing.Do(func() { close(s.quit) })
		return
	case ctx.Err() != nil:
		if res.Source != nil {
			res.Source.Close()
		}
		return
	}

	sup := supervisor.New(supervisor.Options{
		ConfigPath:     s.opts.ConfigPath,
		DiscordPath:    s.opts.DiscordPath,
		Mode:           s.opts.Mode,
		Provision:      res.Provision,
		Source:         res.Source,
		NewTransport:   s.opts.NewTransport,
		RestartDiscord: s.opts.RestartDiscord,
	})
	leasing := s.opts.ConfigPath == "" && res.Provision.Configured()
	s.mu.Lock()
	s.sup, s.leasing, s.phase = sup, leasing, control.PhaseRunning
	s.mu.Unlock()
	s.endStart(&control.Session{Profile: res.Origin, Leasing: leasing})

	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		for st := range sup.Updates() {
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

// reporter streams startup's steps to the clients and takes a token from any.
type reporter struct {
	s   *Service
	ctx context.Context
}

func (r reporter) Step(step startup.Step, state startup.State, detail string, fraction float64) {
	ev := &control.Step{Step: int(step), State: int(state), Detail: detail, Fraction: fraction}
	r.s.mu.Lock()
	r.s.steps[step] = ev
	r.s.mu.Unlock()
	r.s.broadcast(control.Event{Step: ev})
}

func (r reporter) Tell(msg string) {
	r.s.mu.Lock()
	r.s.tell = msg
	r.s.mu.Unlock()
	r.s.broadcast(control.Event{Tell: msg})
}

func (r reporter) Ask() (string, error) {
	r.s.mu.Lock()
	r.s.asking = true
	answers := r.s.answers
	r.s.mu.Unlock()
	r.s.broadcast(control.Event{Ask: true})

	defer func() {
		r.s.mu.Lock()
		r.s.asking, r.s.tell = false, ""
		r.s.mu.Unlock()
	}()
	select {
	case typed := <-answers:
		return typed, nil
	case <-r.ctx.Done():
		return "", errors.New("conexão cancelada")
	}
}
