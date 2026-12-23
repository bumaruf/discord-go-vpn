package appdir

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestPathIsInThePersonsConfigFolder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG_CONFIG_HOME steers os.UserConfigDir only on Linux")
	}
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path, err := Path("session.json")
	if err != nil || path != filepath.Join(home, "shade", "session.json") {
		t.Fatalf("Path = %q, %v", path, err)
	}
}
