#!/bin/sh
# After the package's install or upgrade: the install install.sh hands over to,
# for whoever asked for it (sysinstall.Installer.Owner). It never fails the
# package manager's transaction, which a machine without systemd would.
/opt/shade/shade system install ||
	echo "  o Shade foi instalado, mas não ligado: resolva o erro acima e rode sudo /opt/shade/shade system install" >&2
