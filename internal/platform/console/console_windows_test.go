//go:build windows

package console

import (
	"testing"

	"golang.org/x/sys/windows"
)

// The elevated copy gets the same arguments, a path with spaces included.
func TestElevationKeepsEachArgument(t *testing.T) {
	args := []string{`"citado"`, "-c", `C:\Users\Ana Silva\Downloads\casa.conf`, "", `C:\pasta com espaço\`, `a\"b`, "-token", "dgv1_abc"}
	// The elevated copy reads its parameters after its own program name.
	got, err := windows.DecomposeCommandLine("shade.exe " + elevationArgs(args))
	if err != nil {
		t.Fatal(err)
	}
	got = got[1:]
	if len(got) != len(args) {
		t.Fatalf("elevated copy gets %q, want %q", got, args)
	}
	for i := range args {
		if got[i] != args[i] {
			t.Errorf("argument %d = %q, want %q", i, got[i], args[i])
		}
	}
}
