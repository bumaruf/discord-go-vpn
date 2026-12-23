package desktop

import (
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
)

// SetErrorReports has the service, which keeps this computer's choice, turn the error reports on
// or off, and returns once it did or why it couldn't.
func (a *App) SetErrorReports(on bool) error {
	choice := errorreport.Off
	if on {
		choice = errorreport.On
	}
	return a.choose(control.Request{Op: control.OpErrorReports, ErrorReports: choice},
		&a.errorReports.Error, func() bool { return a.errorReports.Choice == choice })
}

func (a *App) setErrorReports(said control.ErrorReports) {
	a.mu.Lock()
	a.errorReports = said
	if said.Choice != "" {
		a.toldChoice = said.Choice
	}
	a.mu.Unlock()
	a.reports.ChoiceChanged()
}

// reportChoice is what the window's own reports follow: the service's last word.
func (a *App) reportChoice() errorreport.Choice {
	a.mu.Lock()
	defer a.mu.Unlock()
	return errorreport.ParseChoice(string(a.toldChoice))
}
