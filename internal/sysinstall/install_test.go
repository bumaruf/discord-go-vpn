//go:build linux

package sysinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeSystemd struct {
	calls   []string
	failOn  string
	running map[string]bool
	onStart func(unit string)
}

func (f *fakeSystemd) do(verb, unit string) error {
	call := strings.TrimSpace(verb + " " + unit)
	f.calls = append(f.calls, call)
	if f.failOn == call {
		return errors.New("failed: " + call)
	}
	if f.running == nil {
		f.running = map[string]bool{}
	}
	switch verb {
	case "start", "restart":
		f.running[unit] = true
		if f.onStart != nil {
			f.onStart(unit)
		}
	case "stop":
		f.running[unit] = false
	}
	return nil
}

func (f *fakeSystemd) Reload() error             { return f.do("daemon-reload", "") }
func (f *fakeSystemd) Enable(unit string) error  { return f.do("enable", unit) }
func (f *fakeSystemd) Disable(unit string) error { return f.do("disable", unit) }
func (f *fakeSystemd) Start(unit string) error   { return f.do("start", unit) }
func (f *fakeSystemd) Restart(unit string) error { return f.do("restart", unit) }
func (f *fakeSystemd) Stop(unit string) error    { return f.do("stop", unit) }

type world struct {
	t          *testing.T
	root       string
	systemd    *fakeSystemd
	in         *Installer
	answers    bool
	handoffErr error
}

// migrate runs Migrate as the old service does, with the handoff that
// systemd-run would start run in place.
func (w *world) migrate(exe string) error {
	return w.in.Migrate(w.path(exe), func(from Layout) error {
		w.handoffErr = w.in.Handoff(from)
		return nil
	})
}

func (w *world) pending(exe string) bool {
	_, ok := w.in.pending(w.path(exe))
	return ok
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, root: t.TempDir(), systemd: &fakeSystemd{}, answers: true}
	w.in = &Installer{
		Root: w.root, Systemd: w.systemd, Version: "v2.1.0", Icon: []byte("png"),
		Answers: func() bool { return w.answers && w.systemd.running["shade.service"] },
		Wait:    50 * time.Millisecond,
	}
	return w
}

func (w *world) path(p string) string { return filepath.Join(w.root, p) }

func (w *world) write(p, data string, mode os.FileMode) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(w.path(p)), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(w.path(p), []byte(data), mode); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) read(p string) string {
	w.t.Helper()
	data, err := os.ReadFile(w.path(p))
	if err != nil {
		w.t.Fatalf("reading %s: %v", p, err)
	}
	return string(data)
}

func (w *world) exists(p string) bool {
	_, err := os.Lstat(w.path(p))
	return err == nil
}

func (w *world) linksTo(p, target string) bool {
	got, err := os.Readlink(w.path(p))
	return err == nil && got == target
}

