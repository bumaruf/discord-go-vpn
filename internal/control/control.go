// Package control is how the service talks to its clients, the app: one JSON
// object per line over a Unix socket on Linux and a named pipe on Windows.
// Both ends are this same binary, so the shapes change together and need no
// fixture.
package control

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Ops a client can ask for.
const (
	OpConnect    = "connect"
	OpDisconnect = "disconnect"
	// OpRoomsUp brings the room interface up with Rooms' session, replacing a
	// running one; the service keeps it up after the client leaves.
	OpRoomsUp      = "rooms_up"
	OpRoomsDown    = "rooms_down"
	OpRoomsRefresh = "rooms_refresh"
	// OpRoomsSelect replaces the rooms turned off with SwitchedOff, keeping the interface and
	// the other rooms up; without a room interface it does nothing.
	OpRoomsSelect = "rooms_select"
	// OpUpdateChannel saves UpdateChannel for the service's next updates; every client gets
	// Event.UpdateChannel with the answer.
	OpUpdateChannel = "update_channel"
	// OpErrorReports saves ErrorReports, the person's choice, for this computer; every client gets
	// Event.ErrorReports with the answer.
	OpErrorReports = "error_reports"
	// OpInvitePass trades the connection token a v1 install left for the service for a key that
	// signs Email up; Event.InvitePass answers only the client that asked, and the token stays here.
	OpInvitePass = "invite_pass"
)

type Request struct {
	Op string `json:"op"`
	// Env is the desktop session Discord opens in, sent with OpConnect: under
	// systemd the service has none of its own.
	Env map[string]string `json:"env,omitempty"`
	// Rooms comes with OpRoomsUp, and Account with OpConnect: the client holds
	// the account session, and the service only borrows it, to run the room
	// interface or to lease Discord's tunnel.
	Rooms   *AccountSession `json:"rooms,omitempty"`
	Account *AccountSession `json:"account,omitempty"`
	// SwitchedOff comes with OpRoomsUp and OpRoomsSelect: the ids of every room turned off.
	// None, or a client from before it, means every room on.
	SwitchedOff []string `json:"switched_off,omitempty"`
	// UpdateChannel comes with OpUpdateChannel.
	UpdateChannel update.Channel `json:"update_channel,omitempty"`
	// ErrorReports comes with OpErrorReports.
	ErrorReports errorreport.Choice `json:"error_reports,omitempty"`
	// Email comes with OpInvitePass.
	Email string `json:"email,omitempty"`
}

type AccountSession struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	Label   string `json:"label"`
	// Account is its id, for the error reports.
	Account string `json:"account,omitempty"`
}

// Provisioning leases Discord's tunnel with the session; nil leases nothing.
func (a *AccountSession) Provisioning() profile.Provisioning {
	if a == nil {
		return profile.Provisioning{}
	}
	return profile.Provisioning{Server: a.Server, Session: a.Session, Label: a.Label}
}

// LocalAccount is the account signed in on this computer, or nil.
func LocalAccount() *AccountSession {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return nil
	}
	return &AccountSession{Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName(), Account: sess.Account.ID}
}

// ConnectRequest asks for Discord's tunnel with this process's desktop session
// and, when someone is signed in here, their account.
func ConnectRequest() Request {
	return Request{Op: OpConnect, Env: SessionEnv(), Account: LocalAccount()}
}

// SessionEnv reads this process's desktop session, for OpConnect.
func SessionEnv() map[string]string {
	env := map[string]string{}
	for _, name := range []string{"DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XDG_SESSION_TYPE", "DBUS_SESSION_BUS_ADDRESS", "LANG"} {
		if v := os.Getenv(name); v != "" {
			env[name] = v
		}
	}
	return env
}

// Event is one of its fields at a time.
type Event struct {
	Hello   *Hello              `json:"hello,omitempty"`
	Session *Session            `json:"session,omitempty"`
	Status  *Status             `json:"status,omitempty"`
	Reading *supervisor.Reading `json:"reading,omitempty"`
	Rooms   *RoomsStatus        `json:"rooms,omitempty"`
	// UpdateChannel answers OpUpdateChannel.
	UpdateChannel *UpdateChannel `json:"update_channel,omitempty"`
	// ErrorReports answers OpErrorReports.
	ErrorReports *ErrorReports `json:"error_reports,omitempty"`
	// InvitePass answers OpInvitePass.
	InvitePass *InvitePass `json:"invite_pass,omitempty"`
}

// InvitePass is a key for one signup, or why there is none.
type InvitePass struct {
	Email string `json:"email"`
	Key   string `json:"key,omitempty"`
	Error string `json:"error,omitempty"`
}

// UpdateChannel is the channel saved, with why another one couldn't be, if so.
type UpdateChannel struct {
	Channel update.Channel `json:"channel"`
	Error   string         `json:"error,omitempty"`
}

