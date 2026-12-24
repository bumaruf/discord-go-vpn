//go:build linux

package sysinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Manager is the part of systemd the install drives.
type Manager interface {
	Reload() error
	Enable(unit string) error
	Disable(unit string) error
	Restart(unit string) error
	Stop(unit string) error
}

type Installer struct {
	Root    string // "/" outside tests
	Systemd Manager
	// Answers reports whether the service answers on its socket.
	Answers func() bool
	// Wait is how long the new service has to answer.
	Wait time.Duration
	Icon []byte
	// Refresh, when set, rebuilds the desktop's caches of menu entries and icons.
	Refresh func()
}

type Options struct {
	Owner  string
	Binary string // the program to install
}

func (in *Installer) at(path string) string { return filepath.Join(in.Root, path) }

// Install puts the program and its service in place, over one already there too.
func (in *Installer) Install(opts Options) error {
	cur := Current()
	if err := in.writeFiles(cur, opts); err != nil {
		return err
	}
	if err := in.startAndWait(cur); err != nil {
		return err
	}
	in.refresh()
	return nil
}

func (in *Installer) startAndWait(cur Layout) error {
	for _, step := range []func() error{
		in.Systemd.Reload,
		func() error { return in.Systemd.Enable(cur.UnitName) },
		func() error { return in.Systemd.Restart(cur.UnitName) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(in.Wait)
	for !in.Answers() {
		if time.Now().After(deadline) {
			return fmt.Errorf("o serviço %s não respondeu", cur.UnitName)
		}
		time.Sleep(in.Wait / 20)
	}
	return nil
}

// Uninstall removes the install, and with purge the service's saved state too.
func (in *Installer) Uninstall(purge bool) error {
	cur := Current()
	_ = in.Systemd.Stop(cur.UnitName)
	_ = in.Systemd.Disable(cur.UnitName)
	for _, path := range []string{cur.Unit, cur.AppEntry, cur.Icon, cur.Link, cur.Bin, cur.Prefix} {
		_ = os.Remove(in.at(path))
	}
	if purge {
		_ = os.RemoveAll(in.at(cur.State))
	}
	in.refresh()
	return in.Systemd.Reload()
}

func (in *Installer) refresh() {
	if in.Refresh != nil {
		in.Refresh()
	}
}

// writeFiles puts the one file in place, with the command, the unit and the
// menu entry that run it.
func (in *Installer) writeFiles(cur Layout, opts Options) error {
	program, err := os.ReadFile(opts.Binary)
	if err != nil {
		return err
	}
	if err := writeFile(in.at(cur.Bin), program, 0o755); err != nil {
		return err
	}
	in.link(cur.Bin, cur.Link)
	if err := writeFile(in.at(cur.Unit), []byte(unitFile(cur, opts.Owner)), 0o644); err != nil {
		return err
	}
	if err := writeFile(in.at(cur.AppEntry), []byte(desktopEntry(cur)), 0o644); err != nil {
		return err
	}
	return writeFile(in.at(cur.Icon), in.Icon, 0o644)
}

func (in *Installer) link(target, path string) {
	_ = os.MkdirAll(filepath.Dir(in.at(path)), 0o755)
	_ = os.Remove(in.at(path))
	_ = os.Symlink(target, in.at(path))
}

// writeFile writes through a rename, so it may replace a running binary.
func writeFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
