//go:build linux && !android

package rooms

import (
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

func linkUp(name string, mtu int) error {
	return ip("link", "set", "dev", name, "mtu", strconv.Itoa(mtu), "up")
}

// syncAddresses adds each address with its room's prefix; the kernel adds the
// room's route with that address as the source.
func syncAddresses(name string, add, remove []netip.Prefix) error {
	for _, a := range remove {
		// Gone already is fine: the goal is that it isn't there.
		_ = ip("addr", "del", a.String(), "dev", name)
	}
	for _, a := range add {
		if err := ip("addr", "replace", a.String(), "dev", name); err != nil {
			return err
		}
	}
	return nil
}

func ip(args ...string) error {
	if out, err := exec.Command("ip", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("ip %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
