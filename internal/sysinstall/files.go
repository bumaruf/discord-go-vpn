//go:build linux

package sysinstall

import (
	"fmt"

	"github.com/bumaruf/discord-go-vpn/internal/product"
)

// appWMClass is the window class the window carries (cmd/shade-app).
const appWMClass = "govpn"

func unitFile(l Layout, owner string) string {
	return fmt.Sprintf(`[Unit]
Description=Shade: rede das salas e túnel do Discord
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=%s service -user %s
Environment=XDG_CONFIG_HOME=%s
StateDirectory=shade
StateDirectoryMode=0700
RuntimeDirectory=shade
RuntimeDirectoryMode=0755
Restart=on-failure
RestartSec=3
# The service opens Discord, which must outlive it: on stop only the service is
# signalled, and it hands Discord back to the normal network before exiting.
KillMode=process
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
`, l.Bin, owner, l.State)
}

// desktopEntry opens the window from the menu, and the app's links.
func desktopEntry(l Layout) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shade
Comment=%s
Exec=%s %%u
Icon=shade
Categories=Network;
Keywords=jogos;lan;salas;arquivos;discord;vpn;wireguard;
MimeType=x-scheme-handler/shade;
StartupWMClass=%s
`, product.Tagline, l.Bin, appWMClass)
}
