#!/bin/sh
#
# Deploys one commit of the server: its provisiond image, the docker-compose.host.yml, Caddyfile,
# database setup and deploy.sh that image carries, and the settings CI sends on stdin as KEY=value
# lines. When the setup fails or provisiond doesn't answer /health, all of it goes back to what it
# was.
# It is the forced command of the CI's SSH key (server/README.md, Deploy contínuo), so the
# commit SHA and the settings are its only inputs, and nothing runs before they are validated.
#
#   sudo ./deploy.sh <commit sha> [< settings]
#   sudo ./deploy.sh preview <commit sha> [< settings]    (deploy-preview.sh)
set -eu

if [ "${1:-}" = preview ]; then
    shift
    exec sh "$(dirname "$0")/deploy-preview.sh" "$@"
fi

IMAGE=ghcr.io/bumaruf/discord-go-vpn/provisiond
HEALTH_URL=https://localhost:51821/health
HEALTH_TRIES=30
KEEP_IMAGES=3
# Where server/Dockerfile puts the files installed next to this script.
IMAGE_FILES=/usr/local/share/govpn/server
INSTALLED="docker-compose.host.yml Caddyfile db-setup.cjs docker-compose.preview.yml deploy-preview.sh"
# The .env keys CI owns: each one it sends replaces its line, and every other line stays.
SETTINGS="BETA_EMAILS ADMIN_EMAILS APP_URL MAIL_FROM RESEND_API_KEY ROOMS ROOMS_ENDPOINT LEGACY_CUTOFF PREVIEW_DOMAIN PREVIEW_DEPLOY_KEY"

sha=${1:-}
case $sha in
    "" | *[!0-9a-f]*) sha= ;;
esac
if [ ${#sha} -ne 40 ]; then
    echo "usage: deploy.sh <40-character commit sha>" >&2
    exit 2
fi

cd "$(dirname "$0")"
work=$(mktemp -d)
# A deploy that replaced this script hands its folder to the new one to delete.
trap 'rm -r "$work" ${DEPLOY_LEFTOVER:+"$DEPLOY_LEFTOVER"}' EXIT

# A terminal means a deploy by hand, which sends none.
received=$work/received
if [ -t 0 ]; then : > "$received"; else cat > "$received"; fi

# Single quotes keep Compose from expanding the value.
settings=$work/settings
: > "$settings"
while IFS= read -r line || [ -n "$line" ]; do
    key=${line%%=*}
    value=${line#*=}
    case " $SETTINGS " in
        *" $key "*) ;;
        *) echo "unknown setting: ${key%%[!A-Z_]*}" >&2; exit 2 ;;
    esac
    case $line in
        *=*) ;;
        *) echo "$key has no value" >&2; exit 2 ;;
    esac
    case $value in
        *"'"* | *[[:cntrl:]]*) echo "$key has a quote or a control character" >&2; exit 2 ;;
    esac
    printf "%s='%s'\n" "$key" "$value" >> "$settings"
done < "$received"

compose() {
    docker compose -f docker-compose.host.yml "$@"
}

# .env holds secrets: this rewrites only the KEY= line, in place, keeping the file's owner and mode.
set_line() {
    KEY=$1 LINE=$2 awk '
        index($0, ENVIRON["KEY"] "=") == 1 { if (!done) print ENVIRON["LINE"]; done = 1; next }
        { print }
        END { if (!done) print ENVIRON["LINE"] }
    ' .env > "$work/env"
    cat "$work/env" > .env
}

current_tag() {
    sed -n 's/^PROVISIOND_TAG=//p' .env | tail -n 1
}

# The first tries only cover the startup, which waits for wg0 and Mongo.
healthy() {
    i=0
    while [ "$i" -lt "$HEALTH_TRIES" ]; do
        curl -fsSk --max-time 5 "$HEALTH_URL" > /dev/null 2>&1 && return 0
        i=$((i + 1))
        sleep 2
    done
    return 1
}

# Keeps the newest KEEP_IMAGES tags, so the previous image is still local for a rollback. The
# preview's image, from the same repository, is deploy-preview.sh's to remove.
prune() {
    preview=$(sed -n 's/^PROVISIOND_TAG=//p' preview/.env 2>/dev/null | tail -n 1)
    docker images "$IMAGE" --format '{{.Tag}}' | grep -vxF "${preview:-none}" |
        tail -n +$((KEEP_IMAGES + 1)) | while read -r tag; do
        docker rmi "$IMAGE:$tag" > /dev/null 2>&1 || true
    done
}

