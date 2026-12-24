package signin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/signin"
	"github.com/bumaruf/discord-go-vpn/internal/signin/signintest"
)

const (
	email = "bia@exemplo.com"
	key   = "SHADE-RE5T-SMNJ-H8QB"
)

func start(t *testing.T, form signin.Form) *signin.Login {
	t.Helper()
	l, err := signin.Start(context.Background(), form)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAnAccountNeedsOnlyTheEmailAndTheCode(t *testing.T) {
	srv := signintest.New(t)
	srv.Accounts = []string{email}
	l := start(t, signin.Form{Server: srv.URL, Email: " " + email + " ", Device: "pc"})
	if l.KeyRequired || l.Email != email || l.ExpiresAt == "" {
		t.Fatalf("Start = %+v", l)
	}
	if got := srv.Asked()[0]; got["device_name"] != "pc" {
		t.Errorf("asked %v, want the device named", got)
	}

	if _, over, err := l.EnterCode(context.Background(), "000000"); err == nil || over {
		t.Errorf("a wrong code = over %v, %v; want another try", over, err)
	}
	sess, _, err := l.EnterCode(context.Background(), signintest.Code)
	if err != nil || sess.Token != "gvs_ok" || sess.Server != srv.URL || sess.Account.Email != email {
		t.Fatalf("EnterCode = %+v, %v", sess, err)
	}
	if _, over, err := l.EnterCode(context.Background(), signintest.Code); err == nil || !over {
		t.Errorf("the code again = over %v, %v; want the login over", over, err)
	}
}

func TestANewEmailIsAskedForTheKey(t *testing.T) {
	srv := signintest.New(t)
	srv.Keys = []string{key}
	form := signin.Form{Server: srv.URL, Email: email}
	if l := start(t, form); !l.KeyRequired {
		t.Fatalf("Start = %+v, want the key asked for", l)
	}
	form.Key = "Você foi convidado para o Shade.\n3. Cole esta chave de acesso:\n\n" + strings.ToLower(key)
	if l := start(t, form); l.KeyRequired {
		t.Fatalf("Start with the message = %+v", l)
	}
	if got := srv.Asked()[1]["access_key"]; got != key {
		t.Errorf("sent the key %q, want %q", got, key)
	}

	form.Key = "SHADE-RE5T-SMNJ-H8QA"
	if _, err := signin.Start(context.Background(), form); err == nil || !strings.Contains(err.Error(), "digitação") {
		t.Errorf("a key with a typo = %v", err)
	}
	if n := len(srv.Asked()); n != 2 {
		t.Errorf("the typo reached the server: %d logins asked", n)
	}
}
