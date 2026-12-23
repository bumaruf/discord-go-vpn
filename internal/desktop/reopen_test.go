package desktop

import (
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/signin"
)

type reopening struct {
	hidden bool
	env    []string
}

// fakeWindow is the window around the app: Reopen returning means it failed or, on Windows,
// that the new window was started and this one quits.
type fakeWindow struct {
	visible  bool
	behind   atomic.Bool // another window has the focus
	err      error
	reopened chan reopening
}

func newFakeWindow(visible bool) *fakeWindow {
	return &fakeWindow{visible: visible, reopened: make(chan reopening, 4)}
}

func (w *fakeWindow) Visible() bool { return w.visible }
func (w *fakeWindow) Focused() bool { return w.visible && !w.behind.Load() }

func (w *fakeWindow) Reopen(hidden bool, env []string) error {
	w.reopened <- reopening{hidden, env}
	return w.err
}

func (w *fakeWindow) next(t *testing.T) reopening {
	t.Helper()
	select {
	case r := <-w.reopened:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the window never reopened")
		return reopening{}
	}
}

func (w *fakeWindow) none(t *testing.T) {
	t.Helper()
	select {
	case r := <-w.reopened:
		t.Fatalf("reopened: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
}

func windowApp(t *testing.T, version string, win *fakeWindow) (*App, *fakeService) {
	t.Helper()
	app, _, svc := startApp(t, func(a *App) {
		a.version = version
		a.window = win
	})
	return app, svc
}

func TestAServiceInANewVersionReopensAHiddenWindowHidden(t *testing.T) {
	win := newFakeWindow(false)
	_, svc := windowApp(t, "v2.0.0-rc.1", win)
	svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.0-rc.2", Phase: control.PhaseIdle}})

	r := win.next(t)
	if !r.hidden {
		t.Error("a window in the tray reopened visible")
	}
	if !slices.Contains(r.env, ReopenedEnv+"=v2.0.0-rc.2") {
		t.Errorf("env = %q", r.env)
	}
}

func TestAnOpenWindowReopensOpenOnTheSameScreen(t *testing.T) {
	win := newFakeWindow(true)
	app, svc := windowApp(t, "v2.0.0-rc.1", win)
	app.SetScreen(`{"name":"settings"}`)
	svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.0-rc.2", Phase: control.PhaseRunning}})

	r := win.next(t)
	if r.hidden {
		t.Error("an open window reopened hidden")
	}
	if !slices.Contains(r.env, ScreenEnv+`={"name":"settings"}`) {
		t.Errorf("env = %q", r.env)
	}
}

// The window shows first the screen it showed before reopening.
func TestAReopenedWindowStartsOnItsScreen(t *testing.T) {
	t.Setenv(ScreenEnv, `{"name":"transfers"}`)
	app, _, _ := startApp(t, func(*App) {})
	if got := app.ReopenedScreen(); got != `{"name":"transfers"}` {
		t.Errorf("ReopenedScreen = %q", got)
	}
}

func TestNoNewReleaseNoReopen(t *testing.T) {
	for name, c := range map[string]struct{ mine, service, reopenedFor string }{
		"same version":     {"v2.0.0-rc.1", "v2.0.0-rc.1", ""},
		"dev window":       {"dev", "v2.0.0-rc.2", ""},
		"dev service":      {"v2.0.0-rc.1", "dev", ""},
		"unknown service":  {"v2.0.0-rc.1", "", ""},
		"already reopened": {"v2.0.0-rc.1", "v2.0.0-rc.2", "v2.0.0-rc.2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(ReopenedEnv, c.reopenedFor)
			win := newFakeWindow(true)
			app, svc := windowApp(t, c.mine, win)
			svc.send(t, control.Event{Hello: &control.Hello{Version: c.service, Phase: control.PhaseRunning}})
			eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
			win.none(t)
		})
	}
}

// A window that couldn't reopen keeps following the service, and doesn't try again at every
// Hello.
func TestAFailedReopenKeepsTheWindow(t *testing.T) {
	win := newFakeWindow(true)
	win.err = errors.New("no such file")
	app, svc := windowApp(t, "v2.0.0-rc.1", win)
	svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.0-rc.2", Phase: control.PhaseIdle}})
	win.next(t)
	svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.0-rc.2", Phase: control.PhaseRunning}})
	eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
	win.none(t)
}

// The old window leaves the new one to start the tunnel.
func TestAReopeningWindowStopsActing(t *testing.T) {
	win := newFakeWindow(false)
	_, _, svc := startApp(t, func(a *App) {
		a.version, a.window, a.settings = "v2.0.0-rc.1", win, Settings{AutoDiscord: true}
		a.loggedIn, a.session.Server = true, "x"
	})
	svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.0-rc.2", Phase: control.PhaseIdle}})
	win.next(t)
	select {
	case req := <-svc.requests:
		t.Fatalf("the old window sent %q", req.Op)
	case <-time.After(2 * replayWait):
	}
}

func TestAReopenWaitsForWhatThePersonWouldLose(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	for name, c := range map[string]struct{ start, end func(*App, *fakeWindow) }{
		"a text or a dialog": {
			func(a *App, _ *fakeWindow) { a.SetEditing(true) },
			func(a *App, _ *fakeWindow) { a.SetEditing(false) },
		},
		"a login's code": {
			func(a *App, _ *fakeWindow) { a.mu.Lock(); a.login, a.loginEnds = &signin.Login{}, soon; a.mu.Unlock() },
			func(a *App, _ *fakeWindow) { a.CancelLogin() },
		},
		"a login whose code died": {
			func(a *App, _ *fakeWindow) { a.mu.Lock(); a.login, a.loginEnds = &signin.Login{}, soon; a.mu.Unlock() },
			func(a *App, _ *fakeWindow) { a.mu.Lock(); a.loginEnds = time.Now(); a.mu.Unlock() },
		},
		"another window in front": {
			func(_ *App, w *fakeWindow) { w.behind.Store(true) },
			func(_ *App, w *fakeWindow) { w.behind.Store(false) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			win := newFakeWindow(true)
			app, svc := windowApp(t, "v2.0.0", win)
			c.start(app, win)
			svc.send(t, control.Event{Hello: &control.Hello{Version: "v2.0.1", Phase: control.PhaseRunning}})
			// The old window still follows the new service.
			eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
			win.none(t)
			c.end(app, win)
			if r := win.next(t); r.hidden || !slices.Contains(r.env, ReopenedEnv+"=v2.0.1") {
				t.Errorf("reopened %+v", r)
			}
			win.none(t)
		})
	}
}
