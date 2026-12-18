//go:build linux && !android

package main

import (
	"fmt"
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
	"github.com/bumaruf/discord-go-vpn/internal/trayapp"
)

// writeIcon writes the menu entry's icon, so the installer ships no image.
func writeIcon(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: shade icon PATH")
		return 2
	}
	if err := os.WriteFile(args[0], servicemode.MenuIcon(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "icon:", err)
		return 1
	}
	return 0
}

func runTray() int {
	if err := trayapp.Run(); err != nil {
		fmt.Fprintln(os.Stderr, errtext.Translate(err))
		return 1
	}
	return 0
}
