//go:build e2e

package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// The upgrade starts from the last release under the old name, installed by its own install.sh,
// and updates it to this checkout through a release served here, as GitHub serves one.
const (
	oldRelease = "v1.1.3"
	newRelease = "v9.9.9"
	updatePkg  = "github.com/bumaruf/discord-go-vpn/internal/update"
	// A handoff waits for services to stop and answer, longer than a tunnel takes.
	handoffTimeout = 2 * time.Minute
	failDropIn     = "/etc/systemd/system/shade.service.d/e2e-fail.conf"
	discordDropIn  = "/etc/systemd/system/govpn.service.d/e2e-discord.conf"
	// caDropIn, under each unit's drop-in folder, lets the service trust the public front, where
	// the account it is lent leases.
	caDropIn = "e2e-ca.conf"
	// handoffUnit runs the handoff; systemd collects it once the handoff is over.
	handoffUnit = "shade-handoff.service"
)

// TestUpgradeFromAGovpnInstall is the move of a govpn install to shade at the update, as a
// person who installed govpn gets it: the old service updates itself, and the new binary, at
// the service's next idle start, moves the install, keeping it whole when the new service fails.
func TestUpgradeFromAGovpnInstall(t *testing.T) {
	requireUpgrade(t)
	owner := addOwner(t)
	release := startRelease(t)
	old := buildOldRelease(t, release)
	release.publish(t, "latest", newRelease, buildRelease(t, release, newRelease))
	t.Cleanup(uninstallEverything)

	// The token a v1 install saved, which the update keeps for the app's notice until the
	// account carries Discord; the tunnel comes from the account.
	inv := createInvite(t)
	session := signUp(t, "upgrade@e2e.test").sessionToken(t)
	trustPublicCA(t)
	runCmd(t, "sh", filepath.Join(old.src, "install.sh"), "--binary", old.bin, "--user", owner)
	writeFile(t, "/var/lib/govpn/govpn/token", inv.Token, 0o600)
	waitUnit(t, "govpn.service", "active")
	waitHello(t, control.Dial, oldRelease)

	// The update: the old service installs the release when a client connects, and relaunches.
	tray := dialService(t)
	tray.send(t, control.Request{Op: control.OpConnect})
	waitRestartOrClose(t, tray, newRelease)
	waitHello(t, control.Dial, newRelease)
	conn, err := control.Dial()
	if err != nil {
		t.Fatal(err)
	}
	if hello := attach(t, conn).waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil }); !hello.Hello.SavedConnectionToken {
		t.Error("the updated service holds no connection token before the account connects")
	}
	connectAndDisconnect(t, control.Dial, session)
	for _, path := range []string{"/var/lib/govpn/govpn/token", "/var/lib/govpn/shade/token"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s outlived the account's tunnel: %v", path, err)
		}
	}

	t.Run("a new service that fails keeps the old one", func(t *testing.T) {
		writeFile(t, failDropIn, "[Service]\nExecStartPre=/bin/false\n", 0o644)
		runCmd(t, "systemctl", "daemon-reload")
		runCmd(t, "systemctl", "restart", "govpn.service")

		marker := "/var/lib/govpn/shade-migration-failed"
		if err := waitUntil(handoffTimeout, func() bool { data, _ := os.ReadFile(marker); return strings.TrimSpace(string(data)) == newRelease }); err != nil {
			t.Fatalf("no %s naming %s: %v\n%s", marker, newRelease, err, journal("govpn.service", "shade.service", handoffUnit))
		}
		waitUnit(t, "govpn.service", "active")
		if _, err := os.Stat("/etc/systemd/system/shade.service"); !os.IsNotExist(err) {
			t.Errorf("shade.service left behind: %v", err)
		}
		waitHello(t, control.Dial, newRelease)
		connectAndDisconnect(t, control.Dial, session)

		// The marked version isn't tried again.
		runCmd(t, "systemctl", "restart", "govpn.service")
		waitHello(t, control.Dial, newRelease)
		if unitExists("shade.service") || unitState("govpn.service") != "active" {
			t.Errorf("after a restart with the marker: shade.service %v, govpn.service %s",
				unitExists("shade.service"), unitState("govpn.service"))
		}

		_ = os.Remove(failDropIn)
		_ = os.Remove(marker)
		runCmd(t, "systemctl", "daemon-reload")
	})

	t.Run("the next boot moves the install", func(t *testing.T) {
		// What a person adds to a v1 install: a -discord in a drop-in, and the v1 app, which
		// starts with their session.
		writeFile(t, discordDropIn, "[Service]\nExecStart=\nExecStart=/opt/govpn/govpn service -user "+owner+" -discord /bin/true\n", 0o644)
		writeFile(t, "/opt/govpn/govpn-app", "#!/bin/sh\n", 0o755)
		home := "/home/" + owner
		sessionStart := home + "/.config/autostart/go-vpn.desktop"
		writeFile(t, sessionStart, "[Desktop Entry]\nType=Application\nName=Go VPN\nExec=/opt/govpn/govpn-app --hidden\n", 0o644)
		runCmd(t, "chown", "-R", owner+":", home+"/.config")
		runCmd(t, "systemctl", "daemon-reload")

		// As on a machine whose account never carried Discord: the move keeps the token.
		writeFile(t, "/var/lib/govpn/shade/token", inv.Token, 0o600)
		boot(t, "govpn.service")
		// The handoff retires the rest after shade.service answers and govpn.service goes.
		if err := waitUntil(handoffTimeout, func() bool {
			return unitState("shade.service") == "active" && !unitExists("govpn.service") && !unitExists(handoffUnit)
		}); err != nil {
			t.Fatalf("shade.service %s, govpn.service still there %v, handoff still there %v: %v\n%s",
				unitState("shade.service"), unitExists("govpn.service"), unitExists(handoffUnit), err,
				journal("govpn.service", "shade.service", handoffUnit))
		}
		for _, gone := range []string{
			"/etc/systemd/system/govpn.service", "/var/lib/govpn", filepath.Dir(discordDropIn),
			"/opt/govpn/govpn-app", sessionStart, "/etc/xdg/autostart/govpn-tray.desktop",
		} {
			if _, err := os.Stat(gone); !os.IsNotExist(err) {
				t.Errorf("%s was not retired: %v", gone, err)
			}
		}
		if unit, _ := os.ReadFile("/etc/systemd/system/shade.service"); !strings.Contains(string(unit), " -user "+owner) {
			t.Errorf("shade.service lost whose Discord it carries:\n%s", unit)
		}
		// The drop-in exists only under govpn.service.d, so finding it here proves the copy.
		carried := "/etc/systemd/system/shade.service.d/" + filepath.Base(discordDropIn)
		if data, err := os.ReadFile(carried); err != nil || !strings.Contains(string(data), "ExecStart=/opt/shade/shade service ") {
			t.Errorf("%s doesn't run /opt/shade/shade (%v):\n%s", carried, err, data)
		}
		execStart, _ := exec.Command("systemctl", "show", "-P", "ExecStart", "shade.service").Output()
		if !strings.Contains(string(execStart), "argv[]=/opt/shade/shade service -user "+owner+" -discord /bin/true ") {
			t.Errorf("shade.service doesn't run the drop-in's -discord: %s", execStart)
		}
		window, err := os.ReadFile(home + "/.config/autostart/shade.desktop")
		if !strings.Contains(string(window), "\nExec=/opt/shade/shade --hidden\n") {
			t.Errorf("the window doesn't start with the session (%v):\n%s", err, window)
		}
		if info, err := os.Stat(home + "/.config/autostart/shade.desktop"); err == nil && info.Sys().(*syscall.Stat_t).Uid != ownerUID(t, owner) {
			t.Errorf("the window's session entry isn't %s's", owner)
		}
		for link, want := range map[string]string{"/usr/local/bin/govpn": "/opt/shade/shade", "/usr/local/bin/shade": "/opt/shade/shade"} {
			if got, err := filepath.EvalSymlinks(link); err != nil || got != want {
				t.Errorf("%s leads to %q (%v), want %s", link, got, err, want)
			}
		}
		for _, path := range control.SocketPaths()[:2] {
			waitHello(t, func() (*control.Conn, error) { return control.DialPath(path) }, newRelease)
		}
		if token, _ := os.ReadFile("/var/lib/shade/shade/token"); strings.TrimSpace(string(token)) != inv.Token {
			t.Errorf("the token did not come along: %q", token)
		}
		connectAndDisconnect(t, func() (*control.Conn, error) { return control.DialPath(control.SocketPath) }, session)

		// And the boot after that starts shade.service by itself.
		boot(t, "shade.service")
		waitUnit(t, "shade.service", "active")
		waitHello(t, control.Dial, newRelease)
	})
}

