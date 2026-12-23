//go:build linux

package mobile

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

const suspended = "esta conta está suspensa"

// accountServer leases to an account until refuse or down is set.
type accountServer struct {
	*httptest.Server
	refuse atomic.Bool
	down   atomic.Bool
	leases atomic.Int32
}

func newAccountServer(t *testing.T) *accountServer {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := &accountServer{}
	srv.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/lease" {
			srv.leases.Add(1)
		}
		if srv.down.Load() {
			http.Error(w, "sem banco", http.StatusServiceUnavailable)
			return
		}
		if srv.refuse.Load() {
			http.Error(w, suspended, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"id":"l1","address":"10.9.0.10/32","dns":"1.1.1.1","server_pubkey":"` +
			`yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=","endpoint":"127.0.0.1:51820","ttl_seconds":180}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (srv *accountServer) signIn(t *testing.T) {
	t.Helper()
	if err := saveSession(apiclient.Session{Server: srv.URL, Token: "gvs_test"}); err != nil {
		t.Fatal(err)
	}
}

func writeConf(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "casa.conf")
	conf := `[Interface]
PrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=
Address = 10.2.0.2/32

[Peer]
PublicKey = xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=
Endpoint = 127.0.0.1:51820
`
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConnectChoosesTheAccess(t *testing.T) {
	tests := []struct {
		name               string
		conf, typed        bool
		account, saved     bool
		has                bool
		byAccount, byToken bool
	}{
		{name: "nothing"},
		{name: "only an account", account: true, has: true, byAccount: true},
		{name: "only a saved token", saved: true, has: true, byToken: true},
		{name: "the account before the saved token", account: true, saved: true, has: true, byAccount: true},
		{name: "a typed token before the account", typed: true, account: true, has: true, byToken: true},
		{name: "a .conf before everything", conf: true, typed: true, account: true, saved: true, has: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own := setup(t)
			srv := newAccountServer(t)
			var conf, typed string
			if tt.conf {
				conf = writeConf(t)
			}
			if tt.typed {
				typed = tokenFor(own)
			}
			if tt.account {
				srv.signIn(t)
			}
			if tt.saved {
				if err := save(tokenFor(own)); err != nil {
					t.Fatal(err)
				}
			}

			if got := HasAccess(conf); got != tt.has {
				t.Errorf("HasAccess = %v, want %v", got, tt.has)
			}
			s, err := Connect(conf, typed, "Pixel 8", newFakeHost())
			if (err == nil) != tt.has {
				t.Fatalf("Connect err = %v, want access %v", err, tt.has)
			}
			if s != nil {
				s.Stop()
			}
			if got := srv.leases.Load() > 0; got != tt.byAccount {
				t.Errorf("leased with the account = %v, want %v", got, tt.byAccount)
			}
			if got := len(own.Calls("/lease")) > 0; got != tt.byToken {
				t.Errorf("leased with a token = %v, want %v", got, tt.byToken)
			}
		})
	}
}

func TestARefusedAccountIsRememberedUntilTheNextSignIn(t *testing.T) {
	srv := newAccountServer(t)
	srv.signIn(t)
	srv.refuse.Store(true)

	if _, err := Connect("", "", "Pixel 8", newFakeHost()); err == nil || err.Error() != suspended {
		t.Fatalf("Connect = %v, want the server's reason", err)
	}
	if HasAccess("") {
		t.Error("a refused account still counts as access")
	}
	// The system starts an always-on VPN again without asking the app.
	if _, err := Connect("", "", "Pixel 8", newFakeHost()); err == nil || err.Error() != suspended {
		t.Errorf("a start without access = %v, want the reason kept", err)
	}
	if got := srv.leases.Load(); got != 1 {
		t.Errorf("%d leases asked for, want 1", got)
	}
	if LastRefusal() != suspended {
		t.Errorf("LastRefusal = %q", LastRefusal())
	}
	srv.signIn(t)
	if got := LastRefusal(); got != "" {
		t.Errorf("LastRefusal after signing in = %q", got)
	}
}

func TestAnAccountRefusedWhileRunningEndsTheSession(t *testing.T) {
	srv := newAccountServer(t)
	srv.signIn(t)
	host := newFakeHost()
	s, err := Connect("", "", "Pixel 8", host)
	if err != nil {
		t.Fatal(err)
	}
	host.waitFor(t, func(s *Status) bool { return s.State == StateDegraded })
	srv.refuse.Store(true)
	s.Reconnect()

	select {
	case reason := <-host.refused:
		if reason != suspended {
			t.Errorf("reason = %q", reason)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the host was not told")
	}
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the session kept retrying")
	}
	if HasAccess("") || LastRefusal() != suspended {
		t.Errorf("HasAccess = %v, LastRefusal = %q", HasAccess(""), LastRefusal())
	}
}

func TestARefusalLeavesANewerSessionAlone(t *testing.T) {
	srv := newAccountServer(t)
	srv.signIn(t)
	forgetRefusedSession("gvs_older", suspended)
	if !HasAccess("") || LastRefusal() != "" {
		t.Errorf("HasAccess = %v, LastRefusal = %q", HasAccess(""), LastRefusal())
	}
}

func TestAServerThatIsDownKeepsTheAccount(t *testing.T) {
	srv := newAccountServer(t)
	srv.signIn(t)
	srv.down.Store(true)
	host := newFakeHost()
	s, err := Connect("", "", "Pixel 8", host)
	if err != nil {
		t.Fatal(err)
	}
	host.waitFor(t, func(s *Status) bool { return s.State == StateDegraded })
	s.Stop()
	if !HasAccess("") || LastRefusal() != "" || len(host.refused) != 0 {
		t.Errorf("HasAccess = %v, LastRefusal = %q", HasAccess(""), LastRefusal())
	}
}

func TestARefusedAccountKeepsItsReasonBesideASavedToken(t *testing.T) {
	own := setup(t)
	srv := newAccountServer(t)
	srv.signIn(t)
	if err := save(tokenFor(own)); err != nil {
		t.Fatal(err)
	}
	srv.refuse.Store(true)
	if _, err := Connect("", "", "Pixel 8", newFakeHost()); err == nil {
		t.Fatal("Connect fell back to the token by itself")
	}
	if len(own.Calls("/lease")) != 0 || !HasAccess("") || LastRefusal() != suspended {
		t.Errorf("token leases = %d, HasAccess = %v, LastRefusal = %q", len(own.Calls("/lease")), HasAccess(""), LastRefusal())
	}
}

func TestARefusedRenewalIsAnAccountRefusal(t *testing.T) {
	renewal := func(code int) error {
		return fmt.Errorf("não consegui renovar o acesso: %w", &profile.StatusError{StatusCode: code})
	}
	account := &Session{account: "gvs_test"}
	if account.refusal(renewal(http.StatusUnauthorized)) == nil {
		t.Error("a 401 on a renewal isn't a refusal")
	}
	if err := account.refusal(renewal(http.StatusServiceUnavailable)); err != nil {
		t.Errorf("a 503 on a renewal = %v, want no refusal", err)
	}
	if err := (&Session{}).refusal(renewal(http.StatusUnauthorized)); err != nil {
		t.Errorf("without an account = %v, want no refusal", err)
	}
}

func TestTokensEndingWhileRunningEndsTheSession(t *testing.T) {
	gone := &profile.StatusError{StatusCode: http.StatusGone}
	if err := (&Session{}).refusal(fmt.Errorf("não consegui obter um acesso: %w", gone)); err != errEnded {
		t.Errorf("a lease refused with 410 = %v, want EndedHelp", err)
	}
	if err := (&Session{}).refusal(fmt.Errorf("%w: %w", profile.ErrLeaseLost, gone)); err != nil {
		t.Errorf("a lease lost = %v, want a new attempt", err)
	}
}