// govpnInstall lays out what install.sh left before the Shade rename, with
// the binary already updated to the release that migrates.
func (w *world) govpnInstall(withApp bool) {
	w.write("/opt/govpn/govpn", "new binary", 0o755)
	if withApp {
		w.write("/opt/govpn/govpn-app", "new app", 0o755)
		w.write("/usr/share/applications/govpn.desktop", "[Desktop Entry]\nExec=/opt/govpn/govpn-app %u\n", 0o644)
	} else {
		w.write("/etc/xdg/autostart/govpn-tray.desktop", "[Desktop Entry]\nType=Application\nName=Go VPN\nExec=/usr/local/bin/govpn tray\n", 0o644)
		w.write("/usr/share/applications/govpn.desktop", "[Desktop Entry]\n", 0o644)
	}
	w.write("/etc/systemd/system/govpn.service", "[Service]\nExecStart=/opt/govpn/govpn service -user bia\n", 0o644)
	w.write("/etc/systemd/system/govpn.service.d/override.conf", discordDropIn("/opt/govpn/govpn"), 0o644)
	w.write("/usr/share/icons/hicolor/256x256/apps/govpn.png", "old png", 0o644)
	w.write("/var/lib/govpn/shade/token", "dgv1_saved", 0o600)
	w.sessions(withApp)
	if err := os.MkdirAll(w.path("/usr/local/bin"), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Symlink("/opt/govpn/govpn", w.path("/usr/local/bin/govpn")); err != nil {
		w.t.Fatal(err)
	}
}

// discordDropIn is the drop-in a person adds to open Discord through a launcher.
func discordDropIn(bin string) string {
	return "[Service]\nExecStart=\nExecStart=" + bin + " service -user bia -discord /home/bia/launch.sh\n"
}

// sessions lays out the desktop sessions of two people: bia, whose v1 app
// turned its own start at login on (as Wails names it), and ana, who starts
// the tray with her session by hand.
func (w *world) sessions(withApp bool) {
	w.passwd("root:x:0:0:root:/root:/bin/bash", "bia:x:%[1]d:%[2]d::/home/bia:/bin/bash",
		"ana:x:%[1]d:%[2]d::/home/ana:/bin/sh", "nobody:x:65534:65534::/nonexistent:/usr/sbin/nologin")
	if withApp {
		w.write("/home/bia/.config/autostart/go-vpn.desktop", "[Desktop Entry]\nType=Application\nName=Go VPN\n"+
			"Exec=/opt/govpn/govpn-app --hidden\nX-GNOME-Autostart-enabled=true\n", 0o644)
	}
	w.write("/home/bia/.config/autostart/notes.desktop", "[Desktop Entry]\nExec=/usr/bin/notes tray\n", 0o644)
	w.write("/home/ana/.config/autostart/govpn.desktop", "[Desktop Entry]\nExec=govpn tray\n", 0o644)
}

// passwd writes /etc/passwd; the people's ids are the test's own, so the
// install, run without root, may give them their files.
func (w *world) passwd(lines ...string) {
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, l+"\n", os.Getuid(), os.Getgid())
	}
	w.write("/etc/passwd", b.String(), 0o644)
}

// v2Autostart is the entry the window writes to start with the session.
const v2Autostart = "Exec=/opt/shade/shade --hidden\n"

// checkShadeInstalled checks the install is one file, /opt/shade/shade, which
// the service and the menu entry both run.
func (w *world) checkShadeInstalled() {
	w.t.Helper()
	if got := w.read("/opt/shade/shade"); got != "new binary" {
		w.t.Errorf("binary = %q", got)
	}
	if files, _ := os.ReadDir(w.path("/opt/shade")); len(files) != 1 {
		w.t.Errorf("/opt/shade holds %d files, want only shade", len(files))
	}
	unit := w.read("/etc/systemd/system/shade.service")
	for _, want := range []string{
		"ExecStart=/opt/shade/shade service -user bia\n",
		"Environment=XDG_CONFIG_HOME=/var/lib/shade\n",
		"RuntimeDirectory=shade govpn\n",
		"KillMode=process\n",
	} {
		if !strings.Contains(unit, want) {
			w.t.Errorf("unit lacks %q:\n%s", want, unit)
		}
	}
	if got := w.read("/var/lib/shade/shade/token"); got != "dgv1_saved" {
		w.t.Errorf("token = %q", got)
	}
	if !w.linksTo("/usr/local/bin/shade", "/opt/shade/shade") || !w.linksTo("/usr/local/bin/govpn", "/opt/shade/shade") {
		w.t.Error("commands don't lead to /opt/shade/shade")
	}
	if got := w.read("/usr/share/icons/hicolor/256x256/apps/shade.png"); got != "png" {
		w.t.Errorf("icon = %q", got)
	}
	entry := w.read("/usr/share/applications/shade.desktop")
	for _, want := range []string{"Exec=/opt/shade/shade %u\n", "MimeType=x-scheme-handler/shade;x-scheme-handler/govpn;\n"} {
		if !strings.Contains(entry, want) {
			w.t.Errorf("desktop entry lacks %q:\n%s", want, entry)
		}
	}
	if w.exists("/etc/xdg/autostart/shade-tray.desktop") {
		w.t.Error("a session tray starts beside the window")
	}
}

