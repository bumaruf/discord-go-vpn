package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// accountServer signs in whoever asks, with the email as the account id, and has the rooms of
// whoever is signed in.
type accountServer struct {
	*httptest.Server
	mu    sync.Mutex
	rooms []string
	fail  bool
	// beforeList runs once the list was read but not yet answered.
	beforeList func()
}

func newAccountServer(t *testing.T, rooms ...string) *accountServer {
	t.Helper()
	s := &accountServer{rooms: rooms}
	closing := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Email string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		fmt.Fprintf(w, `{"request_id":%q,"poll_secret":"s","expires_at":"2099-12-11T12:00:00Z"}`, req.Email)
	})
	mux.HandleFunc("POST /v2/auth/code", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"request_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		fmt.Fprintf(w, `{"status":"approved","session_token":"gvs_%[1]s","account":{"id":"%[1]s","nickname":"%[1]s"}}`, req.ID)
	})
	mux.HandleFunc("GET /v2/rooms", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		list, fail, before := make([]apiclient.Room, len(s.rooms)), s.fail, s.beforeList
		for i, id := range s.rooms {
			list[i].ID = id
		}
		s.mu.Unlock()
		if before != nil {
			before()
		}
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rooms": list})
	})
	mux.HandleFunc("POST /v2/rooms", func(w http.ResponseWriter, r *http.Request) { s.enter(w, "new") })
	// The code is the room's id.
	mux.HandleFunc("POST /v2/rooms/join", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Code string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		s.enter(w, req.Code)
	})
	mux.HandleFunc("GET /v2/events", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-closing:
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(func() {
		// An event stream opened after CloseClientConnections would hold Close forever.
		close(closing)
		s.CloseClientConnections()
		s.Close()
	})
	return s
}

func (s *accountServer) enter(w http.ResponseWriter, id string) {
	s.mu.Lock()
	s.rooms = append(s.rooms, id)
	s.mu.Unlock()
	_ = json.NewEncoder(w).Encode(apiclient.Room{ID: id})
}

func (s *accountServer) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *accountServer) signIn(t *testing.T, app *App, account string) {
	t.Helper()
	if _, err := app.StartLogin(LoginForm{Server: s.URL, Email: account}); err != nil {
		t.Fatal(err)
	}
	if refusal := app.EnterCode("482913"); refusal != (CodeRefusal{}) {
		t.Fatal(refusal)
	}
	eventually(t, func() bool { st := app.State(); return st.LoggedIn && st.Account.ID == account })
}

func (s *fakeService) idle(t *testing.T) {
	t.Helper()
	s.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
}

func (s *fakeService) roomsStatus(t *testing.T, app *App, st roomsupervisor.State, shown string) {
	t.Helper()
	s.send(t, control.Event{Rooms: &control.RoomsStatus{State: st}})
	eventually(t, func() bool { return app.State().Network.State == shown })
}

// expect waits for the next request, of op, and checks the rooms it turns off.
func (s *fakeService) expect(t *testing.T, op string, switchedOff ...string) control.Request {
	t.Helper()
	req := s.next(t)
	if req.Op != op || !slices.Equal(req.SwitchedOff, switchedOff) {
		t.Fatalf("the service was asked %s with %q off, want %s with %q", req.Op, req.SwitchedOff, op, switchedOff)
	}
	return req
}

func (s *fakeService) quiet(t *testing.T) {
	t.Helper()
	select {
	case req := <-s.requests:
		t.Fatalf("the service was asked %+v", req)
	case <-time.After(replayWait + replayWait/2):
	}
}

func assertRoomsOff(t *testing.T, app *App, want ...string) {
	t.Helper()
	if got := app.State().RoomsOff; got == nil || !slices.Equal(got, want) {
		t.Fatalf("rooms off = %#v, want %q", got, want)
	}
}

func switchRoom(t *testing.T, app *App, id string, on bool) {
	t.Helper()
	if err := app.SwitchRoom(id, on); err != nil {
		t.Fatal(err)
	}
}

// signedInApp is ana signed in for the first time, with the room network up.
func signedInApp(t *testing.T, srv *accountServer) (*App, *fakeService) {
	t.Helper()
	app, _, svc := startApp(t, func(*App) {})
	svc.idle(t)
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseIdle })
	srv.signIn(t, app, "ana")
	svc.expect(t, control.OpRoomsUp)
	svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
	svc.settle(t)
	return app, svc
}

