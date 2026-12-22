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

func openRoutes(name string) error {
	for _, dst := range interfaceRanges() {
		if err := netsh("interface", "ipv4", "add", "route", dst, name, "store=active"); err != nil {
			return err
		}
	}
	return syncRoutes(name, false)
}

func syncRoutes(name string, broadcasts bool) error {
	return netsh(windowsMetricCommand(name, broadcasts)...)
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
