//go:build windows

package main

import (
	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
)

// canHoldInterface relaunches elevated when it can, as the tunnel does.
func canHoldInterface() bool {
	console.EnsureElevated()
	return true
}

// invokingUserSession: an elevated Windows process keeps the person's own config folder.
func invokingUserSession() (apiclient.Session, bool) { return apiclient.Session{}, false }
