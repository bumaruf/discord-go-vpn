package servicemode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A v1 install is govpn.exe wherever the person ran it, which v1.1.3's update replaced with
// this release under its own name, maybe with the app beside it.
func TestV1FilesAreWhatAV1InstallLeftBesideItsExecutable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		exe    string
		beside []string
		want   []string
	}{
		{
			name: "govpn.exe with the app beside it", exe: "govpn.exe",
			beside: []string{"govpn-app.exe"},
			want:   []string{"govpn.exe", "govpn-app.exe"},
		},
		{name: "govpn.exe alone", exe: "govpn.exe", want: []string{"govpn.exe"}},
		{
			name: "what v1.1.3's updates moved aside, and a failed move's marker", exe: "govpn.exe",
			beside: []string{"govpn.exe.old", "govpn-app.exe", "govpn-app.exe.old", "shade-migration-failed"},
			want:   []string{"govpn.exe", "govpn.exe.old", "shade-migration-failed", "govpn-app.exe", "govpn-app.exe.old"},
		},
		{
			name: "the app under the Shade name", exe: "govpn.exe",
			beside: []string{"shade-app.exe"},
			want:   []string{"govpn.exe", "shade-app.exe"},
		},
		{
			name: "the v1 app's copy of the install, which the old service's move left", exe: "govpn-app.exe",
			beside: []string{"govpn-app.exe.old", "shade-app.exe"},
			want:   []string{"govpn-app.exe", "govpn-app.exe.old", "shade-app.exe"},
		},
		{name: "the arm64 release's file", exe: "govpn-arm64.exe", want: []string{"govpn-arm64.exe"}},
		{name: "a second download of it", exe: "govpn (1).exe", want: []string{"govpn (1).exe"}},
		{name: "the name before govpn", exe: "discord-go-vpn.exe", want: []string{"discord-go-vpn.exe"}},
		{name: "the name in capitals", exe: "GOVPN.EXE", want: []string{"GOVPN.EXE"}},
		{
			name: "a downloaded shade.exe is the person's, even beside a v1 app", exe: "shade.exe",
			beside: []string{"govpn-app.exe"},
		},
		{name: "a release file of v2", exe: "shade-windows-amd64.exe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range append([]string{tc.exe}, tc.beside...) {
				write(t, filepath.Join(dir, name))
			}
			var want []string
			for _, name := range tc.want {
				want = append(want, filepath.Join(dir, name))
			}
			if got := v1Files(filepath.Join(dir, tc.exe)); !slices.Equal(got, want) {
				t.Errorf("v1Files = %q, want %q", got, want)
			}
		})
	}
}

// The v1 app started with the session from beside govpn.exe; the migration removes that file.
func TestTheV1AppsStartWithTheSessionMovesToTheInstall(t *testing.T) {
	installed := `C:\Program Files\Shade\shade.exe`
	want := `"C:\Program Files\Shade\shade.exe" --hidden`
	for _, tc := range []struct {
		name, command string
		adopted       bool
	}{
		{"the v1 app", `"C:\Users\ana\Downloads\Go VPN\govpn-app.exe" --hidden`, true},
		{"the v1 app in a folder without spaces", `C:\Users\ana\Downloads\govpn-app.exe --hidden`, true},
		{"the app under the Shade name", `"C:\Users\ana\Downloads\shade-app.exe" --hidden`, true},
		{"another program", `"C:\Program Files\Discord\Update.exe" --processStart Discord.exe`, false},
		{"the install itself", want, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, adopted := adoptedAutostart(tc.command, installed)
			if adopted != tc.adopted {
				t.Fatalf("adopted %q: %v, want %v", tc.command, adopted, tc.adopted)
			}
			if adopted && got != want {
				t.Errorf("start with the session = %q, want %q", got, want)
			}
		})
	}
}

// The files a v1 install left are held until its processes end: the old service, the v1
// console that relaunched this release, the v1 app in the tray.
func TestRemovingV1FilesWaitsForWhatHoldsThem(t *testing.T) {
	dir := t.TempDir()
	free := filepath.Join(dir, "govpn-app.exe")
	write(t, free)
	// A directory with a file in it fails to go, as a running executable does on Windows.
	held := filepath.Join(dir, "govpn.exe")
	write(t, filepath.Join(held, "in use"))
	stuck := filepath.Join(dir, "govpn.exe.old")
	write(t, filepath.Join(stuck, "in use"))
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = os.Remove(filepath.Join(held, "in use"))
	}()

	left := removeWhenFree([]string{held, free, stuck}, 300*time.Millisecond)
	if !slices.Equal(left, []string{stuck}) {
		t.Errorf("left %q, want only %q", left, stuck)
	}
	for _, path := range []string{held, free} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", path, err)
		}
	}
}
