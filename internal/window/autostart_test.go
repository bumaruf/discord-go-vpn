package window

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutostartStartsTheShadeFileNotTheMemfd(t *testing.T) {
	dir := t.TempDir()
	a := Autostart{Dir: dir, Executable: "/opt/shade/shade"}

	if a.Enabled() {
		t.Fatal("enabled before Set")
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "shade.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\nExec=/opt/shade/shade --hidden\n") {
		t.Errorf("entry:\n%s", data)
	}
	// Uninstalled, the session skips the entry, which a reinstall brings back.
	if !strings.Contains(string(data), "\nTryExec=/opt/shade/shade\n") {
		t.Errorf("entry without TryExec:\n%s", data)
	}
	if !a.Enabled() {
		t.Error("not enabled after Set(true)")
	}

	if err := a.Set(false); err != nil {
		t.Fatal(err)
	}
	if a.Enabled() {
		t.Error("enabled after Set(false)")
	}
	if err := a.Set(false); err != nil {
		t.Errorf("Set(false) twice: %v", err)
	}
}

// The window run on its own (make app, or a shade-app from v1) writes the same
// file, naming itself; this shade file then doesn't start with the session.
func TestAnEntryForAnotherExecutableIsNotThisOnes(t *testing.T) {
	dir := t.TempDir()
	other := "[Desktop Entry]\nType=Application\nName=Shade\nExec=/opt/shade/shade-app --hidden\n"
	if err := os.WriteFile(filepath.Join(dir, "shade.desktop"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	a := Autostart{Dir: dir, Executable: "/opt/shade/shade"}
	if a.Enabled() {
		t.Fatal("another executable's entry counts as this one's")
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	if !a.Enabled() {
		t.Error("Set(true) did not replace the other entry")
	}
}

func TestAPathWithSpacesIsQuoted(t *testing.T) {
	dir := t.TempDir()
	a := Autostart{Dir: dir, Executable: "/home/ana/meus programas/shade"}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "shade.desktop"))
	if !strings.Contains(string(data), "\nExec=\"/home/ana/meus programas/shade\" --hidden\n") || !a.Enabled() {
		t.Errorf("enabled %v, entry:\n%s", a.Enabled(), data)
	}
}

// Desktops turn an entry off by marking it, without removing it.
func TestAnEntryTurnedOffInTheDesktopsSettingsIsOff(t *testing.T) {
	for _, mark := range []string{"Hidden=true", "X-GNOME-Autostart-enabled=false"} {
		a := Autostart{Dir: t.TempDir(), Executable: "/opt/shade/shade"}
		entry := "[Desktop Entry]\nExec=/opt/shade/shade --hidden\n" + mark + "\n"
		if err := os.WriteFile(a.Path(), []byte(entry), 0o644); err != nil {
			t.Fatal(err)
		}
		if a.Enabled() {
			t.Errorf("enabled with %s", mark)
		}
		if err := a.Set(true); err != nil {
			t.Fatal(err)
		}
		if !a.Enabled() {
			t.Errorf("Set(true) kept %s", mark)
		}
	}
}
