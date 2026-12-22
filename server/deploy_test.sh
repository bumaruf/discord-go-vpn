#!/bin/sh
# Runs deploy.sh from a temporary directory, with docker, curl and sleep stubbed on PATH.
# /health fails only while PROVISIOND_TAG is $bad; "docker cp" copies $tmp/image, the files the
# deployed image carries.
#
#   sh server/deploy_test.sh [script]
set -eu

here=$(cd "$(dirname "$0")" && pwd)
script=${1:-$here/deploy.sh}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

good=1111111111111111111111111111111111111111
bad=2222222222222222222222222222222222222222
previous=3333333333333333333333333333333333333333

mkdir "$tmp/bin" "$tmp/server" "$tmp/image"
cat > "$tmp/bin/docker" <<STUB
#!/bin/sh
echo "\$*" >> "$tmp/docker"
case "\$*" in
    create*) echo container ;;
    cp*) cp -R "$tmp/image/." "\$3" ;;
    *"run --rm db-setup") [ ! -e "$tmp/setup-fails" ] ;;
esac
STUB
cat > "$tmp/bin/curl" <<STUB
#!/bin/sh
! grep -q "^PROVISIOND_TAG=$bad\\\$" "$tmp/server/.env"
STUB
printf '#!/bin/sh\nexit 0\n' > "$tmp/bin/sleep"
printf '#!/bin/sh\necho "deploy:x:1:1::%s/home:/bin/sh"\n' "$tmp" > "$tmp/bin/getent"
chmod +x "$tmp/bin/docker" "$tmp/bin/curl" "$tmp/bin/sleep" "$tmp/bin/getent"
mkdir -p "$tmp/home/.ssh"

# run ENV SHA [SETTINGS] runs the script with .env holding ENV and SETTINGS on stdin; its exit
# code goes to $status and the docker commands it ran to $tmp/docker. Each run starts from
# $script, the Caddyfile and compose file the VPS has and an image that carries no files.
run() {
    printf '%b' "$1" > "$tmp/server/.env"
    printf '%b' "${3:-}" > "$tmp/settings"
    cp "$script" "$tmp/server/deploy.sh"
    echo old-caddy > "$tmp/server/Caddyfile"
    echo old-compose > "$tmp/server/docker-compose.host.yml"
    rm -f "$tmp/docker"
    status=0
    env -i PATH="$tmp/bin:$PATH" sh "$tmp/server/deploy.sh" "$2" < "$tmp/settings" > "$tmp/log" 2>&1 || status=$?
    find "$tmp/image" -mindepth 1 -delete
}

check() {
    if [ "$2" = "$3" ]; then
        echo "ok: $1"
    else
        echo "FAIL: $1: got '$2', want '$3'"
        failed=1
    fi
}

env_file() {
    tr '\n' ' ' < "$tmp/server/.env"
}

ups() {
    grep -c '^compose -f docker-compose.host.yml up -d$' "$tmp/docker" 2>/dev/null || true
}

setups() {
    grep -c 'run --rm db-setup' "$tmp/docker" 2>/dev/null || true
}

reloads() {
    grep -c 'caddy reload' "$tmp/docker" 2>/dev/null || true
}

for arg in "" abc "$good; reboot" "$(echo "$good" | tr 1 A)" "${good}1"; do
    run 'SECRET=x\n' "$arg"
    check "rejects '$arg'" "$status" 2
    check "runs no docker command for '$arg'" "$(cat "$tmp/docker" 2>/dev/null)" ""
done

run 'SECRET=x\n' "$good"
check "a healthy deploy succeeds" "$status" 0
check "the first deploy appends the tag" "$(env_file)" "SECRET=x PROVISIOND_TAG=$good "
check "the image is pulled" "$(head -n 1 "$tmp/docker")" "pull -q ghcr.io/bumaruf/discord-go-vpn/provisiond:$good"
check "the services are brought up once" "$(ups)" 1
check "an unchanged Caddyfile is not reloaded" "$(reloads)" 0
check "an image without files leaves the Caddyfile" "$(cat "$tmp/server/Caddyfile")" old-caddy
check "no database setup runs without one" "$(setups)" 0

