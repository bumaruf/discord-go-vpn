package desktop

import (
	"context"
	"time"
)

// reopenCheck is how often a reopen that waits looks for its moment.
const reopenCheck = 500 * time.Millisecond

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
	Focused() bool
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

// SetEditing says the page holds something the person would lose with it: a text not sent yet or
// an open dialog.
func (a *App) SetEditing(editing bool) {
	a.mu.Lock()
	a.editing = editing
	a.mu.Unlock()
}

// reopenFor reopens the window in the service's version, once a run, when both are releases
// and they differ, or has it wait while that would get in the person's way. It reports whether
// this window is on its way out.
func (a *App) reopenFor(service string) bool {
	free := a.freeToReopen()
	a.mu.Lock()
	win, screen := a.window, a.screen
	want := win != nil && !a.reopenTried && release(a.version) && release(service) &&
		service != a.version && service != a.reopenedFor
	if want && !free {
		waiting := a.reopenPending != ""
		a.reopenPending, want = service, false
		if !waiting {
			go a.reopenWhenFree(a.ctx)
		}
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

func (a *App) reopenWhenFree(ctx context.Context) {
	for !a.freeToReopen() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(reopenCheck):
		}
	}
	a.mu.Lock()
	service := a.reopenPending
	a.reopenPending = ""
	a.mu.Unlock()
	a.reopenFor(service)
}

// freeToReopen says a reopen now loses nothing and gets in front of nobody: a window that is open
// behind another would take its place.
func (a *App) freeToReopen() bool {
	a.mu.Lock()
	win := a.window
	busy := a.shareOpen() || a.editing || a.signingOut || a.login != nil && time.Now().Before(a.loginEnds)
	a.mu.Unlock()
	// Not under mu: these wait for the window's thread, which may be waiting for mu.
	return !busy && (win == nil || !win.Visible() || win.Focused())
}

func release(version string) bool { return version != "" && version != "dev" }
