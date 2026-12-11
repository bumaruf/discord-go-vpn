package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func configHome(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("XDG_CONFIG_HOME steers os.UserConfigDir only on Linux")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func TestPathMovesTheLegacyFolder(t *testing.T) {
	home := configHome(t)
	if err := os.MkdirAll(filepath.Join(home, legacyName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, legacyName, "token"), []byte("dgv1_x"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := Path("token")
	if err != nil || path != filepath.Join(home, name, "token") {
		t.Fatalf("Path = %q, %v", path, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "dgv1_x" {
		t.Fatalf("token after the move = %q, %v", data, err)
	}
}

func TestPathWithoutLegacy(t *testing.T) {
	home := configHome(t)
	path, err := Path("session.json")
	if err != nil || path != filepath.Join(home, name, "session.json") {
		t.Fatalf("Path = %q, %v", path, err)
	}
}
