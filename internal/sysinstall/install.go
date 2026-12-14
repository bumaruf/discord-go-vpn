package sysinstall

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Manager is the part of systemd the install drives.
type Manager interface {
	Reload() error
	Enable(unit string) error
	Disable(unit string) error
	Start(unit string) error
	Restart(unit string) error
	Stop(unit string) error
}

// failedMarker, in an old install's state folder, holds the version whose
// move failed, so that version doesn't try again at every start.
const failedMarker = "shade-migration-failed"

type Installer struct {
	Root    string // "/" outside tests
	Systemd Manager
	// Answers reports whether the current install's service answers on its socket.
	Answers func() bool
	// Wait is how long Handoff gives the new service to answer.
	Wait    time.Duration
	Version string
	Icon    []byte
}

type Options struct {
	Owner  string
	Binary string // the program to install
	App    string // the desktop app to install beside it; empty puts the tray in its place
	// Homes are where a token saved by a run with sudo may be.
	Homes []string
}

func (in *Installer) at(path string) string { return filepath.Join(in.Root, path) }

// Install puts the current install in place of any other, keeping the saved
// state, and (re)starts its service.
func (in *Installer) Install(opts Options) error {
	cur := Current()
	if err := in.writeFiles(cur, opts); err != nil {
		return err
	}
	if err := in.bringState(cur, opts.Homes); err != nil {
		return err
	}
	for _, old := range Legacies() {
		if in.present(old) {
			_ = in.Systemd.Stop(old.UnitName())
			_ = in.Systemd.Disable(old.UnitName())
			in.retire(old)
		}
	}
	if err := in.Systemd.Reload(); err != nil {
		return err
	}
	if err := in.Systemd.Enable(cur.UnitName()); err != nil {
		return err
	}
	return in.Systemd.Restart(cur.UnitName())
}

// Pending returns the old install that exe, the running service's binary,
// belongs to, when it still has to move to the current name: never moved,
// and no move failed in this version.
func (in *Installer) Pending(exe string) (Layout, bool) {
	if _, err := os.Stat(in.at(Current().Unit)); err == nil {
		return Layout{}, false
	}
	for _, old := range Legacies() {
		if filepath.Clean(exe) != in.at(old.Bin) {
			continue
		}
		failed, _ := os.ReadFile(filepath.Join(in.at(old.State), failedMarker))
		return old, strings.TrimSpace(string(failed)) != in.Version
	}
	return Layout{}, false
}

// Prepare writes the current install beside the old one, which keeps running.
func (in *Installer) Prepare(from Layout, exe string) error {
	unit, err := os.ReadFile(in.at(from.Unit))
	if err != nil {
		return err
	}
	opts := Options{Owner: ownerFromUnit(string(unit)), Binary: exe}
	if opts.Owner == "" {
		return fmt.Errorf("%s has no -user", from.Unit)
	}
	if _, err := os.Stat(in.at(from.App)); err == nil {
		opts.App = in.at(from.App)
	}
	if err := in.writeFiles(Current(), opts); err != nil {
		in.undo(from)
		return err
	}
	if err := in.bringState(Current(), nil); err != nil {
		in.undo(from)
		return err
	}
	return nil
}

// Handoff swaps the old install's service for the current one's, and only
// keeps the swap once the new service answers. Failing, it puts the old
// service back and marks the version, so the machine is never left without
// a service.
func (in *Installer) Handoff(from Layout) error {
	cur := Current()
	err := in.Systemd.Stop(from.UnitName())
	if err == nil {
		err = in.startAndWait(cur)
	}
	if err != nil {
		_ = in.Systemd.Stop(cur.UnitName())
		_ = in.Systemd.Disable(cur.UnitName())
		in.undo(from)
		_ = in.Systemd.Reload()
		_ = in.Systemd.Start(from.UnitName())
		_ = os.WriteFile(filepath.Join(in.at(from.State), failedMarker), []byte(in.Version+"\n"), 0o600)
		return err
	}
	_ = in.Systemd.Disable(from.UnitName())
	in.retire(from)
	return in.Systemd.Reload()
}

