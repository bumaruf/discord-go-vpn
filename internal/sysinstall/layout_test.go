//go:build linux

package sysinstall

import "testing"

func TestOwnerFromUnit(t *testing.T) {
	unit := "[Service]\nExecStart=/opt/shade/shade service -user bia\nEnvironment=XDG_CONFIG_HOME=/var/lib/shade\n"
	if got := ownerFromUnit(unit); got != "bia" {
		t.Fatalf("owner = %q", got)
	}
	if got := ownerFromUnit("[Service]\nExecStart=/opt/shade/shade service\n"); got != "" {
		t.Fatalf("owner = %q", got)
	}
}
