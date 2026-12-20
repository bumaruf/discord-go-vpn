package servicemode

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// migrationMarker, beside the executable a failed move ran from, holds that release's version.
const migrationMarker = "shade-migration-failed"

// legacyApps are the v1 app's executables, which its updates kept beside the program.
var legacyApps = []string{"govpn-app.exe", "shade-app.exe"}

// v1Files is what a v1 install left of itself when exe is its executable, which v1.1.3's
// update replaced with this release under its old name (docs/legacy.md), or its app, which
// the old service's move replaced with the install's: exe, the app beside it, what their
// updates moved aside and a failed move's marker, those that exist. Any other exe, as a
// shade.exe the person downloaded, is theirs: nothing.
func v1Files(exe string) []string {
	if name := filepath.Base(exe); !legacyExe(name) && !legacyApp(name) {
		return nil
	}
	dir := filepath.Dir(exe)
	candidates := []string{exe, exe + ".old", filepath.Join(dir, migrationMarker)}
	for _, app := range legacyApps {
		app = filepath.Join(dir, app)
		candidates = append(candidates, app, app+".old")
	}
	var found []string
	for _, path := range candidates {
		if _, err := os.Lstat(path); err == nil && !slices.Contains(found, path) {
			found = append(found, path)
		}
	}
	return found
}

// legacyExe matches the v1's release files (govpn.exe, govpn-arm64.exe and, before them,
// discord-go-vpn.exe) under the names a browser gives a second download.
func legacyExe(name string) bool {
	name = strings.ToLower(name)
	return (strings.HasPrefix(name, servicemove.LegacyName) || strings.HasPrefix(name, "discord-go-vpn")) &&
		strings.HasSuffix(name, ".exe") && !legacyApp(name)
}

// legacyApp takes a Windows path, which filepath splits only on Windows.
func legacyApp(path string) bool {
	name := strings.ToLower(path[strings.LastIndexAny(path, `\/`)+1:])
	return slices.Contains(legacyApps, name)
}

// appFile is the v1 app or what its update moved aside.
func appFile(path string) bool { return legacyApp(strings.TrimSuffix(path, ".old")) }

// adoptedAutostart is command, a program the session starts, pointed at installed when it was
// the v1 app, whose file the migration removes.
func adoptedAutostart(command, installed string) (string, bool) {
	if !legacyApp(servicemove.ExeOf(command)) {
		return "", false
	}
	return `"` + installed + `" ` + window.HiddenFlag, true
}

// removeWhenFree removes paths as the processes holding them end, for up to wait, and
// returns those still there.
func removeWhenFree(paths []string, wait time.Duration) []string {
	deadline := time.Now().Add(wait)
	for {
		var left []string
		for _, path := range paths {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				left = append(left, path)
			}
		}
		if len(left) == 0 || time.Now().After(deadline) {
			return left
		}
		paths = left
		time.Sleep(wait / 50)
	}
}
