//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

func TestDiscordReachesTheServerOnlyThroughTheTunnel(t *testing.T) {
	inv := createInvite(t)
	c := startClient(t, inv.Token)

	c.waitOutput(t, "token aceito pelo servidor")
	c.waitOutput(t, "conectado")
	runs := c.waitDiscordRuns(t, 1)
	if runs[0] != discordRecord(clientNetns) {
		t.Fatalf("Discord in the tunnel recorded %q, want %q", runs[0], discordRecord(clientNetns))
	}
	if peers := serverPeers(t); len(peers) != 1 {
		t.Fatalf("server peers while connected = %q, want the client's lease", peers)
	}

	c.stop(t)

	if !strings.Contains(c.out.String(), "encerrado.") {
		t.Fatalf("govpn did not say it ended:\n%s", c.out.String())
	}
	if peers := serverPeers(t); len(peers) != 0 {
		t.Fatalf("server peers after exit = %q, want the lease released", peers)
	}
	if netnsExists(clientNetns) {
		t.Fatalf("namespace %s left behind", clientNetns)
	}
	runs = c.waitDiscordRuns(t, 2)
	if want := discordRecord(""); runs[1] != want {
		t.Fatalf("Discord reopened on exit recorded %q, want %q (outside the tunnel)", runs[1], want)
	}
}

func TestRevokedInviteIsRefusedAndNothingIsLeftBehind(t *testing.T) {
	inv := createInvite(t)
	admin(t, http.MethodPost, "/admin/invites/"+inv.ID+"/revoke", nil, nil)

	c := startClient(t, inv.Token)

	if code := c.exitCode(t); code == 0 {
		t.Fatalf("govpn exited 0 with a revoked invite:\n%s", c.out.String())
	}
	if !strings.Contains(c.out.String(), "o acesso pode ter sido revogado") {
		t.Fatalf("govpn did not tell the person the access was revoked:\n%s", c.out.String())
	}
	if peers := serverPeers(t); len(peers) != 0 {
		t.Fatalf("server peers = %q, want none", peers)
	}
	if netnsExists(clientNetns) {
		t.Fatalf("namespace %s left behind", clientNetns)
	}
	if runs := c.discordRuns(t); len(runs) != 0 {
		t.Fatalf("Discord was opened %q, want untouched", runs)
	}
}