// boot stops unit and starts what the machine starts at boot, as a reboot would without
// taking the runner down: an enabled unit comes back through multi-user.target. Other
// stopped units the target wants start too, which on a CI runner is only noise.
func boot(t *testing.T, unit string) {
	t.Helper()
	if out, _ := exec.Command("systemctl", "is-enabled", unit).Output(); strings.TrimSpace(string(out)) != "enabled" {
		t.Fatalf("%s is %q at boot, want enabled", unit, strings.TrimSpace(string(out)))
	}
	runCmd(t, "systemctl", "stop", unit)
	runCmd(t, "systemctl", "start", "multi-user.target")
}

// requireUpgrade runs the upgrade only when asked (CI sets E2E_UPGRADE=1): it installs and then
// purges every install under every name, which on a developer's machine would be their own.
func requireUpgrade(t *testing.T) {
	t.Helper()
	if os.Getenv("E2E_UPGRADE") == "" {
		t.Skip("the upgrade replaces this machine's install: it runs with E2E_UPGRADE=1, as in CI")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		t.Fatal("the upgrade needs a machine running systemd")
	}
}

// addOwner is the person whose Discord the install carries: install.sh refuses root.
func addOwner(t *testing.T) string {
	t.Helper()
	const name = "shade-e2e"
	_ = exec.Command("userdel", "-r", name).Run()
	runCmd(t, "useradd", "-m", name)
	t.Cleanup(func() { _ = exec.Command("userdel", "-r", name).Run() })
	return name
}

