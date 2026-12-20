//go:build !linux || android

package main

import (
	"fmt"
	"os"
)

// openWindow is Linux's: elsewhere the window is cmd/shade-app's executable.
func openWindow([]string) int {
	fmt.Fprintln(os.Stderr, "no Windows, o Shade é o shade.exe do app")
	return 2
}