run 'SECRET=x' "$good"
check "the tag goes on its own line when .env lacks a final newline" "$(env_file)" "SECRET=x PROVISIOND_TAG=$good "

run "PROVISIOND_TAG=$previous\nSECRET=x\n" "$good"
check "a later deploy replaces the tag in place" "$(env_file)" "PROVISIOND_TAG=$good SECRET=x "

run "PROVISIOND_TAG=$previous\nSECRET=x\n" "$bad"
check "an unhealthy deploy fails" "$status" 1
check "an unhealthy deploy restores the previous tag" "$(env_file)" "PROVISIOND_TAG=$previous SECRET=x "
check "the rollback brings the services up again" "$(ups)" 2

run 'SECRET=x\n' "$bad"
check "an unhealthy first deploy fails" "$status" 1
check "an unhealthy first deploy has nothing to roll back to" "$(ups)" 1

settings="ADMIN_EMAILS=a@x.com, b@x.com\nMAIL_FROM=Shade <login@x.com>\nROOMS=\n"
run "PROVISIOND_TAG=$previous\nADMIN_EMAILS='old'\nSECRET=x\n" "$good" "$settings"
check "settings are applied" "$status" 0
check "settings replace their line and append the rest" "$(env_file)" \
    "PROVISIOND_TAG=$good ADMIN_EMAILS='a@x.com, b@x.com' SECRET=x MAIL_FROM='Shade <login@x.com>' ROOMS='' "

run "PROVISIOND_TAG=$previous\nADMIN_EMAILS='old'\n" "$bad" "$settings"
check "an unhealthy deploy restores the settings" "$(env_file)" "PROVISIOND_TAG=$previous ADMIN_EMAILS='old' "

for bad_settings in 'SECRET=x' 'ADMIN_EMAILS' "APP_URL=it's" 'APP_URL=a\tb'; do
    run 'SECRET=x\n' "$good" "$bad_settings\n"
    check "rejects the settings '$bad_settings'" "$status" 2
    check "leaves .env alone for '$bad_settings'" "$(env_file)" "SECRET=x "
    check "runs no docker command for '$bad_settings'" "$(cat "$tmp/docker" 2>/dev/null)" ""
done

printf 'new-caddy\n' > "$tmp/image/Caddyfile"
printf 'new-compose\n' > "$tmp/image/docker-compose.host.yml"
cp "$script" "$tmp/image/deploy.sh"
run "PROVISIOND_TAG=$previous\n" "$good"
check "files from the image are installed" "$(cat "$tmp/server/Caddyfile" "$tmp/server/docker-compose.host.yml" | tr '\n' ' ')" "new-caddy new-compose "
check "a new Caddyfile is reloaded" "$(reloads)" 1

printf 'new-caddy\n' > "$tmp/image/Caddyfile"
run "PROVISIOND_TAG=$previous\n" "$bad"
check "an unhealthy deploy restores the Caddyfile" "$(cat "$tmp/server/Caddyfile")" old-caddy
check "the restored Caddyfile is reloaded too" "$(reloads)" 2

echo setup > "$tmp/image/db-setup.cjs"
run "PROVISIOND_TAG=$previous\n" "$good"
check "the database setup runs" "$(setups)" 1

echo setup > "$tmp/image/db-setup.cjs"
printf 'new-caddy\n' > "$tmp/image/Caddyfile"
touch "$tmp/setup-fails"
run "PROVISIOND_TAG=$previous\n" "$good" 'ROOMS=1\n'
rm "$tmp/setup-fails"
check "a failed database setup fails the deploy" "$status" 1
check "a failed database setup restarts nothing" "$(ups)" 0
check "a failed database setup restores .env" "$(env_file)" "PROVISIOND_TAG=$previous "
check "a failed database setup restores the Caddyfile" "$(cat "$tmp/server/Caddyfile")" old-caddy

