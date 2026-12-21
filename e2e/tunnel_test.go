//go:build e2e

package e2e

import (
	"os"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// TestDiscordReachesTheServerOnlyThroughTheTunnel is the app turning Discord's tunnel on and off
// through the service, with the account it lends.
func TestDiscordReachesTheServerOnlyThroughTheTunnel(t *testing.T) {
	session := signUp(t, "conta@e2e.test").sessionToken(t)
	s := startService(t)
	app := dialService(t)

	app.send(t, control.Request{Op: control.OpConnect, Account: lent(session)})
	app.waitEvent(t, "a healthy tunnel with Discord in it", connected)
	inside := s.discord.waitRuns(t, 1)[0]
	assertTunneled(t, inside)
	if peers := serverPeers(t); len(peers) != 1 {
		t.Fatalf("server peers while connected = %q, want the account's lease", peers)
	}

	app.send(t, control.Request{Op: control.OpDisconnect})

	if err := waitFor(func() bool { return len(serverPeers(t)) == 0 && !netnsExists(clientNetns) }); err != nil {
		t.Fatalf("after disconnect: server peers %q, namespace left: %v", serverPeers(t), netnsExists(clientNetns))
	}
	if err := waitFor(func() bool { return !inside.alive() }); err != nil {
		t.Fatal("the Discord inside the tunnel is still running after disconnect")
	}
	assertOutside(t, s.discord.waitRuns(t, 2)[1])
}

// TestAV1TokenAloneLeasesNothing is a v1 token saved for the service, its
// invite still valid, and nobody signed in: the start ends asking for the account, without
// leasing or touching Discord, and the token stays for the app's notice.
func TestAV1TokenAloneLeasesNothing(t *testing.T) {
	inv := createInvite(t)
	s := startService(t)
	saved := s.saveToken(t, inv.Token)

	app := dialService(t)
	app.send(t, control.Request{Op: control.OpConnect})
	ended := app.waitEvent(t, "the start ending with the reason", func(e control.Event) bool {
		return e.Session != nil && e.Session.Error != ""
	})
	if !strings.Contains(ended.Session.Error, "entre na sua conta para ligar o túnel do Discord") {
		t.Errorf("the start failed with %q, want it to ask for the account", ended.Session.Error)
	}
	if _, err := os.Stat(saved); err != nil {
		t.Errorf("the saved token is gone: %v", err)
	}
	if peers := serverPeers(t); len(peers) != 0 {
		t.Fatalf("server peers = %q, want none", peers)
	}
	if netnsExists(clientNetns) {
		t.Fatalf("namespace %s left behind", clientNetns)
	}
	if runs := s.discord.runs(t); len(runs) != 0 {
		t.Fatalf("Discord was opened %+v, want untouched", runs)
	}
}
