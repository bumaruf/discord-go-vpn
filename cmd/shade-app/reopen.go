//go:build app

package main

import "github.com/bumaruf/discord-go-vpn/internal/window"

// reopener is desktop.Window over the shell's window, apart from the shell the frontend calls.
type reopener struct{ sh *shell }

func (r reopener) Visible() bool { return r.sh.window != nil && r.sh.window.IsVisible() }

func reopenArgs(hidden bool) []string {
	if hidden {
		return []string{window.HiddenFlag}
	}
	return nil
}
