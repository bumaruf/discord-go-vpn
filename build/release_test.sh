#!/bin/sh
# Checks release.sh against a gh that keeps releases as folders.
#
#   sh build/release_test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
failed=0

check() {
	if [ "$2" = "$3" ]; then
		echo "ok: $1"
	else
		echo "FAIL: $1: got '$2', want '$3'"
		failed=1
	fi
}

mkdir -p "$tmp/bin" "$tmp/dist"
# Each release is $tmp/releases/<tag>/ with its files; .flags is how it was created.
cat > "$tmp/bin/gh" <<'GH'
#!/bin/sh
set -eu
releases=$GH_FAKE/releases
cmd=$2
shift 2
case $cmd in
view)
	case ${1:-} in
	--json) echo v2.0.0 ;;
	*)
		[ -z "${GH_DOWN:-}" ] || { echo "HTTP 502" >&2; exit 1; }
		[ -d "$releases/$1" ] || { echo "release not found" >&2; exit 1; }
		ls "$releases/$1"
		;;
	esac
	;;
create)
	[ ! -d "$releases/$1" ] || { echo "exists" >&2; exit 1; }
	mkdir -p "$releases/$1"
	dir=$releases/$1
	echo "$*" > "$dir/.flags"
	for f in "$@"; do case $f in dist/*) cp "$f" "$dir/" ;; esac; done
	;;
download)
	dir=$releases/$1
	shift
	to=.
	out=
	names=
	while [ $# -gt 0 ]; do
		case $1 in
		--dir) to=$2 ;;
		--output) out=$2 ;;
		--pattern) names="$names $2" ;;
		esac
		shift 2
	done
	for n in $names; do
		if [ -n "$out" ]; then cp "$dir/$n" "$out"; else cp "$dir/$n" "$to/"; fi
	done
	;;
upload)
	dir=$releases/$1
	shift 2
	for f in "$@"; do
		cp "$f" "$dir/"
		[ -z "${GH_CUT:-}" ] || exit 1
	done
	;;
esac
GH
chmod +x "$tmp/bin/gh"
export GH_FAKE="$tmp"
PATH=$tmp/bin:$PATH
cd "$tmp"

release() { sh "$here/release.sh" "$@" >/dev/null 2>&1 && echo ok || echo refused; }

for tag in v2.0.0 v0.1.10 v2.1.0-beta.1 v2.1.0-beta.12; do
	check "$tag is a version" "$(release check "$tag")" ok
done
for tag in 2.0.0 v2.0 v02.0.0 v2.0.0-rc.1 v2.0.0-beta v2.0.0-beta.0 v2.0.0-beta.01 v2.0.0-beta.1.2 v2.0.0-beta.1+x \
	v2.0.0-Beta.1 v2026.10.21 v2026.10.21-beta.1 v99999999999999999999.0.0 beta; do
	check "$tag is refused" "$(release check "$tag")" refused
done
check "a refused tag publishes nothing" "$(release create v2.0.0-rc.1)$(ls "$tmp/releases" 2>/dev/null)" refused

# publish TAG builds and releases it, as the workflow's first job.
publish() {
	printf '{"version": "%s"}' "$1" > dist/update.json
	echo "signature of $1" > dist/update.json.sig
	echo "$1" > dist/shade-linux-amd64
	echo "0000  shade-linux-amd64" > dist/SHA256SUMS
	release create "$1"
}
flags() { grep -o -e '--prerelease.*' -e '--latest[^ ]*' "releases/$1/.flags" | cut -d' ' -f1,2 | tr '\n' ' '; }
offered() { cat releases/beta/update.json releases/beta/update.json.sig 2>/dev/null | tr '\n' ' '; }

check "a stable is published" "$(publish v2.0.0)" ok
check "and is no prerelease" "$(flags v2.0.0)" ""
check "with every file" "$(ls releases/v2.0.0 | tr '\n' ' ')" "SHA256SUMS shade-linux-amd64 update.json update.json.sig "
check "a stable never reaches the beta channel" "$(release beta-channel v2.0.0)$(ls -d releases/beta 2>/dev/null)" refused

check "a beta is published" "$(publish v2.1.0-beta.9)" ok
check "as a prerelease" "$(flags v2.1.0-beta.9)" "--prerelease --latest=false "
check "the first beta opens the channel" "$(release beta-channel v2.1.0-beta.9)" ok
check "which is a prerelease too" "$(flags beta)" "--prerelease --latest=false "
check "with the beta's own manifest" "$(offered)" '{"version": "v2.1.0-beta.9"}signature of v2.1.0-beta.9 '

publish v2.1.0-beta.10 >/dev/null
check "an upload cut short fails" "$(GH_CUT=1 release beta-channel v2.1.0-beta.10)" refused
check "with a signature that doesn't match" "$(offered)" '{"version": "v2.1.0-beta.10"}signature of v2.1.0-beta.9 '
check "running it again finishes it" "$(release beta-channel v2.1.0-beta.10)" ok
check "with the new beta" "$(offered)" '{"version": "v2.1.0-beta.10"}signature of v2.1.0-beta.10 '
check "an older beta doesn't take the channel back" "$(release beta-channel v2.1.0-beta.9)" refused
check "which stays" "$(offered)" '{"version": "v2.1.0-beta.10"}signature of v2.1.0-beta.10 '
check "nor while GitHub fails to say what it offers" "$(GH_DOWN=1 release beta-channel v2.1.0-beta.9)" refused
check "and it still stays" "$(offered)" '{"version": "v2.1.0-beta.10"}signature of v2.1.0-beta.10 '
rm releases/beta/update.json
check "a channel left without its manifest is filled again" "$(release beta-channel v2.1.0-beta.10)" ok
check "a beta that wasn't published isn't offered" "$(release beta-channel v2.2.0-beta.1)" refused

exit $failed
