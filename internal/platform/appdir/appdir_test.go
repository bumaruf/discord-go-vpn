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

func writeToken(t *testing.T, dir, token string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPathMovesEachLegacyFolder(t *testing.T) {
	for _, legacy := range []string{"govpn", "discord-go-vpn"} {
		t.Run(legacy, func(t *testing.T) {
			home := configHome(t)
			writeToken(t, filepath.Join(home, legacy), "dgv1_x")
			path, err := Path("token")
			if err != nil || path != filepath.Join(home, "shade", "token") {
				t.Fatalf("Path = %q, %v", path, err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "dgv1_x" {
				t.Fatalf("token after the move = %q, %v", data, err)
			}
			if _, err := os.Stat(filepath.Join(home, legacy)); !os.IsNotExist(err) {
				t.Fatalf("legacy folder still there: %v", err)
			}
		})
	}
}

func TestPathPrefersTheNewestLegacyFolder(t *testing.T) {
	home := configHome(t)
	writeToken(t, filepath.Join(home, "discord-go-vpn"), "dgv1_old")
	writeToken(t, filepath.Join(home, "govpn"), "dgv1_new")
	path, err := Path("token")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "dgv1_new" {
		t.Fatalf("token = %q, %v", data, err)
	}
}

func TestPathKeepsTheCurrentFolder(t *testing.T) {
	home := configHome(t)
	writeToken(t, filepath.Join(home, "shade"), "dgv1_current")
	writeToken(t, filepath.Join(home, "govpn"), "dgv1_stale")
	path, err := Path("token")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "dgv1_current" {
		t.Fatalf("token = %q, %v", data, err)
	}
}

func TestPathWithoutLegacy(t *testing.T) {
	home := configHome(t)
	path, err := Path("session.json")
	if err != nil || path != filepath.Join(home, "shade", "session.json") {
		t.Fatalf("Path = %q, %v", path, err)
	}
}

func TestFindReadsAnotherUsersFolderWithoutMovingIt(t *testing.T) {
	base := t.TempDir()
	if got := Find(base, "session.json"); got != "" {
		t.Errorf("Find with no folder = %q, want empty", got)
	}
	writeToken(t, filepath.Join(base, "govpn"), "dgv1_old")
	if got, want := Find(base, "token"), filepath.Join(base, "govpn", "token"); got != want {
		t.Errorf("Find = %q, want the legacy folder %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(base, "govpn")); err != nil {
		t.Error("Find moved the folder")
	}
	writeToken(t, filepath.Join(base, "shade"), "dgv1_new")
	if got, want := Find(base, "token"), filepath.Join(base, "shade", "token"); got != want {
		t.Errorf("Find = %q, want the current folder %q", got, want)
	}
}
