package rooms

import "net/netip"

// dnsRoute always goes into the interface: no room's /24 holds it.
var dnsRoute = netip.PrefixFrom(DNSAddress, 32).String()

// linuxRouteCommands are the ip commands that put the interface's routes in place. All of them
// follow every address change: the kernel drops an interface's routes with its last address.
func linuxRouteCommands(name string, broadcasts bool) [][]string {
	// flush, unlike del, succeeds when the route is already gone.
	verb := "flush"
	if broadcasts {
		verb = "replace"
	}
	return [][]string{
		{"route", "replace", dnsRoute, "dev", name},
		{"route", verb, netip.PrefixFrom(limitedBroadcast, 32).String(), "dev", name},
	}
}

// windowsOpenCommands are the netsh commands for an interface just created, with no room yet.
func windowsOpenCommands(name string) [][]string {
	return [][]string{
		{"interface", "ipv4", "add", "route", dnsRoute, name, "store=active"},
		windowsMetricCommand(name, false),
	}
}

// windowsMetricCommand is the netsh command that decides who gets the broadcasts: Windows sends
// 255.255.255.255 only out of the interface with the lowest metric. Without broadcasts it is the
// highest one, since the automatic metric of a link as fast as Wintun's beats a real card's.
func windowsMetricCommand(name string, broadcasts bool) []string {
	metric := "9999"
	if broadcasts {
		metric = "1"
	}
	return []string{"interface", "ipv4", "set", "interface", name, "metric=" + metric, "store=active"}
}
