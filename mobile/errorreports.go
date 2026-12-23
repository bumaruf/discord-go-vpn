//go:build linux

package mobile

import (
	"context"
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// reports is nil in a build that sends none.
var reports *errorreport.Reporter

func startReports() {
	reports = errorreport.ForClient("android", update.Version, errorreport.SavedChoice)
	reports.CatchCrashes()
	reportAsAccount()
	go reports.Run(context.Background())
}

// reportAsAccount has the reports name the account signed in now, if any.
func reportAsAccount() {
	sess, _ := apiclient.LoadSession()
	reports.SetAccount(sess.Account.ID)
}

// ErrorReports is what the person chose about them: "not_told", "on" or "off", or empty in a
// build that sends none.
func ErrorReports() string {
	if reports == nil {
		return ""
	}
	return string(errorreport.SavedChoice())
}

func SetErrorReports(on bool) error {
	choice := errorreport.Off
	if on {
		choice = errorreport.On
	}
	if err := errorreport.SaveChoice(choice); err != nil {
		return errors.New("não consegui guardar a escolha: " + errtext.Translate(err))
	}
	reports.ChoiceChanged()
	return nil
}

// ReportCrash keeps the app's own crash, which the next run sends. stack has a line for each call,
// newest first, as "class.method|file|line".
func ReportCrash(exception, stack string) { reports.JavaCrash(exception, stack) }
