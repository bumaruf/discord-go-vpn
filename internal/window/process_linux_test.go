//go:build linux && !android

package window

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// fakeProc lays out the /proc files the uninstall reads, which any user can:
// a process' name and its NUL-separated arguments.
type process struct{ comm, cmdline string }

func fakeProc(t *testing.T, procs map[int]process) string {
	t.Helper()
	dir := t.TempDir()
	for pid, p := range procs {
		d := filepath.Join(dir, strconv.Itoa(pid))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "comm"), []byte(p.comm+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "cmdline"), []byte(p.cmdline), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The window runs from memory, so no file of it shows in /proc; it names itself
// shade (NameProcess) and keeps the arguments that opened it.
func TestStopAllStopsTheWindowsAndSparesTheRest(t *testing.T) {
	proc := fakeProc(t, map[int]process{
		101: {"shade", "/opt/shade/shade\x00--hidden\x00"},
		102: {"shade", "/opt/shade/shade\x00shade://room/K7Q4MX\x00"},
		103: {"shade", "shade\x00"},
		201: {"shade", "/opt/shade/shade\x00service\x00-user\x00ana\x00"},
		202: {"shade", "/tmp/tmp.x/shade\x00system\x00uninstall\x00"},
		203: {"govpn", "/opt/govpn/govpn\x00"},
		204: {"bash", "bash\x00"},
	})
	var stopped []int
	stopWindows(proc, func(pid int) { stopped = append(stopped, pid) })

	slices.Sort(stopped)
	if !slices.Equal(stopped, []int{101, 102, 103}) {
		t.Errorf("stopped %v, want the three windows", stopped)
	}
}
