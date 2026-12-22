package rooms

import (
	"slices"
	"strings"
	"testing"
)

func TestLinuxRoutesTakeTheBroadcastsOnlyWhenAsked(t *testing.T) {
	for broadcasts, want := range map[bool][]string{
		true: {
			"route replace 10.20.255.53/32 dev shade0",
			"route replace 10.20.0.0/24 dev shade0",
			"route replace 255.255.255.255/32 dev shade0",
		},
		false: {
			"route replace 10.20.255.53/32 dev shade0",
			"route replace 10.20.0.0/24 dev shade0",
			"route flush 255.255.255.255/32 dev shade0",
		},
	} {
		if got := lines(linuxRouteCommands("shade0", broadcasts)); !slices.Equal(got, want) {
			t.Errorf("broadcasts %v: %q, want %q", broadcasts, got, want)
		}
	}
}

func TestWindowsMetricTakesTheBroadcastsOnlyWhenAsked(t *testing.T) {
	for broadcasts, want := range map[bool]string{
		true:  "interface ipv4 set interface shade0 metric=1 store=active",
		false: "interface ipv4 set interface shade0 metric=9999 store=active",
	} {
		if got := strings.Join(windowsMetricCommand("shade0", broadcasts), " "); got != want {
			t.Errorf("broadcasts %v: %q, want %q", broadcasts, got, want)
		}
	}
}

func TestAWindowsInterfaceOpensWithoutTheBroadcasts(t *testing.T) {
	want := []string{
		"interface ipv4 add route 10.20.255.53/32 shade0 store=active",
		"interface ipv4 add route 10.20.0.0/24 shade0 store=active",
		"interface ipv4 set interface shade0 metric=9999 store=active",
	}
	if got := lines(windowsOpenCommands("shade0")); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func lines(commands [][]string) []string {
	var out []string
	for _, args := range commands {
		out = append(out, strings.Join(args, " "))
	}
	return out
}
