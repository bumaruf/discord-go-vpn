#!/bin/sh
# Before the package's removal, not its upgrade: dpkg says "upgrade" and rpm
# the count of versions left (1); pacman runs this only on removal. Keeps the
# person's account and app settings, as install.sh --uninstall does.
case ${1:-} in
upgrade | failed-upgrade | deconfigure | 1) exit 0 ;;
esac
/opt/shade/shade system uninstall || true
