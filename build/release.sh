#!/bin/sh
# Publishes a tag, which alone says whether the release is stable (v1.2.3) or a beta
# (v1.2.3-beta.1). A beta is always a prerelease: GitHub leaves those out of releases/latest,
# which v1 clients and the stable channel follow. release.yml doesn't call this yet and refuses
# beta tags.
#
#   sh build/release.sh check TAG         refuses a tag in any other form
#   sh build/release.sh create TAG        publishes dist/ as the tag's release
#   sh build/release.sh beta-channel TAG  offers a published beta to the beta channel
set -eu

# The prerelease whose update.json is the newest beta's (internal/update's betaManifest).
CHANNEL=beta

die() {
	echo "::error::$*" >&2
	exit 1
}

is_beta() {
	case $1 in *-*) ;; *) return 1 ;; esac
}

# Clients compare versions as semver and only move up, so one date tag such as v2026.10.21 would
# outrank every version after it.
check() {
	n='(0|[1-9][0-9]*)'
	printf '%s\n' "$1" | grep -Eqx "v$n\.$n\.$n(-beta\.[1-9][0-9]*)?" ||
		die "tag $1 is neither a stable vMAJOR.MINOR.PATCH, such as v1.2.3, nor a beta, such as v1.2.3-beta.1"
	major=${1#v}
	[ "${major%%.*}" -lt 1000 ] || die "tag $1 looks like a date; tags are versions, such as v1.2.3"
}

create() {
	if is_beta "$1"; then kind="--prerelease --latest=false"; else kind=; fi
	# Without it, a stable release's notes would list only what changed since its last beta.
	previous=$(gh release view --json tagName --jq .tagName)
	# shellcheck disable=SC2046,SC2086 # no name in SHA256SUMS or flag in kind has a space
	gh release create "$1" --verify-tag --generate-notes --notes-start-tag "$previous" $kind \
		$(awk '{print "dist/" $2}' dist/SHA256SUMS) \
		dist/SHA256SUMS dist/update.json dist/update.json.sig
}

# Runs after the beta's release is whole, with the files that release has. Interrupted between the
# two uploads, the signature doesn't match and clients skip the channel until this runs again.
beta_channel() {
	is_beta "$1" || die "$1 is not a beta"
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	gh release download "$1" --dir "$tmp" --pattern update.json --pattern update.json.sig

	# Only a channel known to be missing or empty counts as offering nothing: GitHub failing to
	# answer must not let an older beta in.
	current=
	if assets=$(gh release view "$CHANNEL" --json assets --jq '.assets[].name' 2>"$tmp/error"); then
		if printf '%s\n' "$assets" | grep -qx update.json; then
			gh release download "$CHANNEL" --pattern update.json --output "$tmp/current.json"
			current=$(jq -er .version "$tmp/current.json")
		fi
	elif grep -q "release not found" "$tmp/error"; then
		gh release create "$CHANNEL" --prerelease --latest=false --title "Canal Beta" \
			--notes "O Shade no canal Beta lê aqui qual é a versão beta mais nova. Não apague e não baixe nada daqui: cada beta tem a própria release."
	else
		die "can't read the beta channel: $(cat "$tmp/error")"
	fi
	newest=$(printf '%s\n' "$current" "$1" | sort -V | tail -n 1)
	[ "$newest" = "$1" ] || die "the beta channel already offers $current, newer than $1"
	gh release upload "$CHANNEL" --clobber "$tmp/update.json" "$tmp/update.json.sig"
	echo "the beta channel offers $1"
}

[ $# = 2 ] || die "usage: release.sh check|create|beta-channel TAG"
check "$2"
case $1 in
check) ;;
create) create "$2" ;;
beta-channel) beta_channel "$2" ;;
*) die "unknown command $1" ;;
esac
