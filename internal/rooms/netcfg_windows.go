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

// routeSpecial sends the room DNS address into the interface, and gives it the
// lowest metric: Windows sends 255.255.255.255 only out of the interface with
// the lowest one, which is how games' LAN discovery reaches the rooms.
func routeSpecial(name string) error {
	if err := netsh("interface", "ipv4", "add", "route", DNSAddress.String()+"/32", name, "store=active"); err != nil {
		return err
	}
	return netsh("interface", "ipv4", "set", "interface", name, "metric=1", "store=active")
}

// firewallRule names the rule that lets members in, only through the interface
// and only from the rooms' range.
const firewallRule = "Go VPN salas"

// allowMembers opens the firewall to the rooms and calls the network Private:
// Windows treats a new network as Public, where games' servers get no
// inbound traffic and discovery is off.
func allowMembers(name string) error {
	return powershell(fmt.Sprintf(
		"Get-NetFirewallRule -DisplayName '%[1]s' -ErrorAction SilentlyContinue | Remove-NetFirewallRule; "+
			"New-NetFirewallRule -DisplayName '%[1]s' -Direction Inbound -Action Allow -InterfaceAlias '%[2]s' -RemoteAddress %[3]s -Profile Any | Out-Null; "+
			"Set-NetConnectionProfile -InterfaceAlias '%[2]s' -NetworkCategory Private -ErrorAction SilentlyContinue",
		firewallRule, name, roomsRange))
}

// nrptComment marks the rule this program adds, so only it is removed.
const nrptComment = "Go VPN salas"

// setDNS sends .sala lookups to the interface with a Name Resolution Policy rule.
func setDNS(string) error {
	clearDNS("")
	return powershell(fmt.Sprintf("Add-DnsClientNrptRule -Namespace '.%s' -NameServers '%s' -Comment '%s'", DNSDomain, DNSAddress, nrptComment))
}

func clearDNS(string) {
	_ = powershell(fmt.Sprintf("Get-DnsClientNrptRule | Where-Object Comment -eq '%s' | Remove-DnsClientNrptRule -Force", nrptComment))
}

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
