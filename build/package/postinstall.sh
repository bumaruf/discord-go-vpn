#!/bin/sh
# After the package's install or upgrade: the install install.sh hands over to,
# for whoever asked for it (sysinstall.Installer.Owner). Failing, as without
# systemd, the package stays installed and says how to finish.
/opt/shade/shade system install ||
	echo "  o Shade foi instalado, mas não ligado; termine com: sudo /opt/shade/shade system install -user SEU_USUARIO" >&2
