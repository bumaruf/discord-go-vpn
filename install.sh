#!/bin/sh
# Installs Shade on Linux: one file, /opt/shade/shade, which is the root
# systemd service that holds the Discord tunnel and the room interface, and the
# window, opened from the menu and the app's links. Updates come through the
# client's own signed updater, which the service runs before each connection.
#
# This script only fetches the program: from the Shade rename on, the program
# installs itself ("shade system install", internal/sysinstall), moving an
# install made under an old name. A release from before it (v1, the latest
# until v2 is out) is installed by legacy_install below, which goes with the
# old names (docs/legacy.md). Linux arm64 stays on v1 ($V1_RELEASE): no v2
# release builds it.
#
#   curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh
#
# Options (after "sh -s --" when piped):
#   --user NAME      whose Discord the tunnel carries (default: who ran sudo)
#   --binary PATH    install this build instead of downloading the latest release
#   --uninstall      remove everything but the person's settings and the saved token
#   --purge          with --uninstall, the saved token too
set -eu

REPO=bumaruf/discord-go-vpn
V1_RELEASE=v1.1.3
SHADE=/opt/shade/shade

# legacy_install's names, and the ones from before its own rename.
PREFIX=/opt/govpn
BIN=$PREFIX/govpn
APP=$PREFIX/govpn-app
LINK=/usr/local/bin/govpn
UNIT=/etc/systemd/system/govpn.service
STATE=/var/lib/govpn
APP_ENTRY=/usr/share/applications/govpn.desktop
AUTOSTART=/etc/xdg/autostart/govpn-tray.desktop
ICON=/usr/share/icons/hicolor/256x256/apps/govpn.png

LEGACY_PREFIX=/opt/discord-go-vpn
LEGACY_LINK=/usr/local/bin/discord-go-vpn
LEGACY_UNIT=/etc/systemd/system/discord-go-vpn.service
LEGACY_STATE=/var/lib/discord-go-vpn
LEGACY_APP_ENTRY=/usr/share/applications/discord-go-vpn.desktop
LEGACY_AUTOSTART=/etc/xdg/autostart/discord-go-vpn-tray.desktop
LEGACY_ICON=/usr/share/icons/hicolor/256x256/apps/discord-go-vpn.png

owner=${SUDO_USER:-}
binary=
action=install
purge=

say() { printf '  %s\n' "$*"; }
die() { printf '\n  erro: %s\n\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case $1 in
	--user) owner=${2:?--user precisa de um nome}; shift ;;
	--binary) binary=${2:?--binary precisa de um caminho}; shift ;;
	--uninstall) action=uninstall ;;
	--purge) purge=1 ;;
	*) die "opção desconhecida: $1" ;;
	esac
	shift
done

# pick_asset SUMS NAME... prints the first NAME the release's SHA256SUMS
# lists: a release names its files after the program's name at the time.
pick_asset() {
	sums=$1
	shift
	for n in "$@"; do
		if grep -q " $n\$" "$sums"; then
			echo "$n"
			return 0
		fi
	done
	return 1
}

# installs_itself BINARY: whether it is a release from the Shade rename on.
installs_itself() { grep -q 'shade system install' "$1"; }

# release_files MACHINE sets the release to fetch from (base), the files to
# look for and what to tell first (notice): a v2 release has only
# shade-linux-amd64; the names after it are v1's, for legacy_install.
release_files() {
	case $1 in
	x86_64 | amd64)
		base=https://github.com/$REPO/releases/latest/download
		assets="shade-linux-amd64 govpn" app_assets=govpn-app notice=
		;;
	aarch64 | arm64)
		base=https://github.com/$REPO/releases/download/$V1_RELEASE
		assets=govpn-arm64 app_assets='' notice="o Shade v2 não tem versão para Linux arm64: instalo a $V1_RELEASE"
		;;
	*) return 1 ;;
	esac
}

# fetch NAME downloads a release file into $tmp and checks it against SHA256SUMS.
fetch() {
	curl -fsSL -o "$tmp/$1" "$base/$1" || die "não consegui baixar $base/$1"
	(cd "$tmp" && grep " $1\$" SHA256SUMS | sha256sum -c --status) || die "o arquivo $1 baixado não confere com o SHA256SUMS"
}

