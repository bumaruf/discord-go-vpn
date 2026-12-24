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
)

const (
	version   = "v9.9.9"
	updatePkg = "github.com/bumaruf/discord-go-vpn/internal/update"
	timeout   = 2 * time.Minute
)

// build compiles the shade.exe a release ships: the window program, which the SCM runs as the
// service.
func build(t *testing.T, out string) {
	t.Helper()
	// The dead URL keeps the updater off GitHub.
	buildAs(t, out, version, "-X "+updatePkg+".releasesURL=http://127.0.0.1:9")
}

func buildAs(t *testing.T, out, version, ldflags string) {
	t.Helper()
	root := filepath.Join("..", "..")
	embedFrontend(t, root)
	ldflags = "-H windowsgui -X " + updatePkg + ".Version=" + version + " " + ldflags
	cmd := exec.Command("go", "build", "-tags", "app,production", "-ldflags", ldflags, "-o", out, "./cmd/shade-app")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
}

// embedFrontend stands in for the app's built frontend, which the job doesn't build and the
// service never shows.
func embedFrontend(t *testing.T, root string) {
	t.Helper()
	dist := filepath.Join(root, "cmd", "shade-app", "frontend", "dist")
	if _, err := os.Stat(dist); err == nil {
		return
	}
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dist) })
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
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

// greeting is the release the shade service serves on its pipe, or empty.
func greeting(t *testing.T, m *mgr.Mgr) string {
	t.Helper()
	want := pid(m, "shade")
	conn, err := control.DialPipe(control.PipeName)
	if err != nil {
		return ""
	}
	defer conn.Close()
	var server uint32
	pipe, ok := conn.Raw().(interface{ Fd() uintptr })
	if !ok || windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &server) != nil || server != want || want == 0 {
		return ""
	}
	_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
	var e control.Event
	if conn.Receive(&e) != nil || e.Hello == nil {
		return ""
	}
	return e.Hello.Version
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
