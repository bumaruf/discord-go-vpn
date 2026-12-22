package desktop

// A window reopens from the file the service runs once the service answers in another version.
const (
	// ReopenedEnv names, in a reopened window, the service's version it reopened for: a window
	// that still isn't in it, from a file the update didn't replace, would only reopen again.
	ReopenedEnv = "SHADE_REOPENED"
	// ScreenEnv carries the screen an open window showed, as the frontend spelled it.
	ScreenEnv = "SHADE_SCREEN"
)

// Window is the window around the app.
type Window interface {
	Visible() bool
	// Reopen starts the installed file's window in this one's place, hidden in the tray or not,
	// with env replacing those variables in its environment. On Linux it returns only when
	// that failed.
	Reopen(hidden bool, env []string) error
}

// SetScreen keeps the screen the window shows, which a reopen restores.
func (a *App) SetScreen(screen string) {
	a.mu.Lock()
	a.screen = screen
	a.mu.Unlock()
}

// ReopenedScreen is the screen the window showed before it reopened, or empty.
func (a *App) ReopenedScreen() string { return a.reopenedScreen }

// reopenFor reopens the window in the service's version, once a run, when both are releases
// and they differ. It reports whether this window is on its way out.
func (a *App) reopenFor(service string) bool {
	a.mu.Lock()
	win, screen := a.window, a.screen
	want := win != nil && !a.reopenTried && release(a.version) && release(service) &&
		service != a.version && service != a.reopenedFor
	if want && a.shareOpen() {
		// The link dies with this window; the reopen waits for its end.
		a.reopenPending, want = service, false
	}
	if want {
		a.reopenTried = true
	}
	a.mu.Unlock()
	if !want {
		return false
	}
	hidden := !win.Visible()
	if hidden {
		screen = ""
	}
	return win.Reopen(hidden, []string{ReopenedEnv + "=" + service, ScreenEnv + "=" + screen}) == nil
}

func (a *App) reopenAfterShare() {
	a.mu.Lock()
	service := a.reopenPending
	a.reopenPending = ""
	a.mu.Unlock()
	if service != "" {
		a.reopenFor(service)
	}
}

func release(version string) bool { return version != "" && version != "dev" }
