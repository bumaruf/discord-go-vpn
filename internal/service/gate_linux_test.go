//go:build linux && !android

package service

import (
	"slices"
	"testing"
)

func TestSocketsListenInEachRuntimeDirectory(t *testing.T) {
	cases := map[string][]string{
		"":                      nil,
		"/run/govpn":            {"/run/govpn/control.sock"},
		"/run/shade:/run/govpn": {"/run/shade/control.sock", "/run/govpn/control.sock"},
	}
	for env, want := range cases {
		if got := socketsIn(env); !slices.Equal(got, want) {
			t.Errorf("socketsIn(%q) = %v, want %v", env, got, want)
		}
	}
}
