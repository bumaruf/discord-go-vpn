package servicemode

import (
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// Opening is the Windows window's start: the window opens only from the install, so
// shade.exe opened from anywhere else installs itself, or reopens the install there is.
type Opening struct {
	// Exe is this executable; Installed is the install's.
	Exe, Installed string
	Services       interface{ Exists(name string) bool }
	// Install installs from Exe, as administrator, and returns once it's done.
	Install func() error
	// RemoveV1 removes paths once this process, which holds them, is gone.
	RemoveV1 func(paths []string)
	// Reopen starts Installed with the window's arguments.
	Reopen func(args []string) error
}

// Here reports whether this process opens the window; otherwise Installed was reopened
// with args, after installing it if it wasn't, and the v1 install Exe was goes (v1Files).
func (o Opening) Here(args []string) (bool, error) {
	here, err := servicemove.SamePath(o.Exe, o.Installed)
	if err != nil {
		return false, err
	}
	if !o.installed(here) {
		if err := o.Install(); err != nil {
			return false, err
		}
	}
	if here {
		return true, nil
	}
	if err := o.Reopen(args); err != nil {
		return false, err
	}
	if left := v1Files(o.Exe); len(left) > 0 {
		o.RemoveV1(left)
	}
	return false, nil
}

// installed needs the service under the current name: the old one is a v1 install, which
// installing moves. With both, a move is under way or was cut short, and may still undo the
// install: opened from elsewhere, installing waits for it and finishes it, before Exe goes.
func (o Opening) installed(here bool) bool {
	_, err := os.Stat(o.Installed)
	return err == nil && o.Services.Exists(servicemove.Name) && (here || !o.Services.Exists(servicemove.LegacyName))
}
