package servicemode

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/serviceinstall"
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
		Exe: exe, Installed: installed, Arch: runtime.GOARCH, Machine: machineArch(), Registered: serviceinstall.Registered,
		Install: func() error { return installElevated(exe) },
		Reopen:  func(args []string) error { return reopen(installed, args) },
	}.Here(args)
	switch {
	case errors.Is(err, errInstallReported):
		return false, 1
	case err != nil:
		return failedOpening(err)
	case !here:
		return false, 0
	}
	return true, 0
}

// machineArch is the computer's architecture, which an emulated process doesn't see in GOARCH.
func machineArch() string {
	const arm64 = 0xaa64 // IMAGE_FILE_MACHINE_ARM64
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err == nil && native == arm64 {
		return "arm64"
	}
	return runtime.GOARCH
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

// reopen starts the installed window. Elevated, as when opened as administrator, it has the shell
// start it as the person instead, without args: an elevated window is out of reach of their links
// and file drops.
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
