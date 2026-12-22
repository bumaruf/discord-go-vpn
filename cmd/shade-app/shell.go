//go:build app

package main

import (
	"errors"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

// shell is what the frontend asks of the system: the window, the clipboard, the
// file dialog and starting with the session.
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
		hidden := !s.window.IsVisible()
		// Minimised, it is on no screen to be placed on.
		if s.window.IsMinimised() {
			s.window.UnMinimise()
		}
		if hidden {
			s.place()
		}
		s.window.Show()
		s.window.Focus()
	}
}

// frameless is on Windows, where the app's bar takes the place of the system's title bar.
// On Linux a tiling desktop shows no buttons, and a frameless GTK window in Wails has no title,
// shadow or rounded corners.
const frameless = runtime.GOOS == "windows"

// Frameless tells the frontend to draw the window's buttons and the area that drags it.
func (s *shell) Frameless() bool { return frameless }

func (s *shell) MinimiseWindow() { s.window.Minimise() }

// CloseWindow goes through the WindowClosing hook, like Alt+F4.
func (s *shell) CloseWindow() { s.window.Close() }

// place gives the window its size, in the middle of its screen; a Wayland compositor chooses where.
func (s *shell) place() {
	screen, err := s.window.GetScreen()
	if err != nil || screen == nil {
		screen = s.app.Screen.GetPrimary()
	}
	if screen == nil {
		return
	}
	width, height := window.Fit(screen.WorkArea.Width, screen.WorkArea.Height)
	// GTK takes a fixed window's size from its minimum.
	s.window.SetMinSize(width, height).SetSize(width, height)
	s.window.Center()
}

func (s *shell) CopyText(text string) bool { return s.app.Clipboard.SetText(text) }

// PickFiles asks for the files to send in the system's dialog; none when the person cancels.
func (s *shell) PickFiles() ([]string, error) {
	return picked(s.openFile("Escolher arquivos para enviar").PromptForMultipleSelection())
}

// PickFile asks for one file, with an empty answer when the person cancels.
func (s *shell) PickFile() (string, error) {
	return picked(s.openFile("Escolher um arquivo para o link").PromptForSingleSelection())
}

func (s *shell) openFile(title string) *application.OpenFileDialogStruct {
	return s.app.Dialog.OpenFile().
		SetTitle(title).
		SetButtonText("Escolher").
		AddFilter("Todos os arquivos", "*").
		AttachToWindow(s.window)
}

func picked[T any](choice T, err error) (T, error) {
	var none T
	switch {
	case err == nil:
		return choice, nil
	case err.Error() == windowsPickCancelled:
		return none, nil
	}
	return none, errors.New(errtext.Translate(err))
}

// windowsPickCancelled is how Wails says on Windows that the person cancelled, with an error in
// one of its internal packages; on Linux a cancel is no paths.
const windowsPickCancelled = "cancelled by user"

func (s *shell) Autostart() bool { return s.autostart.Enabled() }

func (s *shell) SetAutostart(on bool) error {
	if err := s.autostart.Set(on); err != nil {
		return errors.New(errtext.Translate(err))
	}
	return nil
}

// autostartID names the app's entry in the system, as Wails does by default.
const autostartID = "shade"

type wailsAutostart struct{ m *application.AutostartManager }

func (w wailsAutostart) Enabled() bool {
	on, err := w.m.IsEnabled()
	return err == nil && on && !window.StartupTurnedOff(autostartID)
}

func (w wailsAutostart) Set(on bool) error {
	if on {
		if err := window.ForgetStartupTurnedOff(autostartID); err != nil {
			return err
		}
		return w.m.EnableWithOptions(application.AutostartOptions{Identifier: autostartID, Arguments: []string{window.HiddenFlag}})
	}
	return w.m.Disable()
}
