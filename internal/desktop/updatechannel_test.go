package desktop

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

func TestTheUpdateChannelIsTheServices(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	channel := func() update.Channel { return app.State().UpdateChannel }
	if channel() != "" {
		t.Errorf("channel = %q before the service said", channel())
	}
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, UpdateChannel: update.Stable}})
	eventually(t, func() bool { return channel() == update.Stable })

	choose := func(answer control.UpdateChannel) error {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- app.SetUpdateChannel(update.Beta) }()
		if req := svc.next(t); req.Op != control.OpUpdateChannel || req.UpdateChannel != update.Beta {
			t.Fatalf("request = %+v", req)
		}
		svc.send(t, control.Event{UpdateChannel: &answer})
		return <-done
	}
	if err := choose(control.UpdateChannel{Channel: update.Stable, Error: "disco cheio"}); err == nil || err.Error() != "disco cheio" {
		t.Errorf("err = %v, want the service's reason", err)
	}
	if channel() != update.Stable {
		t.Errorf("channel = %q after a refusal", channel())
	}
	if err := choose(control.UpdateChannel{Channel: update.Beta}); err != nil || channel() != update.Beta {
		t.Errorf("channel = %q, err %v", channel(), err)
	}

	svc.crash(t, app)
	if err := app.SetUpdateChannel(update.Stable); err == nil || err.Error() != errNoService.Error() || channel() != "" {
		t.Errorf("without the service: err = %v, channel = %q", err, channel())
	}
}

func TestAServiceGoneBeforeAnsweringDoesNotCountAsSaved(t *testing.T) {
	app, _, svc := newApp(t, Settings{})
	svc.send(t, control.Event{Hello: &control.Hello{Phase: control.PhaseIdle, UpdateChannel: update.Stable}})
	eventually(t, func() bool { return app.State().UpdateChannel == update.Stable })
	done := make(chan error, 1)
	go func() { done <- app.SetUpdateChannel(update.Beta) }()
	svc.next(t)
	svc.crash(t, app)
	if err := <-done; err != errNoService {
		t.Errorf("err = %v, want errNoService", err)
	}
}
