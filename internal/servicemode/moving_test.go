package servicemode

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// moving is the service starting on a machine where it may run from Program Files or, as the
// v1's govpn service, from wherever the person ran govpn.exe.
type moving struct {
	Moving
	steps []string
}

func newMoving(t *testing.T, exe string, beside []string, moved bool, moveErr error) *moving {
	t.Helper()
	dir := t.TempDir()
	m := &moving{}
	m.Exe = filepath.Join(dir, "Downloads", exe)
	m.Installed = filepath.Join(dir, "Program Files", "Shade", "shade.exe")
	m.Lock = func() (func(), error) {
		m.steps = append(m.steps, "lock")
		return func() { m.steps = append(m.steps, "unlock") }, nil
	}
	m.Move = func() (bool, error) {
		m.steps = append(m.steps, "move")
		return moved, moveErr
	}
	m.RemoveOldFolder = func() { m.steps = append(m.steps, "remove the old folder") }
	m.Register = func(exe string) error {
		m.steps = append(m.steps, "register "+exe)
		return nil
	}
	m.RemoveV1 = func(paths []string) { m.steps = append(m.steps, removal(paths)) }
	for _, name := range append([]string{exe}, beside...) {
		write(t, filepath.Join(dir, "Downloads", name))
	}
	if err := os.MkdirAll(filepath.Dir(m.Installed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.Installed, []byte(installedBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	return m
}

const installedBinary = "the install's shade.exe"

func TestTheV1ServiceUpdatedInPlaceLeavesOnlyTheInstall(t *testing.T) {
	for _, tc := range []struct {
		name      string
		exe       string
		beside    []string
		moved     bool
		moveErr   error
		wantStops bool
		wantSteps []string
		// wantForwarded are the apps beside exe that became copies of the install.
		wantForwarded []string
	}{
		{
			// The person's session starts the app and points their links at it, which only their
			// session can change: the copy, run at their next login, reopens the install.
			name: "with the app beside it: it moves, registers the install, makes the app a copy of it and removes the rest",
			exe:  "govpn.exe", beside: []string{"govpn.exe.old", "govpn-app.exe", "govpn-app.exe.old"}, moved: true, wantStops: true,
			wantSteps:     []string{"lock", "move", "register INSTALLED", "remove govpn.exe govpn.exe.old", "unlock"},
			wantForwarded: []string{"govpn-app.exe"},
		},
		{
			name: "alone", exe: "govpn.exe", moved: true, wantStops: true,
			wantSteps: []string{"lock", "move", "register INSTALLED", "remove govpn.exe", "unlock"},
		},
		{
			// The person's own copy, registered under the old name by a build before v1.1.3's.
			name: "from a file with the current name: it moves and registers, removing nothing",
			exe:  "shade.exe", beside: []string{"govpn-app.exe"}, moved: true, wantStops: true,
			wantSteps: []string{"lock", "move", "register INSTALLED", "unlock"},
		},
		{
			name: "a failed move keeps the v1 serving as it was",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"}, moveErr: errors.New("shade did not answer"),
			wantSteps: []string{"lock", "move", "unlock"},
		},
		{
			// A dev build, or no old service to move.
			name: "nothing to move", exe: "govpn.exe",
			wantSteps: []string{"lock", "move", "unlock"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t, tc.exe, tc.beside, tc.moved, tc.moveErr)
			stops, err := m.Run()
			if !errors.Is(err, tc.moveErr) {
				t.Errorf("Run error = %v, want %v", err, tc.moveErr)
			}
			if stops != tc.wantStops {
				t.Errorf("the service stops: %v, want %v", stops, tc.wantStops)
			}
			var want []string
			for _, s := range tc.wantSteps {
				if s == "register INSTALLED" {
					s = "register " + m.Installed
				}
				want = append(want, s)
			}
			if !slices.Equal(m.steps, want) {
				t.Errorf("steps = %q, want %q", m.steps, want)
			}
			for _, name := range tc.beside {
				// Making a copy over the app replaces what its update moved aside.
				data, err := os.ReadFile(filepath.Join(filepath.Dir(m.Exe), name))
				if os.IsNotExist(err) && strings.HasSuffix(name, ".old") {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if forwarded := string(data) == installedBinary; forwarded != slices.Contains(tc.wantForwarded, name) {
					t.Errorf("%s is a copy of the install: %v, want %v", name, forwarded, !forwarded)
				}
			}
		})
	}
}

// The service under the current name runs from the install, and only tidies the folder an
// unreleased build left (servicemove.Mover.RemoveLeftovers). It takes no lock: whoever holds
// it is waiting for this service to answer.
func TestTheServiceFromTheInstallServes(t *testing.T) {
	m := newMoving(t, "shade.exe", nil, false, nil)
	m.Exe = m.Installed
	stops, err := m.Run()
	if err != nil || stops {
		t.Errorf("Run = %v, %v; want it to serve", stops, err)
	}
	if want := []string{"remove the old folder"}; !slices.Equal(m.steps, want) {
		t.Errorf("steps = %q, want %q", m.steps, want)
	}
}

// A shortcut or link the install couldn't register doesn't take the service back.
func TestAFailedRegistrationStillRetiresTheOldService(t *testing.T) {
	m := newMoving(t, "govpn.exe", nil, true, nil)
	failed := errors.New("access denied")
	m.Register = func(string) error {
		m.steps = append(m.steps, "register")
		return failed
	}
	stops, err := m.Run()
	if !stops || !errors.Is(err, failed) {
		t.Errorf("Run = %v, %v; want the service to stop, reporting %v", stops, err, failed)
	}
	if want := []string{"lock", "move", "register", "remove govpn.exe", "unlock"}; !slices.Equal(m.steps, want) {
		t.Errorf("steps = %q, want %q", m.steps, want)
	}
}

// The lock never came, or the service was told to stop while it waited.
func TestTheOldServiceMovesNothingWithoutTheLock(t *testing.T) {
	m := newMoving(t, "govpn.exe", nil, true, nil)
	m.Lock = func() (func(), error) { return nil, servicemove.ErrLocked }
	stops, err := m.Run()
	if stops || !errors.Is(err, servicemove.ErrLocked) || len(m.steps) != 0 {
		t.Errorf("Run = %v, %v after %q; want it to do nothing", stops, err, m.steps)
	}
}