type release struct {
	url    string
	key    ed25519.PrivateKey
	public string
	dir    string // each release's files, in a folder named by its version
	// manifests is the version whose manifest each place serves: latest, and the tag beta.
	manifests map[string]string
	// pace, in the ldflags, has the service look for updates faster; empty is as people get it.
	pace string
}

func startRelease(t *testing.T) *release {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// On every address: the pcs of pc_test.go reach it on the server's public one.
	listener, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	r := &release{url: fmt.Sprintf("http://%s:%d", serverPublic, listener.Addr().(*net.TCPAddr).Port), key: key, public: base64.StdEncoding.EncodeToString(pub), dir: t.TempDir(), manifests: map[string]string{}}
	// GitHub's layout: latest/download/<file> and download/<tag>/<file>.
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/{file}", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, filepath.Join(r.dir, r.manifests["latest"], req.PathValue("file")))
	})
	mux.HandleFunc("/download/{tag}/{file}", func(w http.ResponseWriter, req *http.Request) {
		tag := req.PathValue("tag")
		if version, ok := r.manifests[tag]; ok {
			tag = version
		}
		http.ServeFile(w, req, filepath.Join(r.dir, tag, req.PathValue("file")))
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })
	return r
}

// ldflags makes a release build that trusts this release: the e2e-only key and URL.
func (r *release) ldflags(version string) string {
	return "-X " + updatePkg + ".Version=" + version +
		" -X " + updatePkg + ".publicKey=" + r.public +
		" -X " + updatePkg + ".releasesURL=" + r.url + r.pace
}

