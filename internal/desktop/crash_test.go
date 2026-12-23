package desktop

import (
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// tunneledApp is ana with the rooms and Discord's tunnel up.
func tunneledApp(t *testing.T, srv *accountServer) (*App, *fakeService) {
	t.Helper()
	app, svc := signedInApp(t, srv)
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.phase(t, app, control.PhaseRunning)
	return app, svc
}

func (s *fakeService) phase(t *testing.T, app *App, phase string) {
	t.Helper()
	s.send(t, control.Event{Hello: &control.Hello{Phase: phase}})
	eventually(t, func() bool { return app.State().Discord.Phase == phase })
}

// nextTunnelRequest skips the rooms the app brings up, which each connection asks for a while
// after it opens, and is nil when nothing else is asked.
func (s *fakeService) nextTunnelRequest() *control.Request {
	quiet := time.After(replayWait + replayWait/2)
	for {
		select {
		case req := <-s.requests:
			if req.Op != control.OpRoomsUp {
				return &req
			}
		case <-quiet:
			return nil
		}
	}
}

// restoredTunnel crashes the service and takes the tunnel the app asks for once it is back.
func (s *fakeService) restoredTunnel(t *testing.T, app *App) {
	t.Helper()
	s.crash(t, app)
	s.comeBack(t, control.PhaseIdle)
	if req := s.nextTunnelRequest(); req == nil || req.Op != control.OpConnect {
		t.Fatalf("the service was asked %+v, want the tunnel", req)
	}
	s.phase(t, app, control.PhaseRunning)
}

func TestTheTunnelComesBackWithTheServiceThatCrashed(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	svc.expect(t, control.OpConnect)
	svc.phase(t, app, control.PhaseStarting)
	svc.expect(t, control.OpRoomsUp)
	svc.phase(t, app, control.PhaseRunning)
	svc.quiet(t)
}

func TestATunnelStillUpIsLeftAloneWhenTheAppReconnects(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseRunning)
	svc.expect(t, control.OpRoomsUp)
	svc.quiet(t)
}

func TestATunnelThePersonTurnedOffStaysOffAfterACrash(t *testing.T) {
	t.Run("before it", func(t *testing.T) {
		app, svc := tunneledApp(t, newAccountServer(t))
		if err := app.DiscordDisconnect(); err != nil {
			t.Fatal(err)
		}
		svc.expect(t, control.OpDisconnect)
		svc.phase(t, app, control.PhaseIdle)
		svc.crash(t, app)
		svc.comeBack(t, control.PhaseIdle)
		svc.expect(t, control.OpRoomsUp)
		svc.quiet(t)
	})
	t.Run("as it happened", func(t *testing.T) {
		app, svc := tunneledApp(t, newAccountServer(t))
		svc.crash(t, app)
		if err := app.DiscordDisconnect(); err == nil {
			t.Fatal("the click should say the service didn't hear it")
		}
		svc.comeBack(t, control.PhaseIdle)
		svc.expect(t, control.OpRoomsUp)
		svc.quiet(t)
	})
}

func TestAServiceThatIsGoneLeavesDiscordWhereItWas(t *testing.T) {
	for name, c := range map[string]struct {
		last control.Event
		want bool
	}{
		"in the tunnel":         {control.Event{Status: &control.Status{State: supervisor.StateHealthy, DiscordTunneled: true}}, true},
		"in a tunnel that fell": {control.Event{Status: &control.Status{State: supervisor.StateDegraded, DiscordTunneled: true}}, true},
		"opening in it":         {control.Event{Status: &control.Status{State: supervisor.StateStarting, OpeningDiscord: true}}, true},
		"given up for now":      {control.Event{Status: &control.Status{State: supervisor.StateFallback}}, false},
		"off":                   {control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			app, rec, svc := newSignedInApp(t, Settings{})
			svc.phase(t, app, control.PhaseRunning)
			svc.send(t, c.last)
			svc.crash(t, app)
			for range 3 {
				rec.awaitNext(t, EventState)
				if got := app.State().Discord.LeftInTunnel; got != c.want {
					t.Fatalf("left in tunnel = %v, want %v", got, c.want)
				}
			}
		})
	}
}

