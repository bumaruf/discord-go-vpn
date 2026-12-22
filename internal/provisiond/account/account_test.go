package account_test

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail/mailtest"
)

type fixture struct {
	svc    *account.Service
	store  *accounttest.Store
	outbox *mailtest.Outbox
	now    time.Time
}

func newFixture(t *testing.T, admins ...string) *fixture {
	t.Helper()
	f := &fixture{store: accounttest.New(), outbox: &mailtest.Outbox{}, now: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)}
	f.svc = account.New(account.Options{
		Store:       f.store,
		Mail:        f.outbox,
		Now:         func() time.Time { return f.now },
		Random:      rand.Reader,
		AppURL:      "https://vpn.example.com/",
		AdminEmails: admins,
	})
	return f
}

var linkPattern = regexp.MustCompile(`https://vpn\.example\.com/auth/([A-Za-z0-9_-]+)`)

// link returns the token of the last email's button.
func (f *fixture) link(t *testing.T) string {
	t.Helper()
	m, ok := f.outbox.Last()
	if !ok {
		t.Fatal("no email sent")
	}
	match := linkPattern.FindStringSubmatch(m.Text)
	if match == nil {
		t.Fatalf("no link in the email:\n%s", m.Text)
	}
	return match[1]
}

// sessionFor logs an existing account in by email and returns its session token.
func (f *fixture) sessionFor(t *testing.T, email string) string {
	t.Helper()
	ctx := context.Background()
	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Confirm(ctx, f.link(t)); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret)
	if err != nil {
		t.Fatal(err)
	}
	return res.Token
}

func TestSignupThroughInvite(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddInvite(accounttest.Invite{Code: "abc123", MaxSignups: 1})

	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: " Bia@Exemplo.com ", DeviceName: "bia-desktop", InviteCode: "abc123", Nickname: "bia"})
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	if !regexp.MustCompile(`^\d{4}$`).MatchString(started.Code) {
		t.Errorf("code = %q, want 4 digits", started.Code)
	}
	m, _ := f.outbox.Last()
	if m.To != "bia@exemplo.com" || !strings.Contains(m.Subject, started.Code) {
		t.Errorf("email to %q with subject %q, want the normalized address and the code", m.To, m.Subject)
	}
	if !strings.Contains(m.Text, "Criar sua conta no Shade") || !strings.Contains(m.HTML, ">Shade</td>") {
		t.Errorf("the signup email does not carry the Shade name:\n%s", m.Text)
	}

	if res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret); err != nil || res.Token != "" {
		t.Fatalf("Poll before confirming = %+v, %v; want pending", res, err)
	}

	token := f.link(t)
	info, err := f.svc.Link(ctx, token)
	if err != nil || info.Code != started.Code || !info.Signup || info.DeviceName != "bia-desktop" {
		t.Fatalf("Link = %+v, %v", info, err)
	}
	if err := f.svc.Confirm(ctx, token); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if err := f.svc.Confirm(ctx, token); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("second Confirm = %v, want ErrRequestGone", err)
	}

	res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret)
	if err != nil || !strings.HasPrefix(res.Token, account.SessionPrefix) {
		t.Fatalf("Poll after confirming = %+v, %v", res, err)
	}
	if res.Account.Nickname != "bia" || res.Account.Role != account.RoleUser || res.Account.InviteID != "invite-abc123" {
		t.Errorf("account = %+v", res.Account)
	}
	if _, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("second Poll = %v, want ErrRequestGone: the session is handed out once", err)
	}

	id, ok, err := f.svc.Authenticate(ctx, res.Token)
	if err != nil || !ok || id.Account.Email != "bia@exemplo.com" || id.DeviceName != "bia-desktop" {
		t.Fatalf("Authenticate = %+v, %v, %v", id, ok, err)
	}

	// The invite allowed one signup.
	_, err = f.svc.StartLogin(ctx, account.LoginInput{Email: "lucas@exemplo.com", InviteCode: "abc123", Nickname: "lucas"})
	if !errors.Is(err, account.ErrInvalidInvite) {
		t.Errorf("signup on a used invite = %v, want ErrInvalidInvite", err)
	}
}

func TestLoginExistingAccount(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})

	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "otavio@exemplo.com", DeviceName: "pc"})
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	if err := f.svc.Confirm(ctx, f.link(t)); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret)
	if err != nil || res.Account.Nickname != "otavio" {
		t.Fatalf("Poll = %+v, %v", res, err)
	}
}

func TestStartLoginRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "rafa@exemplo.com", Status: account.StatusSuspended})
	f.store.AddInvite(accounttest.Invite{Code: "old", Revoked: true})
	f.store.AddInvite(accounttest.Invite{Code: "late", ExpiresAt: f.now.Add(-time.Minute)})
	f.store.AddInvite(accounttest.Invite{Code: "ok"})

	cases := []struct {
		name string
		in   account.LoginInput
		want error
	}{
		{"bad email", account.LoginInput{Email: "not an email"}, account.ErrInvalidEmail},
		{"display name", account.LoginInput{Email: "Bia <bia@exemplo.com>"}, account.ErrInvalidEmail},
		{"no account, no invite", account.LoginInput{Email: "new@exemplo.com"}, account.ErrNoAccount},
		{"suspended", account.LoginInput{Email: "rafa@exemplo.com"}, account.ErrSuspended},
		{"revoked invite", account.LoginInput{Email: "new@exemplo.com", InviteCode: "old", Nickname: "nn"}, account.ErrInvalidInvite},
		{"expired invite", account.LoginInput{Email: "new@exemplo.com", InviteCode: "late", Nickname: "nn"}, account.ErrInvalidInvite},
		{"unknown invite", account.LoginInput{Email: "new@exemplo.com", InviteCode: "nope", Nickname: "nn"}, account.ErrInvalidInvite},
		{"a nickname without a room name", account.LoginInput{Email: "new@exemplo.com", InviteCode: "ok", Nickname: "!!"}, account.ErrInvalidNickname},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.svc.StartLogin(ctx, c.in); !errors.Is(err, c.want) {
				t.Errorf("StartLogin = %v, want %v", err, c.want)
			}
		})
	}
	if n := len(f.outbox.Sent()); n != 0 {
		t.Errorf("%d emails sent for refused logins", n)
	}
}

func TestBetaLetsOnlyItsEmailsIn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, "admin@exemplo.com")
	f.svc = account.New(account.Options{
		Store:       f.store,
		Mail:        f.outbox,
		Now:         func() time.Time { return f.now },
		Random:      rand.Reader,
		AppURL:      "https://vpn.example.com/",
		AdminEmails: []string{"admin@exemplo.com"},
		BetaEmails:  []string{" Bia@Exemplo.com "},
	})
	f.store.AddAccount(account.Account{Email: "rafa@exemplo.com", Status: account.StatusActive})
	f.store.AddInvite(accounttest.Invite{Code: "ok"})

	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "rafa@exemplo.com"}); !errors.Is(err, account.ErrNotInBeta) {
		t.Errorf("an account outside the beta: StartLogin = %v, want ErrNotInBeta", err)
	}
	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "new@exemplo.com", InviteCode: "ok", Nickname: "nn"}); !errors.Is(err, account.ErrNotInBeta) {
		t.Errorf("a signup outside the beta: StartLogin = %v, want ErrNotInBeta", err)
	}
	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "bia@exemplo.com", InviteCode: "ok", Nickname: "bia"}); err != nil {
		t.Errorf("a beta email: StartLogin = %v", err)
	}
	if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "admin@exemplo.com"}); err != nil {
		t.Errorf("an admin email: StartLogin = %v", err)
	}
}

func TestAdminSignsUpWithoutInviteOrNickname(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, "Admin@Exemplo.com")

	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "admin@exemplo.com"})
	if err != nil {
		t.Fatalf("StartLogin: %v", err)
	}
	if err := f.svc.Confirm(ctx, f.link(t)); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret)
	if err != nil || res.Account.Role != account.RoleAdmin || res.Account.Nickname != "" {
		t.Fatalf("Poll = %+v, %v", res, err)
	}
}

func TestRequestExpires(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})

	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "bia@exemplo.com"})
	if err != nil {
		t.Fatal(err)
	}
	token := f.link(t)
	f.now = f.now.Add(account.RequestTTL)

	if err := f.svc.Confirm(ctx, token); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("Confirm after expiry = %v, want ErrRequestGone", err)
	}
	if _, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("Poll after expiry = %v, want ErrRequestGone", err)
	}
}

func TestPollRejectsWrongSecret(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "bia@exemplo.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Poll(ctx, started.RequestID, "guess"); !errors.Is(err, account.ErrRequestGone) {
		t.Errorf("Poll with a wrong secret = %v, want ErrRequestGone", err)
	}
}

func TestLogoutAndSuspension(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})

	token := f.sessionFor(t, "bia@exemplo.com")
	if err := f.svc.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.svc.Authenticate(ctx, token); ok {
		t.Error("session works after logout")
	}

	token = f.sessionFor(t, "bia@exemplo.com")
	if _, ok, _ := f.svc.Authenticate(ctx, token); !ok {
		t.Fatal("fresh session refused")
	}
	f.store.Accounts[a.ID].Status = account.StatusSuspended
	f.svc.InvalidateAccount(a.ID)
	if _, ok, err := f.svc.Authenticate(ctx, token); ok || !errors.Is(err, account.ErrSuspended) {
		t.Errorf("Authenticate of a suspended account = %v, %v; want ErrSuspended", ok, err)
	}
}

func TestPollRefusesAnAccountSuspendedAfterTheLink(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: "bia@exemplo.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Confirm(ctx, f.link(t)); err != nil {
		t.Fatal(err)
	}
	f.store.Accounts[a.ID].Status = account.StatusSuspended

	// The client polls again after any answer but a 410, so the second poll must say it too.
	for i := range 2 {
		if res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret); !errors.Is(err, account.ErrSuspended) || res.Token != "" {
			t.Errorf("Poll %d = %+v, %v; want ErrSuspended and no session", i+1, res, err)
		}
	}
}

