#!/bin/sh
# Installs Shade on Linux: one file, /opt/shade/shade, which is the root
# systemd service that holds the Discord tunnel and the room interface, and the
# window, opened from the menu and the app's links. Updates come through the
# client's own signed updater, which the service runs before each connection.
#
# This script only fetches the program, which installs itself ("shade system
# install", internal/sysinstall). There is no build for Linux arm64.
#
#   curl -fsSL https://raw.githubusercontent.com/bumaruf/shade/main/install.sh | sudo sh
#
# Options (after "sh -s --" when piped):
#   --user NAME      whose Discord the tunnel carries (default: who ran sudo)
#   --binary PATH    install this build instead of downloading the latest release
#   --uninstall      remove everything but the person's settings and the service's data
#   --purge          with --uninstall, the service's data too
set -eu

REPO=bumaruf/shade
SHADE=/opt/shade/shade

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

# release_files MACHINE sets the release to fetch from (base) and its file for
# the machine (asset), or says why there is none.
release_files() {
	case $1 in
	x86_64 | amd64)
		base=https://github.com/$REPO/releases/latest/download
		asset=shade-linux-amd64
		;;
	aarch64 | arm64) die "ainda não há Shade para Linux arm64, só para amd64 (x86_64); nada foi instalado nem mudado" ;;
	*) die "não há build do Shade para $1" ;;
	esac
}

# fetch NAME downloads a release file into $tmp and checks it against SHA256SUMS.
fetch() {
	curl -fsSL -o "$tmp/$1" "$base/$1" || die "não consegui baixar $base/$1"
	(cd "$tmp" && grep " $1\$" SHA256SUMS | sha256sum -c --status) || die "o arquivo $1 baixado não confere com o SHA256SUMS"
}

[ "${INSTALL_SH_LIB:-}" = 1 ] && return 0

[ "$(id -u)" = 0 ] || die "rode como root: curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sudo sh"
command -v systemctl >/dev/null || die "este instalador precisa do systemd"

if [ "$action" = uninstall ]; then
	[ -x "$SHADE" ] || die "o Shade não está instalado"
	set -- system uninstall
	[ -z "$purge" ] || set -- "$@" -purge
	"$SHADE" "$@"
	exit 0
fi

[ -n "$owner" ] && [ "$owner" != root ] || die "não sei de quem é o Discord: rode com sudo a partir do seu usuário, ou passe --user NOME"
id -u "$owner" >/dev/null 2>&1 || die "o usuário $owner não existe"

for cmd in ip sudo; do
	command -v "$cmd" >/dev/null || die "falta o comando $cmd (pacotes iproute2 e sudo)"
done

[ -n "$binary" ] || release_files "$(uname -m)"

echo
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -n "$binary" ]; then
	asset=shade
	cp "$binary" "$tmp/$asset"
else
	command -v curl >/dev/null || die "falta o comando curl"
	say "baixando a versão mais nova…"
	curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "não consegui baixar o SHA256SUMS da release"
	fetch "$asset"
fi
chmod +x "$tmp/$asset"

"$tmp/$asset" system install -user "$owner" -binary "$tmp/$asset"
echo
