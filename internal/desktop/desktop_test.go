package desktop

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/signin/signintest"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type recorder struct {
	mu     sync.Mutex
	events map[string][]any
}

func (r *recorder) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.events == nil {
		r.events = map[string][]any{}
	}
	r.events[name] = append(r.events[name], data)
}

func (r *recorder) last(name string) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.events[name]
	if len(list) == 0 {
		return nil, false
	}
	return list[len(list)-1], true
}

// awaitNext waits for one more event of that name.
func (r *recorder) awaitNext(t *testing.T, name string) {
	t.Helper()
	count := func() int {
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.events[name])
	}
	seen := count()
	eventually(t, func() bool { return count() > seen })
}

// fakeService is the service's end of the control channel.
type fakeService struct {
	conn     *control.Conn
	requests chan control.Request
	// restarted hands the app its next connection.
	restarted chan *control.Conn
}

// serve returns the app's end of a new connection to s.
func (s *fakeService) serve() *control.Conn {
	ours, theirs := net.Pipe()
	conn := control.NewConn(theirs)
	s.conn = conn
	go func() {
		for {
			var req control.Request
			if conn.Receive(&req) != nil {
				return
			}
			s.requests <- req
		}
	}()
	return control.NewConn(ours)
}

// crash drops the connection, and waits for the app to see the service gone.
func (s *fakeService) crash(t *testing.T, app *App) {
	t.Helper()
	_ = s.conn.Close()
	eventually(t, func() bool { return app.State().Network.State == NetworkNoService })
}

// comeBack takes the app's next connection, in phase.
func (s *fakeService) comeBack(t *testing.T, phase string) {
	t.Helper()
	s.restarted <- s.serve()
	s.send(t, control.Event{Hello: &control.Hello{Phase: phase}})
}

func newApp(t *testing.T, settings Settings) (*App, *recorder, *fakeService) {
	t.Helper()
	return startApp(t, func(a *App) { a.settings = settings })
}

func newSignedInApp(t *testing.T, settings Settings) (*App, *recorder, *fakeService) {
	t.Helper()
	return startApp(t, func(a *App) {
		a.settings = settings
		a.loggedIn, a.session = true, apiclient.Session{Server: "x", Token: "gvs_ok"}
	})
}

// startApp starts an app on a fake service, after setup changed it.
func startApp(t *testing.T, setup func(*App)) (*App, *recorder, *fakeService) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	return openApp(t, setup)
}

// openApp starts an app on a fake service of its own, with what an earlier one saved.
func openApp(t *testing.T, setup func(*App)) (*App, *recorder, *fakeService) {
	t.Helper()
	svc := &fakeService{requests: make(chan control.Request, 16), restarted: make(chan *control.Conn, 1)}
	svc.restarted <- svc.serve()
	rec := &recorder{}
	app := New(rec, nil)
	setup(app)
	app.serviceRetry = 10 * time.Millisecond
	app.dial = func() (*control.Conn, error) {
		select {
		case conn := <-svc.restarted:
			return conn, nil
		default:
			return nil, fmt.Errorf("gone")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	app.Start(ctx)
	return app, rec, svc
}

func (s *fakeService) send(t *testing.T, ev control.Event) {
	t.Helper()
	if err := s.conn.Send(ev); err != nil {
		t.Fatal(err)
	}
}

func (s *fakeService) next(t *testing.T) control.Request {
	t.Helper()
	select {
	case req := <-s.requests:
		return req
	case <-time.After(5 * time.Second):
		t.Fatal("no request reached the service")
		return control.Request{}
	}
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStateFollowsTheService(t *testing.T) {
	app, _, svc := newSignedInApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{
		State: roomsupervisor.StateConnected, Addresses: []string{"10.20.7.2/24"}, Paths: map[string]rooms.PathKind{"a2": rooms.PathLAN},
	}})
	eventually(t, func() bool { return app.State().Network.State == NetworkConnected })
	st := app.State()
	if st.Network.Addresses[0] != "10.20.7.2/24" || st.Network.Paths["a2"] != rooms.PathLAN || st.Discord.Phase != control.PhaseIdle {
		t.Fatalf("state = %+v", st)
	}

	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	if req := svc.next(t); req.Op != control.OpConnect {
		t.Fatalf("op = %q", req.Op)
	}
}

func TestWithoutTheServiceActionsSaySo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	app := New(&recorder{}, nil)
	app.loggedIn = true
	if err := app.DiscordConnect(); err != errNoService {
		t.Fatalf("err = %v", err)
	}
}