func (w *world) checkGovpnRetired() {
	w.t.Helper()
	for _, gone := range []string{
		"/etc/systemd/system/govpn.service", "/usr/share/applications/govpn.desktop",
		"/etc/xdg/autostart/govpn-tray.desktop", "/usr/share/icons/hicolor/256x256/apps/govpn.png", "/var/lib/govpn",
	} {
		if w.exists(gone) {
			w.t.Errorf("%s left behind", gone)
		}
	}
	if !w.linksTo("/opt/govpn/govpn", "/opt/shade/shade") {
		w.t.Error("/opt/govpn/govpn doesn't lead to shade")
	}
	if got := w.read("/etc/systemd/system/shade.service.d/override.conf"); got != discordDropIn("/opt/shade/shade") {
		w.t.Errorf("drop-in = %q", got)
	}
	for _, gone := range []string{
		"/etc/systemd/system/govpn.service.d", "/home/bia/.config/autostart/go-vpn.desktop",
		"/home/ana/.config/autostart/govpn.desktop", "/home/ana/.config/autostart/shade.desktop",
	} {
		if w.exists(gone) {
			w.t.Errorf("%s left behind", gone)
		}
	}
	if !w.exists("/home/bia/.config/autostart/notes.desktop") {
		w.t.Error("another program's start at login went")
	}
}

func TestPendingFindsTheInstallTheServiceRunsFrom(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	if from, ok := w.in.pending(w.path("/opt/govpn/govpn")); !ok || from.Name != "govpn" {
		t.Fatalf("pending = %+v, %v", from, ok)
	}
	if w.pending("/opt/shade/shade") {
		t.Error("the current install is pending")
	}
	if w.pending("/home/bia/govpn") {
		t.Error("a binary outside an install is pending")
	}
	w.in.Version = "dev"
	if w.pending("/opt/govpn/govpn") {
		t.Error("a dev build moves the install")
	}
}

func TestMigrationMovesAGovpnInstall(t *testing.T) {
	for _, withApp := range []bool{true, false} {
		t.Run(map[bool]string{true: "app", false: "tray"}[withApp], func(t *testing.T) {
			w := newWorld(t)
			w.govpnInstall(withApp)
			if err := w.migrate("/opt/govpn/govpn"); err != nil || w.handoffErr != nil {
				t.Fatal(err, w.handoffErr)
			}
			w.checkShadeInstalled()
			w.checkGovpnRetired()
			if w.exists("/opt/govpn/govpn-app") {
				t.Error("the old app beside the one file")
			}
			// The v1 app started with bia's session; the window now does.
			if started := w.exists("/home/bia/.config/autostart/shade.desktop") &&
				strings.Contains(w.read("/home/bia/.config/autostart/shade.desktop"), v2Autostart); started != withApp {
				t.Errorf("the window starts with bia's session: %v", started)
			}
			want := []string{"stop govpn.service", "daemon-reload", "enable shade.service", "start shade.service", "disable govpn.service", "daemon-reload"}
			if !slices.Equal(w.systemd.calls, want) {
				t.Errorf("systemd calls = %v", w.systemd.calls)
			}
			if w.pending("/opt/govpn/govpn") {
				t.Error("still pending after the move")
			}
		})
	}
}

func (w *world) checkGovpnKept() {
	w.t.Helper()
	for _, gone := range []string{"/etc/systemd/system/shade.service", "/opt/shade", "/var/lib/shade", "/usr/local/bin/shade", "/usr/share/applications/shade.desktop"} {
		if w.exists(gone) {
			w.t.Errorf("%s left behind", gone)
		}
	}
	if w.read("/var/lib/govpn/shade/token") != "dgv1_saved" || w.read("/etc/systemd/system/govpn.service") == "" || w.read("/opt/govpn/govpn") != "new binary" {
		w.t.Error("old install damaged")
	}
	if !w.linksTo("/usr/local/bin/govpn", "/opt/govpn/govpn") {
		w.t.Error("govpn command moved")
	}
	if w.exists("/etc/systemd/system/shade.service.d") || w.read("/etc/systemd/system/govpn.service.d/override.conf") != discordDropIn("/opt/govpn/govpn") {
		w.t.Error("drop-ins not as before")
	}
	if !w.exists("/home/bia/.config/autostart/go-vpn.desktop") || !w.exists("/home/ana/.config/autostart/govpn.desktop") ||
		w.exists("/home/bia/.config/autostart/shade.desktop") {
		w.t.Error("session entries not as before")
	}
	if w.pending("/opt/govpn/govpn") {
		w.t.Error("retried in the same version")
	}
	w.in.Version = "v2.1.1"
	if !w.pending("/opt/govpn/govpn") {
		w.t.Error("not retried in the next version")
	}
}

