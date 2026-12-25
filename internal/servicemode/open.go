package servicemode

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/serviceinstall"
)

// Opening is the Windows window's start: the window opens only from the install, so
// shade.exe opened from anywhere else installs itself, or reopens the install there is.
type Opening struct {
	// Exe is this executable; Installed is the install's.
	Exe, Installed string
	// Arch is this executable's architecture; Machine is the computer's.
	Arch, Machine string
	// Registered says the service is.
	Registered func() bool
	// Install installs from Exe, as administrator, and returns once it's done.
	Install func() error
	// Reopen starts Installed with the window's arguments.
	Reopen func(args []string) error
}

// Here reports whether this process opens the window; otherwise Installed was reopened
// with args, after installing it if it wasn't.
func (o Opening) Here(args []string) (bool, error) {
	here, err := serviceinstall.SamePath(o.Exe, o.Installed)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(o.Installed)
	if errors.Is(err, fs.ErrNotExist) && o.Arch != o.Machine {
		return false, fmt.Errorf("este arquivo não é o certo para o seu computador: baixe o shade-windows-%s.exe", o.Machine)
	}
	if err != nil || !o.Registered() {
		if err := o.Install(); err != nil {
			return false, err
		}
	}
	if here {
		return true, nil
	}
	return false, o.Reopen(args)
}
