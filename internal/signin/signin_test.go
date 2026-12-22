package signin_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
	"github.com/bumaruf/discord-go-vpn/internal/signin"
	"github.com/bumaruf/discord-go-vpn/internal/signin/signintest"
)

const (
	email = "bia@exemplo.com"
	key   = "SHADE-RE5T-SMNJ-H8QB"
)

func start(t *testing.T, form signin.Form, saved signin.Pass) *signin.Login {
	t.Helper()
	l, err := signin.Start(context.Background(), form, saved)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAnAccountNeedsOnlyTheEmailAndTheCode(t *testing.T) {
	srv := signintest.New(t)
	srv.Accounts = []string{email}
	saved := func(context.Context, string) (string, error) {
		t.Error("the v1 token was used for an email with account")
		return "", nil
	}
	l := start(t, signin.Form{Server: srv.URL, Email: " " + email + " ", Device: "pc"}, saved)
	if l.KeyRequired || l.Email != email || l.ExpiresAt == "" {
		t.Fatalf("Start = %+v", l)
	}
	if got := srv.Asked()[0]; got["typed_code"] != true || got["device_name"] != "pc" {
		t.Errorf("asked %v, want a code to type", got)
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
	if l := start(t, form, nil); !l.KeyRequired || l.KeyProblem != nil {
		t.Fatalf("Start = %+v, want the key asked for", l)
	}
	form.Key = "Você foi convidado para o Shade.\n3. Cole esta chave de acesso:\n\n" + strings.ToLower(key)
	if l := start(t, form, nil); l.KeyRequired {
		t.Fatalf("Start with the message = %+v", l)
	}
	if got := srv.Asked()[1]["access_key"]; got != key {
		t.Errorf("sent the key %q, want %q", got, key)
	}

	form.Key = "SHADE-RE5T-SMNJ-H8QA"
	if _, err := signin.Start(context.Background(), form, nil); err == nil || !strings.Contains(err.Error(), "digitação") {
		t.Errorf("a key with a typo = %v", err)
	}
	if n := len(srv.Asked()); n != 2 {
		t.Errorf("the typo reached the server: %d logins asked", n)
	}
}

func tokenOf(p *profiletest.Provisiond) connectiontoken.Token {
	return connectiontoken.Token{Server: p.URL, Fingerprint: p.Fingerprint(), Invite: "vpn_secret"}
}

func TestAV1TokenStandsForTheKeyWithoutLeavingItsServer(t *testing.T) {
	own := profiletest.NewProvisiond(t)
	srv := signintest.New(t)
	srv.Keys = []string{profiletest.PassKey(email)}
	form := signin.Form{Server: srv.URL, Email: email}

	t.Run("found by itself", func(t *testing.T) {
		if l := start(t, form, signin.PassFor(tokenOf(own))); l.KeyRequired {
			t.Fatalf("Start = %+v, want the code on its way", l)
		}
	})
	t.Run("pasted", func(t *testing.T) {
		pasted := form
		pasted.Key = "seu token: " + tokenOf(own).String()
		if l := start(t, pasted, nil); l.KeyRequired {
			t.Fatalf("Start = %+v, want the code on its way", l)
		}
	})

	for _, asked := range srv.Asked() {
		for name, value := range asked {
			if s, _ := value.(string); strings.Contains(s, "vpn_secret") || strings.Contains(s, "dgv1_") {
				t.Errorf("the typed server got the token in %s: %q", name, s)
			}
		}
	}
	if calls := own.Calls("/v2/auth/pass"); len(calls) != 2 || calls[0]["token"] != "vpn_secret" || calls[0]["email"] != email {
		t.Errorf("the token's server got %v", calls)
	}
}

func TestATokenGoesToNoServerWithAnotherCertificate(t *testing.T) {
	own, impostor := profiletest.NewProvisiond(t), signintest.New(t)
	token := tokenOf(own)
	// The same test certificate serves every httptest server: another pin stands for another server.
	token.Fingerprint = strings.Repeat("A", 43) + "="
	l := start(t, signin.Form{Server: impostor.URL, Email: email}, signin.PassFor(token))
	if !l.KeyRequired || l.KeyProblem == nil {
		t.Fatalf("Start = %+v, want the key asked for", l)
	}
	if calls := own.Calls("/v2/auth/pass"); len(calls) != 0 {
		t.Errorf("the token went to a server with another certificate: %v", calls)
	}
}

func TestARefusedV1TokenAsksForAKeyAndSaysWhy(t *testing.T) {
	own := profiletest.NewProvisiond(t)
	own.PassStatus = http.StatusUnauthorized
	srv := signintest.New(t)
	l := start(t, signin.Form{Server: srv.URL, Email: email}, signin.PassFor(tokenOf(own)))
	var refusal *apiclient.Error
	if !l.KeyRequired || !errors.As(l.KeyProblem, &refusal) {
		t.Fatalf("Start = %+v, want the key asked for and why", l)
	}
}
