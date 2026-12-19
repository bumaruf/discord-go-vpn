//go:build !linux || android

package main

// openWindow is Linux's: elsewhere the window is its own executable.
func openWindow([]string) (int, bool) { return 0, false }
