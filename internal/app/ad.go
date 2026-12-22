package app

import (
	"runtime"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
	"github.com/bumaruf/discord-go-vpn/internal/ui"
)

// adMark is the file that says the person saw the Shade ad.
const adMark = "shade-ad-seen"

type adMemory struct{}

func (adMemory) Seen() bool { return appdir.Marked(adMark) }

// Remember fails silently: the ad only plays once more.
func (adMemory) Remember() { _ = appdir.Mark(adMark) }

// shadeAd is the ad for this build's platform, or nil where v2 doesn't exist.
func shadeAd() ui.AdMemory {
	if !shadeShipsFor(runtime.GOOS, runtime.GOARCH) {
		return nil
	}
	return adMemory{}
}

// shadeShipsFor follows v2's release manifest, which has no linux/arm64: its
// clients stay on v1, so the ad would promise them an update that never comes.
func shadeShipsFor(goos, goarch string) bool {
	return goos == "windows" || goos == "linux" && goarch == "amd64"
}
