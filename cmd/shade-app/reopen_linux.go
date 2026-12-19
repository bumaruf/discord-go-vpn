//go:build app && linux

package main

import (
	"os"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// previousTimeout bounds the wait for the bus to drop the old window's single-instance name.
const previousTimeout = 5 * time.Second

// Reopen runs the shade file again in this process's place.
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

// awaitPrevious waits for the bus to drop the single-instance name of the window this one
// replaced, whose connection the exec closed: a new window finding it would hand its
// arguments to nobody and exit.
func awaitPrevious() {
	if os.Getenv(desktop.ReopenedEnv) == "" {
		return
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer conn.Close()
	bus := conn.BusObject()
	for deadline := time.Now().Add(previousTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		var held bool
		if bus.Call("org.freedesktop.DBus.NameHasOwner", 0, singleInstanceID+".SingleInstance" /* Wails' bus name */).Store(&held) != nil || !held {
			return
		}
	}
}
