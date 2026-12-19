//go:build e2e && windows

package winservice

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Shade`

// TestInstallAndUninstall is what the installer and the window's own install run: shade.exe
// service install from where it was downloaded puts the program, the service, the Start menu
// shortcut, the links and the entry in the list of apps in place, and service uninstall from
// the install removes them, keeping the person's config folder. Installing again works before
// the boot that deletes what the uninstall couldn't.
func TestInstallAndUninstall(t *testing.T) {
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
	installed := filepath.Join(dir, "shade.exe")
	shortcut := filepath.Join(programs, "Shade.lnk")
	keys := []string{`Software\Classes\shade`, `Software\Classes\govpn`, uninstallKey}
	cleanup := func() {
		for _, name := range []string{"shade", "govpn"} {
			stopAndDelete(m, name)
		}
		_ = os.RemoveAll(dir)
		_ = os.Remove(shortcut)
		for _, k := range keys {
			deleteTree(registry.LOCAL_MACHINE, k)
		}
	}
	cleanup()

	downloads := t.TempDir()
	t.Cleanup(cleanup)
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

	run(t, downloaded, "service", "install", "-quiet")
	serving(t, m)
	if got := exePath(t, m, "shade"); !strings.EqualFold(got, installed) {
		t.Errorf("shade runs %s, want %s", got, installed)
	}
	if _, err := os.Stat(shortcut); err != nil {
		t.Errorf("Start menu shortcut: %v", err)
	}
	for _, scheme := range []string{"shade", "govpn"} {
		if got, want := value(t, `Software\Classes\`+scheme+`\shell\open\command`, ""), `"`+installed+`" "%1"`; got != want {
			t.Errorf("%s:// opens %s, want %s", scheme, got, want)
		}
	}
	if got, want := value(t, uninstallKey, "UninstallString"), `"`+installed+`" service uninstall`; got != want {
		t.Errorf("the list of apps uninstalls with %s, want %s", got, want)
	}

	// As Windows' list of apps runs it: from the install, whose executable is in use.
	run(t, installed, "service", "uninstall", "-quiet")
	waitFor(t, "the shade service gone", func() bool { return !exists(m, "shade") })
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Errorf("%s left behind: %v", installed, err)
	}
	if _, err := os.Stat(shortcut); !os.IsNotExist(err) {
		t.Errorf("Start menu shortcut left behind: %v", err)
	}
	for _, k := range keys {
		if key, err := registry.OpenKey(registry.LOCAL_MACHINE, k, registry.QUERY_VALUE); err == nil {
			_ = key.Close()
			t.Errorf(`HKLM\%s left behind`, k)
		}
	}
	if data, err := os.ReadFile(session); err != nil || string(data) != "signed in" {
		t.Errorf("the person's config folder lost the session: %q, %v", data, err)
	}

	run(t, downloaded, "service", "install", "-quiet")
	serving(t, m)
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
		return state(m, "shade") == svc.Running && answers(t, control.PipeName, pid(m, "shade"))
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