// publish serves bin as version's release, under the name the release files carry, and its
// manifest at place too: latest, or beta as build/release.sh keeps the channel's.
func (r *release) publish(t *testing.T, place, version, bin string) {
	t.Helper()
	dir := filepath.Join(r.dir, version)
	platform := update.Platform(runtime.GOOS, runtime.GOARCH)
	name := update.ReleaseFiles[platform]
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, name), string(data), 0o755)
	m, err := update.BuildManifest(version, dir, map[string]string{platform: name})
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err := update.Sign(m, r.key)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, update.ManifestName), string(manifest), 0o644)
	writeFile(t, filepath.Join(dir, update.SignatureName), string(signature), 0o644)
	r.manifests[place] = version
}

type oldBuild struct{ src, bin string }

// buildOldRelease builds the old release's source as its release was built, but trusting r:
// its key and URL were constants, so the source is patched.
func buildOldRelease(t *testing.T, r *release) oldBuild {
	t.Helper()
	src := filepath.Join(env.work, oldRelease)
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := exec.Command("sh", "-c", `git -c safe.directory='*' archive "$1" | tar -x -C "$2"`, "sh", oldRelease, src)
	archive.Dir = ".."
	if out, err := archive.CombinedOutput(); err != nil {
		t.Fatalf("git archive %s (CI checks out with fetch-depth 0): %v\n%s", oldRelease, err, out)
	}
	updateGo := filepath.Join(src, "internal", "update", "update.go")
	code, err := os.ReadFile(updateGo)
	if err != nil {
		t.Fatal(err)
	}
	patched := string(code)
	for _, decl := range []struct{ name, value string }{{"publicKey", r.public}, {"releasesURL", r.url}} {
		start := strings.Index(patched, "const "+decl.name+" = ")
		if start < 0 {
			t.Fatalf("%s has no const %s", updateGo, decl.name)
		}
		end := start + strings.Index(patched[start:], "\n")
		patched = patched[:start] + "const " + decl.name + " = \"" + decl.value + "\"" + patched[end:]
	}
	writeFile(t, updateGo, patched, 0o644)

	bin := filepath.Join(env.work, "govpn-"+oldRelease)
	goBuild(t, src, bin, "-X "+updatePkg+".Version="+oldRelease, "./cmd/govpn") // the old release's source
	return oldBuild{src: src, bin: bin}
}

func buildRelease(t *testing.T, r *release, version string) string {
	t.Helper()
	bin := filepath.Join(env.work, "shade-"+version)
	goBuild(t, "..", bin, r.ldflags(version), "./cmd/shade")
	return bin
}

func goBuild(t *testing.T, dir, out, ldflags, pkg string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-buildvcs=false", "-ldflags", ldflags, "-o", out, pkg)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building %s in %s: %v\n%s", pkg, dir, err, output)
	}
}

// waitHello waits until the service that dial reaches answers as version.
func waitHello(t *testing.T, dial func() (*control.Conn, error), version string) {
	t.Helper()
	var seen string
	err := waitUntil(handoffTimeout, func() bool {
		conn, err := dial()
		if err != nil {
			return false
		}
		defer conn.Close()
		_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
		var e control.Event
		if conn.Receive(&e) != nil || e.Hello == nil {
			return false
		}
		seen = e.Hello.Version
		return seen == version
	})
	if err != nil {
		t.Fatalf("no service answered as %s (last: %q): %v\n%s", version, seen, err,
			journal("govpn.service", "shade.service", handoffUnit))
	}
}