func TestFailedHandoffKeepsTheOldService(t *testing.T) {
	cases := map[string]func(w *world){
		"stopping the old one fails": func(w *world) { w.systemd.failOn = "stop govpn.service" },
		"enable fails":               func(w *world) { w.systemd.failOn = "enable shade.service" },
		"start fails":                func(w *world) { w.systemd.failOn = "start shade.service" },
		"service never answers":      func(w *world) { w.answers = false },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.govpnInstall(true)
			w.systemd.running = map[string]bool{"govpn.service": true}
			breakIt(w)
			// The old service's start moves the install again unless the version is marked first.
			w.systemd.onStart = func(unit string) {
				if unit == "govpn.service" && w.pending("/opt/govpn/govpn") {
					t.Error("the old service started before the version was marked")
				}
			}
			if err := w.migrate("/opt/govpn/govpn"); err != nil || w.handoffErr == nil {
				t.Fatalf("migrate = %v, handoff = %v", err, w.handoffErr)
			}
			if !w.systemd.running["govpn.service"] || w.systemd.running["shade.service"] {
				t.Errorf("running = %v", w.systemd.running)
			}
			w.checkGovpnKept()
		})
	}
}

func TestMigrationThatCantStartKeepsTheOldInstall(t *testing.T) {
	cases := map[string]func(w *world) func(Layout) error{
		"handoff can't start": func(w *world) func(Layout) error {
			return func(Layout) error { return errors.New("systemd-run failed") }
		},
		"unit without owner": func(w *world) func(Layout) error {
			w.write("/etc/systemd/system/govpn.service", "[Service]\nExecStart=/opt/govpn/govpn service\n", 0o644)
			return func(Layout) error { return nil }
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.govpnInstall(true)
			if err := w.in.Migrate(w.path("/opt/govpn/govpn"), setup(w)); err == nil {
				t.Fatal("Migrate succeeded")
			}
			if len(w.systemd.calls) != 0 {
				t.Errorf("systemd calls = %v", w.systemd.calls)
			}
			for _, gone := range []string{"/etc/systemd/system/shade.service", "/opt/shade", "/var/lib/shade"} {
				if w.exists(gone) {
					t.Errorf("%s left behind", gone)
				}
			}
			if w.pending("/opt/govpn/govpn") {
				t.Error("retried in the same version")
			}
		})
	}
}

func TestHandoffCarriesStateWrittenAfterTheCopy(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	err := w.in.Migrate(w.path("/opt/govpn/govpn"), func(from Layout) error {
		w.write("/var/lib/govpn/shade/session.json", "{\"fresh\":true}", 0o600)
		w.handoffErr = w.in.Handoff(from)
		return nil
	})
	if err != nil || w.handoffErr != nil {
		t.Fatal(err, w.handoffErr)
	}
	if w.read("/var/lib/shade/shade/session.json") != "{\"fresh\":true}" {
		t.Error("late state lost")
	}
	if w.exists("/var/lib/shade/" + copiedMarker) {
		t.Error("copy mark left")
	}
}

func TestHandoffRetiresEveryOldInstall(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	w.write("/etc/systemd/system/discord-go-vpn.service", "ExecStart=/opt/discord-go-vpn/discord-go-vpn service -user bia\n", 0o644)
	if err := w.migrate("/opt/govpn/govpn"); err != nil || w.handoffErr != nil {
		t.Fatal(err, w.handoffErr)
	}
	if w.exists("/etc/systemd/system/discord-go-vpn.service") || !slices.Contains(w.systemd.calls, "stop discord-go-vpn.service") {
		t.Errorf("discord-go-vpn kept; calls = %v", w.systemd.calls)
	}
}

func TestInstallOverAGovpnInstallThatFailsKeepsIt(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	w.systemd.running = map[string]bool{"govpn.service": true}
	w.answers = false
	w.write("/tmp/dl/shade", "new binary", 0o755)
	if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")}); err == nil {
		t.Fatal("Install succeeded")
	}
	if !w.systemd.running["govpn.service"] {
		t.Errorf("running = %v", w.systemd.running)
	}
	w.checkGovpnKept()
}