func TestLoginSavesTheSessionAndBringsRoomsUp(t *testing.T) {
	srv := signintest.New(t)
	srv.Accounts = []string{"bia@x.dev"}
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })

	started, err := app.StartLogin(LoginForm{Server: srv.URL, Email: " bia@x.dev "})
	if err != nil || started.KeyRequired || started.Email != "bia@x.dev" {
		t.Fatalf("StartLogin = %+v, %v", started, err)
	}
	if refusal := app.EnterCode("000000"); refusal.Error == "" || refusal.Over || app.State().LoggedIn {
		t.Fatalf("a wrong code = %+v", refusal)
	}
	if refusal := app.EnterCode(signintest.Code); refusal != (CodeRefusal{}) {
		t.Fatalf("the right code = %+v", refusal)
	}
	if sess, ok := apiclient.LoadSession(); !ok || sess.Token != "gvs_ok" || sess.Server != srv.URL {
		t.Fatalf("saved session = %+v, %v", sess, ok)
	}
	req := svc.next(t)
	if req.Op != control.OpRoomsUp || req.Rooms.Session != "gvs_ok" || req.Rooms.Server != srv.URL {
		t.Fatalf("request = %+v", req)
	}
	if st := app.State(); !st.LoggedIn || !st.AccountChecked || st.Account.Nickname != "bia" {
		t.Fatalf("state = %+v", st)
	}
}

func TestGoingBackForgetsTheLogin(t *testing.T) {
	srv := signintest.New(t)
	srv.Accounts = []string{"bia@x.dev"}
	app, _, _ := newApp(t, Settings{})
	if _, err := app.StartLogin(LoginForm{Server: srv.URL, Email: "bia@x.dev"}); err != nil {
		t.Fatal(err)
	}
	app.CancelLogin()
	if refusal := app.EnterCode(signintest.Code); !refusal.Over || app.State().LoggedIn {
		t.Errorf("the code of a login left behind = %+v", refusal)
	}
}

// The person went back while the server was still answering.
func TestALoginAnsweredAfterGoingBackIsDropped(t *testing.T) {
	asked, answer := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(asked)
		<-answer
		fmt.Fprint(w, `{"request_id":"r","poll_secret":"s","expires_at":"2026-12-11T12:00:00Z"}`)
	}))
	defer srv.Close()
	app, _, _ := newApp(t, Settings{})
	done := make(chan struct{})
	go func() {
		_, _ = app.StartLogin(LoginForm{Server: srv.URL, Email: "bia@x.dev"})
		close(done)
	}()
	<-asked
	app.CancelLogin()
	close(answer)
	<-done
	if refusal := app.EnterCode("482913"); refusal.Error != errNoLogin.Error() {
		t.Errorf("EnterCode = %+v, want no login", refusal)
	}
}

func TestAServiceThatGoesAwayDoesNotHoldTheLogin(t *testing.T) {
	srv := signintest.New(t)
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, SavedConnectionToken: true}})
	eventually(t, func() bool { return app.State().SavedConnectionToken })
	done := make(chan LoginStarted, 1)
	go func() {
		started, _ := app.StartLogin(LoginForm{Server: srv.URL, Email: "bia@x.dev"})
		done <- started
	}()
	svc.next(t)
	_ = svc.conn.Close()
	select {
	case started := <-done:
		if !started.KeyRequired || started.KeyProblem == "" {
			t.Errorf("StartLogin = %+v, want the key asked for and why", started)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the login waited for a service that was gone")
	}
}

// The service holds the token of a v1 install, and gives the window only a pass.
func TestTheServicesV1TokenSignsUpByItself(t *testing.T) {
	srv := signintest.New(t)
	srv.Keys = []string{"pass.bia"}
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, SavedConnectionToken: true}})
	eventually(t, func() bool { return app.State().SavedConnectionToken })

	for _, c := range []struct {
		answer      control.InvitePass
		keyRequired bool
	}{
		{control.InvitePass{Email: "bia@x.dev", Error: "o convite foi revogado"}, true},
		{control.InvitePass{Email: "bia@x.dev", Key: "pass.bia"}, false},
	} {
		type result struct {
			started LoginStarted
			err     error
		}
		done := make(chan result, 1)
		go func() {
			started, err := app.StartLogin(LoginForm{Server: srv.URL, Email: "bia@x.dev"})
			done <- result{started, err}
		}()
		if req := svc.next(t); req.Op != control.OpInvitePass || req.Email != "bia@x.dev" {
			t.Fatalf("request = %+v", req)
		}
		svc.send(t, control.Event{InvitePass: &c.answer})
		got := <-done
		if got.err != nil || got.started.KeyRequired != c.keyRequired || got.started.KeyProblem != c.answer.Error {
			t.Errorf("with %+v: StartLogin = %+v, %v", c.answer, got.started, got.err)
		}
	}
}

