package rooms

import (
	"fmt"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// windowsRuleName names the firewall rule that lets members in and marks the
// .shade NRPT rule, so only this program's rules are removed.
const windowsRuleName = "Shade salas"

// legacyWindowsRuleNames are removed along with it, so none outlives the old
// interface.
var legacyWindowsRuleNames = []string{"Go VPN salas"} // old name, docs/legacy.md

func windowsRuleNames() []string { return append([]string{windowsRuleName}, legacyWindowsRuleNames...) }

// blockedPorts are the services of Windows that no game needs, and that a stranger in a room would
// reach: file sharing (NetBIOS and SMB), remote desktop, and remote management (RPC and WinRM).
var blockedPorts = []struct{ protocol, ports string }{
	{"TCP", "135,139,445,3389,5985,5986"},
	{"UDP", "137,138,3389"},
}

// allowMembersScript opens the firewall to the rooms but for blockedPorts, only through the
// interface and only from the rooms' range, and calls the network Private:
// Windows treats a new network as Public, where games' servers get no inbound
// traffic and discovery is off.
func allowMembersScript(iface string) string {
	var b strings.Builder
	for _, rule := range windowsRuleNames() {
		fmt.Fprintf(&b, "Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Remove-NetFirewallRule; ", rule)
	}
	// Failing to block must not go on to let the rooms in.
	b.WriteString("$ErrorActionPreference = 'Stop'; ")
	// A rule that blocks wins over any that allows, Windows' own for these services included.
	for _, blocked := range blockedPorts {
		fmt.Fprintf(&b, "New-NetFirewallRule -DisplayName '%s' -Direction Inbound -Action Block -InterfaceAlias '%s' -RemoteAddress %s -Profile Any -Protocol %s -LocalPort %s | Out-Null; ",
			windowsRuleName, iface, roomsRange, blocked.protocol, blocked.ports)
	}
	fmt.Fprintf(&b, "New-NetFirewallRule -DisplayName '%s' -Direction Inbound -Action Allow -InterfaceAlias '%s' -RemoteAddress %s -Profile Any | Out-Null; ", windowsRuleName, iface, roomsRange)
	fmt.Fprintf(&b, "Set-NetConnectionProfile -InterfaceAlias '%s' -NetworkCategory Private -ErrorAction SilentlyContinue", iface)
	return b.String()
}

// setDNSScript sends .shade lookups to the interface with a Name Resolution Policy rule.
func setDNSScript() string {
	return fmt.Sprintf("Add-DnsClientNrptRule -Namespace '.%s' -NameServers '%s' -Comment '%s'", roomname.Domain, DNSAddress, windowsRuleName)
}

func clearDNSScript() string {
	var scripts []string
	for _, rule := range windowsRuleNames() {
		scripts = append(scripts, fmt.Sprintf("Get-DnsClientNrptRule | Where-Object Comment -eq '%s' | Remove-DnsClientNrptRule -Force", rule))
	}
	return strings.Join(scripts, "; ")
}
