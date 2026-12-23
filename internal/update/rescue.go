package update

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const (
	// startingFile exists while a start of the service hasn't lasted settleAfter; it holds when
	// a start last looked for an update because of the one before it.
	startingFile = "starting"
	settleAfter  = time.Minute
	// rescueEvery spares GitHub from a service that restarts every few seconds.
	rescueEvery   = time.Minute
	rescueTimeout = 5 * time.Minute
)

// Rescue lets a release that can't run take the next one. It comes before anything else at the
// service's start: when the start before this one didn't last, it looks for an update right
// away and returns the release it installed, for the caller to relaunch. Any other start goes
// on at once. The caller calls Settled when it ends well.
func (up *Updater) Rescue(ctx context.Context) *Installed {
	if !up.build.enabled() {
		return nil
	}
	if !rescueDue(time.Now()) {
		time.AfterFunc(settleAfter, Settled)
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, rescueTimeout)
	defer cancel()
	if version, err := up.Download(ctx, SavedChannel(), nil); err == nil && version != "" {
		if installed, err := up.Install(); err == nil && installed != nil {
			return installed
		}
	}
	time.AfterFunc(settleAfter, Settled)
	return nil
}

// Settled says this start is one that works.
func Settled() {
	if path, err := appdir.Path(startingFile); err == nil {
		_ = os.Remove(path)
	}
}

// rescueDue records a start and says whether it must look for an update first. A folder that
// can't keep the record counts as a start that failed.
func rescueDue(now time.Time) bool {
	path, err := appdir.Path(startingFile)
	if err != nil {
		return true
	}
	data, err := os.ReadFile(path)
	looked, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	due := err == nil && now.Sub(looked).Abs() >= rescueEvery
	switch {
	case due:
		looked = now
	case err != nil:
		looked = time.Time{}
	}
	if appdir.WriteFile(startingFile, []byte(looked.UTC().Format(time.RFC3339)+"\n")) != nil {
		return true
	}
	return due
}
