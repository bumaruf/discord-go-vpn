//go:build e2e && windows

package winservice

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Shade`

// TestInstallAndUninstall is what the installer and the window's own install run: shade.exe
// service install from where it was downloaded puts the program, the service, the Start menu
// shortcut, the links and the entry in the list of apps in place, and service uninstall from
// the install removes them, keeping the person's config folder. Installing again works before
// the boot that deletes what the uninstall couldn't, twice at once too.
func TestInstallAndUninstall(t *testing.T) {
	mc := newMachine(t)
	downloads := t.TempDir()
	t.Cleanup(mc.clean)
	downloaded := filepath.Join(downloads, "shade.exe")
	build(t, downloaded)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(config, "shade", "e2e-session")
	if err := os.MkdirAll(filepath.Dir(session), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(session, []byte("signed in"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(session) })

	// v1's service, which would hold the pipe.
	s, err := mc.m.CreateService("govpn", downloaded, mgr.Config{StartType: mgr.StartManual}, "service")
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	t.Cleanup(func() { stopAndDelete(mc.m, "govpn") })

	run(t, downloaded, "service", "install", "-quiet")
	serving(t, mc.m)
	mc.installed(t)
	if exists(mc.m, "govpn") {
		t.Error("the v1 service is still registered")
	}

	// As Windows' list of apps runs it: from the install, whose executable is in use.
	run(t, mc.exe, "service", "uninstall", "-quiet")
	waitFor(t, "the shade service gone", func() bool { return !exists(mc.m, "shade") })
	if _, err := os.Stat(mc.exe); !os.IsNotExist(err) {
		t.Errorf("%s left behind: %v", mc.exe, err)
	}
	if _, err := os.Stat(mc.shortcut); !os.IsNotExist(err) {
		t.Errorf("Start menu shortcut left behind: %v", err)
	}
	for _, k := range shellKeys {
		if key, err := registry.OpenKey(registry.LOCAL_MACHINE, k, registry.QUERY_VALUE); err == nil {
			_ = key.Close()
			t.Errorf(`HKLM\%s left behind`, k)
		}
	}
	if data, err := os.ReadFile(session); err != nil || string(data) != "signed in" {
		t.Errorf("the person's config folder lost the session: %q, %v", data, err)
	}

	// The installer and the window installing itself, at once.
	installs := make(chan error)
	for range 2 {
		go func() {
			out, err := exec.Command(downloaded, "service", "install", "-quiet").CombinedOutput()
			if err != nil {
				err = fmt.Errorf("service install: %w\n%s", err, out)
			}
			installs <- err
		}()
	}
	for range 2 {
		if err := <-installs; err != nil {
			t.Error(err)
		}
	}
	serving(t, mc.m)
	mc.installed(t)
}

// shellKeys are the links and the entry in the list of apps, under HKLM.
var shellKeys = []string{`Software\Classes\shade`, uninstallKey}

// machine is the throwaway Windows machine: its SCM and where the install goes.
type machine struct {
	m *mgr.Mgr
	// dir holds exe, the installed shade.exe.
	dir, exe, shortcut string
}

// newMachine starts from a machine without Shade.
func newMachine(t *testing.T) *machine {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Fatalf("the SCM (the job runs as administrator): %v", err)
	}
	t.Cleanup(func() { _ = m.Disconnect() })
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	programs, err := windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(programFiles, "Shade")
	mc := &machine{m: m, dir: dir, exe: filepath.Join(dir, "shade.exe"), shortcut: filepath.Join(programs, "Shade.lnk")}
	mc.clean()
	return mc
}

// clean removes the service, the windows a test opened and the install.
func (mc *machine) clean() {
	stopAndDelete(mc.m, "shade")
	_ = exec.Command("taskkill", "/F", "/IM", "shade.exe").Run()
	_ = os.RemoveAll(mc.dir)
	_ = os.Remove(mc.shortcut)
	for _, k := range shellKeys {
		deleteTree(registry.LOCAL_MACHINE, k)
	}
}

// installed checks what service install leaves for every user: the service runs the install,
// and the Start menu shortcut, the links and the entry in the list of apps point at it.
func (mc *machine) installed(t *testing.T) {
	t.Helper()
	if got := exePath(t, mc.m, "shade"); !strings.EqualFold(got, mc.exe) {
		t.Errorf("shade runs %s, want %s", got, mc.exe)
	}
	if _, err := os.Stat(mc.shortcut); err != nil {
		t.Errorf("Start menu shortcut: %v", err)
	}
	if got, want := value(t, `Software\Classes\shade\shell\open\command`, ""), `"`+mc.exe+`" "%1"`; got != want {
		t.Errorf("shade:// opens %s, want %s", got, want)
	}
	if got, want := value(t, uninstallKey, "UninstallString"), `"`+mc.exe+`" service uninstall`; got != want {
		t.Errorf("the list of apps uninstalls with %s, want %s", got, want)
	}
}

// run runs exe with its output captured, so it reports there instead of in a message box.
func run(t *testing.T, exe string, args ...string) {
	t.Helper()
	if out, err := exec.Command(exe, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", exe, strings.Join(args, " "), err, out)
	}
}

func serving(t *testing.T, m *mgr.Mgr) {
	t.Helper()
	waitFor(t, "shade serving", func() bool {
		return state(m, "shade") == svc.Running && greeting(t, m) == version
	})
}

func value(t *testing.T, path, name string) string {
	t.Helper()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf(`HKLM\%s: %v`, path, err)
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		t.Fatalf(`HKLM\%s %q: %v`, path, name, err)
	}
	return v
}

func deleteTree(root registry.Key, path string) {
	if k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, name := range names {
			deleteTree(root, path+`\`+name)
		}
	}
	_ = registry.DeleteKey(root, path)
}
