package sysinstall

import "fmt"

// appWMClass is the window class cmd/govpn-app's window carries.
const appWMClass = "govpn"

func unitFile(l Layout, owner string) string {
	return fmt.Sprintf(`[Unit]
Description=Shade: o Discord num túnel WireGuard e as salas de jogo
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=%s service -user %s
Environment=XDG_CONFIG_HOME=%s
StateDirectory=%s
StateDirectoryMode=0700
# The old names' folders too, so clients from before the rename find the socket.
RuntimeDirectory=%s
RuntimeDirectoryMode=0755
Restart=on-failure
RestartSec=3
# The service opens Discord, which must outlive it: on stop only the service is
# signalled, and it hands Discord back to the normal network before exiting.
KillMode=process
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
`, l.Bin, owner, l.State, l.Name, runtimeDirs(l))
}

func runtimeDirs(l Layout) string {
	dirs := l.Name
	for _, n := range legacyNames[:1] {
		dirs += " " + n
	}
	return dirs
}

// appEntry opens the app from the menu; the app turns its own start at login
// on, per user, so each can turn it off.
func appEntry(l Layout) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shade
Comment=O Discord num túnel WireGuard só dele, e salas para jogar em rede
Exec=%s %%u
Icon=%s
Categories=Network;
Keywords=discord;vpn;wireguard;lan;salas;
MimeType=x-scheme-handler/shade;x-scheme-handler/govpn;
StartupWMClass=%s
`, l.App, l.Name, appWMClass)
}

func trayEntry(l Layout) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shade
Comment=O Discord num túnel WireGuard só dele, e salas para jogar em rede
Exec=%s tray
Icon=%s
Categories=Network;
Keywords=discord;vpn;wireguard;lan;
`, l.Link, l.Name)
}

func trayAutostart(l Layout) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shade
Comment=Ícone na bandeja; conecta o túnel ao entrar
Exec=%s tray
Icon=%s
X-GNOME-Autostart-enabled=true
`, l.Link, l.Name)
}
