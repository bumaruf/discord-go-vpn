package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail/mailtest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
)

type accountServer struct {
	*testServer
	store  *accounttest.Store
	outbox *mailtest.Outbox
}

func newAccountServer(t *testing.T) *accountServer {
	t.Helper()
	ts := newTestServer(t)
	ts.settings = nil // the defaults
	clear(ts.accountStore.Accounts)
	ts.loginsByEmail = windowLimiter{max: loginsPerEmail, window: loginWindow}
	ts.loginsByAddress = windowLimiter{max: loginsPerAddress, window: loginWindow}
	ts.wrongCodesByAddress = windowLimiter{max: wrongCodesPerAddress, window: loginWindow}
	ts.wrongCodesByEmail = windowLimiter{max: wrongCodesPerEmail, window: wrongCodesWindow}
	return &accountServer{testServer: ts, store: ts.accountStore, outbox: ts.outbox}
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return v
}

// testKey is an access key with a right check character.
const testKey = "SHADE-RE5T-SMNJ-H8QB"

func httpRequest(t *testing.T, method, path, bearer string) *http.Request {
	t.Helper()
	req := postRequest(t, path, struct{}{})
	req.Method = method
	req.Header.Set("Authorization", "Bearer "+bearer)
	return req
}

func TestLoginRefusals(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "rafa@exemplo.com", Status: account.StatusSuspended})

	cases := []struct {
		name string
		body loginRequest
		want int
	}{
		{"bad email", loginRequest{Email: "nope"}, http.StatusBadRequest},
		{"suspended", loginRequest{Email: "rafa@exemplo.com"}, http.StatusForbidden},
		{"bad invite", loginRequest{Email: "new@exemplo.com", AccessKey: "x", Nickname: "new"}, http.StatusGone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := as.post(t, "/v2/auth/login", c.body); rec.Code != c.want {
				t.Errorf("status = %d, want %d (%q)", rec.Code, c.want, rec.Body.String())
			}
		})
	}
}

func TestLoginRateLimitPerEmail(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	for range loginsPerEmail {
		if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"}); rec.Code != http.StatusOK {
			t.Fatalf("login = %d", rec.Code)
		}
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "BIA@exemplo.com"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("login past the limit = %d, want 429", rec.Code)
	}
	as.clock.advance(loginWindow)
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"}); rec.Code != http.StatusOK {
		t.Errorf("login after the window = %d, want 200", rec.Code)
	}
}

func TestAccountRoutesNeedDatabase(t *testing.T) {
	ts := newTestServer(t)
	ts.accounts = nil
	if rec := ts.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"}); rec.Code != http.StatusNotFound {
		t.Errorf("login without accounts = %d, want 404", rec.Code)
	}
}

