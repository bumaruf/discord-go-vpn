package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
)

// startLogin asks for a login, and returns the request to answer it with, the
// emailed code in it.
func (as *accountServer) startLogin(t *testing.T, p loginRequest) codeRequest {
	t.Helper()
	rec := as.post(t, "/v2/auth/login", p)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %q", rec.Code, rec.Body.String())
	}
	m, _ := as.outbox.Last()
	code := regexp.MustCompile(`\b\d{6}\b`).FindString(m.Text)
	if code == "" || strings.Contains(rec.Body.String(), code) {
		t.Fatalf("the email's code is %q and the login answered %s", code, rec.Body.String())
	}
	started := decode[loginResponse](t, rec.Body.Bytes())
	return codeRequest{RequestID: started.RequestID, PollSecret: started.PollSecret, Code: code}
}

func (p codeRequest) wrong() codeRequest {
	p.Code = map[bool]string{true: "000001", false: "000000"}[p.Code == "000000"]
	return p
}

// A new person: the email, then the key, then the code.
func TestSignup(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddInvite(accounttest.Invite{Key: testKey})

	rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"})
	if got := decode[loginResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got != (loginResponse{AccessKeyRequired: true}) {
		t.Fatalf("a new email = %d %+v, want only the key asked for", rec.Code, got)
	}
	if n := len(as.outbox.Sent()); n != 0 {
		t.Fatalf("%d emails sent before the key", n)
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", AccessKey: "SHADE-XR2M-KEEA-XYAN"}); rec.Code != http.StatusGone {
		t.Errorf("an unknown key = %d, want 410", rec.Code)
	}

	entered := as.startLogin(t, loginRequest{Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: testKey})
	if rec := as.post(t, "/v2/auth/code", entered.wrong()); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a wrong code = %d, want 422", rec.Code)
	}
	rec = as.post(t, "/v2/auth/code", entered)
	if got := decode[sessionResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.Status != sessionApproved || got.SessionToken == "" || got.Account.Email != "bia@exemplo.com" {
		t.Fatalf("the right code = %d %+v", rec.Code, got)
	}
	if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusGone {
		t.Errorf("the code again = %d, want 410", rec.Code)
	}

	session := decode[sessionResponse](t, rec.Body.Bytes()).SessionToken
	if rec := as.serve(httpRequest(t, http.MethodPost, "/v2/auth/logout", session)); rec.Code != http.StatusOK {
		t.Fatalf("/v2/auth/logout = %d", rec.Code)
	}
	if rec := as.serve(httpRequest(t, http.MethodGet, "/v2/me", session)); rec.Code != http.StatusUnauthorized {
		t.Errorf("/v2/me after logout = %d, want 401", rec.Code)
	}
}

func TestTheLastWrongCodeEndsTheRequest(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	entered := as.startLogin(t, loginRequest{Email: "bia@exemplo.com"})
	for i := range account.CodeAttempts {
		want := http.StatusUnprocessableEntity
		if i == account.CodeAttempts-1 {
			want = http.StatusGone
		}
		if rec := as.post(t, "/v2/auth/code", entered.wrong()); rec.Code != want {
			t.Errorf("wrong code %d = %d, want %d", i+1, rec.Code, want)
		}
	}
	if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusGone {
		t.Errorf("the right code after them = %d, want 410", rec.Code)
	}
}

// Asking for the key sends nothing, so it leaves the email's own limit alone.
func TestOnlyEmailsSentCountForTheEmail(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddInvite(accounttest.Invite{Key: testKey})
	for range loginsPerEmail {
		as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"})
	}
	as.startLogin(t, loginRequest{Email: "bia@exemplo.com", AccessKey: testKey})
}

func TestWrongCodesStopAnAddress(t *testing.T) {
	as := newAccountServer(t)
	var last codeRequest
	for i := range wrongCodesPerAddress {
		if i%account.CodeAttempts == 0 {
			email := fmt.Sprintf("p%d@exemplo.com", i)
			as.store.AddAccount(account.Account{Email: email})
			last = as.startLogin(t, loginRequest{Email: email})
		}
		as.post(t, "/v2/auth/code", last.wrong())
	}
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	entered := as.startLogin(t, loginRequest{Email: "bia@exemplo.com"})
	if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one more code from the address = %d, want 429", rec.Code)
	}
}

func TestWrongCodesStopAnEmailFromAnyAddress(t *testing.T) {
	as := newAccountServer(t)
	as.config.PanelSecret = "panel-secret-for-tests"
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	for i := range wrongCodesPerEmail / account.CodeAttempts {
		entered := as.startLogin(t, loginRequest{Email: "bia@exemplo.com"})
		for range account.CodeAttempts {
			as.serve(as.fromWorker(postRequest(t, "/v2/auth/code", entered.wrong()), fmt.Sprintf("203.0.113.%d", i)))
		}
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("another request for the email = %d, want 429", rec.Code)
	}
	as.clock.advance(wrongCodesWindow)
	as.startLogin(t, loginRequest{Email: "bia@exemplo.com"})
}

func TestARightCodeForgivesTheWrongOnes(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	for range wrongCodesPerEmail/(account.CodeAttempts-1) + 1 {
		as.wrongCodesByAddress = windowLimiter{max: wrongCodesPerAddress, window: loginWindow}
		as.loginsByEmail = windowLimiter{max: loginsPerEmail, window: loginWindow}
		entered := as.startLogin(t, loginRequest{Email: "bia@exemplo.com"})
		for range account.CodeAttempts - 1 {
			as.post(t, "/v2/auth/code", entered.wrong())
		}
		if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusOK {
			t.Fatalf("the right code = %d", rec.Code)
		}
	}
}

// A send that failed may have reached the inbox, which the limit protects.
func TestAFailedSendStillCountsForTheEmail(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	as.accounts = account.New(account.Options{Store: as.store, Mail: failingMail{}, Now: as.clock.now, Random: rand.Reader})
	for range loginsPerEmail {
		as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"})
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com"}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one more after the failures = %d, want 429", rec.Code)
	}
}

type failingMail struct{}

func (failingMail) Send(context.Context, mail.Message) error { return errors.New("timed out") }
