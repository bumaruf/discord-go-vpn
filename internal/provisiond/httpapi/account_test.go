package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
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
	st := accounttest.New()
	outbox := &mailtest.Outbox{}
	ts.accounts = account.New(account.Options{
		Store:  st,
		Mail:   outbox,
		Now:    ts.clock.now,
		Random: rand.Reader,
		AppURL: "https://vpn.example.com",
	})
	ts.loginsByEmail = windowLimiter{max: loginsPerEmail, window: loginWindow}
	ts.loginsByAddress = windowLimiter{max: loginsPerAddress, window: loginWindow}
	ts.wrongCodesByAddress = windowLimiter{max: wrongCodesPerAddress, window: loginWindow}
	ts.wrongCodesByEmail = windowLimiter{max: wrongCodesPerEmail, window: wrongCodesWindow}
	return &accountServer{testServer: ts, store: st, outbox: outbox}
}

var testLink = regexp.MustCompile(`/auth/([A-Za-z0-9_-]+)`)

func (as *accountServer) lastLink(t *testing.T) string {
	t.Helper()
	m, ok := as.outbox.Last()
	if !ok {
		t.Fatal("no email sent")
	}
	return testLink.FindStringSubmatch(m.Text)[1]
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

// What a v1.1 client does: it sends an invite code and waits for the email's button.
func TestLoginByTheButton(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddInvite(accounttest.Invite{Key: testKey})

	rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", DeviceName: "bia-desktop", InviteCode: testKey, Nickname: "bia"})
	if rec.Code != http.StatusOK {
		t.Fatalf("/v2/auth/login = %d %q", rec.Code, rec.Body.String())
	}
	started := decode[loginResponse](t, rec.Body.Bytes())

	poll := pollRequest{RequestID: started.RequestID, PollSecret: started.PollSecret}
	if got := decode[pollResponse](t, as.post(t, "/v2/auth/poll", poll).Body.Bytes()); got.Status != pollPending {
		t.Fatalf("poll before confirming = %+v", got)
	}

	link := as.lastLink(t)
	rec = as.post(t, "/v2/auth/link", linkRequest{Token: link})
	if info := decode[linkResponse](t, rec.Body.Bytes()); info.Code != started.Code || !info.Signup {
		t.Fatalf("/v2/auth/link = %d %+v", rec.Code, info)
	}
	if rec := as.post(t, "/v2/auth/confirm", linkRequest{Token: link}); rec.Code != http.StatusOK {
		t.Fatalf("/v2/auth/confirm = %d %q", rec.Code, rec.Body.String())
	}

	got := decode[pollResponse](t, as.post(t, "/v2/auth/poll", poll).Body.Bytes())
	if got.Status != pollApproved || got.SessionToken == "" || got.Account == nil || got.Account.Nickname != "bia" {
		t.Fatalf("poll after confirming = %+v", got)
	}

	me := httpRequest(t, http.MethodGet, "/v2/me", got.SessionToken)
	rec = as.serve(me)
	if a := decode[accountJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || a.Email != "bia@exemplo.com" {
		t.Fatalf("/v2/me = %d %q", rec.Code, rec.Body.String())
	}

	if rec := as.serve(httpRequest(t, http.MethodPost, "/v2/auth/logout", got.SessionToken)); rec.Code != http.StatusOK {
		t.Fatalf("/v2/auth/logout = %d", rec.Code)
	}
	if rec := as.serve(httpRequest(t, http.MethodGet, "/v2/me", got.SessionToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("/v2/me after logout = %d, want 401", rec.Code)
	}
}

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
		{"no account", loginRequest{Email: "new@exemplo.com"}, http.StatusNotFound},
		{"suspended", loginRequest{Email: "rafa@exemplo.com"}, http.StatusForbidden},
		{"bad invite", loginRequest{Email: "new@exemplo.com", InviteCode: "x", Nickname: "new"}, http.StatusGone},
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

func TestUsedLinkIsGone(t *testing.T) {
	as := newAccountServer(t)
	if rec := as.post(t, "/v2/auth/confirm", linkRequest{Token: "made-up"}); rec.Code != http.StatusGone {
		t.Errorf("confirm of an unknown link = %d, want 410", rec.Code)
	}
}

func TestAccountRoutesNeedDatabase(t *testing.T) {
	ts := newTestServer(t)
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
	t.Run("typed login request", func(t *testing.T) { contracttest.AssertRoundTrip[loginRequest](t, "auth-login-request-typed.json") })
	t.Run("typed login response", func(t *testing.T) { contracttest.AssertRoundTrip[loginResponse](t, "auth-login-response-typed.json") })
	t.Run("access key required", func(t *testing.T) {
		contracttest.AssertRoundTrip[loginResponse](t, "auth-login-response-key-required.json")
	})
	t.Run("code request", func(t *testing.T) { contracttest.AssertRoundTrip[codeRequest](t, "auth-code-request.json") })
	t.Run("invite pass request", func(t *testing.T) { contracttest.AssertRoundTrip[invitePassRequest](t, "auth-pass-request.json") })
	t.Run("invite pass response", func(t *testing.T) { contracttest.AssertRoundTrip[invitePassResponse](t, "auth-pass-response.json") })
	t.Run("poll request", func(t *testing.T) { contracttest.AssertRoundTrip[pollRequest](t, "auth-poll-request.json") })
	t.Run("poll response", func(t *testing.T) { contracttest.AssertRoundTrip[pollResponse](t, "auth-poll-response.json") })
	t.Run("link request", func(t *testing.T) { contracttest.AssertRoundTrip[linkRequest](t, "auth-link-request.json") })
	t.Run("link response", func(t *testing.T) { contracttest.AssertRoundTrip[linkResponse](t, "auth-link-response.json") })
	t.Run("account", func(t *testing.T) { contracttest.AssertRoundTrip[accountJSON](t, "account.json") })
	t.Run("account update", func(t *testing.T) { contracttest.AssertRoundTrip[accountUpdateRequest](t, "account-update.json") })
}

func TestAccountLease(t *testing.T) {
	as := newAccountServer(t)
	a := as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")

	req := postRequest(t, "/v2/lease", accountLeaseRequest{PubKey: testPublicKey(1), Label: "bia-desktop", OSUser: "bia"})
	req.Header.Set("Authorization", "Bearer "+token)
	rec := as.serve(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/v2/lease = %d %q", rec.Code, rec.Body.String())
	}
	got := decode[acquireResponse](t, rec.Body.Bytes())

	l := as.leases()[got.ID]
	if l == nil || l.AccountID != a.ID || l.InviteID != "" {
		t.Fatalf("lease = %+v, want the account's", l)
	}

	renew := postRequest(t, "/v2/renew", leaseIDRequest{ID: got.ID})
	renew.Header.Set("Authorization", "Bearer "+token)
	if rec := as.serve(renew); rec.Code != http.StatusOK {
		t.Errorf("/v2/renew = %d", rec.Code)
	}

	// A legacy token can't renew an account's lease.
	if rec := as.post(t, "/renew", idRequest{Token: testToken, ID: got.ID}); rec.Code != http.StatusGone {
		t.Errorf("/renew of an account lease with an invite = %d, want 410", rec.Code)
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
		req := postRequest(t, "/v2/lease", accountLeaseRequest{PubKey: testPublicKey(byte(i + 1))})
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
	if rec := as.post(t, "/v2/lease", accountLeaseRequest{PubKey: testPublicKey(1)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("/v2/lease without session = %d, want 401", rec.Code)
	}
}

// v1 discards its saved token on a 401 or 403, and the person still signs up with it.
func TestLegacyCutoffEndsTheTunnelAndKeepsTheToken(t *testing.T) {
	as := newAccountServer(t)
	as.legacyCutoff = as.clock.now().Add(time.Minute)
	up := as.acquire(t, testPublicKey(1))
	as.store.AddAccount(account.Account{Email: "ana@exemplo.com"})
	session := as.sessionFor(t, "ana@exemplo.com")
	byAccount := func(path string, body any) *httptest.ResponseRecorder {
		return as.serve(as.authed(t, http.MethodPost, path, session, body))
	}
	accountUp := decode[acquireResponse](t, byAccount("/v2/lease", accountLeaseRequest{PubKey: testPublicKey(2)}).Body.Bytes())
	expires := as.leases()[up.ID].ExpiresAt

	as.clock.advance(time.Minute)
	for path, body := range map[string]any{
		"/lease":   acquireRequest{Token: testToken, PubKey: testPublicKey(3)},
		"/renew":   idRequest{Token: testToken, ID: up.ID},
		"/release": idRequest{Token: testToken, ID: up.ID},
	} {
		if rec := as.post(t, path, body); rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "entre com o seu e-mail") {
			t.Errorf("%s after the cutoff = %d %q, want 410 saying to sign in", path, rec.Code, rec.Body.String())
		}
	}
	if got := as.leases()[up.ID].ExpiresAt; !got.Equal(expires) {
		t.Errorf("the refused renewal moved the expiry from %v to %v", expires, got)
	}

	if rec := byAccount("/v2/renew", idRequest{ID: accountUp.ID}); rec.Code != http.StatusOK {
		t.Errorf("an account's renewal after the cutoff = %d %q", rec.Code, rec.Body.String())
	}
	if rec := byAccount("/v2/lease", accountLeaseRequest{PubKey: testPublicKey(4)}); rec.Code != http.StatusOK {
		t.Errorf("an account's lease after the cutoff = %d %q", rec.Code, rec.Body.String())
	}
}

// sessionFor logs the account in and returns its session token.
func (as *accountServer) sessionFor(t *testing.T, email string) string {
	t.Helper()
	started := decode[loginResponse](t, as.post(t, "/v2/auth/login", loginRequest{Email: email}).Body.Bytes())
	if rec := as.post(t, "/v2/auth/confirm", linkRequest{Token: as.lastLink(t)}); rec.Code != http.StatusOK {
		t.Fatalf("confirm = %d", rec.Code)
	}
	res := decode[pollResponse](t, as.post(t, "/v2/auth/poll", pollRequest{RequestID: started.RequestID, PollSecret: started.PollSecret}).Body.Bytes())
	return res.SessionToken
}
