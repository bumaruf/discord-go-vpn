package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// accountAPI is a server with one account, whose events stay open.
type accountAPI struct {
	mu      sync.Mutex
	account apiclient.Account
	refusal string
	events  chan string
}

func newAccountAPI(t *testing.T) (*accountAPI, *httptest.Server) {
	t.Helper()
	api := &accountAPI{account: apiclient.Account{ID: "a1", Email: "rafa@x.dev", Nickname: "Rafa", Role: "user"}, events: make(chan string)}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.CloseClientConnections)
	return api, srv
}

func (s *accountAPI) rename(nickname string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.account.Nickname = nickname
}

func (s *accountAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v2/events" {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case name := <-s.events:
				fmt.Fprintf(w, "event: %s\ndata: {}\n\n", name)
				w.(http.Flusher).Flush()
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "PATCH /v2/me":
		if s.refusal != "" {
			http.Error(w, s.refusal, http.StatusConflict)
			return
		}
		var req apiclient.AccountUpdate
		_ = json.NewDecoder(r.Body).Decode(&req)
		s.account.Nickname = req.Nickname
		fallthrough
	case "GET /v2/me":
		_ = json.NewEncoder(w).Encode(s.account)
	default:
		http.NotFound(w, r)
	}
}

func signedInTo(srv *httptest.Server, account apiclient.Account) func(*App) {
	return func(a *App) {
		a.loggedIn, a.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_ok", Account: account}
	}
}

func TestANewNicknameIsShownAndSaved(t *testing.T) {
	api, srv := newAccountAPI(t)
	app, rec, svc := startApp(t, signedInTo(srv, api.account))
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })

	if err := app.UpdateNickname("Rafa Lima"); err != nil {
		t.Fatal(err)
	}
	if st := app.State(); st.Account.Nickname != "Rafa Lima" || st.HostName != "rafa-lima.shade" {
		t.Errorf("state = %+v, %q", st.Account, st.HostName)
	}
	if shown, _ := rec.last(EventState); shown.(State).HostName != "rafa-lima.shade" {
		t.Errorf("the window was last told %+v", shown)
	}
	if sess, _ := apiclient.LoadSession(); sess.Account.Nickname != "Rafa Lima" || sess.Token != "gvs_ok" {
		t.Errorf("saved session = %+v", sess)
	}
	if req := svc.next(t); req.Op != control.OpRoomsRefresh {
		t.Errorf("the service was asked for %q, want the rooms again", req.Op)
	}

	api.mu.Lock()
	api.refusal = "o endereço lia.shade já é de outra pessoa na sala Sexta; escolha outro apelido"
	api.mu.Unlock()
	if err := app.UpdateNickname("Lia"); err == nil || err.Error() != api.refusal {
		t.Errorf("a refused nickname = %v, want the server's words", err)
	}
	if st := app.State(); st.Account.Nickname != "Rafa Lima" {
		t.Errorf("nickname after the refusal = %q", st.Account.Nickname)
	}
}

func TestANicknameChangedElsewhereArrives(t *testing.T) {
	api, srv := newAccountAPI(t)
	before := api.account
	api.rename("Rafa de casa")
	app, _, _ := startApp(t, signedInTo(srv, before))
	named := func(nickname string) func() bool {
		return func() bool {
			sess, _ := apiclient.LoadSession()
			return app.State().Account.Nickname == nickname && sess.Account.Nickname == nickname
		}
	}
	// Changed while this PC was off.
	eventually(t, named("Rafa de casa"))

	api.rename("Rafael")
	select {
	case api.events <- apiclient.EventAccount:
	case <-time.After(5 * time.Second):
		t.Fatal("the app never opened its events")
	}
	eventually(t, named("Rafael"))
}

func TestAnAnswerAboutAnEndedSessionIsDropped(t *testing.T) {
	api, srv := newAccountAPI(t)
	app, _, _ := startApp(t, signedInTo(srv, api.account))
	app.signedOut()
	app.keepAccount("gvs_ok", apiclient.Account{ID: "a1", Nickname: "Rafael"})
	if sess, ok := apiclient.LoadSession(); ok || app.State().LoggedIn {
		t.Errorf("signed out, yet the session is back: %+v", sess)
	}
}

func TestANicknameClearedOnTheServerIsAskedAgain(t *testing.T) {
	api, srv := newAccountAPI(t)
	before := api.account
	api.rename("")
	app, _, _ := startApp(t, signedInTo(srv, before))
	eventually(t, func() bool { return app.State().Account.Nickname == "" })
	if st := app.State(); !st.LoggedIn || st.HostName != "" {
		t.Errorf("state = %+v", st)
	}
	if err := app.UpdateNickname("Rafa"); err != nil {
		t.Fatal(err)
	}
	if sess, _ := apiclient.LoadSession(); sess.Account.Nickname != "Rafa" {
		t.Errorf("saved session = %+v, which would ask again on reopening", sess.Account)
	}
}

func TestANicknameChosenElsewhereIsNotAskedAgain(t *testing.T) {
	api, srv := newAccountAPI(t)
	saved := api.account
	saved.Nickname = ""
	app, rec, _ := startApp(t, signedInTo(srv, saved))
	eventually(t, func() bool { return app.State().AccountChecked })
	if st := app.State(); st.Account.Nickname != "Rafa" {
		t.Errorf("checked with the nickname %q, want the one the server has", st.Account.Nickname)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, e := range rec.events[EventState] {
		if st := e.(State); st.AccountChecked && st.Account.Nickname == "" {
			t.Error("the window was told to ask for a nickname the account has")
		}
	}
}

func TestAnAccountWithoutANicknameIsAskedAlsoOffline(t *testing.T) {
	app, _, _ := startApp(t, func(a *App) {
		a.loggedIn, a.session = true, apiclient.Session{Server: "http://127.0.0.1:1", Token: "gvs_ok", Account: apiclient.Account{ID: "a1"}}
	})
	eventually(t, func() bool { return app.State().AccountChecked })
	if st := app.State(); !st.LoggedIn || st.Account.Nickname != "" {
		t.Errorf("state = %+v", st)
	}
}
