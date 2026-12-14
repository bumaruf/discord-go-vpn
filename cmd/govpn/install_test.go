package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallBinaryCopiesIntoItsOwnFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Downloads", "govpn.exe")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	programFiles := filepath.Join(dir, "Program Files")

	dst, err := installBinary(src, programFiles)
	if err != nil {
		t.Fatalf("installBinary: %v", err)
	}
	if want := filepath.Join(programFiles, "Go VPN", "govpn.exe"); dst != want {
		t.Errorf("installed at %q, want %q", dst, want)
	}
	if got, _ := os.ReadFile(dst); string(got) != "new" {
		t.Errorf("installed binary = %q, want the source's", got)
	}

	// Reinstalling replaces the copy, and installing from the copy itself is a no-op.
	if err := os.WriteFile(src, []byte("newer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := installBinary(src, programFiles); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "newer" {
		t.Errorf("reinstalled binary = %q, want newer", got)
	}
	if again, err := installBinary(dst, programFiles); err != nil || again != dst {
		t.Errorf("installBinary from the copy = %q, %v", again, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(dst)); len(entries) != 1 {
		t.Errorf("the install folder holds %d files, want only the binary", len(entries))
	}
}
