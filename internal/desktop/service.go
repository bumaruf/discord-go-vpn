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
	"github.com/bumaruf/discord-go-vpn/internal/transferflow"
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
	// NetworkUnavailable: the server has the rooms off, so the app doesn't ask again.
	NetworkUnavailable = "unavailable"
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
	Since    string `json:"since,omitempty"`
	// RTTMs is zero while unknown. Down and Up are bytes per second, only
	// when Metered: WireSock counts no traffic.
	RTTMs   int64   `json:"rtt_ms"`
	Metered bool    `json:"metered"`
	Down    float64 `json:"down"`
	Up      float64 `json:"up"`
}

// meter turns the service's counters into rates.
type meter struct {
	last supervisor.Reading
	at   time.Time
}

func (m *meter) read(d *Discord, r supervisor.Reading, now time.Time) {
	d.RTTMs, d.Metered = r.RTT.Milliseconds(), r.Metered
	if !r.HasTraffic {
		return
	}
	if !m.at.IsZero() && r.Traffic.RxBytes >= m.last.Traffic.RxBytes && r.Traffic.TxBytes >= m.last.Traffic.TxBytes {
		secs := now.Sub(m.at).Seconds()
		if secs > 0 {
			d.Down = float64(r.Traffic.RxBytes-m.last.Traffic.RxBytes) / secs
			d.Up = float64(r.Traffic.TxBytes-m.last.Traffic.TxBytes) / secs
		}
	}
	m.last, m.at = r, now
}

// registration is the service's entry in the system.
type registration interface {
	// Stopped says the service is installed but not running.
	Stopped() bool
	// Restart starts it, asking for the administrator's consent.
	Restart() error
}

var (
	errNoService    = errors.New("o serviço do Shade não está rodando; reinstale o app")
	errNotStopped   = errors.New("o serviço não está parado")
	errNeedsAccount = errors.New("entre na sua conta para ligar o túnel do Discord")
)

// followService keeps a connection to the service, reconnecting until ctx ends.
func (a *App) followService(ctx context.Context) {
	stoppedBefore := false
	for ctx.Err() == nil {
		conn, err := a.dial()
		if err == nil {
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			a.listen(conn)
			stop()
		}
		// An update from a release that left its service stopped until the next boot
		// (docs/legacy.md) is finished by a restart from here. Seen stopped twice in a row:
		// a current service stops for a moment while the SCM restarts it into an update.
		stopped := a.registration != nil && a.registration.Stopped()
		a.mu.Lock()
		a.service = nil
		a.serviceStopped = stopped && stoppedBefore
		stoppedBefore = stopped
		a.connecting = false
		a.setNetwork(Network{State: NetworkNoService})
		a.discord = Discord{Phase: control.PhaseIdle, Label: statustext.StateLabel(supervisor.StateStopped)}
		a.pairs = nil
		a.mu.Unlock()
		a.endTransfers(transferflow.ErrServiceGone)
		a.publish()
		select {
		case <-ctx.Done():
		case <-time.After(serviceRetry):
		}
	}
}

// RestartService starts the stopped service; the app finds it at its next retry.
func (a *App) RestartService() error {
	a.mu.Lock()
	stopped := a.serviceStopped
	a.mu.Unlock()
	if !stopped || a.registration == nil {
		return errNotStopped
	}
	return a.registration.Restart()
}