func TestTokenFromAHomeMustBeAPlainToken(t *testing.T) {
	w := newWorld(t)
	w.write("/etc/shadow", "root:x:...", 0o600)
	if err := os.MkdirAll(w.path("/home/bia/.config/govpn"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(w.path("/etc/shadow"), w.path("/home/bia/.config/govpn/token")); err != nil {
		t.Fatal(err)
	}
	w.write("/home/bia/.config/shade/token", "not a token", 0o600)
	w.write("/tmp/dl/shade", "new binary", 0o755)
	if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade"), Homes: []string{"/home/bia"}}); err != nil {
		t.Fatal(err)
	}
	if w.exists("/var/lib/shade/shade/token") {
		t.Errorf("copied %q", w.read("/var/lib/shade/shade/token"))
	}
}

func TestInstallAfterAFailedMigrationDropsTheMark(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	w.answers = false
	_ = w.migrate("/opt/govpn/govpn")
	w.answers = true
	w.write("/tmp/dl/shade", "new binary", 0o755)
	if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")}); err != nil {
		t.Fatal(err)
	}
	if w.exists("/var/lib/shade/" + failedMarker) {
		t.Error("the failed mark came along")
	}
}

func TestMigrationFromDiscordGoVPN(t *testing.T) {
	w := newWorld(t)
	w.write("/opt/discord-go-vpn/discord-go-vpn", "new binary", 0o755)
	w.write("/etc/systemd/system/discord-go-vpn.service", "ExecStart=/opt/discord-go-vpn/discord-go-vpn service -user bia\n", 0o644)
	w.write("/var/lib/discord-go-vpn/discord-go-vpn/token", "dgv1_saved", 0o600)
	if err := w.migrate("/opt/discord-go-vpn/discord-go-vpn"); err != nil || w.handoffErr != nil {
		t.Fatal(err, w.handoffErr)
	}
	// The service's appdir moves the folder inside on its first read.
	if w.read("/var/lib/shade/discord-go-vpn/token") != "dgv1_saved" {
		t.Error("token not moved")
	}
	if w.exists("/etc/systemd/system/discord-go-vpn.service") || !w.linksTo("/opt/discord-go-vpn/discord-go-vpn", "/opt/shade/shade") {
		t.Error("old install not retired")
	}
}

func TestInstallOverAGovpnInstall(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	w.write("/tmp/dl/shade", "new binary", 0o755)
	err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")})
	if err != nil {
		t.Fatal(err)
	}
	w.checkShadeInstalled()
	w.checkGovpnRetired()
	if !w.systemd.running["shade.service"] || w.systemd.running["govpn.service"] {
		t.Errorf("running = %v", w.systemd.running)
	}
}

func TestFreshInstallTakesATokenFromAHome(t *testing.T) {
	w := newWorld(t)
	w.write("/home/bia/.config/govpn/token", "dgv1_saved", 0o600)
	w.write("/tmp/dl/shade", "new binary", 0o755)
	err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade"), Homes: []string{"/root", "/home/bia"}})
	if err != nil {
		t.Fatal(err)
	}
	w.checkShadeInstalled()
	if info, err := os.Stat(w.path("/var/lib/shade/shade/token")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("token file: %v, %v", info, err)
	}
}

// A build from before v2 put the window beside shade, or a tray in the
// session; installing the single file takes them out.
func TestInstallOverAnInstallWithTheAppOrTrayLeavesOneFile(t *testing.T) {
	w := newWorld(t)
	w.write("/opt/shade/shade-app", "old app", 0o755)
	w.write("/etc/xdg/autostart/shade-tray.desktop", "[Desktop Entry]\nExec=/usr/local/bin/shade tray\n", 0o644)
	w.passwd("bia:x:%[1]d:%[2]d::/home/bia:/bin/bash")
	// The app before v2 was named Shade too, so its entry already has the window's file name.
	w.write("/home/bia/.config/autostart/shade.desktop", "[Desktop Entry]\nExec=/opt/shade/shade-app --hidden\n", 0o644)
	w.write("/var/lib/shade/shade/token", "dgv1_saved", 0o600)
	w.write("/tmp/dl/shade", "new binary", 0o755)
	if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")}); err != nil {
		t.Fatal(err)
	}
	w.checkShadeInstalled()
	if !strings.Contains(w.read("/home/bia/.config/autostart/shade.desktop"), v2Autostart) {
		t.Error("the window doesn't start with bia's session")
	}
}