# remove_legacy takes down the install from before the rename, keeping its state.
remove_legacy() {
	[ -f "$LEGACY_UNIT" ] || [ -d "$LEGACY_PREFIX" ] || return 0
	systemctl disable --now discord-go-vpn.service 2>/dev/null || true
	pkill -f "$LEGACY_PREFIX/discord-go-vpn tray" 2>/dev/null || true
	pkill -f "$LEGACY_LINK tray" 2>/dev/null || true
	rm -f "$LEGACY_UNIT" "$LEGACY_APP_ENTRY" "$LEGACY_AUTOSTART" "$LEGACY_ICON" "$LEGACY_PREFIX/discord-go-vpn"
	rmdir "$LEGACY_PREFIX" 2>/dev/null || true
	systemctl daemon-reload
	say "instalação antiga (discord-go-vpn) removida"
}

legacy_uninstall() {
	remove_legacy
	systemctl disable --now govpn.service 2>/dev/null || true
	pkill -f "$BIN tray" 2>/dev/null || true
	pkill -f "$LINK tray" 2>/dev/null || true
	pkill -f "^$APP" 2>/dev/null || true
	rm -f "$UNIT" "$LINK" "$LEGACY_LINK" "$APP_ENTRY" "$AUTOSTART" "$ICON" "$BIN" "$APP"
	rmdir "$PREFIX" 2>/dev/null || true
	systemctl daemon-reload
	if [ -n "$purge" ]; then
		rm -rf "$STATE" "$LEGACY_STATE"
		say "removido, inclusive o token salvo."
	else
		say "removido. O token salvo ficou em $STATE; --purge apaga."
	fi
}

# legacy_install installs a release from before the Shade rename, which can't
# install itself, under its own names.
legacy_install() {
	say "instalando o Shade para $owner"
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
		for old in "$LEGACY_STATE/govpn/token" "$LEGACY_STATE/discord-go-vpn/token" /root/.config/shade/token /root/.config/govpn/token \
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
Description=Shade: o Discord num túnel WireGuard e as salas de jogo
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
Name=Shade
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
Name=Shade
Comment=O Discord num túnel WireGuard só dele, e salas para jogar em rede
Exec=$LINK tray
Icon=govpn
Categories=Network;
Keywords=discord;vpn;wireguard;lan;
EOF
		cat >"$AUTOSTART" <<EOF
[Desktop Entry]
Type=Application
Name=Shade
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
		say "pronto. Abra o Shade pelo menu de aplicativos e entre com o seu e-mail."
	else
		say "pronto. A bandeja conecta o túnel; o painel abre por ela, ou com: govpn"
		say "para as salas: govpn login, depois govpn rooms up."
	fi
	echo
}

[ "${INSTALL_SH_LIB:-}" = 1 ] && return 0

[ "$(id -u)" = 0 ] || die "rode como root: curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sudo sh"
command -v systemctl >/dev/null || die "este instalador precisa do systemd"

if [ "$action" = uninstall ]; then
	if [ -x "$SHADE" ] && installs_itself "$SHADE"; then
		set -- system uninstall
		[ -z "$purge" ] || set -- "$@" -purge
		"$SHADE" "$@"
	else
		legacy_uninstall
	fi
	exit 0
fi

[ -n "$owner" ] && [ "$owner" != root ] || die "não sei de quem é o Discord: rode com sudo a partir do seu usuário, ou passe --user NOME"
uid=$(id -u "$owner" 2>/dev/null) || die "o usuário $owner não existe"
home=$(getent passwd "$owner" | cut -d: -f6)

for cmd in ip sudo; do
	command -v "$cmd" >/dev/null || die "falta o comando $cmd (pacotes iproute2 e sudo)"
done

release_files "$(uname -m)" || die "não há build do Shade para $(uname -m)"

echo
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -n "$binary" ]; then
	asset=shade
	cp "$binary" "$tmp/$asset"
else
	command -v curl >/dev/null || die "falta o comando curl"
	[ -z "$notice" ] || say "$notice"
	say "baixando a versão mais nova…"
	curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "não consegui baixar o SHA256SUMS da release"
	# shellcheck disable=SC2086 # assets is a list of names
	asset=$(pick_asset "$tmp/SHA256SUMS" $assets) || die "a release não tem build para $(uname -m)"
	fetch "$asset"
fi
chmod +x "$tmp/$asset"

if installs_itself "$tmp/$asset"; then
	"$tmp/$asset" system install -user "$owner" -binary "$tmp/$asset"
else
	# The v1 app links GTK 4 and WebKitGTK 6 from the system; without them its
	# tray icon stands in.
	app_asset=
	# shellcheck disable=SC2086
	if [ -z "$binary" ] && [ -n "$app_assets" ] && ldconfig -p 2>/dev/null | grep -q 'libwebkitgtk-6.0.so' &&
		app_asset=$(pick_asset "$tmp/SHA256SUMS" $app_assets); then
		fetch "$app_asset"
	fi
	legacy_install
fi
echo
