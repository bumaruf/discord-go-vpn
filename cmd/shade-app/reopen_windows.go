//go:build app && windows

package main

import (
	"os"
	"strconv"
	"time"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
)

// previousEnv names the process of the window a reopen replaces: its single-instance mutex
// lives until it exits, and a new window finding it would only hand its arguments over.
const previousEnv = "SHADE_PREVIOUS_WINDOW"

// previousTimeout covers the old window's shutdown, which waits for its transfers.
const previousTimeout = 15 * time.Second

func (r reopener) Reopen(hidden bool, env []string) error {
	env = append(env, previousEnv+"="+strconv.Itoa(os.Getpid()))
	if err := servicemode.StartInstalled(reopenArgs(hidden), env); err != nil {
		return err
	}
	r.sh.app.Quit()
	return nil
}

// awaitPrevious waits for the window this one replaces to exit.
func awaitPrevious() {
	pid, err := strconv.Atoi(os.Getenv(previousEnv))
	if err != nil {
		return
	}
	_ = os.Unsetenv(previousEnv)
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_, _ = windows.WaitForSingleObject(h, uint32(previousTimeout.Milliseconds()))
}