func TestAV1TokenSavedHereSignsUpByItself(t *testing.T) {
	own := profiletest.NewProvisiond(t)
	srv := signintest.New(t)
	srv.Keys = []string{profiletest.PassKey("bia@x.dev")}
	app, _, _ := newApp(t, Settings{})
	connectiontoken.Save(connectiontoken.Token{Server: own.URL, Fingerprint: own.Fingerprint(), Invite: "vpn_test"})
	app.mu.Lock()
	app.tokenInUserConfig = true
	app.mu.Unlock()
	if started, err := app.StartLogin(LoginForm{Server: srv.URL, Email: "bia@x.dev"}); err != nil || started.KeyRequired {
		t.Fatalf("StartLogin = %+v, %v", started, err)
	}
	if connectiontoken.Saved() == "" {
		t.Error("the token went before the account carried Discord")
	}
}

func TestSignedOutByTheServiceForgetsTheSession(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	if err := apiclient.SaveSession(apiclient.Session{Server: "x", Token: "gvs_old"}); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.loggedIn = true
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnecting}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut, LastError: "sessão expirada"}})
	eventually(t, func() bool { return !app.State().LoggedIn })
	if _, ok := apiclient.LoadSession(); ok {
		t.Fatal("session kept")
	}
}

func TestParseLink(t *testing.T) {
	def, _ := apiclient.BaseURL("")
	defHost := apiclient.Host(def)
	cases := map[string]Link{
		"shade://room/K7Q2ZP":                        {Code: "K7Q2ZP", Server: def, ServerHost: defHost},
		"govpn://room/K7Q2ZP":                        {Code: "K7Q2ZP", Server: def, ServerHost: defHost},
		"https://vpn.bumaruf.dev/s/K7Q2ZP":           {Code: "K7Q2ZP", Server: def, ServerHost: defHost},
		"shade://room/K7Q2ZP?server=VPN.Example.com": {Code: "K7Q2ZP", Server: "https://vpn.example.com", ServerHost: "vpn.example.com"},
	}
	for raw, want := range cases {
		if got, ok := ParseLink(raw); !ok || got != want {
			t.Errorf("ParseLink(%q) = %+v, %v, want %+v", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"shade://room/abc?server=ftp://x", "shade://room/abc?server=http://x", "shade://x/abc", "shade://room/", "govpn://x/abc", "govpn://room/", "ftp://s/abc", "https://a.b/s/abc/extra", "shade://invite/abc", "https://vpn.bumaruf.dev/i/abc"} {
		if _, ok := ParseLink(raw); ok {
			t.Errorf("ParseLink(%q) accepted", raw)
		}
	}
}

// The window tells a room link from another server by comparing Link.Server with State.Server.
func TestARoomLinkAndTheStateSpellTheServerAlike(t *testing.T) {
	app := New(&recorder{}, nil)
	app.loggedIn = true
	app.session.Server = "https://VPN-API.bumaruf.dev:443"
	for raw, same := range map[string]bool{
		"shade://room/K7Q4MX": true,
		"shade://room/K7Q4MX?server=" + apiclient.DefaultServer:       true,
		"shade://room/K7Q4MX?server=https://vpn-api.example.com":      false,
		"https://vpn.example.com/s/K7Q4MX?server=vpn-api.example.com": false,
	} {
		link, _ := ParseLink(raw)
		if got := link.Server == app.State().Server; got != same {
			t.Errorf("%q: link server %q, state %q; same = %v, want %v", raw, link.Server, app.State().Server, got, same)
		}
	}
	if host := app.State().ServerHost; host != "vpn-api.bumaruf.dev" {
		t.Errorf("state host = %q", host)
	}
}

func TestFindLinkInPastedText(t *testing.T) {
	room, _ := ParseLink("shade://room/K7Q4MX")
	cases := map[string]Link{
		"  https://vpn.bumaruf.dev/s/K7Q4MX ":                                        room,
		`Entra na minha sala "Sexta" no Shade: https://vpn.bumaruf.dev/s/K7Q4MX`:     room,
		`Entra na minha sala "https://x/s/AAAAAA": https://vpn.bumaruf.dev/s/K7Q4MX`: room,
		"HTTPS://VPN.BUMARUF.DEV/s/K7Q4MX":                                           room,
	}
	for text, want := range cases {
		if got, ok := FindLink(text); !ok || got != want {
			t.Errorf("FindLink(%q) = %+v, %v; want %+v", text, got, ok, want)
		}
	}
	for _, text := range []string{"K7Q-4MX", `sala "a/s/b"`, "https://a.b/s/%ZZ"} {
		if got, ok := FindLink(text); ok {
			t.Errorf("FindLink(%q) = %+v, want none", text, got)
		}
	}
}

func TestMeterTurnsCountersIntoRates(t *testing.T) {
	var m meter
	var d Discord
	start := time.Unix(0, 0)
	reading := func(rx, tx uint64) supervisor.Reading {
		return supervisor.Reading{Traffic: wg.Traffic{RxBytes: rx, TxBytes: tx}, Metered: true, HasTraffic: true, RTT: 18 * time.Millisecond}
	}
	m.read(&d, reading(1000, 500), start)
	m.read(&d, reading(3000, 1500), start.Add(2*time.Second))
	if d.Down != 1000 || d.Up != 500 || d.RTTMs != 18 || !d.Metered {
		t.Fatalf("discord = %+v", d)
	}
}

func TestOpeningTheAppConnectsDiscordOnce(t *testing.T) {
	_, _, svc := newSignedInApp(t, Settings{AutoDiscord: true})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	if req := svc.next(t); req.Op != control.OpConnect {
		t.Fatalf("op = %q", req.Op)
	}
}

func TestIsAppLink(t *testing.T) {
	for raw, want := range map[string]bool{
		"shade://room/K7Q2ZP":              true,
		"govpn://room/K7Q2ZP":              true,
		"https://vpn.bumaruf.dev/s/K7Q2ZP": false,
		"--hidden":                         false,
	} {
		if got := IsAppLink(raw); got != want {
			t.Errorf("IsAppLink(%q) = %v", raw, got)
		}
	}
}

func TestALinkWaitsForTheWindow(t *testing.T) {
	app := New(&recorder{}, nil)
	if !app.OpenLink("shade://room/K7Q4MX") {
		t.Fatal("link refused")
	}
	if l := app.TakeLink(); l == nil || l.Code != "K7Q4MX" {
		t.Fatalf("TakeLink = %+v", l)
	}
	if l := app.TakeLink(); l != nil {
		t.Fatalf("second TakeLink = %+v", l)
	}
	if !app.OpenLink(`Entra na minha sala "Sexta": https://vpn.bumaruf.dev/s/K7Q4MX`) {
		t.Fatal("pasted share text refused")
	}
}

func TestRoomsOffOnTheServerIsNotRetried(t *testing.T) {
	n := networkFrom(control.RoomsStatus{State: roomsupervisor.StateUnavailable, LastError: "as salas ainda não estão ligadas neste servidor"})
	if n.State != NetworkUnavailable || n.Error == "" {
		t.Errorf("network = %+v, want unavailable with the reason", n)
	}
}

// Rooms the server had off come back once it turns them on: each new connection to the
// service asks once more, which ends at the first refusal while they are still off.
func TestRoomsOffAreAskedForAgainOnTheNextHello(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: "x", Token: "gvs_ok"}
	app.mu.Unlock()
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateUnavailable, LastError: "off"}})
	eventually(t, func() bool { return app.State().Network.State == NetworkUnavailable })

	app.bringRoomsUp()
	if req := svc.next(t); req.Op != control.OpRoomsUp {
		t.Fatalf("request = %+v, want rooms up", req)
	}
}