// settle takes the selection the app sends again to the room network it finds up.
func (s *fakeService) settle(t *testing.T) {
	t.Helper()
	s.expect(t, control.OpRoomsSelect)
}

func TestARoomSwitchedOffStaysOffWhenTheAppReopens(t *testing.T) {
	app, svc := signedInApp(t, newAccountServer(t, "x", "y"))
	assertRoomsOff(t, app)

	switchRoom(t, app, "x", false)
	svc.expect(t, control.OpRoomsSelect, "x")
	assertRoomsOff(t, app, "x")

	reopened, _, svc := openApp(t, func(*App) {})
	assertRoomsOff(t, reopened, "x")
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp, "x")

	switchRoom(t, reopened, "x", true)
	assertRoomsOff(t, reopened)
	last, _, _ := openApp(t, func(*App) {})
	assertRoomsOff(t, last)
}

func TestTheSelectionIsSentAgainToARoomNetworkAlreadyUp(t *testing.T) {
	app, svc := signedInApp(t, newAccountServer(t, "x"))
	switchRoom(t, app, "x", false)
	svc.expect(t, control.OpRoomsSelect, "x")

	reopened, _, svc := openApp(t, func(*App) {})
	svc.idle(t)
	svc.roomsStatus(t, reopened, roomsupervisor.StateConnected, NetworkConnected)
	svc.expect(t, control.OpRoomsSelect, "x")
}

// The service may still hold the room network of whoever was signed in before.
func TestARoomNetworkOfAnotherSessionIsReplaced(t *testing.T) {
	srv := newAccountServer(t, "x")
	app, _, svc := startApp(t, func(*App) {})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	conn := app.service
	app.mu.Lock()
	app.service = nil
	app.mu.Unlock()
	srv.signIn(t, app, "ana")
	app.mu.Lock()
	app.service = conn
	app.mu.Unlock()

	svc.idle(t)
	svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
	if req := svc.expect(t, control.OpRoomsUp); req.Rooms.Session != "gvs_ana" {
		t.Fatalf("lent %q", req.Rooms.Session)
	}
}

func TestARoomSwitchedOnBringsTheRoomNetworkUp(t *testing.T) {
	app, svc := signedInApp(t, newAccountServer(t, "x", "y"))
	switchRoom(t, app, "x", false)
	switchRoom(t, app, "y", false)
	svc.expect(t, control.OpRoomsSelect, "x")
	svc.expect(t, control.OpRoomsSelect, "x", "y")
	svc.roomsStatus(t, app, roomsupervisor.StateStopped, NetworkOff)

	switchRoom(t, app, "x", true)
	svc.expect(t, control.OpRoomsUp, "y")
}

func TestARoomSwitchedWithoutTheServiceWaitsForIt(t *testing.T) {
	app, _, _ := newSignedInApp(t, Settings{})
	app.mu.Lock()
	app.service, app.network = nil, Network{State: NetworkNoService}
	app.mu.Unlock()
	switchRoom(t, app, "x", false)
	assertRoomsOff(t, app, "x")
}

func TestSwitchingARoomNeedsAnAccount(t *testing.T) {
	app, _, _ := newApp(t, Settings{})
	if err := app.SwitchRoom("x", false); err == nil {
		t.Fatal("switched a room with nobody signed in")
	}
}

