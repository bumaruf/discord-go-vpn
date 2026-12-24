//go:build linux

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
	switch verb {
	case "restart":
		f.running[unit] = true
	case "stop":
		f.running[unit] = false
	}
	return nil
}

func (f *fakeSystemd) Reload() error             { return f.do("daemon-reload", "") }
func (f *fakeSystemd) Enable(unit string) error  { return f.do("enable", unit) }
func (f *fakeSystemd) Disable(unit string) error { return f.do("disable", unit) }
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
	w := &world{t: t, root: t.TempDir(), systemd: &fakeSystemd{running: map[string]bool{}}, answers: true}
	w.in = &Installer{
		Root: w.root, Systemd: w.systemd, Icon: []byte("png"),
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

// install installs a downloaded shade for bia.
func (w *world) install() error {
	w.write("/tmp/dl/shade", "new binary", 0o755)
	return w.in.Install(Options{Owner: "bia", Binary: w.path("/tmp/dl/shade")})
}

// The install is one file, /opt/shade/shade, which the service and the menu
// entry both run.
func TestInstallPutsOneFileBehindTheServiceAndTheMenu(t *testing.T) {
	w := newWorld(t)
	if err := w.install(); err != nil {
		t.Fatal(err)
	}
	if got := w.read("/opt/shade/shade"); got != "new binary" {
		t.Errorf("binary = %q", got)
	}
	if files, _ := os.ReadDir(w.path("/opt/shade")); len(files) != 1 {
		t.Errorf("/opt/shade holds %d files, want only shade", len(files))
	}
	unit := w.read("/etc/systemd/system/shade.service")
	for _, want := range []string{
		"ExecStart=/opt/shade/shade service -user bia\n",
		"Environment=XDG_CONFIG_HOME=/var/lib/shade\n",
		"RuntimeDirectory=shade\n",
		"KillMode=process\n",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit lacks %q:\n%s", want, unit)
		}
	}
	if target, err := os.Readlink(w.path("/usr/local/bin/shade")); err != nil || target != "/opt/shade/shade" {
		t.Errorf("the shade command leads to %q, %v", target, err)
	}
	if got := w.read("/usr/share/icons/hicolor/256x256/apps/shade.png"); got != "png" {
		t.Errorf("icon = %q", got)
	}
	entry := w.read("/usr/share/applications/shade.desktop")
	for _, want := range []string{"Exec=/opt/shade/shade %u\n", "Icon=shade\n", "MimeType=x-scheme-handler/shade;\n"} {
		if !strings.Contains(entry, want) {
			t.Errorf("desktop entry lacks %q:\n%s", want, entry)
		}
	}
	if want := []string{"daemon-reload", "enable shade.service", "restart shade.service"}; !slices.Equal(w.systemd.calls, want) {
		t.Errorf("systemd calls = %v", w.systemd.calls)
	}
}

func TestInstallFailsWhenTheServiceDoesNot(t *testing.T) {
	for name, breakIt := range map[string]func(w *world){
		"enable fails":          func(w *world) { w.systemd.failOn = "enable shade.service" },
		"restart fails":         func(w *world) { w.systemd.failOn = "restart shade.service" },
		"service never answers": func(w *world) { w.answers = false },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			breakIt(w)
			if err := w.install(); err == nil {
				t.Fatal("Install succeeded")
			}
		})
	}
}

func TestReinstallKeepsTheStateAndTheDropIns(t *testing.T) {
	w := newWorld(t)
	kept := map[string]string{
		"/var/lib/shade/shade/update-channel":               "beta\n",
		"/etc/systemd/system/shade.service.d/override.conf": "[Service]\n",
	}
	for path, data := range kept {
		w.write(path, data, 0o600)
	}
	if err := w.install(); err != nil {
		t.Fatal(err)
	}
	for path, data := range kept {
		if got := w.read(path); got != data {
			t.Errorf("%s = %q", path, got)
		}
	}
}

func TestUninstall(t *testing.T) {
	for _, purge := range []bool{false, true} {
		w := newWorld(t)
		w.write("/var/lib/shade/shade/update-channel", "beta\n", 0o600)
		w.write("/home/bia/.config/shade/session.json", "{}", 0o600)
		if err := w.install(); err != nil {
			t.Fatal(err)
		}
		if err := w.in.Uninstall(purge); err != nil {
			t.Fatal(err)
		}
		for _, gone := range []string{"/opt/shade", "/etc/systemd/system/shade.service", "/usr/local/bin/shade", "/usr/share/applications/shade.desktop", "/usr/share/icons/hicolor/256x256/apps/shade.png"} {
			if w.exists(gone) {
				t.Errorf("purge=%v: %s left behind", purge, gone)
			}
		}
		if w.systemd.running["shade.service"] {
			t.Errorf("purge=%v: the service still runs", purge)
		}
		if kept := w.exists("/var/lib/shade"); kept == purge {
			t.Errorf("purge=%v: state kept = %v", purge, kept)
		}
		if !w.exists("/home/bia/.config/shade/session.json") {
			t.Errorf("purge=%v: the person's account session went", purge)
		}
	}
}
