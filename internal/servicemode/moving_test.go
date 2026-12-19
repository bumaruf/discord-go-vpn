package servicemode

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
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
	m.Move = func() (bool, error) {
		m.steps = append(m.steps, "move")
		return moved, moveErr
	}
	m.RemoveOldFolder = func() { m.steps = append(m.steps, "remove the old folder") }
	m.Register = func(exe string) error {
		m.steps = append(m.steps, "register "+exe)
		return nil
	}
	m.RemoveLeftovers = func(paths []string) { m.steps = append(m.steps, removal(paths)) }
	for _, name := range append([]string{exe}, beside...) {
		write(t, filepath.Join(dir, "Downloads", name))
	}
	write(t, m.Installed)
	return m
}

func TestTheV1ServiceUpdatedInPlaceLeavesOnlyTheInstall(t *testing.T) {
	for _, tc := range []struct {
		name      string
		exe       string
		beside    []string
		moved     bool
		moveErr   error
		wantStops bool
		wantSteps []string
	}{
		{
			name: "with the app beside it: it moves, registers the install and removes the v1",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"}, moved: true, wantStops: true,
			wantSteps: []string{"move", "register INSTALLED", "remove govpn.exe govpn-app.exe"},
		},
		{
			name: "alone", exe: "govpn.exe", moved: true, wantStops: true,
			wantSteps: []string{"move", "register INSTALLED", "remove govpn.exe"},
		},
		{
			// The person's own copy, registered under the old name by a build before v1.1.3's.
			name: "from a file with the current name: it moves and registers, removing nothing",
			exe:  "shade.exe", beside: []string{"govpn-app.exe"}, moved: true, wantStops: true,
			wantSteps: []string{"move", "register INSTALLED"},
		},
		{
			name: "a failed move keeps the v1 serving as it was",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"}, moveErr: errors.New("shade did not answer"),
			wantSteps: []string{"move"},
		},
		{
			// A dev build, or no old service to move.
			name: "nothing to move", exe: "govpn.exe",
			wantSteps: []string{"move"},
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
		})
	}
}

// The service under the current name runs from the install, and only tidies the folder an
// unreleased build left (servicemove.Mover.RemoveLeftovers).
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
func TestAFailedRegistrationStillLeavesTheOldService(t *testing.T) {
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
	if want := []string{"move", "register", "remove govpn.exe"}; !slices.Equal(m.steps, want) {
		t.Errorf("steps = %q, want %q", m.steps, want)
	}
}
