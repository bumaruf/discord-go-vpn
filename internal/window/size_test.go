package window

import (
	"runtime"
	"testing"
)

func TestFit(t *testing.T) {
	panels := 0
	if runtime.GOOS == "linux" {
		panels = linuxPanels
	}
	for _, c := range []struct {
		name                  string
		areaWidth, areaHeight int
		width, height         int
	}{
		{"1366x768", 1366, 720, Width, Height},
		{"1280x720", 1280, 672, Width, Height},
		{"1366x768 at 125%", 1093, 566, Width, 566},
		{"1366x768 at 150%", 911, 464, Width, 464},
		{"1024x600", 1024, 552, Width, 552},
		{"800x600", 800, 552, 800, 552},
	} {
		if w, h := Fit(c.areaWidth, c.areaHeight+panels); w != c.width || h != c.height {
			t.Errorf("%s: %dx%d, want %dx%d", c.name, w, h, c.width, c.height)
		}
	}
	if w, h := Fit(0, 0); w != Width || h != Height {
		t.Errorf("unknown screen: %dx%d", w, h)
	}
}
