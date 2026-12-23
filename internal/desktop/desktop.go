// Package desktop is what the window shows and does, apart from the window
// itself (cmd/shade-app): the account session, the rooms, and the service's
// Discord tunnel and room interface. Its exported methods are what the
// frontend calls; it reports changes through Emitter events.
package desktop

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
	"github.com/bumaruf/discord-go-vpn/internal/sharelink"
	"github.com/bumaruf/discord-go-vpn/internal/signin"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Emitter sends an event to the frontend.
type Emitter interface {
	Emit(name string, data any)
}

// Event names the frontend listens to.
const (
	EventState = "state"
	// EventRooms says the rooms or their members changed, so lists should reload.
	EventRooms = "rooms"
	// EventLink carries a Link opened from outside, such as a shade:// URL.
	EventLink = "link"
	// EventShareLink carries the *ShareLink whenever it changes, nil once closed.
	EventShareLink = "share_link"
	// EventFilesDropped carries the paths of files and folders dropped on the window's drop
	// target, which cmd/shade-app emits.
	EventFilesDropped = "files_dropped"
)

const requestTimeout = 20 * time.Second

// accountCheckLimit is how long an account saved without a nickname waits for the server to say
// whether one was chosen on another device.
const accountCheckLimit = 3 * time.Second

type App struct {
	emit Emitter
	// dial reaches the service; tests replace it.
	dial func() (*control.Conn, error)
	// serviceRetry is the wait between two tries to reach the service; tests shorten it.
	serviceRetry time.Duration
	// registration is the service's entry in the system, where it can be restarted; nil
	// where there is none to restart.
	registration registration
	// window reopens in the service's version; nil never reopens.
	window  Window
	version string
	// reopenedFor and reopenedScreen are what the reopen that started this window carried.
	reopenedFor, reopenedScreen string

	// lending orders what asks the service for a tunnel or a selection of rooms, so the last one it
	// hears is the current one. It is taken before savingSettings.
	lending sync.Mutex
	// savingSettings orders the writes of app.json; it is taken before mu.
	savingSettings sync.Mutex
	// askingAccount orders the requests about the account, so an older answer never replaces a
	// newer one. It is taken before mu.
	askingAccount sync.Mutex

	// publishingShare orders the share link's events; it is taken before mu.
	publishingShare sync.Mutex

	mu       sync.Mutex
	session  apiclient.Session
	loggedIn bool
	// accountChecked is State.AccountChecked.
	accountChecked bool
	// signingOut refuses to turn anything on while Logout waits for what is on to come down.
	signingOut bool
	// login is the one waiting for its code, and invitePass the service's last answer to it.
	login *signin.Login
	// loginEnds is when its code stops working.
	loginEnds time.Time
	// loginAsks counts StartLogin's and CancelLogin's calls: an answer one of them overtook is dropped.
	loginAsks  int
	invitePass *control.InvitePass
	cancelFeed context.CancelFunc
	// feedOpened says the events opened and no retryUnavailable used it yet.
	feedOpened bool
	service    *control.Conn
	network    Network
	discord    Discord
	// connectSent says the service was asked for the tunnel and hasn't shown it since, so an idle
	// Discord isn't the last word.
	connectSent bool
	settings    Settings
	link        *Link
	// discordRestored says the account's tunnel was already put back as it was left, since the
	// service came up and the account signed in.
	discordRestored bool
	restores        restores
	// lentSession is the last session token the service took with the room network.
	lentSession string
	// roomChoices counts the changes to the account's room switches.
	roomChoices int
	// updatingUntil is how long the service that left for an update has to come back.
	updatingUntil time.Time
	// serviceStopped says the service is installed but not running.
	serviceStopped bool
	// tokenInUserConfig and tokenInService are State.SavedConnectionToken's two places.
	tokenInUserConfig, tokenInService bool
	// updateChannel is the service's last word on it; empty without a service.
	updateChannel control.UpdateChannel
	// errorReports is the service's last word on them; empty without a service that sends any.
	errorReports control.ErrorReports
	// toldChoice is errorReports' last choice, which outlives the service's connection.
	toldChoice errorreport.Choice
	reports    *errorreport.Reporter
	// changed is closed, and replaced, at every publish.
	changed chan struct{}
	// screen is the one the window shows; reopenTried says this run already tried a reopen.
	screen string
	// editing is SetEditing's.
	editing     bool
	reopenTried bool
	// reopenPending is the version a reopen that waits goes into.
	reopenPending string
	// share is the open share link; shareLink is copied for each, and tests set its API.
	share     *shareRun
	shareLink sharelink.Link
	// sharing counts the share links running, which Stop waits for.
	sharing sync.WaitGroup

	ctx context.Context
}

// New is the app inside win, which may be nil.
func New(emit Emitter, win Window) *App {
	a := &App{
		emit: emit, dial: control.Dial, serviceRetry: serviceRetry, registration: platformRegistration(), window: win,
		version: update.Version, reopenedFor: os.Getenv(ReopenedEnv), reopenedScreen: os.Getenv(ScreenEnv),
		ctx: context.Background(), settings: loadSettings(), changed: make(chan struct{}),
	}
	a.session, a.loggedIn = apiclient.LoadSession()
	// An earlier run of the app lent it, if the service holds a room network at all.
	a.lentSession = a.session.Token
	a.tokenInUserConfig = connectiontoken.Saved() != ""
	a.reports = errorreport.ForClient("window", a.version, a.reportChoice)
	a.reports.CatchCrashes()
	return a
}

