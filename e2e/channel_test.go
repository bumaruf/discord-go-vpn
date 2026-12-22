//go:build e2e

package e2e

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// The service of a computer on Beta updates to the beta at its next start, keeps the channel in
// the new version, and stays in it after going back to Stable; on Stable the beta never comes.
func TestOnlyAComputerOnBetaGetsTheBeta(t *testing.T) {
	const stable, beta = "v9.8.0", "v9.9.0-beta.1"
	release := startRelease(t)
	bin := buildRelease(t, release, stable)
	release.publish(t, "latest", stable, bin)
	release.publish(t, "beta", beta, buildRelease(t, release, beta))
	startServiceFrom(t, bin)

	greeted := func(version string, channel update.Channel) {
		t.Helper()
		waitHello(t, control.Dial, version)
		conn, err := control.Dial()
		if err != nil {
			t.Fatal(err)
		}
		hello := attach(t, conn).waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil }).Hello
		if hello.Version != version || hello.UpdateChannel != channel {
			t.Fatalf("the service is %s on %s, want %s on %s", hello.Version, hello.UpdateChannel, version, channel)
		}
	}
	choose := func(app *controlClient, channel update.Channel) {
		t.Helper()
		app.send(t, control.Request{Op: control.OpUpdateChannel, UpdateChannel: channel})
		app.waitEvent(t, "the channel saved", func(e control.Event) bool {
			return e.UpdateChannel != nil && e.UpdateChannel.Channel == channel
		})
	}
	// staysAt starts without an account, which fails only after looking for the update.
	staysAt := func(app *controlClient, version string, channel update.Channel) {
		t.Helper()
		app.send(t, control.Request{Op: control.OpConnect})
		ended := app.waitEvent(t, "the start's end", func(e control.Event) bool { return e.Session != nil })
		if ended.Session.Restart != "" {
			t.Fatalf("on %s, %s updated to %s", channel, version, ended.Session.Restart)
		}
		// A start asked for before this one is over is ignored.
		app.waitEvent(t, "the idle phase", func(e control.Event) bool {
			return e.Hello != nil && e.Hello.Phase == control.PhaseIdle
		})
		greeted(version, channel)
	}

	app := dialService(t)
	staysAt(app, stable, update.Stable)

	choose(app, update.Beta)
	app.send(t, control.Request{Op: control.OpConnect})
	app.waitEvent(t, "the restart into the beta", func(e control.Event) bool {
		return e.Session != nil && e.Session.Restart == beta
	})
	greeted(beta, update.Beta)

	app = dialService(t)
	choose(app, update.Stable)
	// The first start after an update never looks for another.
	for range 2 {
		staysAt(app, beta, update.Stable)
	}
}
