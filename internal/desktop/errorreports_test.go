package desktop

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
)

func TestTheChoiceAboutErrorReportsIsTheServices(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	choice := func() errorreport.Choice { return app.State().ErrorReports }
	if choice() != "" {
		t.Errorf("choice = %q before the service said", choice())
	}
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, ErrorReports: errorreport.NotTold}})
	eventually(t, func() bool { return choice() == errorreport.NotTold })
	if app.reportChoice() != errorreport.NotTold {
		t.Error("the window may report before the person was told")
	}

	choose := func(on bool, want errorreport.Choice, answer control.ErrorReports) error {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- app.SetErrorReports(on) }()
		if req := svc.next(t); req.Op != control.OpErrorReports || req.ErrorReports != want {
			t.Fatalf("request = %+v", req)
		}
		svc.send(t, control.Event{ErrorReports: &answer})
		return <-done
	}
	if err := choose(true, errorreport.On, control.ErrorReports{Choice: errorreport.NotTold, Error: "disco cheio"}); err == nil || err.Error() != "disco cheio" {
		t.Errorf("err = %v, want the service's reason", err)
	}
	if err := choose(false, errorreport.Off, control.ErrorReports{Choice: errorreport.Off}); err != nil || choice() != errorreport.Off {
		t.Errorf("choice = %q, err %v", choice(), err)
	}

	svc.crash(t, app)
	if err := app.SetErrorReports(true); err == nil || err.Error() != errNoService.Error() || choice() != "" {
		t.Errorf("without the service: err = %v, choice = %q", err, choice())
	}
	if app.reportChoice() != errorreport.Off {
		t.Error("the window forgot the choice with the service gone")
	}
}

func TestTheServiceIsLentTheAccountsID(t *testing.T) {
	app, _, svc := newSignedInApp(t, Settings{})
	app.mu.Lock()
	app.session.Account.ID = "65f1a2b3c4d5e6f7a8b9c0d1"
	app.mu.Unlock()
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	if err := app.NetworkUp(); err != nil {
		t.Fatal(err)
	}
	if req := svc.next(t); req.Rooms == nil || req.Rooms.Account != "65f1a2b3c4d5e6f7a8b9c0d1" {
		t.Errorf("request = %+v", req)
	}
}
