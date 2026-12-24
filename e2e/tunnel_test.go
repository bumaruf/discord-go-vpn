//go:build e2e

package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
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
	assertDeviceVersion(t, "conta", update.Version)

	app.send(t, control.Request{Op: control.OpDisconnect})

	if err := waitFor(func() bool { return len(serverPeers(t)) == 0 && !netnsExists(clientNetns) }); err != nil {
		t.Fatalf("after disconnect: server peers %q, namespace left: %v", serverPeers(t), netnsExists(clientNetns))
	}
	if err := waitFor(func() bool { return !inside.alive() }); err != nil {
		t.Fatal("the Discord inside the tunnel is still running after disconnect")
	}
	assertOutside(t, s.discord.waitRuns(t, 2)[1])
}

// assertDeviceVersion checks the version the panel gets for the account's only device.
func assertDeviceVersion(t *testing.T, nickname, want string) {
	t.Helper()
	var list struct {
		Devices []struct {
			AccountID  string `json:"account_id"`
			AppVersion string `json:"app_version"`
		}
		AccountLabels map[string]string `json:"account_labels"`
	}
	admin(t, http.MethodGet, "/admin/devices", nil, &list)
	var versions []string
	for _, d := range list.Devices {
		if list.AccountLabels[d.AccountID] == nickname {
			versions = append(versions, d.AppVersion)
		}
	}
	if !slices.Equal(versions, []string{want}) {
		t.Errorf("app versions of %s's devices = %q, want only %q", nickname, versions, want)
	}
}

// Nobody signed in: the start ends asking for the account, without leasing or touching Discord.
func TestAStartWithoutAnAccountLeasesNothing(t *testing.T) {
	s := startService(t)

	app := dialService(t)
	app.send(t, control.Request{Op: control.OpConnect})
	ended := app.waitEvent(t, "the start ending with the reason", func(e control.Event) bool {
		return e.Session != nil && e.Session.Error != ""
	})
	if !strings.Contains(ended.Session.Error, "entre na sua conta para ligar o túnel do Discord") {
		t.Errorf("the start failed with %q, want it to ask for the account", ended.Session.Error)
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
