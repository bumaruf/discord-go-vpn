//go:build (linux && !android) || windows

package servicemode

import (
	"context"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// reporting starts the service's error reports, which begin with the crash that ended the last
// one, if so. It comes after update.Updater.Rescue, or a fault here would keep out its fix.
func reporting(ctx context.Context) *errorreport.Reporter {
	reports := errorreport.ForClient("service", update.Version, errorreport.SavedChoice)
	reports.CatchCrashes()
	go reports.Run(ctx)
	return reports
}
