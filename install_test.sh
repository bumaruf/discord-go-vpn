#!/bin/sh
# Checks install.sh's choice of release file and what it says without a build,
# by loading its functions without running it.
#
#   sh install_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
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

release_files x86_64
check "amd64 fetches from the latest release" "$asset / $base" \
	"shade-linux-amd64 / https://github.com/$REPO/releases/latest/download"
for machine in aarch64 arm64; do
	told=$( (release_files $machine) 2>&1 && echo "and it went on" || true)
	case $told in
	*"and it went on"*) echo "FAIL: $machine goes on"; failed=1 ;;
	*"ainda não há Shade para Linux arm64"*) echo "ok: $machine stops, told there is no build" ;;
	*) echo "FAIL: $machine is told: $told"; failed=1 ;;
	esac
done
check "another machine has no files" "$( (release_files riscv64) 2>/dev/null && echo some || echo none)" none

exit $failed
