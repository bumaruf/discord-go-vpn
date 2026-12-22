package window

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Autostart starts the shade file with the session, in the window's place:
// Wails' own autostart names the running executable, a memfd here. Its entry
// has the file name Wails gives the app ("Shade"), so either replaces the other.
type Autostart struct {
	Dir        string
	Executable string
}

// AutostartDir is the session's XDG autostart folder.
func AutostartDir() (string, error) {
	if cfg := os.Getenv("XDG_CONFIG_HOME"); cfg != "" {
		return filepath.Join(cfg, "autostart"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "autostart"), nil
}

// Path is the entry's file.
func (a Autostart) Path() string { return filepath.Join(a.Dir, "shade.desktop") }

func (a Autostart) execLine() string { return "Exec=" + quoteExec(a.Executable) + " " + HiddenFlag }

// Enabled reports whether the session starts this shade file.
func (a Autostart) Enabled() bool {
	data, err := os.ReadFile(a.Path())
	if err != nil {
		return false
	}
	starts := false
	for _, line := range strings.Split(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case a.execLine():
			starts = true
		case "Hidden=true", "X-GNOME-Autostart-enabled=false":
			// How a desktop's own settings turn an entry off.
			return false
		}
	}
	return starts
}

func (a Autostart) Set(on bool) error {
	if !on {
		if err := os.Remove(a.Path()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.Path(), a.Entry(), 0o644)
}

// Entry is what Set writes.
func (a Autostart) Entry() []byte {
	// TryExec makes the session skip the entry while the file is uninstalled,
	// keeping the person's choice for a reinstall.
	return []byte("[Desktop Entry]\nType=Application\nName=Shade\n" + a.execLine() +
		"\nTryExec=" + a.Executable + "\nX-GNOME-Autostart-enabled=true\nTerminal=false\n")
}

// quoteExec quotes one argument of a desktop entry's Exec key.
func quoteExec(arg string) string {
	if !strings.ContainsAny(arg, " \t\"`$\\") {
		return arg
	}
	r := strings.NewReplacer(`"`, `\"`, "`", "\\`", `$`, `\$`, `\`, `\\`)
	return `"` + r.Replace(arg) + `"`
}
