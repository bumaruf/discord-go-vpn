//go:build e2e

package e2e

import (
	"strings"
	"testing"
)

// The harness's provisiond runs with the rooms off, as production does under ROOMS=0.
func TestRoomsOffOnTheServerEndRoomsUpWithTheReason(t *testing.T) {
	const email = "salas@e2e.test"
	login := startGovpn(t, t.TempDir(), "login", "-server", "https://"+publicAPI, "-invite", createSignupLink(t), "-nickname", "salas", email)
	login.waitOutput(t, "Mandamos um e-mail para "+email)
	confirmLogin(t, env.resend.waitEmail(t, email))
	if code := login.exitCode(t); code != 0 {
		t.Fatalf("govpn login exited %d:\n%s", code, login.out.String())
	}

	up := login.next(t, "rooms", "up")
	if code := up.exitCode(t); code == 0 {
		t.Fatalf("govpn rooms up exited 0 with the rooms off:\n%s", up.out.String())
	}
	out := up.out.String()
	if !strings.Contains(out, "as salas ainda não estão ligadas neste servidor") {
		t.Errorf("govpn rooms up did not say the rooms are off:\n%s", out)
	}
	if strings.Contains(out, "tentando de novo") {
		t.Errorf("govpn rooms up retried rooms that are off:\n%s", out)
	}
}
