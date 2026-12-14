// Package control is how the service talks to its clients, the tray, the
// screen and the room commands: one JSON object per line over a Unix socket on
// Linux and a named pipe on Windows. Both ends are this same binary, so the
// shapes change together and need no fixture.
package control

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// Ops a client can ask for.
const (
	OpConnect    = "connect"
	OpDisconnect = "disconnect"
	OpReconnect  = "reconnect"
	// OpToken answers an Ask, or replaces the token of a running tunnel.
	OpToken = "token"
	// OpRoomsUp brings the room interface up with Rooms' session, replacing a
	// running one; the service keeps it up after the client leaves.
	OpRoomsUp      = "rooms_up"
	OpRoomsDown    = "rooms_down"
	OpRoomsRefresh = "rooms_refresh"
	// OpPairSet puts a file transfer's pair on the room interface until OpPairRemove,
	// or until the client that set it leaves.
	OpPairSet    = "pair_set"
	OpPairRemove = "pair_remove"
)

type Request struct {
	Op string `json:"op"`
	// Token answers OpToken; on OpConnect, the tunnel starts with it, ahead of the account and
	// a saved one.
	Token string `json:"token,omitempty"`
	// Env is the desktop session Discord opens in, sent with OpConnect: under
	// systemd the service has none of its own.
	Env map[string]string `json:"env,omitempty"`
	// Rooms comes with OpRoomsUp, and Account with OpConnect: the client holds
	// the account session, and the service only borrows it, to run the room
	// interface or to lease Discord's tunnel.
	Rooms   *AccountSession `json:"rooms,omitempty"`
	Account *AccountSession `json:"account,omitempty"`
	// Pair comes with OpPairSet; PairID names the one OpPairRemove takes away.
	Pair   *roomsupervisor.Pair `json:"pair,omitempty"`
	PairID string               `json:"pair_id,omitempty"`
}

type AccountSession struct {
	Server  string `json:"server"`
	Session string `json:"session"`
	Label   string `json:"label"`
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
	return &AccountSession{Server: sess.Server, Session: sess.Token, Label: apiclient.DeviceName()}
}

// ConnectRequest asks for Discord's tunnel with this process's desktop session
// and, when someone is signed in here, their account.
func ConnectRequest() Request {
	return Request{Op: OpConnect, Env: SessionEnv(), Account: LocalAccount()}
}

// Event is one of its fields at a time.
type Event struct {
	Hello   *Hello              `json:"hello,omitempty"`
	Step    *Step               `json:"step,omitempty"`
	Ask     bool                `json:"ask,omitempty"`
	Tell    string              `json:"tell,omitempty"`
	Session *Session            `json:"session,omitempty"`
	Status  *Status             `json:"status,omitempty"`
	Reading *supervisor.Reading `json:"reading,omitempty"`
	Rooms   *RoomsStatus        `json:"rooms,omitempty"`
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
}

// Step mirrors a startup.Reporter call.
type Step struct {
	Step     int     `json:"step"`
	State    int     `json:"state"`
	Detail   string  `json:"detail"`
	Fraction float64 `json:"fraction"`
}

// Session ends startup: a profile to draw, a failure, or a new version the
// service is about to relaunch into.
type Session struct {
	Profile string `json:"profile,omitempty"`
	// Leasing says a token is in use, so the screen may offer to replace it.
	Leasing bool   `json:"leasing,omitempty"`
	Error   string `json:"error,omitempty"`
	Restart string `json:"restart,omitempty"`
}

// Status is supervisor.Status with the error as the text a person reads.
type Status struct {
	State           supervisor.State    `json:"state"`
	Attempt         int                 `json:"attempt"`
	Failures        int                 `json:"failures"`
	Since           time.Time           `json:"since"`
	LastError       string              `json:"last_error,omitempty"`
	LastErrorAt     time.Time           `json:"last_error_at"`
	DiscordTunneled bool                `json:"discord_tunneled"`
	OpeningDiscord  bool                `json:"opening_discord"`
	Progress        string              `json:"progress,omitempty"`
	Warning         string              `json:"warning,omitempty"`
	TokenAsk        supervisor.TokenAsk `json:"token_ask"`
	Endpoint        string              `json:"endpoint,omitempty"`
	Address         string              `json:"address,omitempty"`
}

func StatusFrom(s supervisor.Status) Status {
	return Status{
		State: s.State, Attempt: s.Attempt, Failures: s.Failures, Since: s.Since,
		LastError: errtext.Translate(s.LastError), LastErrorAt: s.LastErrorAt,
		DiscordTunneled: s.DiscordTunneled, OpeningDiscord: s.OpeningDiscord,
		Progress: s.Progress, Warning: s.Warning, TokenAsk: s.TokenAsk,
		Endpoint: s.Endpoint, Address: s.Address,
	}
}

func (s Status) Supervisor() supervisor.Status {
	var err error
	if s.LastError != "" {
		err = errors.New(s.LastError)
	}
	return supervisor.Status{
		State: s.State, Attempt: s.Attempt, Failures: s.Failures, Since: s.Since,
		LastError: err, LastErrorAt: s.LastErrorAt,
		DiscordTunneled: s.DiscordTunneled, OpeningDiscord: s.OpeningDiscord,
		Progress: s.Progress, Warning: s.Warning, TokenAsk: s.TokenAsk,
		Endpoint: s.Endpoint, Address: s.Address,
	}
}

// RoomsStatus is roomsupervisor.Status with the error as the text a person reads.
type RoomsStatus struct {
	State     roomsupervisor.State `json:"state"`
	Addresses []string             `json:"addresses,omitempty"`
	// Direct lists the accounts reached without the relay.
	Direct []string `json:"direct,omitempty"`
	// DirectPairs lists the transfers whose pair is reached directly.
	DirectPairs []string  `json:"direct_pairs,omitempty"`
	Since       time.Time `json:"since"`
	Attempt     int       `json:"attempt"`
	LastError   string    `json:"last_error,omitempty"`
}

func RoomsStatusFrom(s roomsupervisor.Status) RoomsStatus {
	out := RoomsStatus{State: s.State, Direct: s.Direct, DirectPairs: s.DirectPairs, Since: s.Since, Attempt: s.Attempt}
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
	mu   sync.Mutex
	enc  *json.Encoder
	dec  *json.Decoder
}

func NewConn(c net.Conn) *Conn {
	return &Conn{conn: c, enc: json.NewEncoder(c), dec: json.NewDecoder(bufio.NewReader(c))}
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
func (c *Conn) Receive(v any) error { return c.dec.Decode(v) }

func (c *Conn) Close() error { return c.conn.Close() }

// Raw is the socket, for reading the peer's credentials.
func (c *Conn) Raw() net.Conn { return c.conn }
