package desktop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

type fakeRegistration struct {
	stopped   bool
	restarted int
	err       error
}

func (f *fakeRegistration) Stopped() bool { return f.stopped }

func (f *fakeRegistration) Restart() error {
	f.restarted++
	return f.err
}

func appWithoutService(t *testing.T, reg registration) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	app := New(&recorder{}, nil)
	app.registration = reg
	app.dial = func() (*control.Conn, error) { return nil, errors.New("no service") }
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	app.Start(ctx)
	return app
}

func TestAStoppedServiceIsOfferedARestart(t *testing.T) {
	reg := &fakeRegistration{stopped: true}
	app := appWithoutService(t, reg)
	eventually(t, func() bool { return app.State().ServiceStopped })

	if err := app.RestartService(); err != nil {
		t.Fatal(err)
	}
	if reg.restarted != 1 {
		t.Errorf("restarted %d times", reg.restarted)
	}
}

func TestAMissingServiceIsNotOfferedARestart(t *testing.T) {
	for name, reg := range map[string]registration{"not installed": &fakeRegistration{}, "no registry": nil} {
		t.Run(name, func(t *testing.T) {
			app := appWithoutService(t, reg)
			eventually(t, func() bool { return app.State().Network.State == NetworkNoService })
			if app.State().ServiceStopped {
				t.Error("offered a restart")
			}
			if err := app.RestartService(); err == nil {
				t.Error("RestartService succeeded without a stopped service")
			}
		})
	}
}

func TestRestartServiceReportsItsFailure(t *testing.T) {
	app := appWithoutService(t, &fakeRegistration{stopped: true, err: errors.New("UAC refused")})
	eventually(t, func() bool { return app.State().ServiceStopped })
	if err := app.RestartService(); err == nil {
		t.Error("RestartService hid the failure")
	}
}

// Windows takes a few seconds to start the service again.
func TestAServiceGoneForAnUpdateIsNoProblemOfThePersons(t *testing.T) {
	reg := &fakeRegistration{stopped: true}
	app, _, svc := startApp(t, func(a *App) {
		a.registration = reg
		a.loggedIn, a.session = true, apiclient.Session{Server: "x", Token: "gvs_ok"}
	})
	svc.phase(t, app, control.PhaseRunning)
	svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateHealthy, DiscordTunneled: true}})
	svc.send(t, control.Event{Session: &control.Session{Restart: "v2.0.1"}})
	svc.crash(t, app)
	time.Sleep(20 * app.serviceRetry)
	if st := app.State(); st.ServiceStopped || st.Discord.LeftInTunnel {
		t.Errorf("state = %+v", st)
	}

	if err := app.DiscordConnect(); err != nil {
		t.Fatalf("a click meanwhile failed: %v", err)
	}
	svc.comeBack(t, control.PhaseIdle)
	svc.expect(t, control.OpConnect)
	svc.expect(t, control.OpRoomsUp)
	svc.crash(t, app)
	eventually(t, func() bool { return app.State().ServiceStopped })
}
