//go:build linux && !android

// Command shade is the Linux client: the service systemd runs, the install
// install.sh hands over to, and the window it carries (internal/window). On
// Windows the client is cmd/shade-app's shade.exe.
package main

import (
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
)

func main() {
	args := os.Args[1:]
	if service, ok := servicemode.Args(args); ok {
		os.Exit(servicemode.Run(service))
	}
	if len(args) > 0 && args[0] == "system" {
		os.Exit(runSystem(args[1:]))
	}
	os.Exit(openWindow(args))
}
