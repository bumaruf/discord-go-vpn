//go:build linux && !android

package rooms

import (
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

func prepareTUN() error { return nil }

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
	if len(remove) > 0 {
		// The kernel drops the interface's routes along with its last address, as when a
		// transfer ends with no room on.
		return routeSpecial(name)
	}
	return nil
}

// routeSpecial sends the room DNS address, limited broadcasts and the pair
// addresses into the interface: none is in a room's /24, and without the route
// a game's 255.255.255.255 discovery leaves by the default route only.
func routeSpecial(name string) error {
	for _, dst := range []string{DNSAddress.String() + "/32", limitedBroadcast.String() + "/32", PairRange.String()} {
		if err := ip("route", "replace", dst, "dev", name); err != nil {
			return err
		}
	}
	return nil
}

// setDNS sends .sala lookups to the interface through systemd-resolved.
func setDNS(name string) error {
	if err := run("resolvectl", "dns", name, DNSAddress.String()); err != nil {
		return err
	}
	return run("resolvectl", "domain", name, "~"+DNSDomain)
}

// allowMembers has nothing to open: Linux has no inbound firewall by default,
// and one the person set up is theirs to adjust.
func allowMembers(string) error { return nil }

// clearDNS has nothing to undo: resolved forgets a link when it goes away.
func clearDNS(string) {}

func ip(args ...string) error { return run("ip", args...) }

func run(name string, args ...string) error {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
