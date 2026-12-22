//go:build linux && !android

package window_test

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

func TestTheWindowOpensOnlyForTheWindowsOwnArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"no arguments, from the menu", nil, true},
		{"autostart", []string{window.HiddenFlag}, true},
		{"a link", []string{"shade://room/K7Q4MX"}, true},
		{"an old link", []string{"govpn://room/K7Q4MX"}, true},
		{"autostart with a link", []string{window.HiddenFlag, "shade://room/K7Q4MX"}, true},
		{"the systemd unit", []string{servicemode.Command, "-user", "ana"}, false},
		{"the install", []string{"system", "install", "-user", "ana"}, false},
		{"a profile", []string{"-c", "wg.conf"}, false},
		{"a dropped profile", []string{"wg.conf"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := window.Wanted(tc.args); got != tc.want {
				t.Errorf("Wanted(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

// The service never reaches the window's loader: with or without WebKitGTK 6,
// what systemd starts is the service.
func TestTheServiceStartsWhateverTheWindowNeeds(t *testing.T) {
	args := []string{servicemode.Command, "-user", "ana"}
	if _, ok := servicemode.Args(args); !ok || window.Wanted(args) {
		t.Fatalf("%q: service %v, window %v", args, ok, window.Wanted(args))
	}
}
