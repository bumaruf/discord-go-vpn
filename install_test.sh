#!/bin/sh
# Checks install.sh's choice of release files, its handover to a program that
# installs itself and what it says without a build, by loading its functions
# without running it.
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
check "and its v1 app" "$(pick_asset "$tmp/SHA256SUMS" govpn-app)" govpn-app

release_files x86_64
check "amd64 looks for v2, then v1, in the latest release" "$assets / $app_assets / $base" \
	"shade-linux-amd64 govpn / govpn-app / https://github.com/$REPO/releases/latest/download"
for machine in aarch64 arm64; do
	told=$( (release_files $machine) 2>&1 && echo "and it went on" || true)
	case $told in
	*"and it went on"*) echo "FAIL: $machine goes on"; failed=1 ;;
	*"ainda não há Shade v2 para Linux arm64"*) echo "ok: $machine stops, told v2 isn't there" ;;
	*) echo "FAIL: $machine is told: $told"; failed=1 ;;
	esac
done
check "another machine has no files" "$( (release_files riscv64) 2>/dev/null && echo some || echo none)" none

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
