package desktop

import (
	"context"
	"errors"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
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
