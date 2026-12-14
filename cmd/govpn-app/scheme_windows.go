//go:build app

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
)

// registerScheme makes the app's links open this executable, for the current
// user only, so it needs no elevation; each start points them at where the app is now.
func registerScheme() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	for _, scheme := range desktop.Schemes {
		registerLinkScheme(scheme, exe)
	}
}

func registerLinkScheme(scheme, exe string) {
	root, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+scheme, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.SetStringValue("", "URL:Shade")
	_ = root.SetStringValue("URL Protocol", "")
	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+scheme+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer cmd.Close()
	_ = cmd.SetStringValue("", `"`+exe+`" "%1"`)
}
