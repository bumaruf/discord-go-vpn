package servicemode

import (
	"slices"
	"testing"
)

func TestTheServiceModeIsChosenByTheFirstArgument(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		wantService bool
		wantArgs    []string
	}{
		{"no arguments open the window", nil, false, nil},
		{"autostart opens the window", []string{"--hidden"}, false, nil},
		{"a link opens the window", []string{"shade://join/abc"}, false, nil},
		{"service only counts first", []string{"--hidden", "service"}, false, nil},
		{"the Linux unit", []string{"service", "-user", "ana", "-discord", "/opt/discord/Discord"}, true, []string{"-user", "ana", "-discord", "/opt/discord/Discord"}},
		{"the SCM", []string{"service"}, true, []string{}},
		{"the Windows install", []string{"service", "install"}, true, []string{"install"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Args(tc.args)
			if ok != tc.wantService {
				t.Fatalf("Args(%q) chose the service: %v, want %v", tc.args, ok, tc.wantService)
			}
			if ok && !slices.Equal(got, tc.wantArgs) {
				t.Errorf("Args(%q) = %q, want %q", tc.args, got, tc.wantArgs)
			}
		})
	}
}
