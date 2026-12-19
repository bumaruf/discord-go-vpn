//go:build linux

package sysinstall

import (
	"os"
	"slices"
	"strconv"
	"strings"
)

// OwnerHints is what the install knows about who asked for it.
type OwnerHints struct {
	SudoUser   string // SUDO_USER
	PkexecUser string // the name of PKEXEC_UID
	// LoggedIn are the people with a session (DesktopUsers), for an install
	// through PackageKit, which runs as root and names nobody.
	LoggedIn []string
}

// Owner is whose Discord an install without -user carries, or "" when it
// can't tell: an installed one's, newest name first, so an upgrade keeps it,
// else who ran the package manager, else the only person logged in.
func (in *Installer) Owner(h OwnerHints) string {
	for _, l := range All() {
		if unit, err := os.ReadFile(in.at(l.Unit)); err == nil {
			if owner := ownerFromUnit(string(unit)); owner != "" {
				return owner
			}
		}
	}
	for _, owner := range []string{h.SudoUser, h.PkexecUser} {
		if owner != "" && owner != "root" {
			return owner
		}
	}
	if len(h.LoggedIn) == 1 {
		return h.LoggedIn[0]
	}
	return ""
}

// People's uids, as login.defs' UID_MIN and UID_MAX set them by default.
const firstUID, lastUID = 1000, 60000

// DesktopUsers reads `loginctl list-users --no-legend` (UID, name and, since
// systemd 256, linger and state), keeping people with a session.
func DesktopUsers(listUsers string) []string {
	var users []string
	for line := range strings.Lines(listUsers) {
		f := strings.Fields(line)
		if len(f) < 2 || (len(f) >= 4 && f[3] == "lingering") {
			continue
		}
		uid, err := strconv.Atoi(f[0])
		if err != nil || uid < firstUID || uid > lastUID || slices.Contains(users, f[1]) {
			continue
		}
		users = append(users, f[1])
	}
	return users
}
