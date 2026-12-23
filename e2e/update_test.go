//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// fastPace has the service look for updates every 10 s or so and take 0.8 s of quiet for enough.
const (
	fastPace = " -X github.com/bumaruf/discord-go-vpn/internal/service.updatesSpeed=360"
	// severalLooks is long enough for the service to look, download and try to install.
	severalLooks = 20 * time.Second
)

func fastRelease(t *testing.T) *release {
	t.Helper()
	r := startRelease(t)
	r.pace = fastPace
	return r
}

func relaunched(out *syncBuffer, version string) int {
	return strings.Count(out.String(), "relaunching into "+version+"\n")
}

func waitRelaunch(t *testing.T, out *syncBuffer, version string) {
	t.Helper()
	if err := waitUntil(3*severalLooks, func() bool { return relaunched(out, version) > 0 }); err != nil {
		t.Fatalf("never relaunched into %s:\n%s", version, out.String())
	}
}

// Nobody signs in, connects or asks. A release whose binary still says it is the old one is
// installed once, and the next one still comes.
func TestAServiceNobodyUsesKeepsUpdating(t *testing.T) {
	release := fastRelease(t)
	bin := buildRelease(t, release, "v9.7.0")
	next, last := buildRelease(t, release, "v9.7.1"), buildRelease(t, release, "v9.7.3")
	release.publish(t, "latest", "v9.7.0", bin)
	s := startServiceFrom(t, bin)

	release.publish(t, "latest", "v9.7.1", next)
	waitRelaunch(t, s.out, "v9.7.1")

	data, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	mislabeled := filepath.Join(t.TempDir(), "shade")
	// Another file, which runs the same.
	writeFile(t, mislabeled, string(data)+"\x00", 0o755)
	release.publish(t, "latest", "v9.7.2", mislabeled)
	waitRelaunch(t, s.out, "v9.7.2")
	time.Sleep(severalLooks)
	if n := relaunched(s.out, "v9.7.2"); n != 1 {
		t.Errorf("relaunched %d times into a release that reports the old version", n)
	}

	release.publish(t, "latest", "v9.7.3", last)
	waitRelaunch(t, s.out, "v9.7.3")
	waitHello(t, control.Dial, "v9.7.3")
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(bin), ".discord-go-vpn-update-*")); len(left) != 0 {
		t.Errorf("left %v behind", left)
	}
}

// A release that can't serve takes the next one at its second start, before what fails.
func TestAServiceThatCannotServeStillUpdates(t *testing.T) {
	release := fastRelease(t)
	bin := buildRelease(t, release, "v9.4.0")
	release.publish(t, "latest", "v9.4.1", buildRelease(t, release, "v9.4.1"))
	home := t.TempDir()
	start := func() string {
		cmd := exec.Command(bin, "service", "-user", "nobody-by-this-name")
		cmd.Env = append(withoutSudo(os.Environ()), "HOME="+home, "XDG_CONFIG_HOME="+configHome(home), "RUNTIME_DIRECTORY="+t.TempDir())
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("it served:\n%s", out)
		}
		return string(out)
	}
	if out := start(); strings.Contains(out, "relaunching") {
		t.Errorf("the first start looked for an update before serving:\n%s", out)
	}
	if out := start(); !strings.Contains(out, "relaunching into v9.4.1\n") {
		t.Errorf("the second start didn't update:\n%s", out)
	}
}

// The tunnel and its Discord outlast every look; quitting Discord lets the update in, and the
// tunnel comes back without opening it.
func TestAnUpdateWaitsForDiscordInTheTunnel(t *testing.T) {
	person := signUp(t, "espera@e2e.test")
	release := fastRelease(t)
	bin := buildRelease(t, release, "v9.6.0")
	next := buildRelease(t, release, "v9.6.1")
	release.publish(t, "latest", "v9.6.0", bin)
	s := startServiceFrom(t, bin)

	app := person.next(t, "open-discord")
	app.waitOutput(t, "discord tunneled")

	assertTunneled(t, s.discord.waitRuns(t, 1)[0])
	release.publish(t, "latest", "v9.6.1", next)
	time.Sleep(severalLooks)
	if n := relaunched(s.out, "v9.6.1"); n != 0 {
		t.Fatal("updated with Discord in the tunnel")
	}
	if peers := serverPeers(t); len(peers) != 1 {
		t.Errorf("server peers while it waits = %q", peers)
	}

	if err := exec.Command("pkill", "-9", "-x", "Discord").Run(); err != nil {
		t.Fatalf("quitting Discord: %v", err)
	}
	waitRelaunch(t, s.out, "v9.6.1")
	waitHello(t, control.Dial, "v9.6.1")
	if err := waitFor(func() bool { return len(serverPeers(t)) == 1 && netnsExists(clientNetns) }); err != nil {
		t.Fatalf("the app didn't bring the tunnel back: %v\n%s", err, app.out.String())
	}
	time.Sleep(5 * time.Second)
	if runs := s.discord.runs(t); len(runs) != 1 {
		t.Errorf("Discord was opened again after the person quit it: %+v", runs)
	}
}

// A game between two pcs holds one's update; when it ends the pc updates, and its app brings the
// rooms back.
func TestAnUpdateWaitsForTheGameBetweenPCs(t *testing.T) {
	olivia, petra := signUpOn(t, roomsAPI, "olivia@e2e.test"), signUpOn(t, roomsAPI, "petra@e2e.test")
	joinRoom(t, olivia, petra)
	release := fastRelease(t)
	bin := buildRelease(t, release, "v9.5.0")
	next := buildRelease(t, release, "v9.5.1")
	release.publish(t, "latest", "v9.5.0", bin)

	pcA, pcB := startPCFrom(t, 1, bin), startPC(t, 2)
	appA, appB := pcA.app(t, olivia, "open"), pcB.app(t, petra, "open")
	appA.waitOutput(t, "open")
	appB.waitOutput(t, "open")
	service := pcA.dial(t)
	addressA := roomAddress(t, service.waitConnected(t, 1))
	probe := filepath.Join(env.bin, "probe")
	_, heard := pcA.start(t, probe, "gaps", addressA+":7001")
	if err := waitFor(func() bool { return strings.Contains(heard.String(), "listening") }); err != nil {
		t.Fatal(err)
	}
	game, _ := pcB.start(t, probe, "pour", addressA+":7001")
	if err := waitFor(func() bool { return strings.Contains(heard.String(), "started") }); err != nil {
		t.Fatalf("the game never started: %v", err)
	}

	release.publish(t, "latest", "v9.5.1", next)
	time.Sleep(severalLooks)
	if n := relaunched(pcA.out, "v9.5.1"); n != 0 {
		t.Fatal("updated during the game")
	}

	_ = game.Process.Kill()
	waitRelaunch(t, pcA.out, "v9.5.1")
	dial := func() (*control.Conn, error) { return control.DialPath(pcA.socket()) }
	waitHello(t, dial, "v9.5.1")
	if got := roomAddress(t, pcA.dial(t).waitConnected(t, 1)); got != addressA {
		t.Errorf("the pc came back as %s, was %s", got, addressA)
	}
}
