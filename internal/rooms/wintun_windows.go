//go:build windows

package rooms

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// wintunDLLs holds wintun/<arch>.dll when make wintun ran before the build.
//
//go:embed wintun
var wintunDLLs embed.FS

// prepareTUN writes wintun.dll beside the executable, where wireguard-go loads it from.
func prepareTUN() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dst := filepath.Join(filepath.Dir(exe), "wintun.dll")
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	data, err := wintunDLLs.ReadFile("wintun/" + runtime.GOARCH + ".dll")
	if err != nil {
		return errors.New("falta o wintun.dll: ponha-o na pasta do programa ou use um build oficial")
	}
	return os.WriteFile(dst, data, 0o644)
}
