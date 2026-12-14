//go:build e2e && windows

package winservice

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

const (
	version   = "v9.9.9"
	updatePkg = "github.com/bumaruf/discord-go-vpn/internal/update"
	timeout   = 2 * time.Minute
)

// TestMoveFromGovpnToShade registers the service as v1.1.3 did, from the folder where the person
// ran govpn.exe service install, with this checkout's binary as an update leaves it there, and
// checks the move on the real SCM: first with the new service unable to serve, then working.
func TestMoveFromGovpnToShade(t *testing.T) {
	m, err := mgr.Connect()
	if err != nil {
		t.Fatalf("the SCM (the job runs as administrator): %v", err)
	}
	t.Cleanup(func() { _ = m.Disconnect() })
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	oldDir, newDir := filepath.Join(programFiles, "Go VPN"), filepath.Join(programFiles, "Shade")
	cleanup := func() {
		for _, name := range []string{"shade", "govpn"} {
			stopAndDelete(m, name)
		}
		_ = os.RemoveAll(oldDir)
		_ = os.RemoveAll(newDir)
	}
	cleanup()

	// Where a person downloaded it; the Go VPN folder stands for what an unreleased build left.
	downloads := t.TempDir()
	// Registered after TempDir, so it runs before TempDir's removal: the services hold files there.
	t.Cleanup(cleanup)
	oldExe := filepath.Join(downloads, "govpn.exe")
	build(t, oldExe)
	marker := filepath.Join(downloads, "shade-migration-failed")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("a new service that can't serve keeps the old one", func(t *testing.T) {
		// Holding the new pipe, as any user could, and answering on it: the move must not take
		// this for the new service.
		squatter := squat(t)
		install(t, m, "govpn", oldExe)

		waitFor(t, "the failed move's marker", func() bool {
			data, _ := os.ReadFile(marker)
			return strings.TrimSpace(string(data)) == version
		})
		if exists(m, "shade") {
			t.Error("the shade service was left registered")
		}
		if _, err := os.Stat(newDir); !os.IsNotExist(err) {
			t.Errorf("%s was left behind: %v", newDir, err)
		}
		// The old service, which also serves the new pipe, comes back once it's free.
		_ = squatter.Close()
		waitFor(t, "govpn serving", func() bool { return state(m, "govpn") == svc.Running && answers(t, control.PipeName, pid(m, "govpn")) })
		if !exists(m, "govpn") {
			t.Fatal("the govpn service is gone")
		}
	})

	t.Run("the app's restart of a service the update stopped moves it", func(t *testing.T) {
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
		// v1.1.3 exits after updating, and its SCM entry has no restart for that: it stays
		// stopped until the next boot.
		stop(m, "govpn")
		if !servicemove.Stopped() {
			t.Fatal("the app does not see the service stopped")
		}
		exe, err := servicemove.Executable()
		if err != nil || !strings.EqualFold(exe, oldExe) {
			t.Fatalf("the app would run %q (%v), want %s", exe, err, oldExe)
		}
		// The app's "Reiniciar serviço" call; the job is an administrator, so no UAC prompt shows.
		if err := console.RunElevated(exe, "service start", windows.SW_HIDE); err != nil {
			t.Fatalf("RunElevated(%s service start): %v", exe, err)
		}

		waitFor(t, "shade serving and govpn gone", func() bool {
			return !exists(m, "govpn") && state(m, "shade") == svc.Running && answers(t, control.PipeName, pid(m, "shade"))
		})
		// The legacy pipe, for a tray or app from before the move, once govpn left it.
		waitFor(t, "shade on the old pipe", func() bool { return answers(t, `\\.\pipe\govpn`, pid(m, "shade")) })
		if got := exePath(t, m, "shade"); !strings.EqualFold(got, filepath.Join(newDir, "shade.exe")) {
			t.Errorf("shade runs %s", got)
		}

		// A shortcut to the downloaded govpn.exe keeps working: it is the same program and reaches
		// the shade service, which it leaves running.
		running := pid(m, "shade")
		if out, err := exec.Command(oldExe, "service", "start").CombinedOutput(); err != nil {
			t.Fatalf("govpn.exe service start after the move: %v\n%s", err, out)
		}
		if got := pid(m, "shade"); got != running {
			t.Errorf("govpn.exe restarted the shade service (pid %d, was %d)", got, running)
		}

		// The old Program Files folder goes at shade's next start, govpn being gone.
		restart(t, m, "shade")
		waitFor(t, oldDir+" removed", func() bool { _, err := os.Stat(oldDir); return os.IsNotExist(err) })
	})
}

