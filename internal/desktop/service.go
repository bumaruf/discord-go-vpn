package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/statustext"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

const (
	// updateRestart is how long a service updating itself takes to come back: Windows waits up to
	// 30 s to start one that also failed just before.
	updateRestart = time.Minute
	serviceRetry  = 3 * time.Second
	updatedRetry  = 500 * time.Millisecond
	replayWait    = time.Second
)

// Room network states the frontend draws.
const (
	NetworkNoService  = "no_service"
	NetworkOff        = "off"
	NetworkConnecting = "connecting"
	NetworkConnected  = "connected"
	NetworkRetrying   = "retrying"
	// NetworkUnavailable: the server has the rooms off; see retryUnavailable.
	NetworkUnavailable = "unavailable"
)

// Network is the room interface the service holds.
type Network struct {
	State     string   `json:"state"`
	Addresses []string `json:"addresses,omitempty"`
	// Paths is control.RoomsStatus's.
	Paths map[string]rooms.PathKind `json:"paths,omitempty"`
	Error string                    `json:"error,omitempty"`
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
	// Warning is a problem the tunnel runs despite.
	Warning string `json:"warning,omitempty"`
	Since   string `json:"since,omitempty"`
	// RTTMs is zero while unknown. Down and Up are bytes per second, only
	// when Metered: WireSock counts no traffic.
	RTTMs   int64   `json:"rtt_ms"`
	Metered bool    `json:"metered"`
	Down    float64 `json:"down"`
	Up      float64 `json:"up"`

	// LeftInTunnel says the service went away with Discord in its tunnel and hasn't reopened it
	// since. Nobody knows whether Discord has a network: on Linux its namespace outlives the
	// service without one, while on Windows WireSock's filter goes with the service.
	LeftInTunnel   bool `json:"left_in_tunnel"`
	openingDiscord bool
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
	errNoService  = errors.New("o serviço do Shade não está respondendo; tente de novo em instantes")
	errSignedOut  = errors.New("entre na sua conta primeiro")
	errSigningOut = errors.New("a sua conta está saindo deste PC")
	errNotStopped = errors.New("o serviço não está parado")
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
		a.serviceStopped = stopped && stoppedBefore && !a.serviceUpdating()
		stoppedBefore = stopped
		a.network = Network{State: NetworkNoService}
		retry := a.serviceRetry
		if a.serviceUpdating() {
			retry = min(retry, updatedRetry)
		}
		left := a.discord.LeftInTunnel || a.discord.Tunneled || a.discord.openingDiscord
		a.discord = idleDiscord("")
		// A service updating itself left with Discord out of the tunnel or closed.
		a.discord.LeftInTunnel = left && !a.serviceUpdating()
		a.connectSent, a.discordRestored = false, false
		a.updateChannel = control.UpdateChannel{}
		a.errorReports = control.ErrorReports{}
		a.mu.Unlock()
		a.publish()
		select {
		case <-ctx.Done():
		case <-time.After(retry):
		}
	}
}

// serviceUpdating says the service is gone only while it restarts into a newer release. Callers
// hold mu.
func (a *App) serviceUpdating() bool { return time.Now().Before(a.updatingUntil) }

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
	a.mu.Lock()
	a.service = conn
	a.serviceStopped = false
	a.network = Network{State: NetworkOff}
	a.mu.Unlock()
	var m meter
	// The service replays the last room status right after Hello, so the first one may be
	// from a run that ended before a new login. Only the first Hello brings the rooms up:
	// later ones come with every Discord start and stop, and would undo a logout under way.
	roomsSeen, greeted := false, false
	for {
		var ev control.Event
		if conn.Receive(&ev) != nil {
			return
		}
		switch {
		case ev.Hello != nil:
			if a.reopenFor(ev.Hello.Version) {
				return
			}
			a.mu.Lock()
			a.updatingUntil = time.Time{}
			reason := ""
			if ev.Hello.Phase == control.PhaseIdle && a.discord.idle() {
				// Idle follows a failed start: keep why it failed, but not why a tunnel that
				// was turned off had dropped.
				reason = a.discord.Error
			}
			// A tunnel that ran and ended reopened Discord outside, and one still running says where
			// it is; a start that failed before the tunnel never touched it.
			left := a.discord.LeftInTunnel && a.discord.Phase != control.PhaseRunning && ev.Hello.Phase != control.PhaseRunning
			a.discord = idleDiscord(reason)
			a.discord.LeftInTunnel = left
			a.discord.Phase, a.discord.Label = ev.Hello.Phase, phaseLabel(ev.Hello.Phase)
			a.tokenInService = ev.Hello.SavedConnectionToken
			a.updateChannel.Channel = ev.Hello.UpdateChannel
			a.mu.Unlock()
			a.setErrorReports(control.ErrorReports{Choice: ev.Hello.ErrorReports})
		case ev.Status != nil:
			a.mu.Lock()
			a.discord = discordFrom(a.discord, *ev.Status)
			if a.discord.Healthy {
				a.forgetConnectionTokens()
			}
			a.mu.Unlock()
		case ev.Reading != nil:
			a.mu.Lock()
			m.read(&a.discord, *ev.Reading, time.Now())
			a.mu.Unlock()
		case ev.Session != nil:
			a.mu.Lock()
			if ev.Session.Error != "" {
				left := a.discord.LeftInTunnel
				a.discord = idleDiscord(ev.Session.Error)
				a.discord.LeftInTunnel = left
				a.connectSent = false
			} else if ev.Session.Restart == "" {
				a.discord.Phase = control.PhaseRunning
			} else {
				a.updatingUntil = time.Now().Add(updateRestart)
			}
			a.mu.Unlock()
		case ev.Rooms != nil:
			// A replayed SignedOut may predate the session saved since: bringRoomsUp asks afresh.
			if roomsSeen && ev.Rooms.State == roomsupervisor.StateSignedOut {
				a.signedOut()
			}
			roomsSeen = true
			a.mu.Lock()
			a.network = networkFrom(*ev.Rooms)
			a.mu.Unlock()
			a.retryUnavailable()
		case ev.InvitePass != nil:
			a.mu.Lock()
			a.invitePass = ev.InvitePass
			a.mu.Unlock()
		case ev.UpdateChannel != nil:
			a.mu.Lock()
			a.updateChannel = *ev.UpdateChannel
			a.mu.Unlock()
		case ev.ErrorReports != nil:
			a.setErrorReports(*ev.ErrorReports)
		default:
			continue
		}
		a.mu.Lock()
		if !a.discord.idle() {
			a.connectSent = false
		}
		a.mu.Unlock()
		a.publish()
		if ev.Hello != nil {
			if !greeted {
				greeted = true
				time.AfterFunc(replayWait, a.bringRoomsUp)
			}
			a.restoreDiscord()
		}
	}
}

