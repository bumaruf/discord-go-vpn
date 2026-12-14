package control

import (
	"slices"
	"testing"
)

func TestNamesPutTheCurrentOneFirst(t *testing.T) {
	if got, want := SocketPaths(), []string{"/run/shade/control.sock", "/run/govpn/control.sock", "/run/discord-go-vpn/control.sock"}; !slices.Equal(got, want) {
		t.Errorf("SocketPaths = %v", got)
	}
	if got, want := PipeNames(), []string{`\\.\pipe\shade`, `\\.\pipe\govpn`}; !slices.Equal(got, want) {
		t.Errorf("PipeNames = %v", got)
	}
}
