package profile

import (
	"net/netip"
	"reflect"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

const (
	testPrivateKey = "cHJpdmF0ZS1rZXktcGxhY2Vob2xkZXItMzItYnl0ZXM="
	testServerKey  = "c2VydmVyLXB1YmxpYy1rZXktcGxhY2Vob2xkZXItMzI="
)

func TestBuildConfig(t *testing.T) {
	cfg, err := buildConfig(testPrivateKey, testServerKey, "10.8.0.7/32", "10.8.0.1", "203.0.113.10:51820")
	if err != nil {
		t.Fatalf("buildConfig: %v", err)
	}
	want := &wg.Config{
		PrivateKey: testPrivateKey,
		Addresses:  []netip.Addr{netip.MustParseAddr("10.8.0.7")},
		DNS:        []netip.Addr{netip.MustParseAddr("10.8.0.1")},
		MTU:        wg.DefaultMTU,
		Peer: wg.Peer{
			PublicKey:  testServerKey,
			Endpoint:   "203.0.113.10:51820",
			AllowedIPs: []string{"0.0.0.0/0", "::/0"},
			Keepalive:  25,
		},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("buildConfig =\n%+v\nwant\n%+v", cfg, want)
	}
}

func TestBuildConfigKeepsOnlyTheAddressOfTheIPv6Prefix(t *testing.T) {
	cfg, err := buildConfig(testPrivateKey, testServerKey, "fd00::7/128", "1.1.1.1", "[2001:db8::1]:51820")
	if err != nil {
		t.Fatalf("buildConfig: %v", err)
	}
	if got := cfg.Addresses; len(got) != 1 || got[0] != netip.MustParseAddr("fd00::7") {
		t.Errorf("Addresses = %v, want [fd00::7]", got)
	}
}

func TestBuildConfigRejectsAddressWithoutPrefix(t *testing.T) {
	for _, address := range []string{"", "10.8.0.7", "not-an-address/32"} {
		if _, err := buildConfig(testPrivateKey, testServerKey, address, "10.8.0.1", "203.0.113.10:51820"); err == nil {
			t.Errorf("buildConfig accepted address %q", address)
		}
	}
}

func TestBuildConfigFallsBackToPublicDNS(t *testing.T) {
	for _, dns := range []string{"", "dns.example", "10.8.0.1/32"} {
		cfg, err := buildConfig(testPrivateKey, testServerKey, "10.8.0.7/32", dns, "203.0.113.10:51820")
		if err != nil {
			t.Fatalf("buildConfig with dns %q: %v", dns, err)
		}
		if got := cfg.DNS; len(got) != 1 || got[0] != netip.MustParseAddr("1.1.1.1") {
			t.Errorf("dns %q: DNS = %v, want [1.1.1.1]", dns, got)
		}
	}
}

// On Windows the config becomes a file wiresock-client runs as SYSTEM.
func TestBuildConfigRefusesTextThatAddsLines(t *testing.T) {
	const hook = "\n[Interface]\nPostUp = calc.exe"
	for name, c := range map[string]struct{ key, dns, endpoint string }{
		"endpoint":        {testServerKey, "1.1.1.1", "203.0.113.10:51820" + hook},
		"endpoint host":   {testServerKey, "1.1.1.1", "203.0.113.10" + hook + ":51820"},
		"key":             {testServerKey + hook, "1.1.1.1", "203.0.113.10:51820"},
		"key, line break": {testServerKey[:20] + "\n" + testServerKey[20:], "1.1.1.1", "203.0.113.10:51820"},
		"zone of the DNS": {testServerKey, "fe80::1%x" + hook, "203.0.113.10:51820"},
	} {
		if cfg, err := buildConfig(testPrivateKey, c.key, "10.8.0.7/32", c.dns, c.endpoint); err == nil {
			t.Errorf("%s accepted:\n%s", name, cfg.Conf())
		}
	}
}