// The service replays the last run's status to every new client: a SignedOut from before the
// person logged in again says nothing about the session saved since.
func TestReplayedSignedOutKeepsTheSession(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	saved := apiclient.Session{Server: "x", Token: "gvs_new"}
	if err := apiclient.SaveSession(saved); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.loggedIn, app.session = true, saved
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut, LastError: "sessão expirada"}})
	if req := svc.next(t); req.Op != control.OpRoomsUp || req.Rooms.Session != "gvs_new" {
		t.Fatalf("request = %+v, want rooms up with the saved session", req)
	}
	if _, ok := apiclient.LoadSession(); !ok || !app.State().LoggedIn {
		t.Fatal("a replayed SignedOut forgot the session")
	}
}

// The service says Hello again whenever the Discord tunnel starts or stops, as a logout makes it
// do: only the first one of a connection brings the rooms up.
func TestTheTunnelStoppingInALogoutBringsNoRoomsUp(t *testing.T) {
	app, _, svc := newSignedInApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	svc.expect(t, control.OpRoomsUp)
	svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)

	done := make(chan error, 1)
	go func() { done <- app.Logout() }()
	svc.expect(t, control.OpRoomsDown)
	svc.expect(t, control.OpDisconnect)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateStopped}})
	// Not idle yet, so the logout still waits, signed in.
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseStarting}})
	svc.quiet(t)
	svc.idle(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The room routes, the events among them, answer 404 while the server has the rooms off, so the
// events opening is the server having turned them on.
func TestRoomsTheServerTurnsOnComeUpWithTheWindowOpen(t *testing.T) {
	on := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/events" {
			http.NotFound(w, r)
			return
		}
		select {
		case <-on:
		case <-r.Context().Done():
			return
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	app, _, svc := startApp(t, func(a *App) {
		a.loggedIn, a.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok"}
	})
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp)
	svc.roomsStatus(t, app, roomsupervisor.StateUnavailable, NetworkUnavailable)
	close(on)
	svc.expect(t, control.OpRoomsUp)

	// Once per opening, or a server that still refuses would be asked without end.
	svc.roomsStatus(t, app, roomsupervisor.StateConnecting, NetworkConnecting)
	svc.roomsStatus(t, app, roomsupervisor.StateUnavailable, NetworkUnavailable)
	svc.quiet(t)
}

