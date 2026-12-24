//go:build !windows

package errorreport_test

import (
	"os"
	"syscall"
)

func init() { quit = func() { _ = syscall.Kill(os.Getpid(), syscall.SIGQUIT) } }
