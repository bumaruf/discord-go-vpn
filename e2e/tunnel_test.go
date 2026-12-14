//go:build e2e

package e2e

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestDiscordReachesTheServerOnlyThroughTheTunnel(t *testing.T) {
	inv := createInvite(t)
	c := startClient(t, inv.Token)

	c.waitOutput(t, "token aceito pelo servidor")
	c.waitOutput(t, "conectado")
	inside := c.waitDiscordRuns(t, 1)[0]
	if inside.ns != clientNetns {
		t.Fatalf("Discord opened in namespace %q, want %q", inside.ns, clientNetns)
	}
	lease, err := netip.ParseAddr(inside.source)
	if err != nil || lease == netip.MustParseAddr(serverAddr) || !serverSubnet.Contains(lease) {
		t.Fatalf("the gateway saw Discord come from %q, want a lease address in %s", inside.source, serverSubnet)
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
	if inside.alive() {
		t.Fatal("the Discord inside the tunnel is still running after exit")
	}
	outside := c.waitDiscordRuns(t, 2)[1]
	if outside.ns != "" || outside.source != serverAddr {
		t.Fatalf("Discord reopened on exit in namespace %q, seen from %q; want the host's network", outside.ns, outside.source)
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
		t.Fatalf("Discord was opened %+v, want untouched", runs)
	}
}
