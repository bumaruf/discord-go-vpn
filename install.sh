#!/bin/sh
# Installs Go VPN on Linux: a root systemd service that holds the Discord tunnel
# and the room interface, and the desktop app (amd64 with WebKitGTK 6; the
# tray icon elsewhere) in the desktop session. Updates come
# through the client's own signed updater, which the service runs before each
# connection. An install from before the rename (discord-go-vpn) is moved over.
#
#   curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh
#
# Options (after "sh -s --" when piped):
#   --user NAME      whose Discord the tunnel carries (default: who ran sudo)
#   --binary PATH    install this build instead of downloading the latest release
#   --app PATH       with --binary, the desktop app build to install beside it
#   --uninstall      remove everything but the saved token
#   --purge          with --uninstall, the saved token too
set -eu

REPO=bumaruf/discord-go-vpn
PREFIX=/opt/govpn
BIN=$PREFIX/govpn
APP=$PREFIX/govpn-app
LINK=/usr/local/bin/govpn
UNIT=/etc/systemd/system/govpn.service
STATE=/var/lib/govpn
APP_ENTRY=/usr/share/applications/govpn.desktop
AUTOSTART=/etc/xdg/autostart/govpn-tray.desktop
ICON=/usr/share/icons/hicolor/256x256/apps/govpn.png

# The names before the rename (docs/legacy.md). The old command name stays as
# a link to the new binary.
LEGACY_PREFIX=/opt/discord-go-vpn
LEGACY_LINK=/usr/local/bin/discord-go-vpn
LEGACY_UNIT=/etc/systemd/system/discord-go-vpn.service
LEGACY_STATE=/var/lib/discord-go-vpn
LEGACY_APP_ENTRY=/usr/share/applications/discord-go-vpn.desktop
LEGACY_AUTOSTART=/etc/xdg/autostart/discord-go-vpn-tray.desktop
LEGACY_ICON=/usr/share/icons/hicolor/256x256/apps/discord-go-vpn.png

owner=${SUDO_USER:-}
binary=
app_binary=
action=install
purge=

say() { printf '  %s\n' "$*"; }
die() { printf '\n  erro: %s\n\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case $1 in
	--user) owner=${2:?--user precisa de um nome}; shift ;;
	--binary) binary=${2:?--binary precisa de um caminho}; shift ;;
	--app) app_binary=${2:?--app precisa de um caminho}; shift ;;
	--uninstall) action=uninstall ;;
	--purge) purge=1 ;;
	*) die "opção desconhecida: $1" ;;
	esac
	shift
done

[ "$(id -u)" = 0 ] || die "rode como root: curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sudo sh"
command -v systemctl >/dev/null || die "este instalador precisa do systemd"

# remove_legacy takes down the install from before the rename, keeping its state.
remove_legacy() {
	[ -f "$LEGACY_UNIT" ] || [ -d "$LEGACY_PREFIX" ] || return 0
	systemctl disable --now discord-go-vpn.service 2>/dev/null || true
	pkill -x -f "$LEGACY_PREFIX/discord-go-vpn tray" 2>/dev/null || true
	rm -f "$LEGACY_UNIT" "$LEGACY_APP_ENTRY" "$LEGACY_AUTOSTART" "$LEGACY_ICON" "$LEGACY_PREFIX/discord-go-vpn"
	rmdir "$LEGACY_PREFIX" 2>/dev/null || true
	systemctl daemon-reload
	say "instalação antiga (discord-go-vpn) removida"
}

uninstall() {
	remove_legacy
	systemctl disable --now govpn.service 2>/dev/null || true
	pkill -x -f "$BIN tray" 2>/dev/null || true
	pkill -f "^$APP" 2>/dev/null || true
	rm -f "$UNIT" "$LINK" "$LEGACY_LINK" "$APP_ENTRY" "$AUTOSTART" "$ICON" "$BIN" "$APP"
	rmdir "$PREFIX" 2>/dev/null || true
	systemctl daemon-reload
	if [ -n "$purge" ]; then
		rm -f "$STATE/govpn/token" "$STATE/govpn/session.json"
		rmdir "$STATE/govpn" "$STATE" 2>/dev/null || true
		say "removido, inclusive o token salvo."
	else
		say "removido. O token salvo ficou em $STATE; --purge apaga."
	fi
}

if [ "$action" = uninstall ]; then
	uninstall
	exit 0
fi

[ -n "$owner" ] && [ "$owner" != root ] || die "não sei de quem é o Discord: rode com sudo a partir do seu usuário, ou passe --user NOME"
uid=$(id -u "$owner" 2>/dev/null) || die "o usuário $owner não existe"
home=$(getent passwd "$owner" | cut -d: -f6)

for cmd in ip sudo; do
	command -v "$cmd" >/dev/null || die "falta o comando $cmd (pacotes iproute2 e sudo)"
done

case $(uname -m) in
x86_64 | amd64) asset=govpn app_asset=govpn-app ;;
aarch64 | arm64) asset=govpn-arm64 app_asset= ;;
*) die "arquitetura $(uname -m) sem build publicado" ;;
esac

# The app links GTK 4 and WebKitGTK 6 from the system; without them the tray
# icon stands in.
if [ -n "$app_asset" ] && ! ldconfig -p 2>/dev/null | grep -q 'libwebkitgtk-6.0.so'; then
	say "sem WebKitGTK 6 (pacote libwebkitgtk-6.0-4 ou webkitgtk-6.0): instalo só a bandeja"
	app_asset=
fi