func build(t *testing.T, out string) {
	t.Helper()
	// Any release version moves; the dead URL keeps the updater off GitHub.
	ldflags := "-X " + updatePkg + ".Version=" + version + " -X " + updatePkg + ".releasesURL=http://127.0.0.1:9"
	cmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", out, "./cmd/shade")
	cmd.Dir = filepath.Join("..", "..")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
}

// install registers name as v1.1.3's service install did: no restart after a non-crash exit,
// which the new binary turns on when it starts.
func install(t *testing.T, m *mgr.Mgr, name, exe string) {
	t.Helper()
	s, err := m.CreateService(name, exe, mgr.Config{DisplayName: "Go VPN", StartType: mgr.StartAutomatic}, "service")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
}

// squat holds the shade pipe and greets whoever dials it, as the service does.
func squat(t *testing.T) net.Listener {
	t.Helper()
	l, err := winio.ListenPipe(control.PipeName, nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = json.NewEncoder(c).Encode(control.Event{Hello: &control.Hello{Version: version}})
			_ = c.Close()
		}
	}()
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// answers reports whether the process want serves name and greets.
func answers(t *testing.T, name string, want uint32) bool {
	t.Helper()
	conn, err := control.DialPipe(name)
	if err != nil {
		return false
	}
	defer conn.Close()
	var server uint32
	pipe, ok := conn.Raw().(interface{ Fd() uintptr })
	if !ok || windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &server) != nil || server != want || want == 0 {
		return false
	}
	_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
	var e control.Event
	return conn.Receive(&e) == nil && e.Hello != nil && e.Hello.Version == version
}

func exists(m *mgr.Mgr, name string) bool {
	s, err := m.OpenService(name)
	if err != nil {
		return false
	}
	defer s.Close()
	// A deleted service may linger until its process ends; this errs toward "exists".
	_, err = s.Query()
	return !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE)
}

func query(m *mgr.Mgr, name string) (svc.Status, bool) {
	s, err := m.OpenService(name)
	if err != nil {
		return svc.Status{}, false
	}
	defer s.Close()
	st, err := s.Query()
	return st, err == nil
}

func state(m *mgr.Mgr, name string) svc.State {
	st, _ := query(m, name)
	return st.State
}

func pid(m *mgr.Mgr, name string) uint32 {
	st, _ := query(m, name)
	return st.ProcessId
}

func exePath(t *testing.T, m *mgr.Mgr, name string) string {
	t.Helper()
	s, err := m.OpenService(name)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		t.Fatal(err)
	}
	exe, _, _ := strings.Cut(strings.TrimPrefix(cfg.BinaryPathName, `"`), `"`)
	return exe
}

func restart(t *testing.T, m *mgr.Mgr, name string) {
	t.Helper()
	stop(m, name)
	s, err := m.OpenService(name)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
}

func stop(m *mgr.Mgr, name string) {
	s, err := m.OpenService(name)
	if err != nil {
		return
	}
	defer s.Close()
	_, _ = s.Control(svc.Stop)
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return
		}
	}
}

func stopAndDelete(m *mgr.Mgr, name string) {
	stop(m, name)
	if s, err := m.OpenService(name); err == nil {
		_ = s.Delete()
		_ = s.Close()
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(time.Second) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}
