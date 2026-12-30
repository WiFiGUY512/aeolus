#!/bin/sh
# Makes the repository Home Assistant's Marketplace installs the read-only
# integration from (0460, 0468). It is apart from the app's, which make.sh
# makes: the Marketplace takes one item from a repository, and says it
# refuses one that has an app.
#
#	sh deploy/homeassistant/make-integration.sh --version <vX.Y.Z> --out <dir> [--repo <owner/name>]
#
#	--version <tag>      the Aeolus release it is of, or a fix of the integration
#	                     alone after one (0468), stamped in manifest.json
#	--out <dir>          where it goes: a new or empty directory
#	--repo <owner/name>  the GitHub repository it will be, for its links; else
#	                     WiFiGUY512/aeolus-homeassistant-integration
#
# It pushes nothing. The repository's own GitHub release has the same tag.
set -eu

die() { echo "aeolus-integration: $*" >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
domain=aeolus_wifi_manager
version= out= repo=WiFiGUY512/aeolus-homeassistant-integration
while [ $# -gt 0 ]; do
	[ $# -ge 2 ] || die "$1 needs a value"
	case $1 in
	--version) version=$2 ;;
	--out) out=$2 ;;
	--repo) repo=$2 ;;
	*) die "no option $1" ;;
	esac
	shift 2
done
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || die "--version is a release's tag: v1.2.3"
printf '%s\n' "$repo" | grep -Eq '^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$' || die "--repo is a GitHub repository's owner and name"
[ -n "$out" ] || die "--out names the directory to make"
[ ! -e "$out" ] || [ -z "$(ls -A "$out")" ] || die "$out is not empty"

licence=
for f in "$here/../../LICENSE" "$here/../../cmd/publish/LICENSE"; do
	[ -f "$f" ] && licence=$f && break
done
[ -n "$licence" ] || die "no LICENSE found for the repository: it is not made without one"

mkdir -p "$out/custom_components" "$out/blueprints/automation/aeolus" "$out/.github/workflows"
cp "$licence" "$out/LICENSE"
cp -R "$here/custom_components/$domain" "$out/custom_components/"
find "$out/custom_components" -name __pycache__ -prune -exec rm -rf {} +
cp -R "$here/examples" "$out/examples"
cp "$here/hacs.json" "$here/INTEGRATION.md" "$out/"
cp "$here/validate.yml" "$out/.github/workflows/validate.yml"
manifest=custom_components/$domain/manifest.json
sed "s/\"version\": \"0.0.0\"/\"version\": \"${version#v}\"/" "$here/$manifest" >"$out/$manifest"
grep -q "\"version\": \"${version#v}\"" "$out/$manifest" || die "manifest.json has no version to stamp"

# The blueprints, each told where it came from: Home Assistant imports one
# by that address, and can fetch it again from there. The branch is main.
for f in "$here"/blueprints/automation/aeolus/*.yaml; do
	b=blueprints/automation/aeolus/$(basename "$f")
	awk -v u="https://github.com/$repo/blob/main/$b" '{ print } /^  domain: automation$/ { print "  source_url: " u }' "$f" >"$out/$b"
	grep -q "^  source_url: https://github.com/$repo/blob/main/$b\$" "$out/$b" || die "$b has no place for its address"
done

url=https://github.com/$repo
enc=$(printf %s "$url" | sed -e 's|:|%3A|g' -e 's|/|%2F|g')
sed -e "s|@REPO_URL_ENCODED@|$enc|g" -e "s|@REPO_URL@|$url|g" -e "s|@REPO_OWNER@|${repo%/*}|g" -e "s|@REPO_NAME@|${repo#*/}|g" "$here/INTEGRATION-REPOSITORY.md" >"$out/README.md"
! grep -q '@[A-Z_]*@' "$out/README.md" || die "INTEGRATION-REPOSITORY.md has a placeholder this does not fill"
echo "aeolus-integration: $domain ${version#v}, for $repo, is in $out"