func TestAuthenticateDatabaseDown(t *testing.T) {
	f := newFixture(t)
	f.store.Err = errors.New("atlas down")
	if _, ok, err := f.svc.Authenticate(context.Background(), account.SessionPrefix+"x"); ok || err == nil {
		t.Errorf("Authenticate with the database down = %v, %v; want an error", ok, err)
	}
	if _, ok, err := f.svc.Authenticate(context.Background(), "dgv1_x"); ok || err != nil {
		t.Errorf("Authenticate of a non-session token = %v, %v; want a plain refusal", ok, err)
	}
}

func TestCleanNickname(t *testing.T) {
	for raw, want := range map[string]bool{"bia": true, " otavio ": true, "a": false, "nome\x00": false, strings.Repeat("x", 25): false, "joão": true} {
		if _, ok := account.CleanNickname(raw); ok != want {
			t.Errorf("CleanNickname(%q) ok = %v, want %v", raw, ok, want)
		}
	}
}

func TestSetNickname(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := f.sessionFor(t, "bia@exemplo.com")
	if _, ok, err := f.svc.Authenticate(ctx, token); !ok {
		t.Fatal(err)
	}

	changed, err := f.svc.SetNickname(ctx, a, "  Bia Souza ")
	if err != nil || changed.Nickname != "Bia Souza" || changed.ID != a.ID {
		t.Fatalf("SetNickname = %+v, %v", changed, err)
	}
	if id, _, _ := f.svc.Authenticate(ctx, token); id.Account.Nickname != "Bia Souza" {
		t.Errorf("the session still answers for %q", id.Account.Nickname)
	}

	for _, refused := range []string{"", " b ", "abcdefghijklmnopqrstuvwxy", "bi\na", "!!", "日本"} {
		if _, err := f.svc.SetNickname(ctx, a, refused); !errors.Is(err, account.ErrInvalidNickname) {
			t.Errorf("SetNickname(%q) = %v, want ErrInvalidNickname", refused, err)
		}
	}
	if got := f.store.Accounts[a.ID].Nickname; got != "Bia Souza" {
		t.Errorf("stored nickname = %q after the refusals", got)
	}
}

// overtakenStore changes the nickname right after a lookup read the old one.
type overtakenStore struct {
	*accounttest.Store
	overtake func()
}

func (s *overtakenStore) FindAccount(ctx context.Context, id string) (*account.Account, error) {
	a, err := s.Store.FindAccount(ctx, id)
	if overtake := s.overtake; overtake != nil {
		s.overtake = nil
		overtake()
	}
	return a, err
}

func TestALookupOvertakenByANewNicknameIsNotCached(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := f.sessionFor(t, "bia@exemplo.com")
	st := &overtakenStore{Store: f.store}
	svc := account.New(account.Options{Store: st, Now: func() time.Time { return f.now }, Random: rand.Reader})
	st.overtake = func() {
		if _, err := svc.SetNickname(ctx, a, "Bia Souza"); err != nil {
			t.Error(err)
		}
	}
	_, _, _ = svc.Authenticate(ctx, token)
	if id, _, _ := svc.Authenticate(ctx, token); id.Account.Nickname != "Bia Souza" {
		t.Errorf("the session answers for %q", id.Account.Nickname)
	}
}

func TestSignupKeepsOnlyAChosenNickname(t *testing.T) {
	ctx := context.Background()
	for _, email := range []string{"new@exemplo.com", "admin@exemplo.com"} {
		for typed, want := range map[string]string{"": "", "  ": "", " Bia ": "Bia"} {
			f := newFixture(t, "admin@exemplo.com")
			f.store.AddInvite(accounttest.Invite{Code: "ok"})
			started, err := f.svc.StartLogin(ctx, account.LoginInput{Email: email, InviteCode: "ok", Nickname: typed})
			if err != nil {
				t.Fatalf("%s typing %q: StartLogin = %v", email, typed, err)
			}
			if err := f.svc.Confirm(ctx, f.link(t)); err != nil {
				t.Fatal(err)
			}
			res, err := f.svc.Poll(ctx, started.RequestID, started.PollSecret)
			if err != nil || res.Account.Nickname != want {
				t.Errorf("%s typing %q got the nickname %q, %v; want %q", email, typed, res.Account.Nickname, err, want)
			}
		}
		f := newFixture(t, "admin@exemplo.com")
		f.store.AddInvite(accounttest.Invite{Code: "ok"})
		if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: email, InviteCode: "ok", Nickname: "!!"}); !errors.Is(err, account.ErrInvalidNickname) {
			t.Errorf("%s with a bad nickname: StartLogin = %v, want ErrInvalidNickname", email, err)
		}
	}
}
