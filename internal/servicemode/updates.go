//go:build (linux && !android) || windows

package servicemode

import (
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// newerReleases is u, or nil in a build that never updates.
func newerReleases(u *update.Updater) service.Updates {
	if !update.Enabled() {
		return nil
	}
	return u
}
