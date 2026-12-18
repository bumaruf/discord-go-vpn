//go:build linux && !android

package main

import (
	"github.com/bumaruf/discord-go-vpn/internal/window"
	"github.com/bumaruf/discord-go-vpn/internal/window/embedded"
)

// openWindow opens the window when args ask for it and this build carries one;
// a build without it keeps the terminal screen.
func openWindow(args []string) (int, bool) {
	exe := embedded.Window()
	if exe == nil || !window.Wanted(args) {
		return 0, false
	}
	return window.Open(exe, args), true
}
