package account_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
)

var codePattern = regexp.MustCompile(`\b\d{6}\b`)

// start asks for a login, and returns the code the email carries.
func (f *fixture) start(t *testing.T, in account.LoginInput) (account.Started, string) {
	t.Helper()
	started, err := f.svc.StartLogin(context.Background(), in)
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	m, _ := f.outbox.Last()
	code := codePattern.FindString(m.Text)
	if code == "" || !strings.Contains(m.HTML, ">"+code+"</td>") || !strings.Contains(m.Subject, code) {
		t.Fatalf("no 6-digit code all over the email %q:\n%s", m.Subject, m.Text)
	}
	return started, code
}

// wrong is another code than the right one.
func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestSignupWithAKey(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddInvite(accounttest.Invite{Key: keyA, MaxSignups: 1})

	started, code := f.start(t, account.LoginInput{Email: " Bia@Exemplo.com ", DeviceName: "bia-desktop", AccessKey: keyA})
	if m, _ := f.outbox.Last(); m.To != "bia@exemplo.com" {
		t.Errorf("email to %q, want the normalized address", m.To)
	}
	for id, r := range f.store.Requests {
		if stored := fmt.Sprintf("%+v", r); strings.Contains(stored, code) {
			t.Errorf("request %s stores the code: %s", id, stored)
		}
	}

	res, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code)
	if err != nil || !strings.HasPrefix(res.Token, account.SessionPrefix) || res.Account.InviteID != "invite-"+keyA {
		t.Fatalf("EnterCode = %+v, %v", res, err)
	}
	if id, ok, err := f.svc.Authenticate(ctx, res.Token); !ok || err != nil || id.Account.Email != "bia@exemplo.com" || id.DeviceName != "bia-desktop" {
		t.Errorf("Authenticate = %+v, %v, %v", id, ok, err)
	}
	if _, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("the same code again = %v, want ErrRequestGone", err)
	}

	// The key allowed one signup.
	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "lucas@exemplo.com", AccessKey: keyA}); !errors.Is(err, account.ErrInvalidInvite) {
		t.Errorf("signup on a used key = %v, want ErrInvalidInvite", err)
	}
}

func TestARequestTakesFewCodes(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.start(t, account.LoginInput{Email: "bia@exemplo.com"})

	for i := range account.CodeAttempts {
		_, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, wrong(code))
		var refused *account.WrongCodeError
		if !errors.As(err, &refused) || refused.Left != account.CodeAttempts-1-i || refused.Email != "bia@exemplo.com" {
			t.Fatalf("wrong code %d = %v", i+1, err)
		}
	}
	if _, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("the right code after the last attempt = %v, want ErrRequestGone", err)
	}
}

func TestACodeExpires(t *testing.T) {
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.start(t, account.LoginInput{Email: "bia@exemplo.com"})
	f.now = f.now.Add(account.RequestTTL)
	if _, err := f.svc.EnterCode(context.Background(), started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("an expired code = %v, want ErrRequestGone", err)
	}
}

func TestACodeNeedsItsRequestSecret(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.start(t, account.LoginInput{Email: "bia@exemplo.com"})
	for range account.CodeAttempts {
		if _, err := f.svc.EnterCode(ctx, started.RequestID, "guess", code); !errors.Is(err, account.ErrRequestGone) {
			t.Fatalf("a code with another secret = %v, want ErrRequestGone", err)
		}
	}
	if _, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); err != nil {
		t.Errorf("a stranger's tries spent the person's: %v", err)
	}
}

func TestAKeyRevokedBeforeTheCodeCreatesNoAccount(t *testing.T) {
	f := newFixture(t)
	inv := f.store.AddInvite(accounttest.Invite{Key: keyA})
	started, code := f.start(t, account.LoginInput{Email: "bia@exemplo.com", AccessKey: keyA})
	inv.Revoked = true
	if _, err := f.svc.EnterCode(context.Background(), started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrInvalidInvite) {
		t.Errorf("EnterCode = %v, want ErrInvalidInvite", err)
	}
	if len(f.store.Accounts) != 0 {
		t.Errorf("accounts = %v", f.store.Accounts)
	}
}

// Two requests of one new person, or one whose session was lost: the second signs into the
// account the first made, though the key is used up.
func TestASecondRequestOfANewPersonSignsIn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	inv := f.store.AddInvite(accounttest.Invite{Key: keyA, MaxSignups: 1})
	in := account.LoginInput{Email: "bia@exemplo.com", AccessKey: keyA}
	first, firstCode := f.start(t, in)
	second, secondCode := f.start(t, in)
	if _, err := f.svc.EnterCode(ctx, first.RequestID, first.PollSecret, firstCode); err != nil {
		t.Fatal(err)
	}
	inv.Revoked = true
	if _, err := f.svc.EnterCode(ctx, second.RequestID, second.PollSecret, secondCode); err != nil {
		t.Errorf("the second request = %v, want the same account", err)
	}
	if len(f.store.Accounts) != 1 || inv.Signups != 1 {
		t.Errorf("%d accounts, %d signups; want one of each", len(f.store.Accounts), inv.Signups)
	}
}

func TestEnterCodeRefusesAnAccountSuspendedMeanwhile(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.start(t, account.LoginInput{Email: "bia@exemplo.com"})
	f.store.Accounts[a.ID].Status = account.StatusSuspended
	for i := range 2 {
		if res, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrSuspended) || res.Token != "" {
			t.Errorf("EnterCode %d = %+v, %v; want ErrSuspended and no session", i+1, res, err)
		}
	}
}