echo
say "instalando o Go VPN para $owner"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -n "$binary" ]; then
	cp "$binary" "$tmp/$asset"
	if [ -n "$app_asset" ] && [ -n "$app_binary" ]; then
		cp "$app_binary" "$tmp/$app_asset"
	else
		app_asset=
	fi
else
	command -v curl >/dev/null || die "falta o comando curl"
	base=https://github.com/$REPO/releases/latest/download
	say "baixando a versão mais nova…"
	curl -fsSL -o "$tmp/$asset" "$base/$asset" || die "não consegui baixar $base/$asset"
	curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "não consegui baixar o SHA256SUMS da release"
	(cd "$tmp" && grep " $asset\$" SHA256SUMS | sha256sum -c --status) || die "o arquivo baixado não confere com o SHA256SUMS"
	# A release from before the app has none.
	if [ -n "$app_asset" ] && grep -q " $app_asset\$" "$tmp/SHA256SUMS"; then
		curl -fsSL -o "$tmp/$app_asset" "$base/$app_asset" || die "não consegui baixar $base/$app_asset"
		(cd "$tmp" && grep " $app_asset\$" SHA256SUMS | sha256sum -c --status) || die "o app baixado não confere com o SHA256SUMS"
	else
		app_asset=
	fi
fi

# A run with sudo left the old tunnel up: two would fight over the same netns.
systemctl stop govpn.service 2>/dev/null || true
remove_legacy

install -d -m 0755 "$PREFIX"
install -m 0755 "$tmp/$asset" "$BIN"
# The service updates the app beside it along with itself.
if [ -n "$app_asset" ]; then
	install -m 0755 "$tmp/$app_asset" "$APP"
else
	rm -f "$APP"
fi
ln -sf "$BIN" "$LINK"
ln -sf "$BIN" "$LEGACY_LINK"

# The service keeps the token where its XDG_CONFIG_HOME points. One saved by the
# old service or by a run with sudo (in root's or the user's home) comes along.
# A binary from the Shade rename on has moved it to $STATE/shade (docs/legacy.md).
install -d -m 0700 "$STATE" "$STATE/govpn"
if [ ! -f "$STATE/govpn/token" ] && [ ! -f "$STATE/shade/token" ]; then
	for old in "$LEGACY_STATE/discord-go-vpn/token" /root/.config/shade/token /root/.config/govpn/token \
		/root/.config/discord-go-vpn/token "$home/.config/shade/token" "$home/.config/govpn/token" \
		"$home/.config/discord-go-vpn/token"; do
		if [ -f "$old" ]; then
			install -m 0600 "$old" "$STATE/govpn/token"
			say "token salvo reaproveitado de $old"
			break
		fi
	done
fi

cat >"$UNIT" <<EOF
[Unit]
Description=Go VPN: o Discord num túnel WireGuard e as salas de jogo
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=$BIN service -user $owner
Environment=XDG_CONFIG_HOME=$STATE
StateDirectory=govpn
StateDirectoryMode=0700
RuntimeDirectory=govpn
RuntimeDirectoryMode=0755
Restart=on-failure
RestartSec=3
# The service opens Discord, which must outlive it: on stop only the service is
# signalled, and it hands Discord back to the normal network before exiting.
KillMode=process
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
EOF

install -d "$(dirname "$ICON")" "$(dirname "$APP_ENTRY")" "$(dirname "$AUTOSTART")"
"$BIN" icon "$ICON"

if [ -n "$app_asset" ]; then
	# The app turns its own start at login on, per user, so each can turn it off.
	cat >"$APP_ENTRY" <<EOF
[Desktop Entry]
Type=Application
Name=Go VPN
Comment=O Discord num túnel WireGuard só dele, e salas para jogar em rede
Exec=$APP %u
Icon=govpn
Categories=Network;
Keywords=discord;vpn;wireguard;lan;salas;
MimeType=x-scheme-handler/shade;x-scheme-handler/govpn;
StartupWMClass=govpn
EOF
	rm -f "$AUTOSTART"
	command -v update-desktop-database >/dev/null && update-desktop-database -q "$(dirname "$APP_ENTRY")" 2>/dev/null || true
	session_cmd="$APP --hidden"
else
	cat >"$APP_ENTRY" <<EOF
[Desktop Entry]
Type=Application
Name=Go VPN
Comment=O Discord num túnel WireGuard só dele, e salas para jogar em rede
Exec=$LINK tray
Icon=govpn
Categories=Network;
Keywords=discord;vpn;wireguard;lan;
EOF
	cat >"$AUTOSTART" <<EOF
[Desktop Entry]
Type=Application
Name=Go VPN
Comment=Ícone na bandeja; conecta o túnel ao entrar
Exec=$LINK tray
Icon=govpn
X-GNOME-Autostart-enabled=true
EOF
	session_cmd="$LINK tray"
fi

command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q /usr/share/icons/hicolor 2>/dev/null || true

systemctl daemon-reload
systemctl enable --now govpn.service >/dev/null
say "serviço ativo (systemctl status govpn)"

# The app and the tray belong to the desktop session; its systemd user manager
# has the session's environment when the compositor exported it.
# shellcheck disable=SC2086 # session_cmd is a command and its flag
if [ -S "/run/user/$uid/bus" ] && systemd-run --user --machine="$owner@" --collect --quiet $session_cmd 2>/dev/null; then
	say "aberto na bandeja"
else
	say "abre no próximo login; para abrir agora: $session_cmd &"
fi

echo
if [ -n "$app_asset" ]; then
	say "pronto. Abra o Go VPN pelo menu de aplicativos e entre com o seu e-mail."
else
	say "pronto. A bandeja conecta o túnel; o painel abre por ela, ou com: govpn"
	say "para as salas: govpn login, depois govpn rooms up."
fi
echo