// Start follows the service and, with a session, the account's events, until
// ctx ends.
func (a *App) Start(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	loggedIn := a.loggedIn
	a.accountChecked = a.session.Account.Nickname != ""
	checked := a.accountChecked
	a.mu.Unlock()
	if loggedIn {
		if !checked {
			go a.checkAccount()
		}
		a.adoptTunnelChoice()
		a.startFeed()
	}
	go a.reports.Run(ctx)
	go a.followService(ctx)
}

// mayTurnOn says why nothing can turn on now, if so. Callers hold mu.
func (a *App) mayTurnOn() error {
	switch {
	case !a.loggedIn:
		return errSignedOut
	case a.signingOut:
		return errSigningOut
	}
	return nil
}

func (a *App) client() *apiclient.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.session.Client()
}

func (a *App) request() (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx, requestTimeout)
}

// call runs an account request, turning its error into the text a person
// reads, and signs out when the server no longer takes the session.
func call[T any](a *App, f func(ctx context.Context, c *apiclient.Client) (T, error)) (T, error) {
	ctx, cancel := a.request()
	defer cancel()
	out, err := f(ctx, a.client())
	if err != nil {
		return out, a.failed(err)
	}
	return out, nil
}

// failed turns an account request's error into the text a person reads, and signs out when
// the server no longer takes the session.
func (a *App) failed(err error) error {
	if apiclient.IsSignedOut(err) {
		a.signedOut()
	}
	return errors.New(errtext.Translate(err))
}

// State is everything the window draws its frame from.
type State struct {
	LoggedIn bool `json:"logged_in"`
	// SigningOut is a logout under way, which can take a while.
	SigningOut bool              `json:"signing_out"`
	Account    apiclient.Account `json:"account"`
	// AccountChecked says Account may be missing a nickname, and not only out of date.
	AccountChecked bool `json:"account_checked"`
	// Server is in BaseURL's spelling, as Link.Server.
	Server        string  `json:"server"`
	ServerHost    string  `json:"server_host,omitempty"`
	DefaultServer string  `json:"default_server"`
	Network       Network `json:"network"`
	// RoomsOff lists the ids of the account's rooms turned off on this PC; never nil.
	RoomsOff []string `json:"rooms_off"`
	Discord  Discord  `json:"discord"`
	Version  string   `json:"version"`
	// Pages is where room links point, known only for the default server.
	Pages string `json:"pages,omitempty"`
	// HostName is what this PC answers to in its rooms' DNS.
	HostName string `json:"host_name,omitempty"`
	// ServiceStopped offers RestartService.
	ServiceStopped bool `json:"service_stopped"`
	// SavedConnectionToken is control.Hello's, or a token in the person's own config folder.
	SavedConnectionToken bool `json:"saved_connection_token"`
	// UpdateChannel is stable or beta, or empty while the service, which keeps it, isn't there.
	UpdateChannel update.Channel `json:"update_channel"`
	// ErrorReports is not_told, on or off, or empty while there is no service that sends them.
	ErrorReports errorreport.Choice `json:"error_reports"`
}

func (s State) TrayTooltip() string {
	switch {
	case s.Network.State != NetworkNoService:
		return "Shade · Discord " + s.Discord.Label
	case s.ServiceStopped:
		return "Shade · serviço parado"
	}
	return "Shade · serviço fora do ar"
}

func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	server := a.session.Server
	if canonical, err := apiclient.BaseURL(server); server != "" && err == nil {
		server = canonical
	}
	return State{
		LoggedIn: a.loggedIn, SigningOut: a.signingOut, Account: a.session.Account, AccountChecked: a.accountChecked, Server: server, ServerHost: apiclient.Host(server),
		DefaultServer: apiclient.DefaultServer, Network: a.network, Discord: a.discord, RoomsOff: a.roomsOff(),
		Version: a.version, Pages: apiclient.PagesFor(server),
		HostName: roomname.Of(a.session.Account.Nickname), ServiceStopped: a.serviceStopped,
		SavedConnectionToken: a.tokenInUserConfig || a.tokenInService, UpdateChannel: a.updateChannel.Channel,
		ErrorReports: a.errorReports.Choice,
	}
}

func (a *App) publish() {
	a.mu.Lock()
	close(a.changed)
	a.changed = make(chan struct{})
	account := ""
	if a.loggedIn {
		account = a.session.Account.ID
	}
	a.mu.Unlock()
	a.reports.SetAccount(account)
	a.emit.Emit(EventState, a.State())
}

// await waits until ok holds or ctx ends, saying whether ok held. It calls ok with mu held.
func (a *App) await(ctx context.Context, ok func() bool) bool {
	for {
		a.mu.Lock()
		held, changed := ok(), a.changed
		a.mu.Unlock()
		if held {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-changed:
		}
	}
}
