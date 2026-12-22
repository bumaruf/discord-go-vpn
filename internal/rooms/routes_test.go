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
		var got []string
		for _, args := range linuxRouteCommands("shade0", broadcasts) {
			got = append(got, strings.Join(args, " "))
		}
		if !slices.Equal(got, want) {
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
