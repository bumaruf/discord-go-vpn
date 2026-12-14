package rooms

import (
	"strings"
	"testing"
)

func TestAllowMembersScriptReplacesEveryRuleName(t *testing.T) {
	script := allowMembersScript("shade0")
	for _, want := range []string{
		"Get-NetFirewallRule -DisplayName 'Shade salas' -ErrorAction SilentlyContinue | Remove-NetFirewallRule",
		"Get-NetFirewallRule -DisplayName 'Go VPN salas' -ErrorAction SilentlyContinue | Remove-NetFirewallRule",
		"New-NetFirewallRule -DisplayName 'Shade salas' -Direction Inbound -Action Allow -InterfaceAlias 'shade0' -RemoteAddress " + roomsRange.String(),
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "New-NetFirewallRule -DisplayName 'Go VPN") {
		t.Error("script creates a rule under the old name")
	}
}

func TestClearDNSScriptRemovesEveryComment(t *testing.T) {
	script := clearDNSScript()
	for _, comment := range []string{"Shade salas", "Go VPN salas"} {
		if !strings.Contains(script, "Where-Object Comment -eq '"+comment+"' | Remove-DnsClientNrptRule -Force") {
			t.Errorf("script keeps rules marked %q:\n%s", comment, script)
		}
	}
}

func TestSetDNSScriptMarksTheRuleWithTheCurrentName(t *testing.T) {
	if script := setDNSScript(); !strings.Contains(script, "-Comment 'Shade salas'") {
		t.Errorf("script = %s", script)
	}
}
