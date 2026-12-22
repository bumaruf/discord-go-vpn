package account_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
)

// startTyped asks for a login whose code is typed, and returns the code the email carries.
func (f *fixture) startTyped(t *testing.T, in account.LoginInput) (account.Started, string) {
	t.Helper()
	in.TypedCode = true
	started, err := f.svc.StartLogin(context.Background(), in)
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	m, _ := f.outbox.Last()
	code := regexp.MustCompile(`\b\d{6}\b`).FindString(m.Text)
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

func TestSignupWithAKeyAndATypedCode(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddInvite(accounttest.Invite{Key: keyA, MaxSignups: 1})

	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com", DeviceName: "bia-desktop", AccessKey: keyA})
	if started.Code != "" {
		t.Errorf("whoever asked for the login got its code %q", started.Code)
	}
	if m, _ := f.outbox.Last(); strings.Contains(m.Text+m.HTML, "/auth/") {
		t.Error("the email has a page to open")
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
	if _, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("polling a used request = %v, want ErrRequestGone", err)
	}
}

func TestARequestTakesFewCodes(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com"})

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

func TestATypedCodeExpires(t *testing.T) {
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com"})
	f.now = f.now.Add(account.RequestTTL)
	if _, err := f.svc.EnterCode(context.Background(), started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("an expired code = %v, want ErrRequestGone", err)
	}
}

func TestATypedCodeNeedsItsRequestSecret(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com"})
	for range account.CodeAttempts {
		if _, err := f.svc.EnterCode(ctx, started.RequestID, "guess", code); !errors.Is(err, account.ErrRequestGone) {
			t.Fatalf("a code with another secret = %v, want ErrRequestGone", err)
		}
	}
	if _, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); err != nil {
		t.Errorf("a stranger's tries spent the person's: %v", err)
	}
}

// The code of a request for the button is shown to whoever asked for it, not proven by email.
func TestAShownCodeNeverSignsIn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "bia@exemplo.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, started.Code); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("EnterCode with the shown code = %v, want ErrRequestGone", err)
	}
}

func TestAKeyRevokedBeforeTheCodeCreatesNoAccount(t *testing.T) {
	f := newFixture(t)
	inv := f.store.AddInvite(accounttest.Invite{Key: keyA})
	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com", AccessKey: keyA})
	inv.Revoked = true
	if _, err := f.svc.EnterCode(context.Background(), started.RequestID, started.PollSecret, code); !errors.Is(err, account.ErrInvalidInvite) {
		t.Errorf("EnterCode = %v, want ErrInvalidInvite", err)
	}
	if len(f.store.Accounts) != 0 {
		t.Errorf("accounts = %v", f.store.Accounts)
	}
}

func TestAnInvitePassSignsUpOnlyItsEmail(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddInvite(accounttest.Invite{Key: "v1", ID: "65f1a2b3c4d5e6f7a8b9c0d1"})
	pass := f.svc.InvitePass("65f1a2b3c4d5e6f7a8b9c0d1", "bia@exemplo.com")

	refused := map[string]account.LoginInput{
		"another email": {Email: "rafa@exemplo.com", AccessKey: pass},
		"changed":       {Email: "bia@exemplo.com", AccessKey: strings.Replace(pass, "c0d1", "c0d2", 1)},
		"no signature":  {Email: "bia@exemplo.com", AccessKey: pass[:strings.LastIndex(pass, ".")]},
	}
	for name, in := range refused {
		if _, err := f.svc.StartLogin(ctx, in); !errors.Is(err, account.ErrInvalidInvite) {
			t.Errorf("%s: StartLogin = %v, want ErrInvalidInvite", name, err)
		}
	}

	started, code := f.startTyped(t, account.LoginInput{Email: "bia@exemplo.com", AccessKey: pass})
	if res, err := f.svc.EnterCode(ctx, started.RequestID, started.PollSecret, code); err != nil || res.Account.InviteID != "65f1a2b3c4d5e6f7a8b9c0d1" {
		t.Errorf("EnterCode = %+v, %v", res, err)
	}

	late := f.svc.InvitePass("65f1a2b3c4d5e6f7a8b9c0d1", "caio@exemplo.com")
	f.now = f.now.Add(account.RequestTTL + time.Second)
	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "caio@exemplo.com", AccessKey: late}); !errors.Is(err, account.ErrInvalidInvite) {
		t.Errorf("an expired pass = %v, want ErrInvalidInvite", err)
	}
}

// Two requests of one new person, or one whose session was lost: the second signs into the
// account the first made, though the key is used up.
func TestASecondRequestOfANewPersonSignsIn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	inv := f.store.AddInvite(accounttest.Invite{Key: keyA, MaxSignups: 1})
	in := account.LoginInput{Email: "bia@exemplo.com", AccessKey: keyA}
	first, firstCode := f.startTyped(t, in)
	second, secondCode := f.startTyped(t, in)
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