func TestTheFirstSignInTurnsTheRoomsOnAndLeavesDiscordAlone(t *testing.T) {
	for name, saved := range map[string]string{
		"new install": "",
		// Written by a version that started the tunnel by default, before anyone signed in.
		"old settings": `{"auto_discord":true,"autostart_set":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := newAccountServer(t, "x")
			app, _, svc := startWithSettings(t, saved)
			svc.idle(t)
			eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseIdle })
			srv.signIn(t, app, "ana")
			svc.expect(t, control.OpRoomsUp)
			svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
			svc.settle(t)
			svc.quiet(t)

			_, _, svc = openApp(t, func(*App) {})
			svc.idle(t)
			svc.expect(t, control.OpRoomsUp)
			svc.quiet(t)
		})
	}
}

// startWithSettings starts an app that finds saved as its app.json, and none when empty.
func startWithSettings(t *testing.T, saved string) (*App, *recorder, *fakeService) {
	t.Helper()
	return startApp(t, func(a *App) {
		if saved == "" {
			return
		}
		path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "shade", "app.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		a.settings = loadSettings()
	})
}

func TestOldSettingsKeepTheTunnelAndEveryRoomOn(t *testing.T) {
	app, _, svc := startApp(t, func(a *App) {
		a.session, a.loggedIn = apiclient.Session{Server: "x", Token: "gvs_ok", Account: apiclient.Account{ID: "ana"}}, true
		if err := json.Unmarshal([]byte(`{"auto_discord":true,"autostart_set":true}`), &a.settings); err != nil {
			t.Fatal(err)
		}
	})
	assertRoomsOff(t, app)
	if !app.AutostartSet() {
		t.Error("the app would turn its start at login on again")
	}
	svc.idle(t)
	svc.expect(t, control.OpConnect)
	svc.expect(t, control.OpRoomsUp)
}

func TestTheTunnelComesBackAsThePersonLeftIt(t *testing.T) {
	app, svc := signedInApp(t, newAccountServer(t))
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	// Neither a start that failed nor a tunnel that dropped is the person's choice.
	svc.send(t, control.Event{Session: &control.Session{Error: "sem resposta"}})
	svc.idle(t)
	svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateDegraded, LastError: "caiu"}})
	eventually(t, func() bool { return app.State().Discord.Error == "caiu" })

	reopened, _, svc := openApp(t, func(*App) {})
	svc.idle(t)
	svc.expect(t, control.OpConnect)
	svc.expect(t, control.OpRoomsUp)
	if err := reopened.DiscordDisconnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpDisconnect)

	_, _, svc = openApp(t, func(*App) {})
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp)
	svc.quiet(t)
}

func TestAClickTheServiceNeverHeardIsNotRemembered(t *testing.T) {
	app, _, _ := newSignedInApp(t, Settings{})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	app.mu.Lock()
	app.service = nil
	app.mu.Unlock()
	if err := app.DiscordConnect(); err != errNoService {
		t.Fatalf("err = %v", err)
	}
	_, _, svc := openApp(t, func(a *App) { a.loggedIn, a.session.Server = true, "x" })
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp)
	svc.quiet(t)
}

func TestTwoAccountsKeepTheirOwnSwitches(t *testing.T) {
	srv := newAccountServer(t, "x", "y")
	app, svc := signedInApp(t, srv)
	switchRoom(t, app, "x", false)
	svc.expect(t, control.OpRoomsSelect, "x")
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })

	logout := func(ops ...string) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- app.Logout() }()
		for _, op := range ops {
			svc.expect(t, op)
		}
		svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateStopped}})
		svc.idle(t)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		assertRoomsOff(t, app)
	}
	logout(control.OpRoomsDown, control.OpDisconnect)

	srv.signIn(t, app, "bia")
	svc.expect(t, control.OpRoomsUp)
	assertRoomsOff(t, app)
	svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
	switchRoom(t, app, "y", false)
	svc.expect(t, control.OpRoomsSelect, "y")
	logout(control.OpRoomsDown)

	srv.signIn(t, app, "ana")
	svc.expect(t, control.OpRoomsUp, "x")
	svc.expect(t, control.OpConnect)
	assertRoomsOff(t, app, "x")
}

// Only the room's switch, and no longer being in the room, change what is remembered.
func TestNothingElseTheWindowDoesTurnsARememberedRoomOn(t *testing.T) {
	srv := newAccountServer(t, "x", "y")
	app, svc := signedInApp(t, srv)
	switchRoom(t, app, "x", false)
	svc.expect(t, control.OpRoomsSelect, "x")

	if _, err := app.Rooms(); err != nil {
		t.Fatal(err)
	}
	if err := app.NetworkUp(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsUp, "x")
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseStarting}})
	if err := app.DiscordDisconnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpDisconnect)
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	if _, err := app.JoinRoom("y"); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsRefresh)
	if _, err := app.CreateRoom("nova", 0); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsRefresh)
	if err := app.MarkAutostartSet(); err != nil {
		t.Fatal(err)
	}
	assertRoomsOff(t, app, "x")

	done := make(chan error, 1)
	go func() { done <- app.Logout() }()
	svc.expect(t, control.OpRoomsDown)
	svc.roomsStatus(t, app, roomsupervisor.StateStopped, NetworkOff)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	srv.signIn(t, app, "ana")
	svc.expect(t, control.OpRoomsUp, "x")

	svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut}})
	eventually(t, func() bool { return !app.State().LoggedIn })
	srv.signIn(t, app, "ana")
	svc.expect(t, control.OpRoomsUp, "x")

	reopened, _, svc := openApp(t, func(*App) {})
	assertRoomsOff(t, reopened, "x")
	svc.idle(t)
	svc.expect(t, control.OpRoomsUp, "x")
}

func TestARoomJoinedAgainStartsOn(t *testing.T) {
	srv := newAccountServer(t, "x", "y")
	app, svc := signedInApp(t, srv)
	switchRoom(t, app, "x", false)
	switchRoom(t, app, "y", false)
	svc.expect(t, control.OpRoomsSelect, "x")
	svc.expect(t, control.OpRoomsSelect, "x", "y")

	if _, err := app.JoinRoom("x"); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsSelect, "y")
	svc.expect(t, control.OpRoomsRefresh)
	assertRoomsOff(t, app, "y")

	if _, err := app.CreateRoom("nova", 0); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsRefresh)
	assertRoomsOff(t, app, "y")
}

func TestRoomsTheAccountLeftAreForgottenOnlyByAListThatArrived(t *testing.T) {
	srv := newAccountServer(t, "x", "y")
	app, svc := signedInApp(t, srv)
	switchRoom(t, app, "x", false)
	switchRoom(t, app, "y", false)
	svc.expect(t, control.OpRoomsSelect, "x")
	svc.expect(t, control.OpRoomsSelect, "x", "y")

	srv.set(func() { srv.rooms, srv.fail = []string{"y"}, true })
	if _, err := app.Rooms(); err == nil {
		t.Fatal("the list should have failed")
	}
	assertRoomsOff(t, app, "x", "y")

	srv.set(func() { srv.fail = false })
	if _, err := app.Rooms(); err != nil {
		t.Fatal(err)
	}
	assertRoomsOff(t, app, "y")
	svc.expect(t, control.OpRoomsSelect, "y")
}

// A list read before a room was joined and turned off doesn't have it, and would turn it on.
func TestAListOlderThanASwitchForgetsNothing(t *testing.T) {
	srv := newAccountServer(t)
	app, svc := signedInApp(t, srv)
	srv.set(func() {
		srv.beforeList = func() {
			if err := app.SwitchRoom("x", false); err != nil {
				t.Error(err)
			}
		}
	})
	if _, err := app.Rooms(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpRoomsSelect, "x")
	assertRoomsOff(t, app, "x")
}

// Nobody signed in, the service would refuse the start, and its reason would still be on the
// card after signing in.
func TestNobodySignedInStartsNoTunnel(t *testing.T) {
	app, _, svc := newApp(t, Settings{AutoDiscord: true})
	svc.idle(t)
	svc.quiet(t)
	if err := app.DiscordConnect(); err == nil {
		t.Error("the tunnel was asked for with nobody signed in")
	}
	svc.quiet(t)
}

func TestSigningInClearsAFailureFromBefore(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	svc.idle(t)
	svc.send(t, control.Event{Session: &control.Session{Error: "sua sessão expirou"}})
	eventually(t, func() bool { return app.State().Discord.Error != "" })
	newAccountServer(t).signIn(t, app, "ana")
	if got := app.State().Discord.Error; got != "" {
		t.Errorf("the card still says %q", got)
	}
}

// A tunnel still up at a sign-in runs on the session before it, such as one that was revoked.
func TestSigningInReplacesTheTunnelOfTheSessionBefore(t *testing.T) {
	srv := newAccountServer(t)
	app, svc := signedInApp(t, srv)
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
	revoke := func() {
		t.Helper()
		svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut}})
		eventually(t, func() bool { return !app.State().LoggedIn })
	}
	revoke()

	srv.signIn(t, app, "ana")
	svc.expect(t, control.OpRoomsUp)
	svc.expect(t, control.OpDisconnect)
	svc.idle(t)
	svc.expect(t, control.OpConnect)
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseRunning}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
	revoke()

	srv.signIn(t, app, "bia")
	svc.expect(t, control.OpRoomsUp)
	svc.expect(t, control.OpDisconnect)
	svc.idle(t)
	svc.quiet(t)
}
