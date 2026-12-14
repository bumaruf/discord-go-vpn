//go:build linux

package sysinstall

import "testing"

func TestLayoutsUnderRoot(t *testing.T) {
	cur := Current()
	want := Layout{
		Name: "shade", Prefix: "/opt/shade", Bin: "/opt/shade/shade", App: "/opt/shade/shade-app",
		Link: "/usr/local/bin/shade", Unit: "/etc/systemd/system/shade.service", State: "/var/lib/shade",
		AppEntry: "/usr/share/applications/shade.desktop", Autostart: "/etc/xdg/autostart/shade-tray.desktop",
		Icon: "/usr/share/icons/hicolor/256x256/apps/shade.png",
	}
	if cur != want {
		t.Fatalf("Current = %+v", cur)
	}
	legacies := Legacies()
	if len(legacies) != 2 || legacies[0].Bin != "/opt/govpn/govpn" || legacies[1].Unit != "/etc/systemd/system/discord-go-vpn.service" {
		t.Fatalf("Legacies = %+v", legacies)
	}
	if cur.UnitName() != "shade.service" {
		t.Fatalf("UnitName = %q", cur.UnitName())
	}
}

func TestOwnerFromUnit(t *testing.T) {
	unit := "[Service]\nExecStart=/opt/govpn/govpn service -user bia\nEnvironment=XDG_CONFIG_HOME=/var/lib/govpn\n"
	if got := ownerFromUnit(unit); got != "bia" {
		t.Fatalf("owner = %q", got)
	}
	if got := ownerFromUnit("[Service]\nExecStart=/opt/govpn/govpn service\n"); got != "" {
		t.Fatalf("owner = %q", got)
	}
}
