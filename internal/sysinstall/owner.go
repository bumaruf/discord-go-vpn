//go:build linux

package sysinstall

import (
	"os"
	"slices"
	"strconv"
	"strings"
)

// OwnerHints is what an install without -user (a package's) knows about who
// asked for it.
type OwnerHints struct {
	SudoUser   string // SUDO_USER
	PkexecUser string // the name of PKEXEC_UID
	// LoggedIn are the people with a session (DesktopUsers), for an install
	// through PackageKit, which runs as root and names nobody.
	LoggedIn []string
}

// Owner is whose Discord an install without -user carries: the current
// install's, so an upgrade keeps it, else who ran the package manager, else
// the only person logged in.
func (in *Installer) Owner(h OwnerHints) (string, bool) {
	if unit, err := os.ReadFile(in.at(Current().Unit)); err == nil {
		if owner := ownerFromUnit(string(unit)); owner != "" {
			return owner, true
		}
	}
	for _, owner := range []string{h.SudoUser, h.PkexecUser} {
		if owner != "" && owner != "root" {
			return owner, true
		}
	}
	if len(h.LoggedIn) == 1 {
		return h.LoggedIn[0], true
	}
	return "", false
}

// DesktopUsers reads `loginctl list-users --no-legend` (UID and name first),
// keeping people: login.defs' UID_MIN to UID_MAX.
func DesktopUsers(listUsers string) []string {
	var users []string
	for line := range strings.Lines(listUsers) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		uid, err := strconv.Atoi(f[0])
		if err != nil || uid < 1000 || uid >= 60000 || slices.Contains(users, f[1]) {
			continue
		}
		users = append(users, f[1])
	}
	return users
}
