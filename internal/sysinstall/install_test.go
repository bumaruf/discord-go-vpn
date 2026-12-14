package sysinstall

import (
	"errors"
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
	t       *testing.T
	root    string
	systemd *fakeSystemd
	in      *Installer
	answers bool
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
		w.write("/etc/xdg/autostart/govpn-tray.desktop", "[Desktop Entry]\n", 0o644)
		w.write("/usr/share/applications/govpn.desktop", "[Desktop Entry]\n", 0o644)
	}
	w.write("/etc/systemd/system/govpn.service", "[Service]\nExecStart=/opt/govpn/govpn service -user bia\n", 0o644)
	w.write("/usr/share/icons/hicolor/256x256/apps/govpn.png", "old png", 0o644)
	w.write("/var/lib/govpn/shade/token", "dgv1_saved", 0o600)
	if err := os.MkdirAll(w.path("/usr/local/bin"), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Symlink("/opt/govpn/govpn", w.path("/usr/local/bin/govpn")); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) checkShadeInstalled(withApp bool) {
	w.t.Helper()
	if got := w.read("/opt/shade/shade"); got != "new binary" {
		w.t.Errorf("binary = %q", got)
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
	if withApp {
		if !strings.Contains(entry, "Exec=/opt/shade/shade-app %u\n") || !strings.Contains(entry, "MimeType=x-scheme-handler/shade;x-scheme-handler/govpn;\n") {
			w.t.Errorf("app entry:\n%s", entry)
		}
		if w.exists("/etc/xdg/autostart/shade-tray.desktop") {
			w.t.Error("tray autostart beside the app")
		}
	} else {
		if !strings.Contains(entry, "Exec=/usr/local/bin/shade tray\n") || !w.exists("/etc/xdg/autostart/shade-tray.desktop") {
			w.t.Errorf("tray entry or autostart missing:\n%s", entry)
		}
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
}

func TestPendingFindsTheInstallTheServiceRunsFrom(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	from, ok := w.in.Pending(w.path("/opt/govpn/govpn"))
	if !ok || from.Name != "govpn" {
		t.Fatalf("Pending = %+v, %v", from, ok)
	}
	if _, ok := w.in.Pending(w.path("/opt/shade/shade")); ok {
		t.Error("the current install is pending")
	}
	if _, ok := w.in.Pending("/home/bia/govpn"); ok {
		t.Error("a binary outside an install is pending")
	}
}

func TestMigrationMovesAGovpnInstall(t *testing.T) {
	for _, withApp := range []bool{true, false} {
		t.Run(map[bool]string{true: "app", false: "tray"}[withApp], func(t *testing.T) {
			w := newWorld(t)
			w.govpnInstall(withApp)
			from, _ := w.in.Pending(w.path("/opt/govpn/govpn"))
			if err := w.in.Prepare(from, w.path("/opt/govpn/govpn")); err != nil {
				t.Fatal(err)
			}
			if err := w.in.Handoff(from); err != nil {
				t.Fatal(err)
			}
			w.checkShadeInstalled(withApp)
			w.checkGovpnRetired()
			if withApp && (w.read("/opt/shade/shade-app") != "new app" || !w.linksTo("/opt/govpn/govpn-app", "/opt/shade/shade-app")) {
				t.Error("app not moved")
			}
			want := []string{"stop govpn.service", "daemon-reload", "enable shade.service", "start shade.service", "disable govpn.service", "daemon-reload"}
			if !slices.Equal(w.systemd.calls, want) {
				t.Errorf("systemd calls = %v", w.systemd.calls)
			}
			if _, ok := w.in.Pending(w.path("/opt/govpn/govpn")); ok {
				t.Error("still pending after the move")
			}
		})
	}
}

func TestFailedMigrationKeepsTheOldService(t *testing.T) {
	cases := map[string]func(w *world){
		"enable fails":          func(w *world) { w.systemd.failOn = "enable shade.service" },
		"start fails":           func(w *world) { w.systemd.failOn = "start shade.service" },
		"service never answers": func(w *world) { w.answers = false },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.govpnInstall(true)
			breakIt(w)
			from, _ := w.in.Pending(w.path("/opt/govpn/govpn"))
			if err := w.in.Prepare(from, w.path("/opt/govpn/govpn")); err != nil {
				t.Fatal(err)
			}
			if err := w.in.Handoff(from); err == nil {
				t.Fatal("Handoff succeeded")
			}
			if !w.systemd.running["govpn.service"] || w.systemd.running["shade.service"] {
				t.Errorf("running = %v", w.systemd.running)
			}
			for _, gone := range []string{"/etc/systemd/system/shade.service", "/opt/shade", "/var/lib/shade", "/usr/local/bin/shade", "/usr/share/applications/shade.desktop"} {
				if w.exists(gone) {
					t.Errorf("%s left behind", gone)
				}
			}
			if w.read("/var/lib/govpn/shade/token") != "dgv1_saved" || w.read("/etc/systemd/system/govpn.service") == "" {
				t.Error("old install damaged")
			}
			if !w.linksTo("/usr/local/bin/govpn", "/opt/govpn/govpn") {
				t.Error("govpn command moved")
			}
			if _, ok := w.in.Pending(w.path("/opt/govpn/govpn")); ok {
				t.Error("retried in the same version")
			}
			w.in.Version = "v2.1.1"
			if _, ok := w.in.Pending(w.path("/opt/govpn/govpn")); !ok {
				t.Error("not retried in the next version")
			}
		})
	}
}

func TestInstallAfterAFailedMigrationDropsTheMark(t *testing.T) {
	w := newWorld(t)
	w.govpnInstall(true)
	w.answers = false
	from, _ := w.in.Pending(w.path("/opt/govpn/govpn"))
	if err := w.in.Prepare(from, w.path("/opt/govpn/govpn")); err != nil {
		t.Fatal(err)
	}
	_ = w.in.Handoff(from)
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
	from, ok := w.in.Pending(w.path("/opt/discord-go-vpn/discord-go-vpn"))
	if !ok {
		t.Fatal("not pending")
	}
	if err := w.in.Prepare(from, w.path("/opt/discord-go-vpn/discord-go-vpn")); err != nil {
		t.Fatal(err)
	}
	if err := w.in.Handoff(from); err != nil {
		t.Fatal(err)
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
	w.write("/tmp/dl/shade-app", "new app", 0o755)
	err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade"), App: w.path("/tmp/dl/shade-app")})
	if err != nil {
		t.Fatal(err)
	}
	w.checkShadeInstalled(true)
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
	w.checkShadeInstalled(false)
	if info, err := os.Stat(w.path("/var/lib/shade/shade/token")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("token file: %v, %v", info, err)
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
		if err := w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")}); err != nil {
			t.Fatal(err)
		}
		if err := w.in.Uninstall(purge); err != nil {
			t.Fatal(err)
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
	}
}
