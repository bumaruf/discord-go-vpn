// Package desktop is what the window shows and does, apart from the window
// itself (cmd/shade-app): the account session, the rooms, and the service's
// Discord tunnel and room interface. Its exported methods are what the
// frontend calls; it reports changes through Emitter events.
package desktop

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Emitter sends an event to the frontend.
type Emitter interface {
	Emit(name string, data any)
}

// Event names the frontend listens to.
const (
	EventState = "state"
	// EventLogin carries a LoginResult once the email's button is pressed or the request ends.
	EventLogin = "login"
	// EventRooms says the rooms or their members changed, so lists should reload.
	EventRooms = "rooms"
	// EventLink carries a Link opened from outside, such as a shade:// URL.
	EventLink = "link"
	// EventTransfers carries every Transfer whenever one changes.
	EventTransfers = "transfers"
	// EventFilesDropped carries the paths of files and folders dropped on the window's drop
	// target, which cmd/shade-app emits.
	EventFilesDropped = "files_dropped"
)

const requestTimeout = 20 * time.Second

type App struct {
	emit Emitter
	// dial reaches the service; tests replace it.
	dial func() (*control.Conn, error)
	// registration is the service's entry in the system, where it can be restarted; nil
	// where there is none to restart.
	registration registration

	mu          sync.Mutex
	session     apiclient.Session
	loggedIn    bool
	cancelLogin context.CancelFunc
	cancelFeed  context.CancelFunc
	service     *control.Conn
	network     Network
	discord     Discord
	settings    Settings
	link        *Link
	// autoDone says the Discord tunnel was already started once this run.
	autoDone bool
	// serviceStopped says the service is installed but not running.
	serviceStopped bool
	// tokenHere and tokenInService are State.SavedConnectionToken's two places.
	tokenHere, tokenInService bool
	// networkChanged is closed, and replaced, whenever network changes.
	networkChanged chan struct{}
	// pairs is the room interface over the service connection, for the transfers.
	pairs     *transferflow.ServicePairs
	transfers []*transferRun
	// flows counts the transfers running, which Stop waits for.
	flows sync.WaitGroup
	// flow is copied for each transfer; tests set its API, Listen, Dial and timeouts.
	flow transferflow.Flow

	ctx context.Context
}

func New(emit Emitter) *App {
	a := &App{
		emit: emit, dial: control.Dial, registration: platformRegistration(),
		ctx: context.Background(), settings: loadSettings(), networkChanged: make(chan struct{}),
	}
	a.session, a.loggedIn = apiclient.LoadSession()
	a.tokenHere = connectiontoken.Saved() != ""
	return a
}

// Start follows the service and, with a session, the account's events, until
// ctx ends.
func (a *App) Start(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	loggedIn := a.loggedIn
	a.mu.Unlock()
	go a.followService(ctx)
	if loggedIn {
		a.startFeed()
	}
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
	LoggedIn bool              `json:"logged_in"`
	Account  apiclient.Account `json:"account"`
	// Server is in BaseURL's spelling, as Link.Server.
	Server        string  `json:"server"`
	ServerHost    string  `json:"server_host,omitempty"`
	DefaultServer string  `json:"default_server"`
	Network       Network `json:"network"`
	Discord       Discord `json:"discord"`
	Version       string  `json:"version"`
	// Pages is where room links point, known only for the default server.
	Pages string `json:"pages,omitempty"`
	// HostName is what this PC answers to in its rooms' DNS.
	HostName string `json:"host_name,omitempty"`
	// ServiceStopped offers RestartService.
	ServiceStopped bool `json:"service_stopped"`
	// SavedConnectionToken says a v1 install left its connection token, for the service or
	// here; it takes nothing, and the sign-in screen tells that person to ask for a signup link.
	SavedConnectionToken bool `json:"saved_connection_token"`
}

func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	server := a.session.Server
	if canonical, err := apiclient.BaseURL(server); server != "" && err == nil {
		server = canonical
	}
	return State{
		LoggedIn: a.loggedIn, Account: a.session.Account, Server: server, ServerHost: apiclient.Host(server),
		DefaultServer: apiclient.DefaultServer, Network: a.network, Discord: a.discord,
		Version: update.Version, Pages: apiclient.PagesFor(server),
		HostName: hostName(a.session.Account.Nickname), ServiceStopped: a.serviceStopped,
		SavedConnectionToken: a.tokenHere || a.tokenInService,
	}
}

func (a *App) publish() { a.emit.Emit(EventState, a.State()) }

func hostName(nickname string) string {
	if label := rooms.HostLabel(nickname); label != "" {
		return label + "." + rooms.DNSDomain
	}
	return ""
}
