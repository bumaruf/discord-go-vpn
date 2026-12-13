//go:build app

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// shell is what the frontend asks of the system: links, the clipboard,
// starting with the session.
type shell struct {
	app    *application.App
	window *application.WebviewWindow
}

func (s *shell) show() {
	if s.window != nil {
		s.window.Show()
		s.window.Focus()
	}
}

func (s *shell) OpenURL(url string) error { return s.app.Browser.OpenURL(url) }

func (s *shell) CopyText(text string) bool { return s.app.Clipboard.SetText(text) }

func (s *shell) Autostart() bool {
	on, err := s.app.Autostart.IsEnabled()
	return err == nil && on
}

func (s *shell) SetAutostart(on bool) error {
	if on {
		return s.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{hiddenFlag}})
	}
	return s.app.Autostart.Disable()
}
