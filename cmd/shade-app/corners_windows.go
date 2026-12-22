//go:build app && windows

package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// roundCorners asks Windows 11 for the round corners it gives a window by itself only when its
// edges resize it; Windows 10 has none and ignores it.
func roundCorners(w *application.WebviewWindow) {
	const cornerPreference, round = 33, int32(2)
	preference := round
	w32.DwmSetWindowAttribute(w32.HWND(w.NativeWindow()), cornerPreference, unsafe.Pointer(&preference), unsafe.Sizeof(preference))
}
