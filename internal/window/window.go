// Package window opens the desktop app's window from the shade executable on
// Linux. The window links WebKitGTK 6 through CGO, and a dynamically linked
// program can't even start without one of its libraries; shade stays
// CGO-free, so the service starts on any machine, and carries the window's
// executable (package embedded), which it runs from memory only once the
// dynamic loader finds every library the window links.
package window

import "os"

// ExecutableEnv names, in the window's environment, the shade file that ran it:
// run from memory, the window's own path is a memfd nothing can start again.
const ExecutableEnv = "SHADE_EXECUTABLE"

// HiddenFlag starts the window in the tray, as autostart does.
const HiddenFlag = "--hidden"

// Launched returns the shade file that ran this window from memory.
func Launched() (string, bool) {
	exe := os.Getenv(ExecutableEnv)
	return exe, exe != ""
}
