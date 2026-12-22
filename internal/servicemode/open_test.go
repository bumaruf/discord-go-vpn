package servicemode

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type services map[string]bool

func (s services) Exists(name string) bool { return s[name] }

// opening is a machine where Shade may be installed in Program Files, with shade.exe
// opened from Downloads or from there.
type opening struct {
	Opening
	steps []string
	fail  error
}

// newOpening opens exe, a file in Downloads with beside next to it.
func newOpening(t *testing.T, exe string, beside []string, registered services, installedExe bool) *opening {
	t.Helper()
	dir := t.TempDir()
	o := &opening{}
	o.Exe = filepath.Join(dir, "Downloads", exe)
	o.Installed = filepath.Join(dir, "Program Files", "Shade", "shade.exe")
	o.Services = registered
	o.Install = func() error {
		o.steps = append(o.steps, "install")
		return o.fail
	}
	o.RemoveV1 = func(paths []string) { o.steps = append(o.steps, removal(paths)) }
	o.Reopen = func(args []string) error {
		o.steps = append(o.steps, "reopen "+o.Installed+" "+strings.Join(args, " "))
		return nil
	}
	for _, name := range append([]string{exe}, beside...) {
		write(t, filepath.Join(dir, "Downloads", name))
	}
	if installedExe {
		write(t, o.Installed)
	}
	return o
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("shade.exe"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// removal is the step that removes paths, by their names.
func removal(paths []string) string {
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	return "remove " + strings.Join(names, " ")
}

func (o *opening) fromInstall() { o.Exe = o.Installed }

func TestTheWindowOpensFromTheInstall(t *testing.T) {
	link := []string{"shade://join/abc"}
	for _, tc := range []struct {
		name         string
		exe          string
		beside       []string
		registered   services
		installedExe bool
		fromInstall  bool
		wantHere     bool
		wantSteps    []string
	}{
		{
			name:       "installed: it opens directly",
			registered: services{"shade": true}, installedExe: true, fromInstall: true,
			wantHere: true,
		},
		{
			name:     "downloaded on a fresh machine: it installs and reopens from Program Files",
			wantHere: false, wantSteps: []string{"install", "reopen"},
		},
		{
			name:       "a downloaded copy with Shade installed: it reopens the install, asking for nothing",
			registered: services{"shade": true}, installedExe: true,
			wantHere: false, wantSteps: []string{"reopen"},
		},
		{
			name:         "the program without its service: it installs again and opens here",
			installedExe: true, fromInstall: true,
			wantHere: true, wantSteps: []string{"install"},
		},
		{
			name:       "the service without its program: it installs and reopens",
			registered: services{"shade": true},
			wantHere:   false, wantSteps: []string{"install", "reopen"},
		},
		{
			// Installing moves the v1 service to the current one.
			name:       "only the service under the old name: it installs and reopens",
			registered: services{"govpn": true}, installedExe: true,
			wantHere: false, wantSteps: []string{"install", "reopen"},
		},
		{
			name: "the v1 exe while its service moves: it installs, which waits for the move",
			exe:  "govpn.exe", registered: services{"govpn": true, "shade": true}, installedExe: true,
			wantHere: false, wantSteps: []string{"install", "reopen", "remove govpn.exe"},
		},
		{
			name:       "the install while the old service goes: it opens directly",
			registered: services{"govpn": true, "shade": true}, installedExe: true, fromInstall: true,
			wantHere: true,
		},
		{
			// v1.1.3's update put this release over govpn.exe and relaunched it.
			name: "the v1 exe on a machine without its service: it installs, removes the v1 and reopens",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"},
			wantHere: false, wantSteps: []string{"install", "reopen", "remove govpn.exe govpn-app.exe"},
		},
		{
			name: "the v1 exe with its service: it installs, removes the v1 and reopens",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"}, registered: services{"govpn": true},
			wantHere: false, wantSteps: []string{"install", "reopen", "remove govpn.exe govpn-app.exe"},
		},
		{
			name: "the v1 exe without the app beside it",
			exe:  "govpn.exe", registered: services{"govpn": true},
			wantHere: false, wantSteps: []string{"install", "reopen", "remove govpn.exe"},
		},
		{
			// As after the old service moved itself, or with v2 installed beside a v1 download.
			name: "the v1 exe with Shade installed: it removes the v1 and reopens, asking for nothing",
			exe:  "govpn.exe", beside: []string{"govpn-app.exe"},
			registered: services{"shade": true}, installedExe: true,
			wantHere: false, wantSteps: []string{"reopen", "remove govpn.exe govpn-app.exe"},
		},
		{
			// The old service's move made the v1 app a copy of the install, which the session starts.
			name: "the v1 app's copy of the install, at the next login: it reopens the install and removes the v1",
			exe:  "govpn-app.exe", beside: []string{"govpn-app.exe.old"},
			registered: services{"shade": true}, installedExe: true,
			wantHere: false, wantSteps: []string{"reopen", "remove govpn-app.exe govpn-app.exe.old"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := tc.exe
			if exe == "" {
				exe = "shade.exe"
			}
			o := newOpening(t, exe, tc.beside, tc.registered, tc.installedExe)
			if tc.fromInstall {
				o.fromInstall()
			}
			here, err := o.Here(link)
			if err != nil {
				t.Fatalf("Here: %v", err)
			}
			if here != tc.wantHere {
				t.Errorf("opens here: %v, want %v", here, tc.wantHere)
			}
			var want []string
			for _, s := range tc.wantSteps {
				if s == "reopen" {
					s = "reopen " + o.Installed + " " + link[0]
				}
				want = append(want, s)
			}
			if !slices.Equal(o.steps, want) {
				t.Errorf("steps = %q, want %q", o.steps, want)
			}
		})
	}
}

// A declined UAC prompt or a failed install opens nothing and removes nothing: no window
// without its service, and the v1 stays as it was.
func TestAFailedInstallOpensNothing(t *testing.T) {
	for _, fromInstall := range []bool{false, true} {
		o := newOpening(t, "govpn.exe", []string{"govpn-app.exe"}, nil, fromInstall)
		if fromInstall {
			o.fromInstall()
		}
		o.fail = errors.New("cancelled")
		here, err := o.Here(nil)
		if err == nil || here {
			t.Errorf("from the install %v: Here = %v, %v; want an error", fromInstall, here, err)
		}
		if !slices.Equal(o.steps, []string{"install"}) {
			t.Errorf("from the install %v: steps = %q, want only the install", fromInstall, o.steps)
		}
	}
}
