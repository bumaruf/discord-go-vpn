#!/bin/sh
# Runs deploy-preview.sh from a temporary directory, with docker, curl, openssl and sleep stubbed
# on PATH. /health fails while $tmp/unhealthy exists.
#
#   sh server/deploy-preview_test.sh [script]
set -eu

here=$(cd "$(dirname "$0")" && pwd)
script=${1:-$here/deploy-preview.sh}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

sha=1111111111111111111111111111111111111111

mkdir "$tmp/bin" "$tmp/server"
cat > "$tmp/bin/docker" <<STUB
#!/bin/sh
echo "\$*" >> "$tmp/docker"
case "\$*" in
    create*) echo container ;;
    cp*) echo setup > "\$3" ;;
esac
STUB
cat > "$tmp/bin/curl" <<STUB
#!/bin/sh
case "\$*" in
    *ipify*) echo 203.0.113.7 ;;
    *) [ ! -e "$tmp/unhealthy" ] ;;
esac
STUB
cat > "$tmp/bin/openssl" <<'STUB'
#!/bin/sh
case $1 in
    rand) head -c 32 /dev/zero | base64 ;;
    dgst) cat > /dev/null; printf 'digest' ;;
    *) cat > /dev/null 2>&1 || true; echo cert ;;
esac
STUB
printf '#!/bin/sh\nexit 0\n' > "$tmp/bin/sleep"
chmod +x "$tmp/bin/docker" "$tmp/bin/curl" "$tmp/bin/openssl" "$tmp/bin/sleep"

# run SHA [SETTINGS] runs the script beside a production .env; its exit code goes to $status,
# its output to $tmp/log and the docker commands it ran to $tmp/docker.
run() {
    printf '%b' "${2:-}" > "$tmp/settings"
    cp "$script" "$tmp/server/deploy-preview.sh"
    touch "$tmp/server/docker-compose.preview.yml"
    rm -f "$tmp/docker"
    status=0
    env -i PATH="$tmp/bin:$PATH" sh "$tmp/server/deploy-preview.sh" "$1" < "$tmp/settings" > "$tmp/log" 2>&1 || status=$?
}

check() {
    if [ "$2" = "$3" ]; then
        echo "ok: $1"
    else
        echo "FAIL: $1: got '$2', want '$3'"
        failed=1
    fi
}

preview_env() {
    sed -n "s/^$1=//p" "$tmp/server/preview/.env"
}

printf "MONGODB_URI='mongodb+srv://prod'\nPREVIEW_DOMAIN='api-preview.example.com'\nMONGODB_DB=vpn\nPROVISIOND_TAG=3333333333333333333333333333333333333333\n" > "$tmp/server/.env"

for arg in "" abc "$sha; reboot" "${sha}1"; do
    run "$arg"
    check "rejects '$arg'" "$status" 2
    check "runs no docker command for '$arg'" "$(cat "$tmp/docker" 2>/dev/null)" ""
done

run "$sha" 'MONGODB_URI=\n'
check "fails without a preview MONGODB_URI, never taking production's" "$status" 1
check "runs no docker command without a MONGODB_URI" "$(cat "$tmp/docker" 2>/dev/null)" ""

run "$sha" 'PANEL_ORIGIN=https://*-panel.example.workers.dev\nMONGODB_URI=mongodb+srv://preview\n'
check "a healthy deploy succeeds" "$status" 0
check "the preview's MONGODB_URI is written" "$(preview_env MONGODB_URI)" "'mongodb+srv://preview'"
check "the preview gets its own database" "$(preview_env MONGODB_DB)" vpn_preview
check "the endpoint uses the preview port" "$(preview_env ENDPOINT)" "'203.0.113.7:51830'"
check "the rooms use the preview port" "$(preview_env ROOMS_ENDPOINT)" "'203.0.113.7:51832'"
check "settings are written" "$(preview_env PANEL_ORIGIN)" "'https://*-panel.example.workers.dev'"
check "the tag is written" "$(preview_env PROVISIOND_TAG)" "$sha"
check "only the preview project is touched" "$(grep -vc -e '-p govpn-preview' -e '^pull' -e '^create' -e '^cp' -e '^rm' "$tmp/docker")" 0
check "the database setup runs" "$(grep -c 'run --rm db-setup' "$tmp/docker")" 1
check "the panel gets the preview's domain" "$(grep '^panel: PROVISIOND_URL=' "$tmp/log")" "panel: PROVISIOND_URL=https://api-preview.example.com"
check "the panel gets the lease URL" "$(grep '^panel: PROVISIOND_LEASE_URL=' "$tmp/log")" "panel: PROVISIOND_LEASE_URL=https://203.0.113.7:51831"
check "the panel gets the fingerprint" "$(grep '^panel: PROVISIOND_FINGERPRINT=' "$tmp/log")" "panel: PROVISIOND_FINGERPRINT=$(printf digest | base64)"
secret=$(grep '^panel: VPN_LIVE_SECRET=' "$tmp/log")
check "the panel gets a generated secret" "${#secret}" $((23 + 44))

other=2222222222222222222222222222222222222222
run "$other" 'MONGODB_URI=\n'
check "a later deploy keeps the secrets" "$(grep '^panel: VPN_LIVE_SECRET=' "$tmp/log")" "$secret"
check "an empty MONGODB_URI keeps the one there" "$(preview_env MONGODB_URI)" "'mongodb+srv://preview'"
check "the previous preview image is removed" "$(grep -c "^rmi ghcr.io/bumaruf/discord-go-vpn/provisiond:$sha\$" "$tmp/docker")" 1

printf "PROVISIOND_TAG=$other\nPREVIEW_DOMAIN='api-preview.example.com'\n" > "$tmp/server/.env"
run "$sha"
check "production's image is never removed" "$(grep -c '^rmi' "$tmp/docker")" 0

printf "PREVIEW_DOMAIN='api-preview.example.com'\nSENTRY_DSN='https://k@o1.example.com/7'\n" > "$tmp/server/.env"
run "$sha"
check "the preview reports where production does" "$(preview_env SENTRY_DSN)" "'https://k@o1.example.com/7'"

for bad in 'MONGODB_DB=vpn' 'PROVISIOND_TAG=x' "PANEL_ORIGIN=it's"; do
    run "$sha" "$bad\n"
    check "rejects the setting '$bad'" "$status" 2
    check "runs no docker command for '$bad'" "$(cat "$tmp/docker" 2>/dev/null)" ""
done

touch "$tmp/unhealthy"
run "$sha"
rm "$tmp/unhealthy"
check "an unhealthy preview fails" "$status" 1

: > "$tmp/server/.env"
run "$sha"
check "fails without PREVIEW_DOMAIN" "$status" 1
check "runs no docker command without PREVIEW_DOMAIN" "$(cat "$tmp/docker" 2>/dev/null)" ""

exit "$failed"
