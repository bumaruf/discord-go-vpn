//go:build e2e

package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestSignupByEmailLink(t *testing.T) {
	code := createSignupLink(t)
	const email = "pessoa@e2e.test"

	login := startGovpn(t, t.TempDir(), "login", "-server", "https://"+publicAPI, "-invite", code, "-nickname", "pessoa", email)

	login.waitOutput(t, "Mandamos um e-mail para "+email)
	sent := env.resend.waitEmail(t, email)
	if !strings.Contains(sent.From, "login@e2e.test") {
		t.Errorf("email from %q, want MAIL_FROM", sent.From)
	}
	confirmLogin(t, sent)

	if code := login.exitCode(t); code != 0 {
		t.Fatalf("govpn login exited %d:\n%s", code, login.out.String())
	}
	if !strings.Contains(login.out.String(), "Pronto, você entrou como pessoa.") {
		t.Fatalf("govpn login did not confirm the account:\n%s", login.out.String())
	}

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
