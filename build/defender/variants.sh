#!/bin/sh
# Builds the Windows files a virus scanner is asked about, one difference from the release at a
# time, into the folder given. Run from the repository's root, after make wintun app-web.
#
#   sh build/defender/variants.sh OUT
set -eu

out=$1
mkdir -p "$out"
version=v2.0.0
module=github.com/bumaruf/discord-go-vpn
base="-buildid= -X $module/internal/update.Version=$version -H windowsgui"

app() { # name, extra ldflags
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags app,production \
		-ldflags "$base $2" -o "$out/exe-$1.exe" ./cmd/shade-app
}

setup() { # name, exe, script
	makensis -V1 -INPUTCHARSET UTF8 -DARCH=amd64 -DEXE="$(realpath "$2")" \
		-DOUTFILE="$(realpath "$out")/setup-$1.exe" "$3"
}

app release ""
app no-dwarf "-w"
app stripped "-s -w"
app plain-dwarf "-compressdwarf=false"

hello=$(mktemp -d)
# Relative names in the script are read from its own folder, so the copies stay beside it.
sed '/^SetCompressor/d; s/^SetDateSave off/&\nSetCompress off/' build/installer.nsi >build/installer-plain.nsi
sed 's/^RequestExecutionLevel admin/RequestExecutionLevel user/' build/installer.nsi >build/installer-user.nsi
trap 'rm -rf build/installer-plain.nsi build/installer-user.nsi "$hello"' EXIT

setup release "$out/exe-release.exe" build/installer.nsi
setup no-dwarf "$out/exe-no-dwarf.exe" build/installer.nsi
setup uncompressed "$out/exe-release.exe" build/installer-plain.nsi
setup user "$out/exe-release.exe" build/installer-user.nsi

# Controls: Go and NSIS with nothing of Shade in them.
printf 'package main\n\nfunc main() { println("hello") }\n' >"$hello/main.go"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o "$out/control-go.exe" "$hello/main.go"
setup control-go "$out/control-go.exe" build/installer.nsi
