package rooms

import "net/netip"

// IsRoomAddress reports an address of a room or of a transfer's pair, which is no direct path:
// what is sent to it may go through the relay.
func IsRoomAddress(addr netip.Addr) bool { return roomsRange.Contains(addr.Unmap()) }

// IsVirtualInterface reports a link, by name, that leads through a tunnel or stays in this PC,
// the rooms' and the Discord tunnel's included.
func IsVirtualInterface(name string) bool { return skipped(name) }
