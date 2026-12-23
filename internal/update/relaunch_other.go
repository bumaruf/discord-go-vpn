//go:build !windows

package update

import (
	"fmt"
	"os"
	"syscall"
)

// Relaunch runs the installed release in this process's place, keeping its PID, and
// returns only on failure.
func (i *Installed) Relaunch() error {
	err := syscall.Exec(i.exe, os.Args, append(os.Environ(), relaunchedEnv+"=1"))
	return fmt.Errorf("a versão %s foi instalada, mas não consegui reabrir o programa (abra de novo): %w", i.Version, err)
}

// Relaunched reports, once, whether Relaunch started this process.
func Relaunched() bool {
	relaunched := os.Getenv(relaunchedEnv) != ""
	_ = os.Unsetenv(relaunchedEnv)
	return relaunched
}
