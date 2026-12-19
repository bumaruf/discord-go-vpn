package servicemode

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

// OpenFromInstall runs before the window opens. Opened from anywhere but the install, it
// installs (behind the UAC prompt) and reopens the install with args; when this process
// doesn't open the window, it exits with code.
func OpenFromInstall(args []string) (bool, int) {
	exe, err := os.Executable()
	if err != nil {
		return failedOpening(err)
	}
	installed, err := installedExe()
	if err != nil {
		return failedOpening(err)
	}
	here, err := Opening{
		Exe: exe, Installed: installed, Services: servicemove.Registered{},
		Install: func() error { return installElevated(exe) },
		Reopen:  func(args []string) error { return StartInstalled(args, nil) },
	}.Here(args)
	switch {
	case errors.Is(err, errInstallReported):
		return false, 1
	case err != nil:
		return failedOpening(err)
	case !here:
		return false, 0
	}
	// Versions before the install pointed the person's own links, which win over the
	// machine's, at wherever they ran from.
	_ = registerSchemes(registry.CURRENT_USER, exe)
	return true, 0
}

// StartInstalled starts the install's window with args, and env replacing those variables in
// this process's environment.
func StartInstalled(args, env []string) error {
	installed, err := installedExe()
	if err != nil {
		return err
	}
	cmd := exec.Command(installed, args...)
	cmd.Dir = filepath.Dir(installed)
	if env != nil {
		// exec.Cmd keeps the last value of a name.
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd.Start()
}

// errInstallReported is a failed install, which told the person why.
var errInstallReported = errors.New("install failed")

func installElevated(exe string) error {
	code, err := console.RunElevatedAndWait(exe, Command+" install -quiet", windows.SW_HIDE)
	switch {
	case errors.Is(err, windows.ERROR_CANCELLED):
		return errors.New("o Shade precisa de permissão de administrador para se instalar")
	case err != nil:
		return err
	case code != 0:
		return errInstallReported
	}
	return nil
}

func failedOpening(err error) (bool, int) { return false, failWith(err) }