// ErrorReports is the choice saved, with why another one couldn't be, if so.
type ErrorReports struct {
	Choice errorreport.Choice `json:"choice"`
	Error  string             `json:"error,omitempty"`
}

// Phases of the service.
const (
	PhaseIdle     = "idle"
	PhaseStarting = "starting"
	PhaseRunning  = "running"
)

// Hello opens every connection.
type Hello struct {
	Version string `json:"version"`
	Phase   string `json:"phase"`
	// SavedConnectionToken says a v1 install left its connection token for the service, which
	// leases nothing with it: the window signs that person up with it (OpInvitePass).
	SavedConnectionToken bool `json:"saved_connection_token,omitempty"`
	// UpdateChannel is this computer's; empty comes only from a service from before channels.
	UpdateChannel update.Channel `json:"update_channel,omitempty"`
	// ErrorReports is this computer's choice; empty from a service that sends none.
	ErrorReports errorreport.Choice `json:"error_reports,omitempty"`
}

// Session ends a start: a profile to draw, a failure, or a new version the
// service is about to relaunch into.
type Session struct {
	Profile string `json:"profile,omitempty"`
	Error   string `json:"error,omitempty"`
	Restart string `json:"restart,omitempty"`
}

// Status is supervisor.Status with the error as the text a person reads.
type Status struct {
	State           supervisor.State `json:"state"`
	Attempt         int              `json:"attempt"`
	Failures        int              `json:"failures"`
	Since           time.Time        `json:"since"`
	LastError       string           `json:"last_error,omitempty"`
	LastErrorAt     time.Time        `json:"last_error_at"`
	DiscordTunneled bool             `json:"discord_tunneled"`
	OpeningDiscord  bool             `json:"opening_discord"`
	Progress        string           `json:"progress,omitempty"`
	Warning         string           `json:"warning,omitempty"`
	Endpoint        string           `json:"endpoint,omitempty"`
	Address         string           `json:"address,omitempty"`
}

func StatusFrom(s supervisor.Status) Status {
	return Status{
		State: s.State, Attempt: s.Attempt, Failures: s.Failures, Since: s.Since,
		LastError: errtext.Translate(s.LastError), LastErrorAt: s.LastErrorAt,
		DiscordTunneled: s.DiscordTunneled, OpeningDiscord: s.OpeningDiscord,
		Progress: s.Progress, Warning: s.Warning,
		Endpoint: s.Endpoint, Address: s.Address,
	}
}

// RoomsStatus is roomsupervisor.Status with the error as the text a person reads.
type RoomsStatus struct {
	State     roomsupervisor.State `json:"state"`
	Addresses []string             `json:"addresses,omitempty"`
	// Paths is how each account is reached; one missing, through the server.
	Paths map[string]rooms.PathKind `json:"paths,omitempty"`
	// SwitchedOff lists the ids of the rooms the service holds off. Nil comes only from a
	// service that can't turn a room off.
	SwitchedOff []string  `json:"switched_off,omitzero"`
	Since       time.Time `json:"since"`
	Attempt     int       `json:"attempt"`
	LastError   string    `json:"last_error,omitempty"`
}

func RoomsStatusFrom(s roomsupervisor.Status) RoomsStatus {
	out := RoomsStatus{State: s.State, Paths: s.Paths, SwitchedOff: s.SwitchedOff, Since: s.Since, Attempt: s.Attempt}
	for _, a := range s.Addresses {
		out.Addresses = append(out.Addresses, a.String())
	}
	if s.LastError != nil {
		out.LastError = errtext.Translate(s.LastError)
	}
	return out
}

// Conn is one end of the socket, safe to Send on from several goroutines.
type Conn struct {
	conn net.Conn
	in   *capped
	mu   sync.Mutex
	enc  *json.Encoder
	dec  *json.Decoder
}

func NewConn(c net.Conn) *Conn {
	in := &capped{r: c}
	return &Conn{conn: c, in: in, enc: json.NewEncoder(c), dec: json.NewDecoder(bufio.NewReader(in))}
}

// maxMessage is far above any message; without it, one without an end would fill the memory of
// the service, which runs as root.
const maxMessage = 1 << 20

var errMessageTooLong = errors.New("mensagem longa demais no canal do serviço")

type capped struct {
	r    io.Reader
	left int
}

func (c *capped) Read(b []byte) (int, error) {
	if c.left <= 0 {
		return 0, errMessageTooLong
	}
	n, err := c.r.Read(b[:min(len(b), c.left)])
	c.left -= n
	return n, err
}

// Send writes v as one line.
func (c *Conn) Send(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.enc.Encode(v); err != nil {
		return fmt.Errorf("falando com o serviço: %w", err)
	}
	return nil
}

// Receive reads the next line into v.
func (c *Conn) Receive(v any) error {
	c.in.left = maxMessage
	return c.dec.Decode(v)
}

func (c *Conn) Close() error { return c.conn.Close() }

// Raw is the socket, for reading the peer's credentials.
func (c *Conn) Raw() net.Conn { return c.conn }