func TestClientAddr(t *testing.T) {
	cases := []struct {
		remote, forwarded, want string
	}{
		{"203.0.113.9:4000", "198.51.100.1", "203.0.113.9"},
		{"127.0.0.1:4000", "198.51.100.1, 198.51.100.2", "198.51.100.2"},
		{"[::1]:4000", "", "::1"},
	}
	for _, c := range cases {
		req := postRequest(t, "/", struct{}{})
		req.RemoteAddr = c.remote
		if c.forwarded != "" {
			req.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := clientAddr(req); got != c.want {
			t.Errorf("clientAddr(%s, %q) = %q, want %q", c.remote, c.forwarded, got, c.want)
		}
	}
}

func TestAccountContractFixtures(t *testing.T) {
	t.Run("login request", func(t *testing.T) { contracttest.AssertRoundTrip[loginRequest](t, "auth-login-request.json") })
	t.Run("login response", func(t *testing.T) { contracttest.AssertRoundTrip[loginResponse](t, "auth-login-response.json") })
	t.Run("access key required", func(t *testing.T) {
		contracttest.AssertRoundTrip[loginResponse](t, "auth-login-response-key-required.json")
	})
	t.Run("code request", func(t *testing.T) { contracttest.AssertRoundTrip[codeRequest](t, "auth-code-request.json") })
	t.Run("session", func(t *testing.T) { contracttest.AssertRoundTrip[sessionResponse](t, "auth-session-response.json") })
	t.Run("account", func(t *testing.T) { contracttest.AssertRoundTrip[accountJSON](t, "account.json") })
	t.Run("account update", func(t *testing.T) { contracttest.AssertRoundTrip[accountUpdateRequest](t, "account-update.json") })
}

func TestAccountLease(t *testing.T) {
	as := newAccountServer(t)
	a := as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")

	req := postRequest(t, "/v2/lease", acquireRequest{PubKey: testPublicKey(1), Label: "bia-desktop", OSUser: "bia"})
	req.Header.Set("Authorization", "Bearer "+token)
	rec := as.serve(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/v2/lease = %d %q", rec.Code, rec.Body.String())
	}
	got := decode[acquireResponse](t, rec.Body.Bytes())

	l := as.leases()[got.ID]
	if l == nil || l.AccountID != a.ID {
		t.Fatalf("lease = %+v, want the account's", l)
	}

	renew := postRequest(t, "/v2/renew", leaseIDRequest{ID: got.ID})
	renew.Header.Set("Authorization", "Bearer "+token)
	if rec := as.serve(renew); rec.Code != http.StatusOK {
		t.Errorf("/v2/renew = %d", rec.Code)
	}

	release := postRequest(t, "/v2/release", leaseIDRequest{ID: got.ID})
	release.Header.Set("Authorization", "Bearer "+token)
	as.serve(release)
	if len(as.leases()) != 0 {
		t.Errorf("leases after release = %v", as.leases())
	}
}

func TestAccountLeaseLimit(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	for i := range settings.Defaults().AccountMaxLeases + 1 {
		req := postRequest(t, "/v2/lease", acquireRequest{PubKey: testPublicKey(byte(i + 1))})
		req.Header.Set("Authorization", "Bearer "+token)
		rec := as.serve(req)
		if want := http.StatusOK; i == settings.Defaults().AccountMaxLeases {
			if rec.Code != http.StatusTooManyRequests {
				t.Errorf("lease past the account's limit = %d, want 429", rec.Code)
			}
		} else if rec.Code != want {
			t.Fatalf("lease %d = %d %q", i, rec.Code, rec.Body.String())
		}
	}
}

func TestAccountLeaseNeedsSession(t *testing.T) {
	as := newAccountServer(t)
	if rec := as.post(t, "/v2/lease", acquireRequest{PubKey: testPublicKey(1)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("/v2/lease without session = %d, want 401", rec.Code)
	}
}

// sessionFor logs the account in and returns its session token.
func (as *accountServer) sessionFor(t *testing.T, email string) string {
	t.Helper()
	res := decode[sessionResponse](t, as.post(t, "/v2/auth/code", as.startLogin(t, loginRequest{Email: email})).Body.Bytes())
	return res.SessionToken
}

// An outage must not sign anyone out: a 401 would.
func TestAnOutageSignsNobodyOut(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	up := decode[acquireResponse](t, as.postAs(t, token, "/v2/lease", acquireRequest{PubKey: testPublicKey(1)}).Body.Bytes())
	captureLog(t)

	as.store.Err = errors.New("atlas down")
	assertStatus(t, as.postAs(t, token, "/v2/renew", leaseIDRequest{ID: up.ID}), http.StatusOK) // cached

	as.clock.advance(time.Minute)
	for path, body := range map[string]any{
		"/v2/lease":   acquireRequest{PubKey: testPublicKey(2)},
		"/v2/renew":   leaseIDRequest{ID: up.ID},
		"/v2/release": leaseIDRequest{ID: up.ID},
	} {
		if rec := as.postAs(t, token, path, body); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s during the outage = %d, want 503", path, rec.Code)
		}
	}
	if len(as.leases()) != 1 {
		t.Errorf("leases = %v, want the one from before kept", as.leases())
	}

	as.store.Err = nil
	assertStatus(t, as.postAs(t, token, "/v2/renew", leaseIDRequest{ID: up.ID}), http.StatusOK)
}