// The refusal can reach the window after the server is back and its events open.
func TestARefusalOlderThanTheEventsIsAskedAgain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	app, _, svc := startApp(t, func(a *App) {
		a.loggedIn, a.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok"}
	})
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp)
	eventually(t, func() bool { app.mu.Lock(); defer app.mu.Unlock(); return app.feedOpened })
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateUnavailable}})
	svc.expect(t, control.OpRoomsUp)
}

// A start the service refuses, such as with a suspended account, leaves the tunnel off with why.
func TestARefusedStartKeepsItsReason(t *testing.T) {
	app, _, svc := newSignedInApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	if req := svc.next(t); req.Op != control.OpConnect {
		t.Fatalf("request = %+v, want connect", req)
	}
	const why = "essa conta está suspensa"
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseStarting}})
	svc.send(t, control.Event{Session: &control.Session{Error: why}})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool {
		d := app.State().Discord
		return d.Phase == control.PhaseIdle && d.Error == why
	})
}

// An app that joins a room run already up acts on that run's SignedOut, which comes without
// a new Connecting.
func TestSignedOutOfARunInProgressForgetsTheSession(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	if err := apiclient.SaveSession(apiclient.Session{Server: "x", Token: "gvs_old"}); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.loggedIn = true
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut, LastError: "sessão expirada"}})
	eventually(t, func() bool { return !app.State().LoggedIn })
}

// Revoking the session first would leave the tunnel's and the rooms' peers on the server.
func TestLogoutReleasesTheTunnelAndTheRoomsBeforeRevokingTheSession(t *testing.T) {
	revoked := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/auth/logout" {
			close(revoked)
		}
	}))
	defer srv.Close()
	app, _, svc := newApp(t, Settings{})
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok"}
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	if req := svc.next(t); req.Op != control.OpRoomsUp {
		t.Fatalf("first request = %+v, want rooms up", req)
	}
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	eventually(t, func() bool {
		st := app.State()
		return st.Discord.Phase == control.PhaseRunning && st.Network.State == NetworkConnected
	})

	done := make(chan error, 1)
	go func() { done <- app.Logout() }()
	ops := map[string]bool{}
	for range 2 {
		ops[svc.next(t).Op] = true
	}
	if !ops[control.OpRoomsDown] || !ops[control.OpDisconnect] {
		t.Fatalf("logout sent %v, want rooms down and disconnect", ops)
	}
	// Logout wakes at each change it sees, so a wrong revoke follows within moments.
	notRevoked := func(still string) {
		t.Helper()
		select {
		case <-revoked:
			t.Fatalf("the session was revoked while %s", still)
		case <-time.After(200 * time.Millisecond):
		}
	}
	notRevoked("the service still held both")
	if !app.State().SigningOut {
		t.Error("the window doesn't say the person is signing out")
	}
	for name, turnOn := range map[string]func() error{
		"the rooms": app.NetworkUp, "Discord": app.DiscordConnect,
		"a room": func() error { return app.SwitchRoom("x", true) },
		"a link": func() error { return app.StartShareLink([]string{aFile(t)}) },
	} {
		if err := turnOn(); err != errSigningOut {
			t.Errorf("turning on %s while signing out = %v, want %v", name, err, errSigningOut)
		}
	}

	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateStopped}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	notRevoked("the tunnel was still up")

	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	select {
	case <-revoked:
	case <-time.After(5 * time.Second):
		t.Fatal("the session was never revoked")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if st := app.State(); st.LoggedIn || st.SigningOut {
		t.Errorf("after the logout: logged in %v, signing out %v", st.LoggedIn, st.SigningOut)
	}
}

