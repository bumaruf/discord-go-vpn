#!/bin/sh
# Runs rooms-firewall.sh with iptables stubbed on PATH and checks the rules it writes.
#
#   sh server/rooms-firewall_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

mkdir "$tmp/bin"
printf '#!/bin/sh\necho "$*" >> "%s/calls"\n' "$tmp" > "$tmp/bin/iptables"
chmod +x "$tmp/bin/iptables"

check() {
    if [ "$2" = "$3" ]; then
        echo "ok: $1"
    else
        echo "FAIL: $1: got '$2', want '$3'"
        failed=1
    fi
}

PATH="$tmp/bin:$PATH" sh "$here/rooms-firewall.sh" up wg1
check "one accept per room" "$(grep -c -- '-A ROOMS -s 10.20.[0-9]*.0/24 -d 10.20.[0-9]*.0/24 -j ACCEPT' "$tmp/calls")" "254"
check "room 7 only reaches room 7" "$(grep -c -- '-A ROOMS -s 10.20.7.0/24 -d 10.20.7.0/24 -j ACCEPT' "$tmp/calls")" "1"
check "the chain ends in a drop" "$(grep -- '-A ROOMS' "$tmp/calls" | tail -1)" "-A ROOMS -j DROP"
check "nothing leaves the rooms interface" "$(grep -c -- '-I FORWARD 1 -i wg1 ! -o wg1 -j DROP' "$tmp/calls")" "1"
check "rooms traffic goes through the chain" "$(grep -c -- '-I FORWARD 1 -i wg1 -o wg1 -j ROOMS' "$tmp/calls")" "1"
check "the server itself isn't reachable from a room" "$(grep -c -- '-I INPUT -i wg1 -j DROP' "$tmp/calls")" "1"
check "room 0, which no one is in, is never forwarded" "$(grep -c -- '10.20.0.0/24' "$tmp/calls")" "0"
check "nothing but one room's /24 is accepted" "$(grep -c -- '-j ACCEPT' "$tmp/calls")" "254"

: > "$tmp/calls"
PATH="$tmp/bin:$PATH" sh "$here/rooms-firewall.sh" down wg1
check "down removes both forward rules" "$(grep -c -- '-D FORWARD' "$tmp/calls")" "2"
check "down removes the input rule" "$(grep -c -- '-D INPUT -i wg1 -j DROP' "$tmp/calls")" "1"
check "down removes the chain" "$(grep -c -- '-X ROOMS' "$tmp/calls")" "1"

exit "$failed"
