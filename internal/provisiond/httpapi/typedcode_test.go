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
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/auth"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

// startTyped asks for a login whose code is typed, and returns the request to answer it with, the
// emailed code in it.
func (as *accountServer) startTyped(t *testing.T, p loginRequest) codeRequest {
	t.Helper()
	p.TypedCode = true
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
func TestSignupWithATypedCode(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddInvite(accounttest.Invite{Key: testKey})

	rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true})
	if got := decode[loginResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got != (loginResponse{AccessKeyRequired: true}) {
		t.Fatalf("a new email = %d %+v, want only the key asked for", rec.Code, got)
	}
	if n := len(as.outbox.Sent()); n != 0 {
		t.Fatalf("%d emails sent before the key", n)
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true, AccessKey: "SHADE-XR2M-KEEA-XYAN"}); rec.Code != http.StatusGone {
		t.Errorf("an unknown key = %d, want 410", rec.Code)
	}

	entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: testKey})
	if rec := as.post(t, "/v2/auth/code", entered.wrong()); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a wrong code = %d, want 422", rec.Code)
	}
	rec = as.post(t, "/v2/auth/code", entered)
	if got := decode[pollResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || got.Status != pollApproved || got.SessionToken == "" || got.Account.Email != "bia@exemplo.com" {
		t.Fatalf("the right code = %d %+v", rec.Code, got)
	}
	if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusGone {
		t.Errorf("the code again = %d, want 410", rec.Code)
	}
}

func TestTheLastWrongCodeEndsTheRequest(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com"})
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
		as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true})
	}
	as.startTyped(t, loginRequest{Email: "bia@exemplo.com", AccessKey: testKey})
}

func TestWrongCodesStopAnAddress(t *testing.T) {
	as := newAccountServer(t)
	var last codeRequest
	for i := range wrongCodesPerAddress {
		if i%account.CodeAttempts == 0 {
			email := fmt.Sprintf("p%d@exemplo.com", i)
			as.store.AddAccount(account.Account{Email: email})
			last = as.startTyped(t, loginRequest{Email: email})
		}
		as.post(t, "/v2/auth/code", last.wrong())
	}
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com"})
	if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one more code from the address = %d, want 429", rec.Code)
	}
}

func TestWrongCodesStopAnEmailFromAnyAddress(t *testing.T) {
	as := newAccountServer(t)
	as.config.PanelSecret = "panel-secret-for-tests"
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	for i := range wrongCodesPerEmail / account.CodeAttempts {
		entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com"})
		for range account.CodeAttempts {
			as.serve(as.fromWorker(postRequest(t, "/v2/auth/code", entered.wrong()), fmt.Sprintf("203.0.113.%d", i)))
		}
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("another request for the email = %d, want 429", rec.Code)
	}
	as.clock.advance(wrongCodesWindow)
	as.startTyped(t, loginRequest{Email: "bia@exemplo.com"})
}

func TestARightCodeForgivesTheWrongOnes(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	for range wrongCodesPerEmail/(account.CodeAttempts-1) + 1 {
		as.wrongCodesByAddress = windowLimiter{max: wrongCodesPerAddress, window: loginWindow}
		as.loginsByEmail = windowLimiter{max: loginsPerEmail, window: loginWindow}
		entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com"})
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
		as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true})
	}
	if rec := as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", TypedCode: true}); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one more after the failures = %d, want 429", rec.Code)
	}
}

type failingMail struct{}

func (failingMail) Send(context.Context, mail.Message) error { return errors.New("timed out") }

// A v1 token gives a pass its email signs up with, also once it no longer connects.
func TestAnInvitePassStandsForTheKey(t *testing.T) {
	for name, passed := range map[string]bool{"before the cutoff": false, "after the cutoff": true} {
		t.Run(name, func(t *testing.T) {
			as := newAccountServer(t)
			if passed {
				as.legacyCutoff = as.clock.now()
			}
			as.store.AddInvite(accounttest.Invite{Key: "v1", ID: testTokenInviteID})

			rec := as.post(t, "/v2/auth/pass", invitePassRequest{Token: testToken, Email: "bia@exemplo.com"})
			if rec.Code != http.StatusOK {
				t.Fatalf("/v2/auth/pass = %d %q", rec.Code, rec.Body.String())
			}
			entered := as.startTyped(t, loginRequest{Email: "bia@exemplo.com", AccessKey: decode[invitePassResponse](t, rec.Body.Bytes()).AccessKey})
			if rec := as.post(t, "/v2/auth/code", entered); rec.Code != http.StatusOK {
				t.Errorf("signing up with the pass = %d %q", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAnInvitePassNeedsAnActiveInvite(t *testing.T) {
	as := newAccountServer(t)
	as.legacyCutoff = as.clock.now()
	const revoked = "vpn_revoked"
	as.addInvite(revoked, "65f1a2b3c4d5e6f7a8b9c0d1")
	record := as.invites.records[auth.HashToken(revoked)]
	record.Status = store.InviteRevoked
	as.invites.records[auth.HashToken(revoked)] = record

	ask := func(token string) int {
		return as.post(t, "/v2/auth/pass", invitePassRequest{Token: token, Email: "bia@exemplo.com"}).Code
	}
	if got := ask(revoked); got != http.StatusUnauthorized {
		t.Errorf("a revoked invite = %d, want 401", got)
	}
	for range maxFailures {
		ask("vpn_unknown")
	}
	if got := ask(testToken); got != http.StatusTooManyRequests {
		t.Errorf("after too many wrong tokens = %d, want 429", got)
	}
}
