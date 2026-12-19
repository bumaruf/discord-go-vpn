//go:build app && linux

package main

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// Reopen runs the shade file again in this process's place. The exec closes the session bus
// connection holding the single-instance name, which the new window then claims.
func (r reopener) Reopen(hidden bool, env []string) error {
	exe, fromMemory := window.Launched()
	if !fromMemory {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
	}
	return unix.Exec(exe, append([]string{exe}, reopenArgs(hidden)...), window.WithEnv(os.Environ(), env...))
}

func awaitPrevious() {}