// bringRoomsUp starts the room interface for a signed-in account when the service holds none, as
// after a reboot, or when the server had the rooms off. One already up gets the selection again:
// the service may have it with other rooms off.
func (a *App) bringRoomsUp() {
	a.mu.Lock()
	loggedIn := a.loggedIn
	start := a.network.down() || a.lentSession != a.session.Token
	a.mu.Unlock()
	switch {
	case !loggedIn:
	case start:
		_ = a.NetworkUp()
	default:
		a.selectRooms()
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

// forgetConnectionTokens deletes the connection token in the person's folder once the account
// carries Discord, and stops reporting the service's, which it deletes on the same status.
// Callers hold mu.
func (a *App) forgetConnectionTokens() {
	if a.tokenInUserConfig {
		connectiontoken.Forget()
	}
	a.tokenInUserConfig, a.tokenInService = false, false
}

// discordFrom keeps the last reading, which arrives apart from the status.
func discordFrom(prev Discord, st control.Status) Discord {
	d := prev
	if d.Phase == control.PhaseIdle {
		d.Phase = control.PhaseRunning
	}
	d.Label, d.Healthy = statustext.StateLabel(st.State), st.State == supervisor.StateHealthy
	d.Tunneled, d.openingDiscord, d.Progress = st.DiscordTunneled, st.OpeningDiscord, st.Progress
	d.LeftInTunnel = d.LeftInTunnel && !d.Tunneled
	d.Error, d.Warning = st.LastError, st.Warning
	d.Since = ""
	if !st.Since.IsZero() {
		d.Since = st.Since.Format(time.RFC3339)
	}
	return d
}

// down says the service holds no room connection.
func (n Network) down() bool {
	return n.State == NetworkOff || n.State == NetworkNoService || n.State == NetworkUnavailable
}

// idle says the service runs no Discord tunnel, nor any start of one.
func (d Discord) idle() bool { return d.Phase == control.PhaseIdle || d.Phase == "" }

func networkFrom(st control.RoomsStatus) Network {
	n := Network{Addresses: st.Addresses, Paths: st.Paths, Error: st.LastError}
	switch st.State {
	case roomsupervisor.StateConnecting:
		n.State = NetworkConnecting
	case roomsupervisor.StateConnected:
		n.State = NetworkConnected
	case roomsupervisor.StateRetrying:
		n.State = NetworkRetrying
	case roomsupervisor.StateUnavailable:
		n.State, n.Addresses, n.Paths = NetworkUnavailable, nil, nil
	default:
		n.State, n.Addresses, n.Paths = NetworkOff, nil, nil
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

// NetworkUp lends the session to the service, which keeps up the rooms not turned off.
func (a *App) NetworkUp() error {
	a.lending.Lock()
	defer a.lending.Unlock()
	a.mu.Lock()
	sess, off, err := a.session, a.roomsOff(), a.mayTurnOn()
	a.mu.Unlock()
	if err != nil {
		return err
	}
	err = a.send(control.Request{Op: control.OpRoomsUp, SwitchedOff: off, Rooms: &control.AccountSession{
		Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName(), Account: sess.Account.ID,
	}})
	if err == nil {
		a.mu.Lock()
		a.lentSession = sess.Token
		a.mu.Unlock()
	}
	return err
}

func (a *App) networkDown() error { return a.send(control.Request{Op: control.OpRoomsDown}) }

// retryUnavailable asks again for rooms the server had off, once each time its events open: it
// has them only with the rooms on.
func (a *App) retryUnavailable() {
	a.mu.Lock()
	due := a.feedOpened && a.network.State == NetworkUnavailable
	if due {
		a.feedOpened = false
	}
	a.mu.Unlock()
	if due {
		_ = a.NetworkUp()
	}
}

func (a *App) refreshNetwork() { _ = a.send(control.Request{Op: control.OpRoomsRefresh}) }

func (a *App) connectDiscord() error {
	a.setConnectSent(true)
	err := a.send(control.ConnectRequest())
	if err != nil {
		a.setConnectSent(false)
	}
	return err
}

func (a *App) setConnectSent(sent bool) {
	a.mu.Lock()
	a.connectSent = sent
	a.mu.Unlock()
}

func (a *App) disconnectDiscord() error { return a.send(control.Request{Op: control.OpDisconnect}) }
