//go:build linux && !android

package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

func setChannel(t *testing.T, conn *control.Conn, channel update.Channel) control.UpdateChannel {
	t.Helper()
	if err := conn.Send(control.Request{Op: control.OpUpdateChannel, UpdateChannel: channel}); err != nil {
		t.Fatal(err)
	}
	return *nextEvent(t, conn, "the channel saved", func(e control.Event) bool { return e.UpdateChannel != nil }).UpdateChannel
}

func greetedChannel(t *testing.T, socket string) update.Channel {
	t.Helper()
	return nextEvent(t, dialWhenUp(t, socket), "its hello", func(e control.Event) bool { return e.Hello != nil }).Hello.UpdateChannel
}

func TestTheServiceUpdatesToTheChannelChosen(t *testing.T) {
	found := &releases{}
	socket := serve(t, Options{Updates: found})
	if got := greetedChannel(t, socket); got != update.Stable {
		t.Errorf("a computer where nobody chose is on %q", got)
	}

	app := dialWhenUp(t, socket)
	waitLooks(t, found, 1) // the service's start
	looks := 1
	for _, channel := range []update.Channel{update.Beta, update.Stable} {
		if got := setChannel(t, app, channel); got.Channel != channel || got.Error != "" {
			t.Fatalf("choosing %s answered %+v", channel, got)
		}
		if found.count() != looks {
			t.Error("the choice alone looked for an update")
		}
		if got := greetedChannel(t, socket); got != channel {
			t.Errorf("the next client is told %q, want %q", got, channel)
		}
		connect(t, app, control.Request{Op: control.OpConnect})
		looks = found.count()
		if got := found.channels[looks-1]; got != channel {
			t.Errorf("the start updated to %q, want %q", got, channel)
		}
		nextEvent(t, app, "the idle phase", func(e control.Event) bool {
			return e.Hello != nil && e.Hello.Phase == control.PhaseIdle
		})
	}
}

func waitLooks(t *testing.T, found *releases, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); found.count() != n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d looks, want %d", found.count(), n)
		}
	}
}

func TestAChannelThatCannotBeSavedKeepsTheOldOne(t *testing.T) {
	socket := serve(t, Options{})
	// A file where the service's folder goes: root writes through permissions.
	if err := os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "shade"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := setChannel(t, dialWhenUp(t, socket), update.Beta); got.Channel != update.Stable || got.Error == "" {
		t.Errorf("answered %+v, want stable and why", got)
	}
}
