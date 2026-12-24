package errorreport

import (
	"os"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// DSN is the app's Sentry project, which a release sets (-X). Without it the app reports nothing.
var DSN string

const choiceFile = "error-reports-choice"

// ForClient is the reporter of one of the app's programs.
func ForClient(process, release string, choice func() Choice) *Reporter {
	dir, err := appdir.Path("error-reports")
	if err != nil {
		return nil
	}
	return New(Options{DSN: DSN, Release: release, Environment: "production", Process: process, Dir: dir, Choice: choice, Online: apiclient.DefaultSite})
}

// ParseChoice reads anything unknown as NotTold: nothing is sent by mistake.
func ParseChoice(text string) Choice {
	switch c := Choice(strings.TrimSpace(text)); c {
	case On, Off:
		return c
	}
	return NotTold
}

// SavedChoice is the choice made on this device, for the process that keeps it.
func SavedChoice() Choice {
	path, err := appdir.Path(choiceFile)
	if err != nil {
		return NotTold
	}
	data, _ := os.ReadFile(path)
	return ParseChoice(string(data))
}

func SaveChoice(c Choice) error { return appdir.WriteFile(choiceFile, []byte(c+"\n")) }
