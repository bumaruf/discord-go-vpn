//go:build linux

package sysinstall

import (
	"slices"
	"testing"
)

func TestOwnerOfAPackageInstall(t *testing.T) {
	cases := []struct {
		name  string
		unit  string
		govpn bool // over a v1 install, govpn.service for bia
		hints OwnerHints
		want  string
	}{
		{name: "an upgrade keeps the installed owner", unit: "[Service]\nExecStart=/opt/shade/shade service -user bia\n",
			hints: OwnerHints{SudoUser: "admin", LoggedIn: []string{"admin"}}, want: "bia"},
		{name: "a package over an old install keeps its owner", govpn: true, hints: OwnerHints{SudoUser: "admin"}, want: "bia"},
		{name: "who ran sudo", hints: OwnerHints{SudoUser: "bia", PkexecUser: "caio", LoggedIn: []string{"caio"}}, want: "bia"},
		{name: "sudo from root says nothing", hints: OwnerHints{SudoUser: "root", PkexecUser: "caio"}, want: "caio"},
		{name: "who ran pkexec", hints: OwnerHints{PkexecUser: "caio", LoggedIn: []string{"bia"}}, want: "caio"},
		{name: "the only person logged in", hints: OwnerHints{LoggedIn: []string{"bia"}}, want: "bia"},
		{name: "two people logged in", hints: OwnerHints{LoggedIn: []string{"bia", "caio"}}, want: ""},
		{name: "nobody", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			if c.govpn {
				w.govpnInstall(false)
			}
			if c.unit != "" {
				w.write("/etc/systemd/system/shade.service", c.unit, 0o644)
			}
			if got := w.in.Owner(c.hints); got != c.want {
				t.Fatalf("Owner = %q; want %q", got, c.want)
			}
		})
	}
}

func TestDesktopUsersFromLoginctl(t *testing.T) {
	// loginctl list-users --no-legend, from systemd 256: a root session, the
	// display manager's, two of one person's and someone not logged in whose
	// services linger.
	out := "      0 root     no  active\n    120 gdm      no  active\n   1000 bia      no  active\n   1000 bia      no  active\n   1001 caio     yes lingering\n  65534 nobody   no  closing\n"
	if got := DesktopUsers(out); !slices.Equal(got, []string{"bia"}) {
		t.Fatalf("DesktopUsers = %q", got)
	}
}
