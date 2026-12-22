package update

import (
	"os"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// Channel is which releases this computer updates to.
type Channel string

const (
	Stable Channel = "stable"
	// Beta takes the newest of the beta and the stable releases.
	Beta Channel = "beta"
)

const channelFile = "update-channel"

// ParseChannel reads anything but Beta as Stable: a computer is never on Beta by mistake.
func ParseChannel(name string) Channel {
	if strings.TrimSpace(name) == string(Beta) {
		return Beta
	}
	return Stable
}

// SavedChannel is the channel chosen on this computer, for the process that updates it.
func SavedChannel() Channel {
	path, err := appdir.Path(channelFile)
	if err != nil {
		return Stable
	}
	data, _ := os.ReadFile(path)
	return ParseChannel(string(data))
}

func SaveChannel(c Channel) error {
	return appdir.WriteFile(channelFile, []byte(c+"\n"))
}
