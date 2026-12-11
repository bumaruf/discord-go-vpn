//go:build app && !windows

package main

// registerScheme is the installer's job on Linux: its .desktop entry declares
// x-scheme-handler/govpn.
func registerScheme() {}
