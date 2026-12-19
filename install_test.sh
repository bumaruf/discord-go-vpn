#!/bin/sh
# Checks install.sh's choice of release files and its handover to a program
# that installs itself, by loading its functions without running it.
#
#   sh install_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

INSTALL_SH_LIB=1
# shellcheck source=install.sh
. "$here/install.sh"

check() {
	if [ "$2" = "$3" ]; then
		echo "ok: $1"
	else
		echo "FAIL: $1: got '$2', want '$3'"
		failed=1
	fi
}

sums() { for n in "$@"; do echo "0000  $n"; done > "$tmp/SHA256SUMS"; }

sums govpn govpn-app govpn.exe SHA256SUMS
check "a govpn release gives govpn" "$(pick_asset "$tmp/SHA256SUMS" shade-linux-amd64 govpn)" govpn
check "and its app" "$(pick_asset "$tmp/SHA256SUMS" govpn-app)" govpn-app

sums shade-linux-amd64 shade-windows-amd64.exe govpn-like
check "a shade release gives shade-linux-amd64" "$(pick_asset "$tmp/SHA256SUMS" shade-linux-amd64 govpn)" shade-linux-amd64
check "and no app" "$(pick_asset "$tmp/SHA256SUMS" govpn-app || echo none)" none
check "a name only as a prefix doesn't count" "$(pick_asset "$tmp/SHA256SUMS" govpn || echo none)" none

sums discord-go-vpn discord-go-vpn.exe
check "a release with neither gives nothing" "$(pick_asset "$tmp/SHA256SUMS" shade-linux-amd64 govpn || echo none)" none

printf 'header\nUso: shade system install -user NOME\n' > "$tmp/new"
printf 'Uso de govpn:\n' > "$tmp/old"
check "a Shade binary installs itself" "$(installs_itself "$tmp/new" && echo yes || echo no)" yes
check "an older one doesn't" "$(installs_itself "$tmp/old" && echo yes || echo no)" no

exit $failed
