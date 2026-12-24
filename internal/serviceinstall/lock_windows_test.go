package serviceinstall

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const holdEnv = "SHADE_TEST_HOLD_LOCK"

func TestOneHolderAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), LockFile)
	release, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Errorf("a second holder: %v, want ErrLocked", err)
	}
	// Whoever could open the file could hold it against every install.
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := sd.String(), "D:P(A;;FA;;;SY)(A;;FA;;;BA)"; got != want {
		t.Errorf("access list = %s, want only SYSTEM and administrators: %s", got, want)
	}
	release()

	// What any user may still open, for the file's attributes, holds nothing.
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	for range 2 {
		release, err := TryLock(path)
		if err != nil {
			t.Fatalf("after the release: %v", err)
		}
		release()
	}
}

func TestAKilledHolderReleasesTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), LockFile)
	holder := exec.Command(os.Args[0], "-test.run=^TestHoldLock$")
	holder.Env = append(os.Environ(), holdEnv+"="+path)
	out, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Process.Kill(); _ = holder.Wait() })
	if _, err := io.ReadFull(out, make([]byte, len("held"))); err != nil {
		t.Fatalf("the holder: %v", err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("held by another process: %v, want ErrLocked", err)
	}

	time.AfterFunc(500*time.Millisecond, func() { _ = holder.Process.Kill() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	release, waited, err := Acquire(ctx, func() (func(), error) { return TryLock(path) })
	if err != nil || !waited {
		t.Fatalf("after the kill: waited %v, %v", waited, err)
	}
	release()
}

// TestHoldLock is the process TestAKilledHolderReleasesTheLock kills.
func TestHoldLock(t *testing.T) {
	path := os.Getenv(holdEnv)
	if path == "" {
		t.Skip("run by TestAKilledHolderReleasesTheLock")
	}
	if _, err := TryLock(path); err != nil {
		t.Fatal(err)
	}
	_, _ = os.Stdout.WriteString("held")
	time.Sleep(time.Minute)
}
