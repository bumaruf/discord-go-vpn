//go:build linux

// Package sysinstall is the Linux install: the root service's unit, the
// program in /opt and the menu entry. It works under a root folder and drives
// systemd through Manager, so tests run it in a temp dir.
package sysinstall

import "regexp"

// Layout is where the install keeps its files.
type Layout struct {
	Prefix   string
	Bin      string
	Link     string
	UnitName string
	Unit     string
	State    string
	AppEntry string
	Icon     string
}

func Current() Layout {
	return Layout{
		Prefix:   "/opt/shade",
		Bin:      "/opt/shade/shade",
		Link:     "/usr/local/bin/shade",
		UnitName: "shade.service",
		Unit:     "/etc/systemd/system/shade.service",
		State:    "/var/lib/shade",
		AppEntry: "/usr/share/applications/shade.desktop",
		Icon:     "/usr/share/icons/hicolor/256x256/apps/shade.png",
	}
}

var execUser = regexp.MustCompile(`(?m)^ExecStart=.* -user (\S+)`)

// ownerFromUnit reads whose Discord a unit's service carries.
func ownerFromUnit(unit string) string {
	if m := execUser.FindStringSubmatch(unit); m != nil {
		return m[1]
	}
	return ""
}
