#!/bin/sh
#
# rooms-firewall.sh up|down <iface>: the forwarding rules of the rooms interface. Room n is
# 10.20.n.0/24, and a packet is forwarded only between two addresses of the same room. Room 0
# doesn't exist: 10.20.0.0/24 holds only the server's own address. Nobody in a room reaches the
# server itself through it: on a host's wg1 that would go around the cloud's firewall.
set -eu

action=$1
iface=$2
chain=ROOMS

rules() {
    # Out of the rooms interface to anything else (the internet, wg0) is dropped.
    echo "-i $iface ! -o $iface -j DROP"
    echo "-i $iface -o $iface -j $chain"
}

block_server() {
    iptables "$1" INPUT -i "$iface" -j DROP
}

case $action in
up)
    iptables -N "$chain" 2>/dev/null || iptables -F "$chain"
    n=1
    while [ "$n" -le 254 ]; do
        iptables -A "$chain" -s "10.20.$n.0/24" -d "10.20.$n.0/24" -j ACCEPT
        n=$((n + 1))
    done
    iptables -A "$chain" -j DROP
    # Inserted at the top, so wg0's ACCEPTs and Docker's rules never see rooms traffic.
    rules | while read -r rule; do
        # shellcheck disable=SC2086
        iptables -I FORWARD 1 $rule
    done
    block_server -I
    ;;
down)
    rules | while read -r rule; do
        # shellcheck disable=SC2086
        iptables -D FORWARD $rule 2>/dev/null || true
    done
    block_server -D 2>/dev/null || true
    iptables -F "$chain" 2>/dev/null || true
    iptables -X "$chain" 2>/dev/null || true
    ;;
*)
    echo "usage: $0 up|down <iface>" >&2
    exit 2
    ;;
esac
