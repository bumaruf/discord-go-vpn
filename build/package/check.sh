#!/bin/sh
# Checks the packages make dist built in DIR (default dist): each holds the
# release's Linux executable as /opt/shade/shade, declares its distro's
# WebKitGTK 6, and runs the install after installing and the uninstall before
# removing. Needs dpkg-deb, rpm and bsdtar.
#
#   sh build/package/check.sh [DIR]
set -eu

dir=${1:-dist}
bin=$dir/shade-linux-amd64
failed=0

fail() {
	echo "  $1: $2" >&2
	failed=1
}

# has PACKAGE WHAT TEXT NEEDLE checks TEXT, which PACKAGE's WHAT is, holds NEEDLE.
has() {
	case $3 in
	*"$4"*) ;;
	*) fail "$1" "$2 lacks \"$4\"" ;;
	esac
}

# executable PACKAGE LISTING checks the listing (ls -l style) has /opt/shade/shade as rwxr-xr-x.
executable() {
	printf '%s\n' "$2" | grep 'opt/shade/shade$' | grep -q '^-rwxr-xr-x' || fail "$1" "no executable /opt/shade/shade"
}

sum() { sha256sum | cut -d' ' -f1; }

# same PACKAGE SHA256 checks the executable inside PACKAGE is the release's.
same() {
	[ "$2" = "$(sum <"$bin")" ] || fail "$1" "/opt/shade/shade is not $bin"
}

deb=$dir/shade-linux-amd64.deb
executable "$deb" "$(dpkg-deb -c "$deb")"
has "$deb" Depends "$(dpkg-deb -f "$deb" Depends)" "libwebkitgtk-6.0-4"
has "$deb" postinst "$(dpkg-deb -I "$deb" postinst)" "/opt/shade/shade system install"
has "$deb" prerm "$(dpkg-deb -I "$deb" prerm)" "/opt/shade/shade system uninstall"
same "$deb" "$(dpkg-deb --fsys-tarfile "$deb" | tar -xO ./opt/shade/shade | sum)"

rpm=$dir/shade-linux-amd64.rpm
executable "$rpm" "$(rpm -qplv "$rpm")"
has "$rpm" Requires "$(rpm -qpR "$rpm")" "webkitgtk6.0"
has "$rpm" scripts "$(rpm -qp --scripts "$rpm")" "/opt/shade/shade system install"
has "$rpm" scripts "$(rpm -qp --scripts "$rpm")" "/opt/shade/shade system uninstall"
same "$rpm" "$(bsdtar -xPOf "$rpm" /opt/shade/shade | sum)"

arch=$dir/shade-linux-amd64.pkg.tar.zst
executable "$arch" "$(bsdtar -tvf "$arch")"
has "$arch" .PKGINFO "$(bsdtar -xOf "$arch" .PKGINFO)" "depend = webkitgtk-6.0"
install=$(bsdtar -xOf "$arch" .INSTALL)
for fn in post_install post_upgrade pre_remove; do
	has "$arch" .INSTALL "$install" "function $fn()"
done
has "$arch" .INSTALL "$install" "/opt/shade/shade system install"
has "$arch" .INSTALL "$install" "/opt/shade/shade system uninstall"
same "$arch" "$(bsdtar -xOf "$arch" opt/shade/shade | sum)"

[ "$failed" = 0 ] || exit 1
echo "· packages: files, dependencies and scripts check out"
