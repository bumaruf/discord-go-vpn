//go:build e2e && windows

package winservice

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	v1Binary = "v1.1.3"
)

// TestV1ExeOpenedByHand is the v1 console that v1.1.3's update relaunched, or the person
// opening govpn.exe again: this checkout's binary in govpn.exe's place, beside the v1 app that
// starts with the session, with v1.1.3's service stopped after updating itself or with no
// service. Opening it leaves only the install, and the window opened from there.
func TestV1ExeOpenedByHand(t *testing.T) {
	for _, withService := range []bool{true, false} {
		name := "without the v1 service"
		if withService {
			name = "with the v1 service stopped by its update"
		}
		t.Run(name, func(t *testing.T) {
			mc := newMachine(t)
			downloads := t.TempDir()
			t.Cleanup(mc.clean)
			exe := v1Layout(t, downloads)
			if withService {
				register(t, mc.m, "govpn", exe)
			}

			// The job is an administrator: the install's UAC prompt doesn't show.
			run(t, exe, "--hidden")

			serving(t, mc.m)
			if exists(mc.m, "govpn") {
				t.Error("the govpn service is still registered")
			}
			onlyTheInstall(t, downloads)
			mc.installed(t)
			mc.startsWithSession(t)
		})
	}
}

// TestV1ExeOpenedWhileItsServiceMoves is v1.1.4, whose service comes back by itself after
// updating, with the person opening govpn.exe at that moment: both wait for the lock this test
// holds and then race for it. Whoever wins, no one fails and only the install is left.
func TestV1ExeOpenedWhileItsServiceMoves(t *testing.T) {
	mc := newMachine(t)
	downloads := t.TempDir()
	t.Cleanup(mc.clean)
	exe := v1Layout(t, downloads)
	release, err := servicemove.TryLock(filepath.Join(filepath.Dir(mc.dir), servicemove.LockFile))
	if err != nil {
		t.Fatal(err)
	}
	unlock := sync.OnceFunc(release)
	defer unlock()
	install(t, mc.m, "govpn", exe)
	// An install holding the lock stops the service that waits for it.
	time.Sleep(2 * time.Second)
	if stop(mc.m, "govpn"); state(mc.m, "govpn") != svc.Stopped {
		t.Fatal("govpn doesn't stop while it waits for the lock")
	}
	restart(t, mc.m, "govpn")
	var out bytes.Buffer
	opened := exec.Command(exe, "--hidden")
	opened.Stdout, opened.Stderr = &out, &out
	if err := opened.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Second)
	if exists(mc.m, "shade") {
		t.Error("shade was registered while another process held the lock")
	}
	unlock()

	if err := opened.Wait(); err != nil {
		t.Errorf("govpn.exe opened by hand: %v\n%s", err, out.String())
	}
	serving(t, mc.m)
	waitFor(t, "govpn gone", func() bool { return !exists(mc.m, "govpn") })
	mc.installed(t)
	onlyTheInstall(t, downloads)
}

// startsWithSession opens the window from the install, as the Start menu does, and checks
// that the session starts the install instead of the v1 app. The window's first run on a
// machine turns its own start on, under its own name, in place of the one it adopted.
func (mc *machine) startsWithSession(t *testing.T) {
	t.Helper()
	if err := exec.Command(mc.exe, "--hidden").Start(); err != nil {
		t.Fatal(err)
	}
	want := `"` + mc.exe + `" --hidden`
	waitFor(t, "the v1 app's start with the session on the install", func() bool {
		commands := startCommands(t)
		return slices.Contains(commands, want) && !slices.ContainsFunc(commands, func(c string) bool {
			return strings.Contains(strings.ToLower(c), "govpn-app.exe")
		})
	})
}

// v1Layout puts in dir what v1.1.3 leaves once its update brought this release: govpn.exe, the
// one it replaced moved aside, and the app beside them, which the update no longer reaches and
// the session starts. It returns govpn.exe.
func v1Layout(t *testing.T, dir string) string {
	t.Helper()
	exe := filepath.Join(dir, "govpn.exe")
	build(t, exe)
	for _, name := range []string{"govpn.exe.old", "govpn-app.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v1Binary), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	startWithSession(t, `"`+filepath.Join(dir, "govpn-app.exe")+`" --hidden`)
	return exe
}

// removed waits for paths to go once the processes holding them end.
func removed(t *testing.T, paths ...string) {
	t.Helper()
	waitFor(t, fmt.Sprint(paths, " removed"), func() bool {
		for _, path := range paths {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				return false
			}
		}
		return true
	})
}

// onlyTheInstall waits for the v1's files to go from dir once the processes holding them end,
// which comes after the install's registration.
func onlyTheInstall(t *testing.T, dir string) {
	t.Helper()
	waitFor(t, "the v1's files removed from "+dir, func() bool {
		entries, err := os.ReadDir(dir)
		return err == nil && len(entries) == 0
	})
}

// startWithSession has the job's user start command with the session, as the v1 app turned
// itself on, under the name it used.
func startWithSession(t *testing.T, command string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetStringValue("Go VPN", command); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
			// The v1 app's name, and the window's own.
			for _, name := range []string{"Go VPN", "shade"} {
				_ = k.DeleteValue(name)
			}
			_ = k.Close()
		}
	})
}

func startCommands(t *testing.T) []string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	for _, name := range names {
		if v, _, err := k.GetStringValue(name); err == nil {
			commands = append(commands, v)
		}
	}
	return commands
}