// Entries in a home belong to its person: one behind a link may be any file,
// which the migration, running as root, must not touch.
func TestSessionEntriesBehindALinkStayPut(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(false)
	w.passwd("bia:x:%[1]d:%[2]d::/home/bia:/bin/bash", "eve:x:%[1]d:%[2]d::/home/eve:/bin/bash")
	app := "[Desktop Entry]\nExec=/opt/govpn/govpn-app --hidden\n"
	w.write("/etc/kept/app.desktop", app, 0o644)
	w.write("/etc/linked/go-vpn.desktop", app, 0o644)
	for link, target := range map[string]string{
		"/home/bia/.config/autostart/go-vpn.desktop": w.path("/etc/kept/app.desktop"),
		"/home/eve/.config/autostart":                w.path("/etc/linked"),
	} {
		if err := os.MkdirAll(filepath.Dir(w.path(link)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, w.path(link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.migrate("/opt/govpn/govpn"); err != nil || w.handoffErr != nil {
		t.Fatal(err, w.handoffErr)
	}
	if w.read("/etc/kept/app.desktop") != app || w.read("/etc/linked/go-vpn.desktop") != app {
		t.Error("a file behind a link changed")
	}
	if w.exists("/etc/linked/shade.desktop") || w.exists("/home/bia/.config/autostart/shade.desktop") {
		t.Error("wrote through a link")
	}
}

func TestReinstallKeepsTheState(t *testing.T) {
	w := newWorld(t)
	w.write("/tmp/dl/shade", "new binary", 0o755)
	w.write("/var/lib/shade/shade/token", "dgv1_saved", 0o600)
	w.write("/var/lib/shade/shade/session.json", "{}", 0o600)
	w.write("/home/bia/.config/govpn/token", "dgv1_other", 0o600)
	if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade"), Homes: []string{"/home/bia"}}); err != nil {
		t.Fatal(err)
	}
	if w.read("/var/lib/shade/shade/token") != "dgv1_saved" || w.read("/var/lib/shade/shade/session.json") != "{}" {
		t.Error("state replaced")
	}
	if w.systemd.calls[len(w.systemd.calls)-1] != "restart shade.service" {
		t.Errorf("calls = %v", w.systemd.calls)
	}
}

func TestUninstallRemovesEveryName(t *testing.T) {
	for _, purge := range []bool{false, true} {
		w := newWorld(t)
		w.govpnInstall(true)
		w.write("/tmp/dl/shade", "new binary", 0o755)
		w.write("/var/lib/discord-go-vpn/govpn/token", "dgv1_v1", 0o600)
		w.write("/home/bia/.config/shade/session.json", "{}", 0o600)
		if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")}); err != nil {
			t.Fatal(err)
		}
		// What the clients from before v2 start at login, left by an install the migration never saw.
		w.write("/etc/xdg/autostart/govpn-tray.desktop", "[Desktop Entry]\nExec=/usr/local/bin/govpn tray\n", 0o644)
		w.write("/home/ana/.config/autostart/go-vpn.desktop", "[Desktop Entry]\nExec=/opt/govpn/govpn-app --hidden\n", 0o644)
		w.write("/home/ana/.config/autostart/tray.desktop", "[Desktop Entry]\nExec=/opt/shade/shade tray\n", 0o644)
		if err := w.in.Uninstall(purge); err != nil {
			t.Fatal(err)
		}
		for _, gone := range []string{
			"/etc/xdg/autostart/govpn-tray.desktop", "/home/ana/.config/autostart/go-vpn.desktop",
			"/home/ana/.config/autostart/tray.desktop", "/home/ana/.config/autostart/shade.desktop",
		} {
			if w.exists(gone) {
				t.Errorf("purge=%v: %s left behind", purge, gone)
			}
		}
		for _, gone := range []string{"/opt/shade", "/opt/govpn", "/etc/systemd/system/shade.service", "/usr/local/bin/shade", "/usr/local/bin/govpn", "/usr/share/applications/shade.desktop"} {
			if w.exists(gone) {
				t.Errorf("purge=%v: %s left behind", purge, gone)
			}
		}
		if kept := w.exists("/var/lib/shade/shade/token"); kept == purge {
			t.Errorf("purge=%v: token kept = %v", purge, kept)
		}
		if purge && w.exists("/var/lib/discord-go-vpn") {
			t.Error("purge left the v1 state")
		}
		if !w.exists("/home/bia/.config/shade/session.json") {
			t.Errorf("purge=%v: the person's account session went", purge)
		}
	}
}