sed 's/^set -eu$/&\necho "updated run: ${DEPLOY_LEFTOVER:-}"/' "$script" > "$tmp/image/deploy.sh"
run "PROVISIOND_TAG=$previous\n" "$good" 'ROOMS=1\n'
check "a new deploy.sh is installed" "$(grep -c 'updated run' "$tmp/server/deploy.sh")" 1
check "the new deploy.sh deploys" "$(env_file)" "PROVISIOND_TAG=$good ROOMS='1' "
leftover=$(sed -n 's/^updated run: //p' "$tmp/log")
check "the new deploy.sh gets the old run's folder" "${leftover:+set}" set
check "the new deploy.sh deletes that folder" "$(ls -d "$leftover" 2>/dev/null)" ""

prod_key='restrict,command="sudo -n deploy.sh \\"$SSH_ORIGINAL_COMMAND\\"" ssh-ed25519 AAAAprod github-deploy'
printf '%s\n' "$prod_key" > "$tmp/home/.ssh/authorized_keys"
run "PROVISIOND_TAG=$previous\n" "$good" 'PREVIEW_DEPLOY_KEY=ssh-ed25519 AAAA+preview/key=\n'
check "the preview key is authorized" "$(sed -n 2p "$tmp/home/.ssh/authorized_keys")" \
    "restrict,command=\"sudo -n $tmp/server/deploy.sh preview \\\"\$SSH_ORIGINAL_COMMAND\\\"\" ssh-ed25519 AAAA+preview/key= govpn-preview-deploy"
check "the production key stays first" "$(sed -n 1p "$tmp/home/.ssh/authorized_keys")" "$prod_key"

run "PROVISIOND_TAG=$previous\n" "$good" 'PREVIEW_DEPLOY_KEY=ssh-ed25519 AAAAother me@pc\n'
check "a new preview key replaces the old" "$(wc -l < "$tmp/home/.ssh/authorized_keys" | tr -d ' ')" 2
check "the new preview key goes without its comment" "$(grep -c 'AAAAother govpn-preview-deploy$' "$tmp/home/.ssh/authorized_keys")" 1

run "PROVISIOND_TAG=$previous\n" "$good" 'PREVIEW_DEPLOY_KEY=ssh-ed25519 AAAA x\nssh-rsa B\n'
check "rejects a second line" "$status" 2
run "PROVISIOND_TAG=$previous\n" "$good" 'PREVIEW_DEPLOY_KEY=ssh-ed25519 AAAA"x\n'
check "ignores an invalid key" "$(grep -c 'AAAA"x' "$tmp/home/.ssh/authorized_keys")" 0

run "PROVISIOND_TAG=$previous\n" "$good" 'PREVIEW_DEPLOY_KEY=\n'
check "an empty preview key removes it" "$(cat "$tmp/home/.ssh/authorized_keys")" "$prod_key"

cp "$script" "$tmp/server/deploy.sh"
rm -f "$tmp/docker"
printf 'echo "preview: $*"\n' > "$tmp/server/deploy-preview.sh"
env -i PATH="$tmp/bin:$PATH" sh "$tmp/server/deploy.sh" preview "$good" < /dev/null > "$tmp/log" 2>&1
check "deploy-preview.sh gets the sha" "$(cat "$tmp/log")" "preview: $good"
check "preview runs no production docker command" "$(cat "$tmp/docker" 2>/dev/null)" ""

cat > "$tmp/bin/docker" <<STUB
#!/bin/sh
echo "\$*" >> "$tmp/docker"
case "\$*" in
    images*) printf '%s\n' p5 p4 p3 p2 p1 ;;
esac
STUB
mkdir -p "$tmp/server/preview"
echo PROVISIOND_TAG=p4 > "$tmp/server/preview/.env"
run "PROVISIOND_TAG=$previous\n" "$good"
check "prune leaves the preview's image" "$(grep '^rmi' "$tmp/docker" | tr '\n' ' ')" \
    "rmi ghcr.io/bumaruf/discord-go-vpn/provisiond:p1 "

exit "$failed"
