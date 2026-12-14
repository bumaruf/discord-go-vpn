//go:build windows

package rooms

import (
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

func linkUp(name string, mtu int) error {
	return netsh("interface", "ipv4", "set", "subinterface", name, "mtu="+strconv.Itoa(mtu), "store=active")
}

// syncAddresses adds each address with its room's mask; Windows adds the room's
// on-link route and picks that address as the source.
func syncAddresses(name string, add, remove []netip.Prefix) error {
	for _, a := range remove {
		_ = netsh("interface", "ipv4", "delete", "address", "name="+name, "address="+a.Addr().String())
	}
	for _, a := range add {
		if err := netsh("interface", "ipv4", "add", "address", "name="+name, "address="+a.Addr().String(), "mask="+mask(a), "store=active"); err != nil {
			return err
		}
	}
	return nil
}

// routeSpecial sends the room DNS address and the pair addresses into the interface, and gives it the
// lowest metric: Windows sends 255.255.255.255 only out of the interface with
// the lowest one, which is how games' LAN discovery reaches the rooms.
func routeSpecial(name string) error {
	for _, dst := range []string{DNSAddress.String() + "/32", PairRange.String()} {
		if err := netsh("interface", "ipv4", "add", "route", dst, name, "store=active"); err != nil {
			return err
		}
	}
	return netsh("interface", "ipv4", "set", "interface", name, "metric=1", "store=active")
}

func allowMembers(name string) error { return powershell(allowMembersScript(name)) }

func setDNS(string) error {
	clearDNS("")
	return powershell(setDNSScript())
}

func clearDNS(string) { _ = powershell(clearDNSScript()) }

func powershell(script string) error {
	if out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("powershell: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func mask(p netip.Prefix) string {
	return net.IP(net.CIDRMask(p.Bits(), 32)).String()
}

func netsh(args ...string) error {
	if out, err := exec.Command("netsh", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("netsh %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
