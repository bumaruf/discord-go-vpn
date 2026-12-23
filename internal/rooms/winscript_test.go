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

func TestMembersDontReachWindowsOwnServices(t *testing.T) {
	script := allowMembersScript("shade0")
	allow := strings.Index(script, "-Action Allow")
	for _, want := range []string{"-Protocol TCP -LocalPort 135,139,445,3389,5985,5986", "-Protocol UDP -LocalPort 137,138,3389"} {
		if at := strings.Index(script, want); at < 0 || at > allow {
			t.Errorf("%q isn't blocked before the rooms are let in:\n%s", want, script)
		}
	}
	if n := strings.Count(script, "-Action Block -InterfaceAlias 'shade0'"); n != len(blockedPorts) {
		t.Errorf("%d rules block on the rooms' interface only, want %d", n, len(blockedPorts))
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
