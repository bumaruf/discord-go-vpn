//go:build app

package main

import "github.com/bumaruf/discord-go-vpn/internal/window"

// reopener is desktop.Window; it isn't the shell, so the frontend can't call Reopen.
type reopener struct{ sh *shell }

func (r reopener) Visible() bool { return r.sh.window != nil && r.sh.window.IsVisible() }

func (r reopener) Focused() bool { return r.sh.window != nil && r.sh.window.IsFocused() }

func reopenArgs(hidden bool) []string {
	if hidden {
		return []string{window.HiddenFlag}
	}
	return nil
}
