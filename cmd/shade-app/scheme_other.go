//go:build app && !windows

package main

// registerScheme is the installer's job on Linux: its .desktop entry declares
// x-scheme-handler for each of desktop.Schemes.
func registerScheme() {}
