//go:build linux

package sysinstall

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// systemAutostart is where install.sh before v2 started the tray with every session.
const systemAutostart = "/etc/xdg/autostart"

// retireSessionEntries takes out what started the clients from before v2 with
// a desktop session: the tray, and the app beside the binary. The app turned
// its own start on for its person, and the window takes that place.
func (in *Installer) retireSessionEntries() {
	in.retireEntries(in.at(systemAutostart), false)
	for _, home := range in.homes() {
		config := filepath.Join(in.at(home), ".config")
		// The person owns these folders: a link there may lead anywhere.
		if !realDir(config) || !realDir(filepath.Join(config, "autostart")) {
			continue
		}
		in.retireEntries(filepath.Join(config, "autostart"), true)
	}
}

func (in *Installer) retireEntries(dir string, personal bool) {
	entries, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
	for _, path := range entries {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		app, tray := oldClient(data)
		if !app && !tray {
			continue
		}
		start := window.Autostart{Dir: dir, Executable: Current().Bin}
		taken, err := os.Lstat(start.Path())
		startWindow := personal && app && (err != nil || os.SameFile(taken, info))
		_ = os.Remove(path)
		if startWindow {
			writeAs(start.Path(), start.Entry(), info)
		}
	}
}

// writeAs writes path as root, owned by whoever owned like, without following
// a link the owner may have put at path.
func writeAs(path string, data []byte, like fs.FileInfo) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".shade-*.desktop")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if st, ok := like.Sys().(*syscall.Stat_t); ok && err == nil {
		err = tmp.Chown(int(st.Uid), int(st.Gid))
	}
	if tmp.Close() == nil && err == nil {
		_ = os.Rename(tmp.Name(), path)
	}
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

// homes are the people's home folders, from /etc/passwd.
func (in *Installer) homes() []string {
	data, _ := os.ReadFile(in.at("/etc/passwd"))
	var homes []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 6 || !filepath.IsAbs(fields[5]) || fields[5] == "/" || slices.Contains(homes, fields[5]) {
			continue
		}
		homes = append(homes, fields[5])
	}
	return homes
}

func realDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}
