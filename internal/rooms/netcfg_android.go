//go:build android

package rooms

import (
	"errors"
	"net/netip"
)

// On Android the VpnService owns the interface, its addresses and routes, and
// the room network runs through OpenTUN.

func prepareTUN() error {
	return errors.New("no Android, a interface das salas vem do app")
}

func linkUp(string, int) error                                   { return nil }
func syncAddresses(string, []netip.Prefix, []netip.Prefix) error { return nil }
func routeSpecial(string) error                                  { return nil }
func setDNS(string) error                                        { return nil }
func allowMembers(string) error                                  { return nil }
func clearDNS(string)                                            {}
