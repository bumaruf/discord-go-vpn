//go:build app

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// registerScheme makes govpn:// links open this executable, for the current
// user only, so it needs no elevation; each start points it at where the app is now.
func registerScheme() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\govpn`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.SetStringValue("", "URL:Go VPN")
	_ = root.SetStringValue("URL Protocol", "")
	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\govpn\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer cmd.Close()
	_ = cmd.SetStringValue("", `"`+exe+`" "%1"`)
}
