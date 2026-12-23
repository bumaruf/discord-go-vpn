package desktop

import (
	"errors"
	"slices"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
)

const (
	// maxRestores bounds the tunnels restoreDiscord turns on in a row: each one reopens Discord,
	// and may be what brings the service down.
	maxRestores = 3
	// restoreWindow is how soon after a restore the next one counts as in a row with it.
	restoreWindow = 5 * time.Minute
)

var errServiceKeepsCrashing = errors.New("o serviço do Shade caiu várias vezes seguidas; ligue o túnel para tentar de novo")

// DiscordConnect turns Discord's tunnel on and remembers it as the account's choice.
func (a *App) DiscordConnect() error {
	a.lending.Lock()
	defer a.lending.Unlock()
	a.mu.Lock()
	err := a.mayTurnOn()
	a.restores = restores{}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	if err := a.connectDiscord(); err != nil {
		a.mu.Lock()
		updating := a.serviceUpdating()
		a.mu.Unlock()
		if !updating {
			return err
		}
		// The service that comes back takes the choice.
	}
	return a.rememberDiscord(true)
}

// DiscordDisconnect turns Discord's tunnel off and remembers it as the account's choice, also
// when the service is going down and can't hear it: it would turn the tunnel on when it returns.
func (a *App) DiscordDisconnect() error {
	a.lending.Lock()
	defer a.lending.Unlock()
	return errors.Join(a.disconnectDiscord(), a.rememberDiscord(false))
}

func (a *App) rememberDiscord(on bool) error {
	return a.changeSettings(func(s *Settings) {
		if a.loggedIn {
			s.leaveDiscord(a.session.Account.ID, on)
		}
	})
}

// adoptTunnelChoice gives the signed-in account the tunnel choice of a file from before each
// account had its own.
func (a *App) adoptTunnelChoice() {
	a.mu.Lock()
	_, known := a.settings.DiscordByAccount[a.session.Account.ID]
	on := a.settings.AutoDiscord
	a.mu.Unlock()
	if !known {
		_ = a.rememberDiscord(on)
	}
}

// signIn takes the session with the switches its account left here: on its first time, every
// room on and Discord's tunnel off.
func (a *App) signIn(sess apiclient.Session) {
	_ = a.changeSettings(func(s *Settings) {
		a.session, a.loggedIn, a.accountChecked = sess, true, true
		a.discordRestored, a.restores = false, restores{}
		a.roomChoices++
		if a.discord.idle() {
			// It is about whoever was signed in before.
			a.discord.Error = ""
		}
		s.leaveDiscord(sess.Account.ID, s.DiscordByAccount[sess.Account.ID])
	})
}

// restores are the tunnels turned on by restoreDiscord in a row.
type restores struct {
	count  int
	last   time.Time
	gaveUp bool
}

// another counts one more, or says there were too many; time alone doesn't undo that.
func (r *restores) another(now time.Time) bool {
	if now.Sub(r.last) > restoreWindow {
		r.count = 0
	}
	r.gaveUp = r.gaveUp || r.count == maxRestores
	if r.gaveUp {
		return false
	}
	r.count, r.last = r.count+1, now
	return true
}

// restoreDiscord turns the tunnel on if the account left it on, once per sign-in and connection
// to the service: a later Hello keeps what happened since, such as a refused start. A service
// that keeps crashing is left with the tunnel off, until the person turns it on or signs in.
func (a *App) restoreDiscord() {
	a.lending.Lock()
	defer a.lending.Unlock()
	a.mu.Lock()
	due := a.mayTurnOn() == nil && a.service != nil && !a.discordRestored
	if due {
		a.discordRestored = true
	}
	want := due && a.settings.AutoDiscord && a.discord.idle()
	gaveUp := want && !a.restores.another(time.Now())
	if gaveUp {
		a.discord.Error = errServiceKeepsCrashing.Error()
	}
	a.mu.Unlock()
	switch {
	case gaveUp:
		a.publish()
	case want:
		_ = a.connectDiscord()
	}
}

// replaceTunnel restores the tunnel of the account that just signed in. One still up runs on the
// session before it: it goes down first, and the service's Hello after that restores the choice.
func (a *App) replaceTunnel() {
	a.mu.Lock()
	up := !a.discord.idle()
	a.mu.Unlock()
	if up {
		_ = a.disconnectDiscord()
		return
	}
	a.restoreDiscord()
}

// SwitchRoom turns a room of the account on or off on this PC and remembers it. A service that
// isn't there takes the choice when it comes back.
func (a *App) SwitchRoom(id string, on bool) error {
	a.mu.Lock()
	err, down := a.mayTurnOn(), a.network.down()
	a.mu.Unlock()
	if err != nil {
		return err
	}
	err = a.rememberRoom(id, on)
	if on && down {
		_ = a.NetworkUp()
	} else {
		a.selectRooms()
	}
	return err
}

// startRoomOn turns on a room the account just joined, off since an earlier time in it.
func (a *App) startRoomOn(id string) {
	a.mu.Lock()
	off := slices.Contains(a.roomsOff(), id)
	a.mu.Unlock()
	if off {
		_ = a.rememberRoom(id, true)
		a.selectRooms()
	}
}

func (a *App) rememberRoom(id string, on bool) error {
	err := a.changeSettings(func(s *Settings) {
		if a.loggedIn {
			a.roomChoices++
			s.switchRoom(a.session.Account.ID, id, on)
		}
	})
	a.publish()
	return err
}

// forgetLeftRooms drops the choices about rooms missing from list, unless a switch changed since
// roomChoices was choices: the list may predate the room.
func (a *App) forgetLeftRooms(list []apiclient.Room, choices int) {
	left := func(id string) bool {
		return !slices.ContainsFunc(list, func(r apiclient.Room) bool { return r.ID == id })
	}
	a.mu.Lock()
	stale := a.roomChoices == choices && slices.ContainsFunc(a.roomsOff(), left)
	a.mu.Unlock()
	if !stale {
		return
	}
	_ = a.changeSettings(func(s *Settings) {
		if a.roomChoices == choices {
			s.setRoomsOff(a.session.Account.ID, slices.DeleteFunc(a.roomsOff(), left))
		}
	})
	a.publish()
	a.selectRooms()
}

// roomsOff copies the ids of the account's rooms turned off. Callers hold mu.
func (a *App) roomsOff() []string {
	if !a.loggedIn {
		return []string{}
	}
	return append([]string{}, a.settings.RoomsOff[a.session.Account.ID]...)
}

// selectRooms tells the service which rooms are off, if it has the room network up.
func (a *App) selectRooms() {
	a.lending.Lock()
	defer a.lending.Unlock()
	a.mu.Lock()
	off := a.roomsOff()
	a.mu.Unlock()
	_ = a.send(control.Request{Op: control.OpRoomsSelect, SwitchedOff: off})
}
