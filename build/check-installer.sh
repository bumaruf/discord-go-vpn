#!/bin/sh
# Checks that a Windows installer carries the given shade.exe, byte for byte: it is
# what the installer runs (build/installer.nsi). make dist runs it on each one.
# Needs 7z (p7zip-full), which reads NSIS installers.
#
#   sh build/check-installer.sh dist/shade-setup-windows-amd64.exe dist/shade-windows-amd64.exe
set -eu

setup=$1 exe=$2
[ -f "$setup" ] || { echo "$setup: missing" >&2; exit 1; }
# shellcheck disable=SC2016 # NSIS's own folder name, not a variable
carried=$(7z e -so "$setup" '$PLUGINSDIR/shade.exe' 2>/dev/null | sha256sum | cut -d' ' -f1)
built=$(sha256sum < "$exe" | cut -d' ' -f1)
[ "$carried" = "$built" ] || { echo "$setup: does not carry $exe" >&2; exit 1; }
echo "· $setup carries $exe"
