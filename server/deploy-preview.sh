#!/bin/sh
#
# Deploys one commit's provisiond image as the preview server (server/README.md, Ambiente de
# preview): docker-compose.preview.yml under the project govpn-preview, with preview/.env, its own
# database and secrets. It is what deploy.sh runs for "deploy.sh preview <sha>", the forced command
# of the preview deploy key, which any branch can use: so it takes only the image from that commit,
# never a script or compose file, and touches nothing of production.
#
# Prints the panel Previews' settings as "panel: KEY=value" lines for CI to hand to Cloudflare.
#
#   sudo ./deploy.sh preview <commit sha> [< settings]
set -eu

IMAGE=ghcr.io/bumaruf/discord-go-vpn/provisiond
HEALTH_URL=https://localhost:51831/health
HEALTH_TRIES=30
# The preview/.env keys CI owns.
SETTINGS="PANEL_ORIGIN ADMIN_EMAILS MONGODB_URI"
# Generated once into preview/.env, so they survive deploys.
SECRETS="VPN_PANEL_SECRET VPN_LIVE_SECRET AUTH_SECRET"

sha=${1:-}
case $sha in
    "" | *[!0-9a-f]*) sha= ;;
esac
if [ ${#sha} -ne 40 ]; then
    echo "usage: deploy.sh preview <40-character commit sha>" >&2
    exit 2
fi

cd "$(dirname "$0")"
if [ ! -f docker-compose.preview.yml ]; then
    echo "no docker-compose.preview.yml here: deploy production once with it first" >&2
    exit 1
fi
install -d -m 700 preview
env_file=preview/.env
[ -f "$env_file" ] || install -m 600 /dev/null "$env_file"
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT

# value FILE KEY prints KEY's value in a .env, without the quotes deploy writes.
value() {
    sed -n "s/^$2=//p" "$1" | tail -n 1 | sed "s/^'\(.*\)'\$/\1/"
}

set_line() {
    KEY=$1 LINE=$2 awk '
        index($0, ENVIRON["KEY"] "=") == 1 { if (!done) print ENVIRON["LINE"]; done = 1; next }
        { print }
        END { if (!done) print ENVIRON["LINE"] }
    ' "$env_file" > "$work/env"
    cat "$work/env" > "$env_file"
}

# A terminal means a deploy by hand, which sends none.
if [ ! -t 0 ]; then
    while IFS= read -r line || [ -n "$line" ]; do
        key=${line%%=*}
        val=${line#*=}
        case " $SETTINGS " in
            *" $key "*) ;;
            *) echo "unknown setting: ${key%%[!A-Z_]*}" >&2; exit 2 ;;
        esac
        case $line in
            *=*) ;;
            *) echo "$key has no value" >&2; exit 2 ;;
        esac
        case $val in
            *"'"* | *[[:cntrl:]]*) echo "$key has a quote or a control character" >&2; exit 2 ;;
        esac
        # An empty MONGODB_URI keeps the one preview/.env has.
        [ -n "$val" ] || [ "$key" != MONGODB_URI ] || continue
        set_line "$key" "$key='$val'"
    done
fi

# Never production's: the pull request's code runs with it, so it must reach vpn_preview alone.
if [ -z "$(value "$env_file" MONGODB_URI)" ]; then
    echo "no MONGODB_URI for the preview: set PREVIEW_MONGODB_URI, an Atlas user for vpn_preview only" >&2
    exit 1
fi
domain=$(value .env PREVIEW_DOMAIN)
if [ -z "$domain" ]; then
    echo "no PREVIEW_DOMAIN in .env: the panel could not reach the preview" >&2
    exit 1
fi
[ -n "$(value "$env_file" MONGODB_DB)" ] || set_line MONGODB_DB "MONGODB_DB=vpn_preview"

for key in $SECRETS; do
    [ -z "$(value "$env_file" "$key")" ] || continue
    secret=$(openssl rand -base64 32)
    [ ${#secret} -eq 44 ] || { echo "could not generate $key" >&2; exit 1; }
    set_line "$key" "$key='$secret'"
done

# The same Sentry project: the compose file marks the preview's reports.
set_line SENTRY_DSN "SENTRY_DSN='$(value .env SENTRY_DSN)'"

# The preview's tunnel listens on the same public address as production's.
if [ -z "$(value "$env_file" ENDPOINT)" ]; then
    host=$(value .env ENDPOINT)
    host=${host%:*}
    [ -n "$host" ] || host=$(curl -fsS --max-time 10 https://api.ipify.org)
    set_line ENDPOINT "ENDPOINT='$host:51830'"
    set_line ROOMS_ENDPOINT "ROOMS_ENDPOINT='$host:51832'"
fi
compose() {
    docker compose -p govpn-preview --project-directory preview --env-file "$env_file" \
        -f docker-compose.preview.yml "$@"
}

previous=$(value "$env_file" PROVISIOND_TAG)
set_line PROVISIOND_TAG "PROVISIOND_TAG=$sha"

echo "==> pulling $IMAGE:$sha"
docker pull -q "$IMAGE:$sha"

container=$(docker create "$IMAGE:$sha")
rm -f preview/db-setup.cjs
docker cp "$container:/usr/local/share/govpn/server/db-setup.cjs" preview/db-setup.cjs > /dev/null 2>&1 || true
docker rm -v "$container" > /dev/null
if [ -f preview/db-setup.cjs ] && ! compose --profile setup run --rm db-setup; then
    echo "deploy failed: the database setup failed" >&2
    exit 1
fi

compose up -d --remove-orphans wireguard provisiond

i=0
until curl -fsSk --max-time 5 "$HEALTH_URL" > /dev/null 2>&1; do
    i=$((i + 1))
    if [ "$i" -ge "$HEALTH_TRIES" ]; then
        echo "deploy failed: $sha did not answer $HEALTH_URL" >&2
        compose logs --tail 50 provisiond >&2
        exit 1
    fi
    sleep 2
done
echo "==> $sha deployed to the preview"

# Production's prune leaves the preview's images alone, so the previous one goes here, unless
# production runs it.
if [ -n "$previous" ] && [ "$previous" != "$sha" ] && [ "$previous" != "$(value .env PROVISIOND_TAG)" ]; then
    docker rmi "$IMAGE:$previous" > /dev/null 2>&1 || true
fi

fingerprint=$(openssl s_client -connect localhost:51831 < /dev/null 2> /dev/null |
    openssl x509 -outform DER | openssl dgst -sha256 -binary | base64)
endpoint=$(value "$env_file" ENDPOINT)
echo "panel: PROVISIOND_URL=https://$domain"
echo "panel: PROVISIOND_LEASE_URL=https://${endpoint%:*}:51831"
echo "panel: PROVISIOND_FINGERPRINT=$fingerprint"
for key in $SECRETS; do
    echo "panel: $key=$(value "$env_file" "$key")"
done
