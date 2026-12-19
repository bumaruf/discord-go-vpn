//go:build app

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// shell is what the frontend asks of the system: links, the clipboard,
// starting with the session.
type shell struct {
	app       *application.App
	window    *application.WebviewWindow
	autostart autostart
}

// autostart starts the app with the session.
type autostart interface {
	Enabled() bool
	Set(on bool) error
}

func (s *shell) show() {
	if s.window != nil {
		s.window.Show()
		s.window.Focus()
	}
}

func (s *shell) OpenURL(url string) error { return s.app.Browser.OpenURL(url) }

func (s *shell) CopyText(text string) bool { return s.app.Clipboard.SetText(text) }

func (s *shell) Autostart() bool { return s.autostart.Enabled() }

func (s *shell) SetAutostart(on bool) error { return s.autostart.Set(on) }

type wailsAutostart struct{ m *application.AutostartManager }

func (w wailsAutostart) Enabled() bool {
	on, err := w.m.IsEnabled()
	return err == nil && on
}

func (w wailsAutostart) Set(on bool) error {
	if on {
		return w.m.EnableWithOptions(application.AutostartOptions{Arguments: []string{window.HiddenFlag}})
	}
	return w.m.Disable()
}
