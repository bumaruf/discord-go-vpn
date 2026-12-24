package account_test

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail/mailtest"
)

// Keys with a right check character.
const (
	keyA       = "SHADE-AAAA-AAAA-AAAA"
	keyOld     = "SHADE-RE5T-SMNJ-H8QB"
	keyLate    = "SHADE-XR2M-KEEA-XYAN"
	keyUnknown = "SHADE-NMEZ-RXQE-KGXG"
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

// logIn asks for a login and enters its code.
func (f *fixture) logIn(t *testing.T, in account.LoginInput) (account.NewSession, error) {
	t.Helper()
	started, code := f.start(t, in)
	return f.svc.EnterCode(context.Background(), started.RequestID, started.PollSecret, code)
}

// sessionFor logs an existing account in by email and returns its session token.
func (f *fixture) sessionFor(t *testing.T, email string) string {
	t.Helper()
	res, err := f.logIn(t, account.LoginInput{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	return res.Token
}

func TestLoginExistingAccount(t *testing.T) {
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})

	res, err := f.logIn(t, account.LoginInput{Email: "otavio@exemplo.com", DeviceName: "pc"})
	if err != nil || res.Account.Nickname != "otavio" {
		t.Fatalf("login = %+v, %v", res, err)
	}
}

func TestStartLoginRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.store.AddAccount(account.Account{Email: "rafa@exemplo.com", Status: account.StatusSuspended})
	f.store.AddInvite(accounttest.Invite{Key: keyOld, Revoked: true})
	f.store.AddInvite(accounttest.Invite{Key: keyLate, ExpiresAt: f.now.Add(-time.Minute)})
	f.store.AddInvite(accounttest.Invite{Key: keyA})

	cases := []struct {
		name string
		in   account.LoginInput
		want error
	}{
		{"bad email", account.LoginInput{Email: "not an email"}, account.ErrInvalidEmail},
		{"display name", account.LoginInput{Email: "Bia <bia@exemplo.com>"}, account.ErrInvalidEmail},
		{"no account, no invite", account.LoginInput{Email: "new@exemplo.com"}, account.ErrNoAccount},
		{"suspended", account.LoginInput{Email: "rafa@exemplo.com"}, account.ErrSuspended},
		{"revoked invite", account.LoginInput{Email: "new@exemplo.com", AccessKey: keyOld, Nickname: "nn"}, account.ErrInvalidInvite},
		{"expired invite", account.LoginInput{Email: "new@exemplo.com", AccessKey: keyLate, Nickname: "nn"}, account.ErrInvalidInvite},
		{"unknown invite", account.LoginInput{Email: "new@exemplo.com", AccessKey: keyUnknown, Nickname: "nn"}, account.ErrInvalidInvite},
		{"a nickname without a room name", account.LoginInput{Email: "new@exemplo.com", AccessKey: keyA, Nickname: "!!"}, account.ErrInvalidNickname},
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

func TestAdminSignsUpWithoutInviteOrNickname(t *testing.T) {
	f := newFixture(t, "Admin@Exemplo.com")

	res, err := f.logIn(t, account.LoginInput{Email: "admin@exemplo.com"})
	if err != nil || res.Account.Role != account.RoleAdmin || res.Account.Nickname != "" {
		t.Fatalf("login = %+v, %v", res, err)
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

func TestAuthenticateDatabaseDown(t *testing.T) {
	f := newFixture(t)
	f.store.Err = errors.New("atlas down")
	if _, ok, err := f.svc.Authenticate(context.Background(), account.SessionPrefix+"x"); ok || err == nil {
		t.Errorf("Authenticate with the database down = %v, %v; want an error", ok, err)
	}
	if _, ok, err := f.svc.Authenticate(context.Background(), "x"); ok || err != nil {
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
			f.store.AddInvite(accounttest.Invite{Key: keyA})
			res, err := f.logIn(t, account.LoginInput{Email: email, AccessKey: keyA, Nickname: typed})
			if err != nil || res.Account.Nickname != want {
				t.Errorf("%s typing %q got the nickname %q, %v; want %q", email, typed, res.Account.Nickname, err, want)
			}
		}
		f := newFixture(t, "admin@exemplo.com")
		f.store.AddInvite(accounttest.Invite{Key: keyA})
		if _, err := f.svc.StartLogin(ctx, account.LoginInput{Email: email, AccessKey: keyA, Nickname: "!!"}); !errors.Is(err, account.ErrInvalidNickname) {
			t.Errorf("%s with a bad nickname: StartLogin = %v, want ErrInvalidNickname", email, err)
		}
	}
}
