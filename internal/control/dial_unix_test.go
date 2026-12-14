//go:build !windows

package control

import (
	"slices"
	"testing"
)

func TestSocketPathsPutTheCurrentNameFirst(t *testing.T) {
	want := []string{"/run/shade/control.sock", "/run/govpn/control.sock", "/run/discord-go-vpn/control.sock"}
	if got := SocketPaths(); !slices.Equal(got, want) {
		t.Fatalf("SocketPaths = %v", got)
	}
}