func TestLogoutTakesDownATunnelTheServiceHasNotShownYet(t *testing.T) {
	revoked := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/auth/logout" {
			close(revoked)
		}
	}))
	defer srv.Close()
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseIdle })
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok"}
	app.mu.Unlock()
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- app.Logout() }()
	for op := ""; op != control.OpDisconnect; op = svc.next(t).Op {
	}
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseStarting}})
	select {
	case <-revoked:
		t.Fatal("the session was revoked while the tunnel was starting")
	case <-time.After(200 * time.Millisecond):
	}
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-revoked
}

func TestLogoutLeavesAnIdleServiceAlone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseIdle })
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok"}
	app.mu.Unlock()

	if err := app.Logout(); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case req := <-svc.requests:
			if req.Op == control.OpDisconnect {
				t.Fatal("logout sent a disconnect with no tunnel up")
			}
		case <-time.After(2 * replayWait):
			return
		}
	}
}

// The sign-in screen tells someone coming from v1 that the email is enough: the service says
// whether it holds their connection token.
func TestStateSaysTheServiceHoldsAConnectionToken(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseIdle })
	if app.State().SavedConnectionToken {
		t.Fatal("a token was reported before the service said so")
	}

	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, SavedConnectionToken: true}})
	eventually(t, func() bool { return app.State().SavedConnectionToken })
}

// A v1 run that held the tunnel itself, without the service, saved its token in the person's
// own config folder.
func TestStateSaysAConnectionTokenIsSavedHere(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	connectiontoken.Save(connectiontoken.Token{Server: "https://203.0.113.10:51821", Fingerprint: "x", Invite: "vpn_test"})

	if !New(&recorder{}, nil).State().SavedConnectionToken {
		t.Fatal("the token saved here went unnoticed")
	}
}

func TestAnAccountTunnelForgetsTheSavedTokens(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	connectiontoken.Save(connectiontoken.Token{Server: "https://203.0.113.10:51821", Fingerprint: "x", Invite: "vpn_test"})
	app.mu.Lock()
	app.tokenInUserConfig = true
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning, SavedConnectionToken: true}})

	svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateDegraded, LastError: "sem resposta"}})
	eventually(t, func() bool { return app.State().Discord.Error == "sem resposta" })
	if !app.State().SavedConnectionToken || connectiontoken.Saved() == "" {
		t.Fatal("a tunnel that never came up dropped the token")
	}

	svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateHealthy, DiscordTunneled: true}})
	eventually(t, func() bool { return app.State().Discord.Healthy })
	if app.State().SavedConnectionToken {
		t.Error("the state still reports a saved token")
	}
	if connectiontoken.Saved() != "" {
		t.Error("the token saved here outlived the account's tunnel")
	}
}

func TestTheTunnelsWarningReachesTheWindowUntilItClears(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	up := control.Status{State: supervisor.StateHealthy, DiscordTunneled: true, Warning: "o IPv6 ficou de fora"}
	svc.send(t, control.Event{Status: &up})
	eventually(t, func() bool { return app.State().Discord.Warning == "o IPv6 ficou de fora" })

	up.Warning = ""
	svc.send(t, control.Event{Status: &up})
	eventually(t, func() bool { return app.State().Discord.Warning == "" })
}

func TestOnlyAStartThatFailedKeepsItsReasonOnceIdle(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Session: &control.Session{Error: "sem resposta"}})
	svc.idle(t)
	eventually(t, func() bool { return app.State().Discord.Error == "sem resposta" })

	// Turned off while it reconnected: the last status still carries why it had dropped.
	svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateStopped, LastError: "caiu"}})
	eventually(t, func() bool { return app.State().Discord.Error == "caiu" })
	svc.idle(t)
	eventually(t, func() bool { st := app.State().Discord; return st.idle() && st.Error == "" })
}
