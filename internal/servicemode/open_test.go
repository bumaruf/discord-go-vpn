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

func newOpening(t *testing.T, registered services, installedExe bool) *opening {
	t.Helper()
	dir := t.TempDir()
	o := &opening{}
	o.Exe = filepath.Join(dir, "Downloads", "shade.exe")
	o.Installed = filepath.Join(dir, "Program Files", "Shade", "shade.exe")
	o.Services = registered
	o.Install = func() error {
		o.steps = append(o.steps, "install")
		return o.fail
	}
	o.Reopen = func(args []string) error {
		o.steps = append(o.steps, "reopen "+o.Installed+" "+strings.Join(args, " "))
		return nil
	}
	write(t, o.Exe)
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

func (o *opening) fromInstall() { o.Exe = o.Installed }

func TestTheWindowOpensFromTheInstall(t *testing.T) {
	link := []string{"shade://join/abc"}
	for _, tc := range []struct {
		name         string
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := newOpening(t, tc.registered, tc.installedExe)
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

// A declined UAC prompt or a failed install opens nothing: no window without its service.
func TestAFailedInstallOpensNothing(t *testing.T) {
	for _, fromInstall := range []bool{false, true} {
		o := newOpening(t, nil, fromInstall)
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
