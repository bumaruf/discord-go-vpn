//go:build windows

package main

import "github.com/bumaruf/discord-go-vpn/internal/platform/console"

// canHoldInterface relaunches elevated when it can, as the tunnel does.
func canHoldInterface() bool {
	console.EnsureElevated()
	return true
}
