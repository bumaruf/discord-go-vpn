//go:build linux

package sysinstall

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// systemAutostart is where install.sh before v2 started the tray with every
// desktop login.
const systemAutostart = "/etc/xdg/autostart"

// person is someone with a home folder, from /etc/passwd.
type person struct {
	home     string
	uid, gid int
}

// retireAutostartEntries takes out what started the clients from before v2 at
// a desktop login: the tray, and the app beside the binary. The app turned its
// own start on for its person; with startWindow, the window takes that place.
func (in *Installer) retireAutostartEntries(startWindow bool) {
	if dir, err := os.OpenRoot(in.at(systemAutostart)); err == nil {
		retireEntries(dir, ".", nil)
		_ = dir.Close()
	}
	for _, p := range in.people() {
		// The person owns everything in their home, links included: os.Root
		// keeps each step root takes there inside it.
		home, err := os.OpenRoot(in.at(p.home))
		if err != nil {
			continue
		}
		owner := &p
		if !startWindow {
			owner = nil
		}
		retireEntries(home, ".config/autostart", owner)
		_ = home.Close()
	}
}

// retireEntries removes the old clients' entries in dir, and gives owner the
// window's in place of the app's.
func retireEntries(root *os.Root, dir string, owner *person) {
	f, err := root.Open(dir)
	if err != nil {
		return
	}
	names, _ := f.Readdirnames(-1)
	_ = f.Close()
	start := window.Autostart{Dir: dir, Executable: Current().Bin}
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := root.Lstat(path)
		if !strings.HasSuffix(name, ".desktop") || err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			continue
		}
		data, err := root.ReadFile(path)
		if err != nil {
			continue
		}
		app, tray := oldClient(data)
		if !app && !tray {
			continue
		}
		taken, err := root.Lstat(start.Path())
		replace := owner != nil && app && (err != nil || os.SameFile(taken, info))
		_ = root.Remove(path)
		if replace {
			writeOwned(root, start.Path(), start.Entry(), owner)
		}
	}
}

// writeOwned writes path as root, owned by the person.
func writeOwned(root *os.Root, path string, data []byte, owner *person) {
	tmp := path + ".new"
	_ = root.Remove(tmp)
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chown(owner.uid, owner.gid)
	}
	if f.Close() == nil && err == nil && root.Rename(tmp, path) == nil {
		return
	}
	_ = root.Remove(tmp)
}

// oldClient tells whether a desktop entry starts the app beside an install's
// binary, or an install's tray.
func oldClient(entry []byte) (app, tray bool) {
	var names, apps []string
	for _, l := range All() {
		names = append(names, l.Name)
		apps = append(apps, l.App)
	}
	for _, line := range strings.Split(string(entry), "\n") {
		exec, ok := strings.CutPrefix(strings.TrimSpace(line), "Exec=")
		if !ok {
			continue
		}
		args := strings.Fields(exec)
		if len(args) == 0 {
			return false, false
		}
		exe := strings.Trim(args[0], `"`)
		return slices.Contains(apps, exe), len(args) > 1 && args[1] == "tray" && slices.Contains(names, filepath.Base(exe))
	}
	return false, false
}

func (in *Installer) people() []person {
	data, _ := os.ReadFile(in.at("/etc/passwd"))
	var people []person
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 6 || !filepath.IsAbs(fields[5]) || fields[5] == "/" {
			continue
		}
		uid, errU := strconv.Atoi(fields[2])
		gid, errG := strconv.Atoi(fields[3])
		if errU == nil && errG == nil {
			people = append(people, person{home: fields[5], uid: uid, gid: gid})
		}
	}
	return people
}
