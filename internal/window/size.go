package window

import "runtime"

// The window has one size, in logical pixels: the lowest height where a drawer needs no scrolling,
// which fits above the taskbar of a 1280x720 screen, and a width that fits 1366x768 at 150%.
// frontend/dev/capture.mjs takes the boards at it.
const (
	Width  = 880
	Height = 640
)

// linuxPanels is what GDK leaves in a screen's area: the desktop's top bar and the window's title bar.
const linuxPanels = 80

// Fit is the window's size on a screen with this area for windows: smaller only where the size
// doesn't fit.
func Fit(areaWidth, areaHeight int) (width, height int) {
	if runtime.GOOS == "linux" {
		areaHeight -= linuxPanels
	}
	return fit(Width, areaWidth), fit(Height, areaHeight)
}

func fit(want, area int) int {
	if area <= 0 {
		return want
	}
	return min(want, area)
}