// waitRestartOrClose waits for the old service to announce the restart, or to
// close the connection without it: it may go before the event is sent.
// The new version's hello is the proof.
func waitRestartOrClose(t *testing.T, c *controlClient, version string) {
	t.Helper()
	deadline := time.After(waitTimeout)
	for {
		select {
		case e, ok := <-c.events:
			if !ok || (e.Session != nil && e.Session.Restart == version) {
				return
			}
			if e.Session != nil && e.Session.Error != "" {
				t.Fatalf("the old service failed to update: %s", e.Session.Error)
			}
		case <-deadline:
			t.Fatalf("the old service never restarted into %s", version)
		}
	}
}

// connectAndDisconnect brings the tunnel up through the service dial reaches, with the account
// session lent, and down again.
func connectAndDisconnect(t *testing.T, dial func() (*control.Conn, error), session string) {
	t.Helper()
	conn, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	c := attach(t, conn)
	c.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })
	c.send(t, control.Request{Op: control.OpConnect, Account: lent(session)})
	c.waitEvent(t, "a healthy tunnel", func(e control.Event) bool {
		return e.Status != nil && e.Status.State == supervisor.StateHealthy
	})
	if peers := serverPeers(t); len(peers) != 1 {
		t.Errorf("server peers while connected = %q, want the service's lease", peers)
	}
	c.send(t, control.Request{Op: control.OpDisconnect})
	if err := waitFor(func() bool { return len(serverPeers(t)) == 0 && !netnsExists(clientNetns) }); err != nil {
		t.Fatalf("after disconnect: server peers %q, namespace left: %v", serverPeers(t), netnsExists(clientNetns))
	}
}

// trustPublicCA gives both units, the old and the new, the public front's CA.
func trustPublicCA(t *testing.T) {
	t.Helper()
	for _, unit := range []string{"govpn", "shade"} {
		writeFile(t, "/etc/systemd/system/"+unit+".service.d/"+caDropIn, "[Service]\nEnvironment=SSL_CERT_FILE="+env.publicCA+"\n", 0o644)
	}
	runCmd(t, "systemctl", "daemon-reload")
}

func unitState(unit string) string {
	out, _ := exec.Command("systemctl", "is-active", unit).Output()
	return strings.TrimSpace(string(out))
}

func unitExists(unit string) bool {
	out, _ := exec.Command("systemctl", "show", "-P", "LoadState", unit).Output()
	return strings.TrimSpace(string(out)) == "loaded"
}

func waitUnit(t *testing.T, unit, state string) {
	t.Helper()
	if err := waitUntil(handoffTimeout, func() bool { return unitState(unit) == state }); err != nil {
		t.Fatalf("%s is %s, want %s: %v\n%s", unit, unitState(unit), state, err, journal(unit))
	}
}

func journal(units ...string) string {
	args := []string{"--no-pager", "-n", "80"}
	for _, u := range units {
		args = append(args, "-u", u)
	}
	out, _ := exec.Command("journalctl", args...).CombinedOutput()
	return string(out)
}

// uninstallEverything leaves the machine as before the upgrade, whichever names it reached.
func uninstallEverything() {
	// The old name's binary is the new release once updated, and removes the menu entries too.
	for _, bin := range []string{"/opt/shade/shade", "/opt/govpn/govpn"} {
		_ = exec.Command(bin, "system", "uninstall", "--purge").Run()
	}
	for _, name := range []string{"shade", "govpn"} {
		_ = exec.Command("systemctl", "disable", "--now", name+".service").Run()
		_ = os.Remove("/etc/systemd/system/" + name + ".service")
		_ = os.RemoveAll("/opt/" + name)
		_ = os.RemoveAll("/var/lib/" + name)
		_ = os.Remove("/usr/local/bin/" + name)
	}
	_ = os.Remove("/usr/local/bin/discord-go-vpn")
	for _, name := range []string{"shade", "govpn"} {
		_ = os.RemoveAll("/etc/systemd/system/" + name + ".service.d")
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	_ = exec.Command("ip", "netns", "del", clientNetns).Run()
}

func ownerUID(t *testing.T, name string) uint32 {
	t.Helper()
	u, err := user.Lookup(name)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	return uint32(uid)
}

func runCmd(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}
