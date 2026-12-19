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
		Install:  func() error { return installElevated(exe) },
		RemoveV1: func(paths []string) { startRemoval(installed, paths) },
		Reopen:   func(args []string) error { return reopen(installed, args) },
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
	adoptAutostart(installed)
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

// reopen starts the installed window. Elevated, as when the v1 console relaunched this
// release, it has the shell start it as the person instead, without args: an elevated
// window is out of reach of their links and file drops.
func reopen(installed string, args []string) error {
	if console.IsElevated() && shellRunning() {
		return exec.Command("explorer.exe", installed).Start()
	}
	return StartInstalled(args, nil)
}

var getShellWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetShellWindow")

func shellRunning() bool {
	h, _, _ := getShellWindow.Call()
	return h != 0
}

// adoptAutostart points the person's start of the v1 app with the session at the install.
func adoptAutostart(installed string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	names, _ := k.ReadValueNames(-1)
	for _, name := range names {
		command, _, err := k.GetStringValue(name)
		if adopted, ok := adoptedAutostart(command, installed); err == nil && ok {
			_ = k.SetStringValue(name, adopted)
		}
	}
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
