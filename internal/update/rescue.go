package update

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const (
	// startingFile exists while a start of the service hasn't lasted settleAfter; it holds when
	// the last rescue was, and how many there were in a row.
	startingFile = "starting"
	settleAfter  = time.Minute
	// rescueEvery spares GitHub from a service that restarts every few seconds.
	rescueEvery = time.Minute
	// rescueWait is how long the first rescue holds the service, which may be a good one whose PC
	// lost power. It doubles with each in a row, up to downloadTimeout: one that can't serve has
	// nothing to hold, and a slow connection needs the time.
	rescueWait = 30 * time.Second
)

// Rescue lets a release that can't run take the next one. It comes before anything else at the
// service's start: when the start before this one didn't last, it looks for an update right
// away and returns the release it installed, for the caller to relaunch. Any other start goes
// on at once. The caller calls Settled when it ends well.
func (up *Updater) Rescue(ctx context.Context) *Installed {
	if !up.build.enabled() {
		return nil
	}
	wait := rescueDue(time.Now())
	if wait == 0 {
		time.AfterFunc(settleAfter, Settled)
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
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

// rescueDue records a start and says how long it looks for an update first, zero for not at all.
// A folder that can't keep the record counts as a start that failed.
func rescueDue(now time.Time) time.Duration {
	path, err := appdir.Path(startingFile)
	if err != nil {
		return rescueWait
	}
	data, unread := os.ReadFile(path)
	at, count, _ := strings.Cut(strings.TrimSpace(string(data)), " ")
	last, _ := time.Parse(time.RFC3339, at)
	rescues, _ := strconv.Atoi(count)
	var wait time.Duration
	if unread == nil && now.Sub(last).Abs() >= rescueEvery {
		wait = min(rescueWait<<min(rescues, 10), downloadTimeout)
		last = now
		rescues++
	}
	record := last.UTC().Format(time.RFC3339) + " " + strconv.Itoa(rescues) + "\n"
	if appdir.WriteFile(startingFile, []byte(record)) != nil {
		return max(wait, rescueWait)
	}
	return wait
}
