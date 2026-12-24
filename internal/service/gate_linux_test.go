//go:build linux && !android

package service

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

func TestTheSocketIsInTheUnitsOwnFolder(t *testing.T) {
	for env, want := range map[string]string{
		"":                      control.SocketPath,
		"/run/other":            "/run/other/control.sock",
		"/run/shade:/run/govpn": "/run/shade/control.sock",
	} {
		if got := socketIn(env); got != want {
			t.Errorf("socketIn(%q) = %q, want %q", env, got, want)
		}
	}
}