func TestDiscordIsLeftInTheTunnelUntilTheServiceReopensIt(t *testing.T) {
	tunneled := control.Event{Status: &control.Status{State: supervisor.StateHealthy, DiscordTunneled: true}}
	left := func(t *testing.T, app *App, want bool) {
		t.Helper()
		if got := app.State().Discord.LeftInTunnel; got != want {
			t.Fatalf("left in tunnel = %v, want %v", got, want)
		}
	}
	// stranded is an app whose service came back idle after leaving Discord in the tunnel.
	stranded := func(t *testing.T) (*App, *fakeService) {
		t.Helper()
		app, _, svc := newSignedInApp(t, Settings{})
		svc.phase(t, app, control.PhaseRunning)
		svc.send(t, tunneled)
		svc.crash(t, app)
		svc.comeBack(t, control.PhaseIdle)
		eventually(t, func() bool { return app.State().Network.State == NetworkOff })
		svc.phase(t, app, control.PhaseIdle)
		left(t, app, true)
		return app, svc
	}
	t.Run("a start that failed and another crash", func(t *testing.T) {
		app, svc := stranded(t)
		svc.phase(t, app, control.PhaseStarting)
		svc.send(t, control.Event{Session: &control.Session{Error: "a conta está suspensa"}})
		svc.phase(t, app, control.PhaseIdle)
		left(t, app, true)
		svc.crash(t, app)
		left(t, app, true)
	})
	t.Run("a start that ended in an update", func(t *testing.T) {
		app, svc := stranded(t)
		svc.phase(t, app, control.PhaseStarting)
		svc.send(t, control.Event{Session: &control.Session{Restart: "v2.0.1"}})
		svc.phase(t, app, control.PhaseIdle)
		left(t, app, true)
	})
	t.Run("a tunnel that can't connect, then turned off", func(t *testing.T) {
		app, svc := stranded(t)
		svc.phase(t, app, control.PhaseStarting)
		svc.send(t, control.Event{Session: &control.Session{Profile: "servidor"}})
		svc.send(t, control.Event{Status: &control.Status{State: supervisor.StateFallback, LastError: "sem resposta"}})
		eventually(t, func() bool { return app.State().Discord.Error != "" })
		left(t, app, true)
		svc.phase(t, app, control.PhaseIdle)
		left(t, app, false)
	})
	t.Run("in a new tunnel", func(t *testing.T) {
		app, svc := stranded(t)
		svc.phase(t, app, control.PhaseStarting)
		svc.send(t, tunneled)
		eventually(t, func() bool { return app.State().Discord.Tunneled })
		left(t, app, false)
	})
	t.Run("in the tunnel of a service that never stopped", func(t *testing.T) {
		app, _, svc := newSignedInApp(t, Settings{})
		svc.phase(t, app, control.PhaseRunning)
		svc.send(t, tunneled)
		svc.crash(t, app)
		svc.comeBack(t, control.PhaseRunning)
		eventually(t, func() bool { return app.State().Discord.Phase == control.PhaseRunning })
		left(t, app, false)
	})
}

func TestTheTraySaysTheServiceIsGoneAndNotThatDiscordIsOff(t *testing.T) {
	discord := idleDiscord("")
	for want, st := range map[string]State{
		"Shade · Discord desligado":  {Discord: discord, Network: Network{State: NetworkOff}},
		"Shade · serviço fora do ar": {Discord: discord, Network: Network{State: NetworkNoService}},
		"Shade · serviço parado":     {Discord: discord, Network: Network{State: NetworkNoService}, ServiceStopped: true},
	} {
		if got := st.TrayTooltip(); got != want {
			t.Errorf("label = %q, want %q", got, want)
		}
	}
}

func TestACrashTurnsNoTunnelOnWithoutAnAccountThatLeftItOn(t *testing.T) {
	srv := newAccountServer(t)
	app, svc := tunneledApp(t, srv)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateSignedOut}})
	eventually(t, func() bool { return !app.State().LoggedIn })
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	svc.quiet(t)

	srv.signIn(t, app, "bia")
	svc.expect(t, control.OpRoomsUp)
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	svc.expect(t, control.OpRoomsUp)
	svc.quiet(t)
}

func TestACrashDuringALogoutTurnsNoTunnelOn(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	done := make(chan error, 1)
	go func() { done <- app.Logout() }()
	svc.expect(t, control.OpRoomsDown)
	svc.expect(t, control.OpDisconnect)
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	svc.quiet(t)
}

// An update ends the start in a service that says it is idle before it leaves.
func TestTheTunnelComesUpInTheServiceThatRestartedForAnUpdate(t *testing.T) {
	app, svc := signedInApp(t, newAccountServer(t))
	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.phase(t, app, control.PhaseStarting)
	svc.send(t, control.Event{Session: &control.Session{Restart: "v2.0.1"}})
	svc.phase(t, app, control.PhaseIdle)
	svc.quiet(t)
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	svc.expect(t, control.OpConnect)
}

func TestARefusedTunnelIsNotAskedForAgain(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	svc.crash(t, app)
	svc.comeBack(t, control.PhaseIdle)
	svc.expect(t, control.OpConnect)
	svc.phase(t, app, control.PhaseStarting)
	svc.send(t, control.Event{Session: &control.Session{Error: "a conta está suspensa"}})
	svc.phase(t, app, control.PhaseIdle)
	svc.expect(t, control.OpRoomsUp)
	svc.quiet(t)
	if got := app.State().Discord.Error; got != "a conta está suspensa" {
		t.Errorf("error = %q", got)
	}
}

func TestAServiceThatKeepsCrashingIsLeftWithTheTunnelOff(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	for range maxRestores {
		svc.restoredTunnel(t, app)
	}
	leftOff := func() {
		t.Helper()
		svc.crash(t, app)
		svc.comeBack(t, control.PhaseIdle)
		eventually(t, func() bool { return app.State().Discord.Error == errServiceKeepsCrashing.Error() })
		if req := svc.nextTunnelRequest(); req != nil {
			t.Fatalf("the service was asked %+v", req)
		}
	}
	leftOff()
	app.ageLastRestore(restoreWindow * 2)
	leftOff()

	if err := app.DiscordConnect(); err != nil {
		t.Fatal(err)
	}
	svc.expect(t, control.OpConnect)
	svc.phase(t, app, control.PhaseRunning)
	if got := app.State().Discord.Error; got != "" {
		t.Errorf("error = %q", got)
	}
	svc.restoredTunnel(t, app)
}

func TestCrashesFarApartAlwaysBringTheTunnelBack(t *testing.T) {
	app, svc := tunneledApp(t, newAccountServer(t))
	for range maxRestores + 2 {
		svc.restoredTunnel(t, app)
		app.ageLastRestore(restoreWindow * 2)
	}
}

// ageLastRestore makes the last restore ago old.
func (a *App) ageLastRestore(ago time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.restores.last = time.Now().Add(-ago)
}
