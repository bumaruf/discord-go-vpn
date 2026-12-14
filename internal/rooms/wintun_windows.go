//go:build windows

package rooms

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"golang.zx2c4.com/wintun"
	"golang.zx2c4.com/wireguard/tun"
)

// wintunDLLs holds wintun/<arch>.dll when make wintun ran before the build.
//
//go:embed wintun
var wintunDLLs embed.FS

// prepareTUN writes wintun.dll beside the executable, where wireguard-go loads
// it from, and removes an adapter left under the interface's old name.
func prepareTUN() error {
	if err := writeDLL(); err != nil {
		return err
	}
	removeLegacyAdapter()
	return nil
}

// legacyInterfaceName is the interface's name before the rename (docs/legacy.md).
const legacyInterfaceName = "govpn0"

// removeLegacyAdapter deletes a govpn0 adapter a crash left behind: wireguard-go
// requests the same GUID for every adapter it creates. Closing an adapter
// removes it only when this process created it, so an existing one is
// created again, which reuses it, before closing.
func removeLegacyAdapter() {
	found, err := wintun.OpenAdapter(legacyInterfaceName)
	if err != nil {
		return
	}
	_ = found.Close()
	if owned, err := wintun.CreateAdapter(legacyInterfaceName, tun.WintunTunnelType, nil); err == nil {
		_ = owned.Close()
	}
}

func writeDLL() error {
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
