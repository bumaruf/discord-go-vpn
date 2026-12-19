//go:build linux && !android

package main

import (
	"fmt"
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/window"
	"github.com/bumaruf/discord-go-vpn/internal/window/embedded"
)

// openWindow opens the window this build carries, for the arguments the menu
// entry, autostart and links pass.
func openWindow(args []string) int {
	if !window.Wanted(args) {
		fmt.Fprintln(os.Stderr, "Uso: shade [--hidden] [link shade://]")
		fmt.Fprintln(os.Stderr, systemUsage)
		return 2
	}
	exe := embedded.Window()
	if exe == nil {
		fmt.Fprintln(os.Stderr, "esta build do shade não traz a janela: ela vem só no Linux amd64, com make window antes do build")
		return 1
	}
	return window.Open(exe, args)
}
