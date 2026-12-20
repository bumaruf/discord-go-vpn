//go:build linux

// Package sysinstall is the Linux install: the root service's unit, the
// program in /opt, the menu entries, and the move of an install made under an
// old name (docs/legacy.md) to the current one. It works under a root folder
// and drives systemd through Manager, so tests run it in a temp dir.
package sysinstall

import (
	"path/filepath"
	"regexp"
)

const name = "shade"

// legacyNames are the install's names before each rename, newest first.
var legacyNames = []string{"govpn", "discord-go-vpn"}

// Layout is where an install under one name keeps its files.
type Layout struct {
	Name   string
	Prefix string
	Bin    string
	// App and Autostart are what builds before v2 put beside Bin: the window,
	// and the tray started with every session.
	App       string
	Link      string
	Unit      string
	State     string
	AppEntry  string
	Autostart string
	Icon      string
}

func layoutOf(n string) Layout {
	at := func(parts ...string) string { return filepath.Join(append([]string{"/"}, parts...)...) }
	return Layout{
		Name:      n,
		Prefix:    at("opt", n),
		Bin:       at("opt", n, n),
		App:       at("opt", n, n+"-app"),
		Link:      at("usr/local/bin", n),
		Unit:      at("etc/systemd/system", n+".service"),
		State:     at("var/lib", n),
		AppEntry:  at("usr/share/applications", n+".desktop"),
		Autostart: at("etc/xdg/autostart", n+"-tray.desktop"),
		Icon:      at("usr/share/icons/hicolor/256x256/apps", n+".png"),
	}
}

// Current is the install under the current name.
func Current() Layout { return layoutOf(name) }

// Legacies are the installs under the old names, newest first.
func Legacies() []Layout {
	var ls []Layout
	for _, n := range legacyNames {
		ls = append(ls, layoutOf(n))
	}
	return ls
}

// All is the current install and the old ones.
func All() []Layout { return append([]Layout{Current()}, Legacies()...) }

func (l Layout) UnitName() string { return l.Name + ".service" }

var execUser = regexp.MustCompile(`(?m)^ExecStart=.* -user (\S+)`)

// ownerFromUnit reads whose Discord a unit's service carries.
func ownerFromUnit(unit string) string {
	if m := execUser.FindStringSubmatch(unit); m != nil {
		return m[1]
	}
	return ""
}
