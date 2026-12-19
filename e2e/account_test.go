//go:build e2e

package e2e

import (
	"encoding/json"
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

// signUpOn signs up against the front at api, which the account's later commands use too.
func signUpOn(t *testing.T, api, email string) *client {
	t.Helper()
	code := createSignupLink(t)
	nickname, _, _ := strings.Cut(email, "@")
	login := startApp(t, t.TempDir(), "login", "-server", "https://"+api, "-invite", code, "-nickname", nickname, email)

	login.waitOutput(t, "email sent to "+email)
	sent := env.resend.waitEmail(t, email)
	if !strings.Contains(sent.From, "login@e2e.test") {
		t.Errorf("email from %q, want MAIL_FROM", sent.From)
	}
	confirmLogin(t, sent)

	if code := login.exitCode(t); code != 0 {
		t.Fatalf("the login exited %d:\n%s", code, login.out.String())
	}
	if !strings.Contains(login.out.String(), "signed in as "+nickname) {
		t.Fatalf("the login did not confirm the account:\n%s", login.out.String())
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