func (in *Installer) startAndWait(cur Layout) error {
	for _, step := range []func() error{
		in.Systemd.Reload,
		func() error { return in.Systemd.Enable(cur.UnitName()) },
		func() error { return in.Systemd.Start(cur.UnitName()) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(in.Wait)
	for !in.Answers() {
		if time.Now().After(deadline) {
			return errors.New(cur.UnitName() + " did not answer")
		}
		time.Sleep(in.Wait / 20)
	}
	return nil
}

// Uninstall removes every install, under every name, and with purge their
// saved state too.
func (in *Installer) Uninstall(purge bool) error {
	for _, l := range append([]Layout{Current()}, Legacies()...) {
		_ = in.Systemd.Stop(l.UnitName())
		_ = in.Systemd.Disable(l.UnitName())
		in.remove(l.Unit, l.AppEntry, l.Autostart, l.Icon, l.Link, l.Bin, l.App)
		_ = os.Remove(in.at(l.Prefix))
		if purge {
			_ = os.RemoveAll(in.at(l.State))
		}
	}
	return in.Systemd.Reload()
}

func (in *Installer) present(l Layout) bool {
	for _, p := range []string{l.Unit, l.Prefix, l.State} {
		if _, err := os.Lstat(in.at(p)); err == nil {
			return true
		}
	}
	return false
}

// retire takes an old install down once the current one runs, keeping its
// paths as links to the current program for what still points there: the
// person's command, and the app's own start at login.
func (in *Installer) retire(old Layout) {
	cur := Current()
	in.remove(old.Unit, old.AppEntry, old.Autostart, old.Icon)
	_ = os.RemoveAll(in.at(old.State))
	in.link(cur.Bin, old.Link)
	if _, err := os.Lstat(in.at(old.Prefix)); err == nil {
		in.link(cur.Bin, old.Bin)
		if _, err := os.Stat(in.at(cur.App)); err == nil {
			in.link(cur.App, old.App)
		} else {
			in.remove(old.App)
		}
	}
}

// undo removes what Prepare wrote, leaving the old install as it was.
func (in *Installer) undo(from Layout) {
	cur := Current()
	in.remove(cur.Unit, cur.AppEntry, cur.Autostart, cur.Icon, cur.Link)
	_ = os.RemoveAll(in.at(cur.Prefix))
	if _, err := os.Stat(in.at(from.State)); err == nil {
		_ = os.RemoveAll(in.at(cur.State))
	}
	for _, old := range Legacies() {
		if target, err := os.Readlink(in.at(old.Link)); err == nil && target == cur.Bin {
			in.link(from.Bin, old.Link)
		}
	}
}

func (in *Installer) remove(paths ...string) {
	for _, p := range paths {
		_ = os.Remove(in.at(p))
	}
}

func (in *Installer) link(target, path string) {
	_ = os.MkdirAll(filepath.Dir(in.at(path)), 0o755)
	_ = os.Remove(in.at(path))
	_ = os.Symlink(target, in.at(path))
}

func (in *Installer) writeFiles(cur Layout, opts Options) error {
	if err := copyFile(opts.Binary, in.at(cur.Bin), 0o755); err != nil {
		return err
	}
	if opts.App != "" {
		if err := copyFile(opts.App, in.at(cur.App), 0o755); err != nil {
			return err
		}
	} else {
		in.remove(cur.App)
	}
	for _, l := range append([]Layout{cur}, Legacies()...) {
		in.link(cur.Bin, l.Link)
	}
	files := map[string]string{cur.Unit: unitFile(cur, opts.Owner)}
	if opts.App != "" {
		files[cur.AppEntry] = appEntry(cur)
		in.remove(cur.Autostart)
	} else {
		files[cur.AppEntry] = trayEntry(cur)
		files[cur.Autostart] = trayAutostart(cur)
	}
	for path, content := range files {
		if err := writeFile(in.at(path), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return writeFile(in.at(cur.Icon), in.Icon, 0o644)
}

// bringState gives the current install the newest old install's state, or a
// token saved by a run with sudo, unless it has its own.
func (in *Installer) bringState(cur Layout, homes []string) error {
	if _, err := os.Stat(in.at(cur.State)); err == nil {
		return nil
	}
	for _, old := range Legacies() {
		if _, err := os.Stat(in.at(old.State)); err == nil {
			if err := copyTree(in.at(old.State), in.at(cur.State)); err != nil {
				return err
			}
			if err := os.Remove(filepath.Join(in.at(cur.State), failedMarker)); !os.IsNotExist(err) {
				return err
			}
			return nil

		}
	}
	if err := os.MkdirAll(filepath.Join(in.at(cur.State), name), 0o700); err != nil {
		return err
	}
	_ = os.Chmod(in.at(cur.State), 0o700)
	for _, home := range homes {
		for _, n := range append([]string{name}, legacyNames...) {
			token := in.at(filepath.Join(home, ".config", n, "token"))
			if _, err := os.Stat(token); err == nil {
				return copyFile(token, filepath.Join(in.at(cur.State), name, "token"), 0o600)
			}
		}
	}
	return nil
}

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

// copyFile writes through a rename, so it may replace a running binary.
func copyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeFile(dst, data, mode)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
}