echo "==> pulling $IMAGE:$sha"
docker pull -q "$IMAGE:$sha"

# Images built before the server files went into them carry none: the ones here stay.
mkdir "$work/image"
container=$(docker create "$IMAGE:$sha")
docker cp "$container:$IMAGE_FILES/." "$work/image" > /dev/null 2>&1 || true
docker rm -v "$container" > /dev/null

# A new inode, because the running shell still reads the old one.
if [ -f "$work/image/deploy.sh" ] && [ -z "${DEPLOY_LEFTOVER:-}" ] && ! cmp -s "$work/image/deploy.sh" deploy.sh; then
    echo "==> updating deploy.sh"
    install -m 755 "$work/image/deploy.sh" deploy.sh.new
    mv deploy.sh.new deploy.sh
    trap - EXIT
    DEPLOY_LEFTOVER=$work exec sh ./deploy.sh "$sha" < "$received"
fi

# Bind mounts follow the inode, so files are rewritten in place rather than replaced.
mkdir "$work/previous"
cp .env "$work/previous/.env"
caddy_changed=
for file in $INSTALLED; do
    [ -f "$work/image/$file" ] && ! cmp -s "$work/image/$file" "$file" || continue
    echo "==> updating $file"
    [ -f "$file" ] && cp "$file" "$work/previous/$file"
    cat "$work/image/$file" > "$file"
    [ "$file" != Caddyfile ] || caddy_changed=1
done

restore() {
    cat "$work/previous/.env" > .env
    for file in $INSTALLED; do
        [ ! -f "$work/previous/$file" ] || cat "$work/previous/$file" > "$file"
    done
}

# Recreates only the services whose definition changed; a new Caddyfile needs a reload.
start() {
    compose up -d
    [ -z "$caddy_changed" ] || compose exec -T caddy caddy reload --config /etc/caddy/Caddyfile
}

previous=$(current_tag)
while IFS= read -r line; do
    set_line "${line%%=*}" "$line"
done < "$settings"
set_line PROVISIOND_TAG "PROVISIOND_TAG=$sha"

# The preview deploy key may run only "deploy.sh preview <sha>"; an empty PREVIEW_DEPLOY_KEY
# removes it. Lines are found by their comment, so the production key's line is never touched.
authorize_preview_key() {
    # The type and the key, without the comment a .pub file ends with.
    key=$(sed -n "s/^PREVIEW_DEPLOY_KEY='\(.*\)'\$/\1/p" .env | tail -n 1 | awk '{ print $1, $2 }')
    key=${key% }
    case $key in
        "" | "ssh-ed25519 "*) ;;
        *) echo "warning: PREVIEW_DEPLOY_KEY is not an ssh-ed25519 public key; ignored" >&2; return ;;
    esac
    case ${key#ssh-ed25519 } in
        *[!A-Za-z0-9+/=]*) echo "warning: PREVIEW_DEPLOY_KEY is not a valid key; ignored" >&2; return ;;
    esac
    home=$(getent passwd deploy | cut -d: -f6)
    [ -n "$home" ] && [ -f "$home/.ssh/authorized_keys" ] || return 0
    keys=$home/.ssh/authorized_keys
    awk '$NF != "govpn-preview-deploy"' "$keys" > "$work/keys"
    [ -z "$key" ] || printf 'restrict,command="sudo -n %s/deploy.sh preview \\"$SSH_ORIGINAL_COMMAND\\"" %s govpn-preview-deploy\n' \
        "$(pwd)" "$key" >> "$work/keys"
    cmp -s "$work/keys" "$keys" || cat "$work/keys" > "$keys"
}
authorize_preview_key

# Idempotent, so it runs on every deploy, before any service changes.
if [ -f db-setup.cjs ] && ! compose run --rm db-setup; then
    echo "deploy failed: the database setup failed; nothing was restarted" >&2
    restore
    exit 1
fi

if start && healthy; then
    echo "==> $sha deployed"
    prune
    exit 0
fi

echo "deploy failed: $sha did not answer $HEALTH_URL" >&2
if [ -z "$previous" ]; then
    echo "no previous PROVISIOND_TAG in .env to roll back to; check: docker compose logs provisiond" >&2
    exit 1
fi
echo "==> rolling back to $previous" >&2
restore
if ! start || ! healthy; then
    echo "the rollback to $previous is not healthy either; check: docker compose logs provisiond" >&2
fi
exit 1