func (a *App) listen(conn *control.Conn) {
	defer conn.Close()
	pairs := transferflow.NewServicePairs(func(r control.Request) error { return conn.Send(r) })
	a.mu.Lock()
	a.service = conn
	a.serviceStopped = false
	a.setNetwork(Network{State: NetworkOff})
	a.pairs = pairs
	a.mu.Unlock()
	var m meter
	// The service replays the last room status right after Hello, so the first one may be
	// from a run that ended before a new login. Only the first Hello brings the rooms up:
	// later ones come with every Discord start and stop, and would undo rooms turned off.
	roomsSeen, greeted := false, false
	for {
		var ev control.Event
		if conn.Receive(&ev) != nil {
			return
		}
		switch {
		case ev.Hello != nil:
			a.mu.Lock()
			reason := ""
			if ev.Hello.Phase == control.PhaseIdle {
				// Idle follows a failed start: keep why it failed.
				reason = a.discord.Error
			}
			a.discord = idleDiscord(reason)
			a.discord.Phase, a.discord.Label = ev.Hello.Phase, phaseLabel(ev.Hello.Phase)
			a.mu.Unlock()
		case ev.Status != nil:
			a.mu.Lock()
			a.discord = discordFrom(a.discord, *ev.Status)
			a.mu.Unlock()
		case ev.Reading != nil:
			a.mu.Lock()
			m.read(&a.discord, *ev.Reading, time.Now())
			a.mu.Unlock()
		case ev.Ask:
			a.mu.Lock()
			ours := a.connecting
			a.connecting, a.needsAccount = false, ours
			a.mu.Unlock()
			if !ours {
				continue
			}
			// Asked for a token, which only a terminal can type: the app's way in is the account.
			_ = a.DiscordDisconnect()
			a.mu.Lock()
			a.discord = idleDiscord(errNeedsAccount.Error())
			a.mu.Unlock()
		case ev.Session != nil:
			a.mu.Lock()
			a.connecting = false
			if ev.Session.Error != "" {
				reason := ev.Session.Error
				if a.needsAccount {
					// The start failed because the app cancelled it at the token ask.
					reason, a.needsAccount = errNeedsAccount.Error(), false
				}
				a.discord = idleDiscord(reason)
			} else {
				a.discord.Phase = control.PhaseRunning
			}
			a.mu.Unlock()
		case ev.Rooms != nil:
			// A replayed SignedOut may predate the session saved since: bringRoomsUp asks afresh.
			if roomsSeen && ev.Rooms.State == roomsupervisor.StateSignedOut {
				a.signedOut()
			}
			roomsSeen = true
			pairs.Update(*ev.Rooms)
			a.mu.Lock()
			a.setNetwork(networkFrom(*ev.Rooms))
			a.mu.Unlock()
		default:
			continue
		}
		a.publish()
		if ev.Hello != nil {
			if !greeted {
				greeted = true
				time.AfterFunc(replayWait, a.bringRoomsUp)
			}
			a.autoDiscord(ev.Hello.Phase)
		}
	}
}

// bringRoomsUp starts the room interface for a signed-in account when the
// service holds none, as after a reboot, or when the server had the rooms off.
func (a *App) bringRoomsUp() {
	a.mu.Lock()
	want := a.loggedIn && (a.network.State == NetworkOff || a.network.State == NetworkUnavailable)
	a.mu.Unlock()
	if want {
		_ = a.NetworkUp()
	}
}

// autoDiscord starts the tunnel the first time the app reaches the service,
// when the person wants it; a reconnection keeps what they chose since.
func (a *App) autoDiscord(phase string) {
	a.mu.Lock()
	want := !a.autoDone && a.settings.AutoDiscord && phase == control.PhaseIdle
	a.autoDone = true
	a.mu.Unlock()
	if want {
		_ = a.DiscordConnect()
	}
}

func idleDiscord(reason string) Discord {
	return Discord{Phase: control.PhaseIdle, Label: phaseLabel(control.PhaseIdle), Error: reason}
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

// discordFrom keeps the last reading, which arrives apart from the status.
func discordFrom(prev Discord, st control.Status) Discord {
	d := prev
	if d.Phase == control.PhaseIdle {
		d.Phase = control.PhaseRunning
	}
	d.Label, d.Healthy = statustext.StateLabel(st.State), st.State == supervisor.StateHealthy
	d.Tunneled, d.Progress, d.Error = st.DiscordTunneled, st.Progress, st.LastError
	d.Since = ""
	if !st.Since.IsZero() {
		d.Since = st.Since.Format(time.RFC3339)
	}
	return d
}

// setNetwork wakes whoever waits on the network. Callers hold mu.
func (a *App) setNetwork(n Network) {
	a.network = n
	close(a.networkChanged)
	a.networkChanged = make(chan struct{})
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
	case roomsupervisor.StateUnavailable:
		n.State, n.Addresses, n.Direct = NetworkUnavailable, nil, nil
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
	return a.send(control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{
		Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName(),
	}})
}

func (a *App) NetworkDown() error { return a.send(control.Request{Op: control.OpRoomsDown}) }

func (a *App) refreshNetwork() { _ = a.send(control.Request{Op: control.OpRoomsRefresh}) }

func (a *App) DiscordConnect() error {
	a.mu.Lock()
	a.connecting = true
	a.mu.Unlock()
	err := a.send(control.ConnectRequest())
	if err != nil {
		a.mu.Lock()
		a.connecting = false
		a.mu.Unlock()
	}
	return err
}

func (a *App) DiscordDisconnect() error { return a.send(control.Request{Op: control.OpDisconnect}) }
