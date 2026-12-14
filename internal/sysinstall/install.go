//go:build linux

package sysinstall

import (
	"bytes"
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

const (
	// failedMarker, in an old install's state folder, holds the version whose
	// move failed, so that version doesn't try again at every start.
	failedMarker = "shade-migration-failed"
	// copiedMarker, in the current state folder, says Prepare copied it from an
	// old install, so Handoff copies it again once the old service has stopped.
	copiedMarker = ".copied-from-old-install"
)

type Installer struct {
	Root    string // "/" outside tests
	Systemd Manager
	// Answers reports whether the current install's service answers on its socket.
	Answers func() bool
	// Wait is how long the new service has to answer.
	Wait time.Duration
	// Version is the running release; "dev" never moves an install.
	Version string
	Icon    []byte
	// Refresh, when set, rebuilds the desktop's caches of menu entries and icons.
	Refresh func()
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
// state. Over an old install it is a Handoff, so a new service that fails
// leaves the old one running.
func (in *Installer) Install(opts Options) error {
	cur := Current()
	if err := in.writeFiles(cur, opts); err != nil {
		return err
	}
	if err := in.bringState(cur, opts.Homes); err != nil {
		return err
	}
	if from, ok := in.newestPresent(); ok {
		return in.Handoff(from)
	}
	if err := in.startAndWait(cur, in.Systemd.Restart); err != nil {
		return err
	}
	in.refresh()
	return nil
}

// Migrate moves the old install exe belongs to, when it still has to: it
// writes the current install beside the old one, which keeps running, and
// calls startHandoff, which runs Handoff outside the old service. Failing, it
// leaves the old install as it was and marks the version.
func (in *Installer) Migrate(exe string, startHandoff func(from Layout) error) error {
	from, ok := in.pending(exe)
	if !ok {
		return nil
	}
	err := in.prepare(from, exe)
	if err == nil {
		err = startHandoff(from)
	}
	if err != nil {
		in.undo(from)
		in.markFailed(from)
	}
	return err
}

// pending returns the old install exe, the running service's binary, belongs
// to, when it was never moved and no move failed in this version.
func (in *Installer) pending(exe string) (Layout, bool) {
	if in.Version == "" || in.Version == "dev" {
		return Layout{}, false
	}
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

func (in *Installer) prepare(from Layout, exe string) error {
	unit, err := os.ReadFile(in.at(from.Unit))
	if err != nil {
		return err
	}
	opts := Options{Owner: ownerFromUnit(string(unit)), Binary: exe}
	if opts.Owner == "" {
		return fmt.Errorf("a unidade %s não diz de quem é o Discord (-user)", from.Unit)
	}
	if _, err := os.Stat(in.at(from.App)); err == nil {
		opts.App = in.at(from.App)
	}
	if err := in.writeFiles(Current(), opts); err != nil {
		return err
	}
	if err := in.bringState(Current(), nil); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(in.at(Current().State), copiedMarker), []byte(from.Name+"\n"), 0o600)
}

// Handoff swaps the old installs' services for the current one's, and only
// keeps the swap once the new service answers. Failing, it marks the version
// and puts from's service back, so the machine is never left without one.
func (in *Installer) Handoff(from Layout) error {
	cur := Current()
	var olds []Layout
	for _, old := range Legacies() {
		if in.present(old) {
			olds = append(olds, old)
		}
	}
	err := in.stopAll(olds)
	if err == nil {
		err = in.recopyState(from)
	}
	if err == nil {
		err = in.startAndWait(cur, in.Systemd.Start)
	}
	if err != nil {
		_ = in.Systemd.Stop(cur.UnitName())
		_ = in.Systemd.Disable(cur.UnitName())
		in.undo(from)
		// Marked before the old service starts, since its start would move it again.
		in.markFailed(from)
		_ = in.Systemd.Reload()
		_ = in.Systemd.Start(from.UnitName())
		return err
	}
	for _, old := range olds {
		_ = in.Systemd.Disable(old.UnitName())
		in.retire(old)
	}
	in.refresh()
	return in.Systemd.Reload()
}

func (in *Installer) stopAll(units []Layout) error {
	for _, l := range units {
		if err := in.Systemd.Stop(l.UnitName()); err != nil {
			return err
		}
	}
	return nil
}

// recopyState copies the old state again once its service stopped writing it,
// when prepare copied it.
func (in *Installer) recopyState(from Layout) error {
	cur := Current()
	if _, err := os.Stat(filepath.Join(in.at(cur.State), copiedMarker)); err != nil {
		return nil
	}
	if err := os.RemoveAll(in.at(cur.State)); err != nil {
		return err
	}
	return in.copyState(from, cur)
}

func (in *Installer) startAndWait(cur Layout, start func(string) error) error {
	for _, step := range []func() error{
		in.Systemd.Reload,
		func() error { return in.Systemd.Enable(cur.UnitName()) },
		func() error { return start(cur.UnitName()) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(in.Wait)
	for !in.Answers() {
		if time.Now().After(deadline) {
			return fmt.Errorf("o serviço %s não respondeu", cur.UnitName())
		}
		time.Sleep(in.Wait / 20)
	}
	return nil
}

// Uninstall removes every install, under every name, and with purge their
// saved state too.
func (in *Installer) Uninstall(purge bool) error {
	for _, l := range All() {
		_ = in.Systemd.Stop(l.UnitName())
		_ = in.Systemd.Disable(l.UnitName())
		in.remove(l.Unit, l.AppEntry, l.Autostart, l.Icon, l.Link, l.Bin, l.App)
		_ = os.Remove(in.at(l.Prefix))
		if purge {
			_ = os.RemoveAll(in.at(l.State))
		}
	}
	in.refresh()
	return in.Systemd.Reload()
}

func (in *Installer) markFailed(from Layout) {
	_ = os.WriteFile(filepath.Join(in.at(from.State), failedMarker), []byte(in.Version+"\n"), 0o600)
}

func (in *Installer) refresh() {
	if in.Refresh != nil {
		in.Refresh()
	}
}

func (in *Installer) present(l Layout) bool {
	_, err := os.Stat(in.at(l.Unit))
	return err == nil
}

func (in *Installer) newestPresent() (Layout, bool) {
	for _, old := range Legacies() {
		if in.present(old) {
			return old, true
		}
	}
	return Layout{}, false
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

// undo removes what prepare wrote, leaving the old install as it was.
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
	for _, l := range All() {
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
			return in.copyState(old, cur)
		}
	}
	if err := os.MkdirAll(filepath.Join(in.at(cur.State), name), 0o700); err != nil {
		return err
	}
	_ = os.Chmod(in.at(cur.State), 0o700)
	for _, home := range homes {
		for _, n := range append([]string{name}, legacyNames...) {
			if token, ok := savedToken(in.at(filepath.Join(home, ".config", n, "token"))); ok {
				return writeFile(filepath.Join(in.at(cur.State), name, "token"), token, 0o600)
			}
		}
	}
	return nil
}

// copyState copies whole or not at all, without the old install's marks.
func (in *Installer) copyState(from, cur Layout) error {
	tmp := in.at(cur.State) + ".new"
	_ = os.RemoveAll(tmp)
	if err := copyTree(in.at(from.State), tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	_ = os.Remove(filepath.Join(tmp, failedMarker))
	return os.Rename(tmp, in.at(cur.State))
}

// savedToken reads a token from a folder a person owns: as root, only a plain
// file that holds a token, so a link to another file can't be copied.
func savedToken(path string) ([]byte, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<10 {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte("dgv1_")) {
		return nil, false
	}
	return data, true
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
	src, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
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
		return copyRegular(path, target, info.Mode().Perm())
	})
}

func copyRegular(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return errors.Join(err, os.Remove(dst))
	}
	return out.Close()
}
