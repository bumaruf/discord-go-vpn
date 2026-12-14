//go:build windows

package console

import (
	"testing"

	"golang.org/x/sys/windows"
)

// The elevated copy gets the same arguments, a path with spaces included.
func TestElevationKeepsEachArgument(t *testing.T) {
	args := []string{"-c", `C:\Users\Ana Silva\Downloads\casa.conf`, "-token", "dgv1_abc"}
	got, err := windows.DecomposeCommandLine(elevationArgs(args))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(args) {
		t.Fatalf("elevated copy gets %q, want %q", got, args)
	}
	for i := range args {
		if got[i] != args[i] {
			t.Errorf("argument %d = %q, want %q", i, got[i], args[i])
		}
	}
}
