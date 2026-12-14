//go:build e2e

package e2e

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// signUp creates an account with a signup link the way a person does, with govpn login and the
// emailed link, and returns the finished login run.
func signUp(t *testing.T, email string) *client {
	t.Helper()
	code := createSignupLink(t)
	nickname, _, _ := strings.Cut(email, "@")
	login := startGovpn(t, t.TempDir(), "login", "-server", "https://"+publicAPI, "-invite", code, "-nickname", nickname, email)

	login.waitOutput(t, "Mandamos um e-mail para "+email)
	sent := env.resend.waitEmail(t, email)
	if !strings.Contains(sent.From, "login@e2e.test") {
		t.Errorf("email from %q, want MAIL_FROM", sent.From)
	}
	confirmLogin(t, sent)

	if code := login.exitCode(t); code != 0 {
		t.Fatalf("govpn login exited %d:\n%s", code, login.out.String())
	}
	if !strings.Contains(login.out.String(), "Pronto, você entrou como "+nickname+".") {
		t.Fatalf("govpn login did not confirm the account:\n%s", login.out.String())
	}
	return login
}

// sessionToken is the account session govpn login saved, which the app lends to the service.
func (c *client) sessionToken(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.home, "config", "govpn", "session.json"))
	if err != nil {
		var files []string
		_ = filepath.WalkDir(c.home, func(path string, _ fs.DirEntry, _ error) error {
			files = append(files, path)
			return nil
		})
		t.Fatalf("%v; files under the home: %q", err, files)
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
	if code := logout.exitCode(t); code != 0 || !strings.Contains(logout.out.String(), "Você saiu da conta.") {
		t.Fatalf("govpn logout with the saved session exited %d:\n%s", code, logout.out.String())
	}
}
