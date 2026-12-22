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

// allowMembersScript opens the firewall to the rooms, only through the
// interface and only from the rooms' range, and calls the network Private:
// Windows treats a new network as Public, where games' servers get no inbound
// traffic and discovery is off.
func allowMembersScript(iface string) string {
	var b strings.Builder
	for _, rule := range windowsRuleNames() {
		fmt.Fprintf(&b, "Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Remove-NetFirewallRule; ", rule)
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
