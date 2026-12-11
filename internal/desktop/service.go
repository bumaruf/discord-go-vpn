package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/statustext"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

const (
	serviceRetry = 3 * time.Second
	replayWait   = time.Second
)

// Room network states the frontend draws.
const (
	NetworkNoService  = "no_service"
	NetworkOff        = "off"
	NetworkConnecting = "connecting"
	NetworkConnected  = "connected"
	NetworkRetrying   = "retrying"
)

// Network is the room interface the service holds.
type Network struct {
	State     string   `json:"state"`
	Addresses []string `json:"addresses,omitempty"`
	// Direct lists the accounts reached without the relay.
	Direct []string `json:"direct,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// Discord is the service's Discord tunnel.
type Discord struct {
	// Phase is a control phase: idle, starting or running.
	Phase    string `json:"phase"`
	Label    string `json:"label"`
	Healthy  bool   `json:"healthy"`
	Tunneled bool   `json:"tunneled"`
	Progress string `json:"progress,omitempty"`
	Error    string `json:"error,omitempty"`
}

var errNoService = errors.New("o serviço do Go VPN não está rodando; reinstale o app")

// followService keeps a connection to the service, reconnecting until ctx ends.
func (a *App) followService(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := a.dial()
		if err == nil {
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			a.listen(conn)
			stop()
		}
		a.mu.Lock()
		a.service = nil
		a.network = Network{State: NetworkNoService}
		a.discord = Discord{Phase: control.PhaseIdle, Label: statustext.StateLabel(supervisor.StateStopped)}
		a.mu.Unlock()
		a.publish()
		select {
		case <-ctx.Done():
		case <-time.After(serviceRetry):
		}
	}
}

func (a *App) listen(conn *control.Conn) {
	defer conn.Close()
	a.mu.Lock()
	a.service = conn
	a.network = Network{State: NetworkOff}
	a.mu.Unlock()
	for {
		var ev control.Event
		if conn.Receive(&ev) != nil {
			return
		}
		switch {
		case ev.Hello != nil:
			a.mu.Lock()
			a.discord = Discord{Phase: ev.Hello.Phase, Label: phaseLabel(ev.Hello.Phase)}
			a.mu.Unlock()
		case ev.Status != nil:
			a.mu.Lock()
			a.discord = discordFrom(a.discord.Phase, *ev.Status)
			a.mu.Unlock()
		case ev.Session != nil:
			a.mu.Lock()
			if ev.Session.Error != "" {
				a.discord = Discord{Phase: control.PhaseIdle, Label: phaseLabel(control.PhaseIdle), Error: ev.Session.Error}
			} else {
				a.discord.Phase = control.PhaseRunning
			}
			a.mu.Unlock()
		case ev.Rooms != nil:
			if ev.Rooms.State == roomsupervisor.StateSignedOut {
				a.signedOut()
			}
			a.mu.Lock()
			a.network = networkFrom(*ev.Rooms)
			a.mu.Unlock()
		default:
			continue
		}
		a.publish()
		if ev.Hello != nil {
			// The replay after Hello says whether rooms are already up.
			time.AfterFunc(replayWait, a.bringRoomsUp)
		}
	}
}

// bringRoomsUp starts the room interface for a signed-in account when the
// service holds none, as after a reboot.
func (a *App) bringRoomsUp() {
	a.mu.Lock()
	want := a.loggedIn && a.network.State == NetworkOff
	a.mu.Unlock()
	if want {
		_ = a.NetworkUp()
	}
}

func phaseLabel(phase string) string {
	switch phase {
	case control.PhaseStarting:
		return statustext.StateLabel(supervisor.StateStarting)
	case control.PhaseRunning:
		return statustext.StateLabel(supervisor.StateHealthy)
	}
	return statustext.StateLabel(supervisor.StateStopped)
}

func discordFrom(phase string, st control.Status) Discord {
	if phase == control.PhaseIdle {
		phase = control.PhaseRunning
	}
	return Discord{
		Phase: phase, Label: statustext.StateLabel(st.State), Healthy: st.State == supervisor.StateHealthy,
		Tunneled: st.DiscordTunneled, Progress: st.Progress, Error: st.LastError,
	}
}

func networkFrom(st control.RoomsStatus) Network {
	n := Network{Addresses: st.Addresses, Direct: st.Direct, Error: st.LastError}
	switch st.State {
	case roomsupervisor.StateConnecting:
		n.State = NetworkConnecting
	case roomsupervisor.StateConnected:
		n.State, n.Error = NetworkConnected, ""
	case roomsupervisor.StateRetrying:
		n.State = NetworkRetrying
	default:
		n.State, n.Addresses, n.Direct = NetworkOff, nil, nil
	}
	return n
}

func (a *App) send(req control.Request) error {
	a.mu.Lock()
	conn := a.service
	a.mu.Unlock()
	if conn == nil {
		return errNoService
	}
	return conn.Send(req)
}

// NetworkUp lends the session to the service, which keeps the rooms up.
func (a *App) NetworkUp() error {
	a.mu.Lock()
	sess, loggedIn := a.session, a.loggedIn
	a.mu.Unlock()
	if !loggedIn {
		return errors.New("entre na sua conta primeiro")
	}
	return a.send(control.Request{Op: control.OpRoomsUp, Rooms: &control.RoomsRequest{
		Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName(),
	}})
}

func (a *App) NetworkDown() error { return a.send(control.Request{Op: control.OpRoomsDown}) }

func (a *App) refreshNetwork() { _ = a.send(control.Request{Op: control.OpRoomsRefresh}) }

func (a *App) DiscordConnect() error {
	return a.send(control.Request{Op: control.OpConnect, Env: control.SessionEnv()})
}

func (a *App) DiscordDisconnect() error { return a.send(control.Request{Op: control.OpDisconnect}) }
