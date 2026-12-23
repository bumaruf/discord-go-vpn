package desktop

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
)

// SetErrorReports has the service, which keeps this computer's choice, turn the error reports on
// or off, and returns once it did or why it couldn't.
func (a *App) SetErrorReports(on bool) error {
	choice := errorreport.Off
	if on {
		choice = errorreport.On
	}
	a.mu.Lock()
	a.errorReports.Error = ""
	a.mu.Unlock()
	if err := a.send(control.Request{Op: control.OpErrorReports, ErrorReports: choice}); err != nil {
		return errors.New(errtext.Translate(err))
	}
	ctx, cancel := a.request()
	defer cancel()
	var refused string
	saved := false
	a.await(ctx, func() bool {
		refused, saved = a.errorReports.Error, a.errorReports.Choice == choice
		return saved || refused != "" || a.service == nil
	})
	switch {
	case refused != "":
		return errors.New(refused)
	case !saved:
		return errNoService
	}
	return nil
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
