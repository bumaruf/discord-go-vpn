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
		{"no arguments", nil, false, nil},
		{"a flag", []string{"--hidden"}, false, nil},
		{"a link", []string{"shade://join/abc"}, false, nil},
		{"service after another argument", []string{"--hidden", "service"}, false, nil},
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

// The Windows executable is a window program; the SCM starts it as "shade.exe service".
func TestTheWindowsModeIsChosenByTheArgumentsAndTheSCM(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		underSCM bool
		want     Mode
	}{
		{"opened", nil, false, Window},
		{"opened by a link", []string{"shade://join/abc"}, false, Window},
		{"started at login", []string{"--hidden"}, false, Window},
		{"started by the SCM", []string{"service"}, true, UnderSCM},
		{"run from a console", []string{"service"}, false, Foreground},
		{"install", []string{"service", "install"}, false, Install},
		{"uninstall", []string{"service", "uninstall"}, false, Uninstall},
		{"the app's restart", []string{"service", "start"}, false, Start},
		{"a command the SCM never sends", []string{"service", "install"}, true, Install},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked := false
			scm := func() bool { asked = true; return tc.underSCM }
			if got := WindowsMode(tc.args, scm); got != tc.want {
				t.Errorf("WindowsMode(%q) = %v, want %v", tc.args, got, tc.want)
			}
			if asked && tc.want != UnderSCM && tc.want != Foreground {
				t.Errorf("WindowsMode(%q) asked the SCM, which only tells the service from its console run", tc.args)
			}
		})
	}
}
