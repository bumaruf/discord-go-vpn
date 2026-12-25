package servicemode

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// opening is a machine where Shade may be installed in Program Files, with shade.exe
// opened from Downloads or from there.
type opening struct {
	Opening
	steps []string
	fail  error
}

// newOpening opens shade.exe in Downloads.
func newOpening(t *testing.T, registered, installedExe bool) *opening {
	t.Helper()
	dir := t.TempDir()
	o := &opening{}
	o.Exe = filepath.Join(dir, "Downloads", "shade.exe")
	o.Installed = filepath.Join(dir, "Program Files", "Shade", "shade.exe")
	o.Registered = func() bool { return registered }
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
		registered   bool
		installedExe bool
		fromInstall  bool
		wantHere     bool
		wantSteps    []string
	}{
		{
			name:       "installed: it opens directly",
			registered: true, installedExe: true, fromInstall: true,
			wantHere: true,
		},
		{
			name:     "downloaded on a fresh machine: it installs and reopens from Program Files",
			wantHere: false, wantSteps: []string{"install", "reopen"},
		},
		{
			name:       "a downloaded copy with Shade installed: it reopens the install, asking for nothing",
			registered: true, installedExe: true,
			wantHere: false, wantSteps: []string{"reopen"},
		},
		{
			name:         "the program without its service: it installs again and opens here",
			installedExe: true, fromInstall: true,
			wantHere: true, wantSteps: []string{"install"},
		},
		{
			name:       "the service without its program: it installs and reopens",
			registered: true,
			wantHere:   false, wantSteps: []string{"install", "reopen"},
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

// A declined UAC prompt or a failed install opens nothing: no window without its
// service.
func TestAFailedInstallOpensNothing(t *testing.T) {
	for _, fromInstall := range []bool{false, true} {
		o := newOpening(t, false, fromInstall)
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

// An emulated shade.exe can't load the rooms' driver, and it updates to its own architecture for good.
func TestAnotherArchitecturesFileDoesNotInstall(t *testing.T) {
	for _, tc := range []struct {
		name         string
		installedExe bool
		wantSteps    []string
	}{
		{name: "a fresh machine: it stops"},
		{name: "already installed that way: it still repairs the service", installedExe: true, wantSteps: []string{"install"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := newOpening(t, false, tc.installedExe)
			if tc.installedExe {
				o.fromInstall()
			}
			o.Arch, o.Machine = "amd64", "arm64"
			_, err := o.Here(nil)
			if (err == nil) != tc.installedExe {
				t.Errorf("Here = %v", err)
			}
			if err != nil && !strings.Contains(err.Error(), "shade-windows-arm64.exe") {
				t.Errorf("the error %q doesn't name the file to download", err)
			}
			if !slices.Equal(o.steps, tc.wantSteps) {
				t.Errorf("steps = %q, want %q", o.steps, tc.wantSteps)
			}
		})
	}
}
