//go:build linux && amd64 && !android

package embedded

import "embed"

// bin holds the window's executable when make window ran before the build.
//
//go:embed bin
var bin embed.FS

// Window returns the window's executable this build carries, or nil.
func Window() []byte {
	exe, err := bin.ReadFile("bin/window")
	if err != nil {
		return nil
	}
	return exe
}
