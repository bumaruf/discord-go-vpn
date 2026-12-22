//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// signUp creates an account with a signup link the way a person does, in the app and with the
// emailed link, and returns the finished login.
func signUp(t *testing.T, email string) *client {
	t.Helper()
	return signUpOn(t, publicAPI, email)
}

// signUpOn signs up against the front at api, which the account's later commands use too, and
// answers the nickname the window asks for next: the email's part before the @.
func signUpOn(t *testing.T, api, email string) *client {
	t.Helper()
	login := newAccount(t, api, email)
	nickname, _, _ := strings.Cut(email, "@")
	rename := login.next(t, "rename", nickname)
	if code := rename.exitCode(t); code != 0 {
		t.Fatalf("choosing the nickname exited %d:\n%s", code, rename.out.String())
	}
	return login
}

// newAccount signs up and leaves the account without a nickname.
func newAccount(t *testing.T, api, email string) *client {
	t.Helper()
	return logIn(t, api, email, "", "-invite", createSignupLink(t))
}

// logIn signs in on a PC of its own, and checks the nickname the account comes with.
func logIn(t *testing.T, api, email, nickname string, args ...string) *client {
	t.Helper()
	args = append(append([]string{"login", "-server", "https://" + api}, args...), email)
	login := startApp(t, t.TempDir(), args...)

	login.waitOutput(t, "email sent to "+email)
	sent := env.resend.waitEmail(t, email)
	if !strings.Contains(sent.From, "login@e2e.test") {
		t.Errorf("email from %q, want MAIL_FROM", sent.From)
	}
	confirmLogin(t, sent)

	if code := login.exitCode(t); code != 0 {
		t.Fatalf("the login exited %d:\n%s", code, login.out.String())
	}
	if want := fmt.Sprintf("signed in as %s, nickname %q", email, nickname); !strings.Contains(login.out.String(), want) {
		t.Fatalf("the login did not print %q:\n%s", want, login.out.String())
	}
	return login
}

// sessionToken is the account session the login saved, which the app lends to the service.
func (c *client) sessionToken(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(c.sessionFile())
	if err != nil {
		t.Fatal(err)
	}
	var s struct{ Token string }
	if err := json.Unmarshal(raw, &s); err != nil || s.Token == "" {
		t.Fatalf("session.json %q: %v", raw, err)
	}
	return s.Token
}

func TestSignupByEmailLink(t *testing.T) {
	const email = "pessoa@e2e.test"
	login := signUp(t, email)

	var list struct {
		Accounts []struct{ Email, Nickname, Status string }
	}
	admin(t, http.MethodGet, "/admin/accounts", nil, &list)
	if !slices.ContainsFunc(list.Accounts, func(a struct{ Email, Nickname, Status string }) bool {
		return a.Email == email && a.Nickname == "pessoa" && a.Status == "active"
	}) {
		t.Fatalf("the panel lists no active account for %s: %+v", email, list.Accounts)
	}

	logout := login.next(t, "logout")
	if code := logout.exitCode(t); code != 0 {
		t.Fatalf("the logout exited %d:\n%s", code, logout.out.String())
	}
	if _, err := os.Stat(login.sessionFile()); !os.IsNotExist(err) {
		t.Fatalf("the session outlived the logout: %v", err)
	}
}

func (c *client) sessionFile() string {
	return filepath.Join(configHome(c.home), "shade", "session.json")
}
