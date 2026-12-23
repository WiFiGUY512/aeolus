#!/bin/sh
# Makes the Home Assistant app repository of an Aeolus release (0458), from
# its release files (0316):
#
#	sh deploy/homeassistant/make.sh --from <dir> [--out <dir>] [--image <name>] [--repo <owner/name>]
#
#	--from <dir>    where the release files are: aeolus-<tag>-linux-amd64.tar.gz,
#	                aeolus-<tag>-linux-arm64.tar.gz and their SHA256SUMS
#	--out <dir>     where the repository goes; else homeassistant/ beside them
#	--image <name>  make the repository Home Assistant users add (0459): the
#	                app names this image, built ahead and pulled, with no tag
#	                (Home Assistant pulls the version's), and the managers
#	                are left out. The name is lower case, as a registry's is.
#	--repo <owner/name>  the GitHub repository this one will be, for the
#	                links in its README; else WiFiGUY512/aeolus-homeassistant
#
# What it makes is a directory Home Assistant takes as a repository, with
# the app in aeolus/: this directory's files, the manager of each
# architecture out of its release file, checked against SHA256SUMS, and the
# release's version in config.yaml. Copied into Home Assistant's local_apps
# folder, aeolus/ is an app it builds and installs with nothing fetched but
# the base image, jq and curl.
#
# A tag that is not a release (vX.Y.Z) makes an app that says so in its
# name: a test build.
set -eu

die() {
	echo "aeolus-app: $*" >&2
	exit 1
}

from= out= image= repo=WiFiGUY512/aeolus-homeassistant
while [ $# -gt 0 ]; do
	case $1 in
	--from | --out | --image | --repo)
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--from) from=$2 ;;
		--out) out=$2 ;;
		--image) image=$2 ;;
		--repo) repo=$2 ;;
		esac
		shift 2
		;;
	*) die "no option $1: the options are at the top of deploy/homeassistant/make.sh" ;;
	esac
done
[ -n "$from" ] && [ -d "$from" ] || die "name where the release files are: --from <dir>"
case $image in
*[!a-z0-9./_-]* | */ | /*) die "--image is a registry's name for the image, lower case and with no tag: ghcr.io/someone/aeolus-homeassistant" ;;
esac
case $repo in
*/*/* | /* | */ | *[!A-Za-z0-9._/-]*) die "--repo is a GitHub repository's owner and name: WiFiGUY512/aeolus-homeassistant" ;;
*/*) ;;
*) die "--repo is a GitHub repository's owner and name: WiFiGUY512/aeolus-homeassistant" ;;
esac
from=$(cd "$from" && pwd)
[ -f "$from/SHA256SUMS" ] || die "no SHA256SUMS in $from"
here=$(cd "$(dirname "$0")" && pwd)
[ -n "$out" ] || out=$from/homeassistant
mkdir -p "$out"
out=$(cd "$out" && pwd)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

rm -rf "$out/aeolus"
mkdir -p "$out/aeolus"
cp "$here/repository.yaml" "$out/"
cp -R "$here/aeolus/." "$out/aeolus/"

# Home Assistant's name for each architecture, beside the release's.
tag=
for pair in amd64:amd64 arm64:aarch64; do
	arch=${pair%:*} ha=${pair#*:}
	file=$(cd "$from" && ls aeolus-*-linux-"$arch".tar.gz 2>/dev/null | head -n1)
	[ -n "$file" ] || die "no release file for $arch in $from"
	(cd "$from" && grep " $file\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1) || die "$file is not what SHA256SUMS says it is"
	tar -xzf "$from/$file" -C "$tmp"
	dir=$tmp/${file%.tar.gz}
	t=$(sed -n 's/^tag=//p' "$dir/RELEASE")
	[ -z "$tag" ] || [ "$t" = "$tag" ] || die "the release files are of two releases: $tag and $t"
	tag=$t
	version=$(sed -n 's/^version=//p' "$dir/RELEASE")
	[ -n "$image" ] && continue
	cp "$dir/aeolus" "$out/aeolus/aeolus-$ha"
	chmod 0755 "$out/aeolus/aeolus-$ha"
done
chmod 0755 "$out/aeolus/run.sh"

# Home Assistant's version is the release's, without its v. Anything else
# is a test build, and its name says so.
case $tag in
v[0-9]*.[0-9]*.[0-9]*) app=${tag#v} name= ;;
*) app=0.0.0-$tag name=" (test build $version)" ;;
esac
sed -e "s/^version: dev\$/version: \"$app\"/" -e "s/^name: \\(.*\\)\$/name: \\1$name/" "$here/aeolus/config.yaml" >"$out/aeolus/config.yaml"
grep -q "^version: \"$app\"\$" "$out/aeolus/config.yaml" || die "config.yaml has no version to stamp"

# The integration has a repository of its own, made by make-integration.sh
# (0468). What an earlier run of this left of it here goes.
rm -rf "$out/custom_components" "$out/examples" "$out/blueprints" "$out/hacs.json" "$out/INTEGRATION.md"
# The licence goes with it: at the tree's top in the public tree, and where
# the export takes it from in the lab's.
licence=
for f in "$here/../../LICENSE" "$here/../../cmd/publish/LICENSE"; do
	[ -f "$f" ] && licence=$f && break
done
[ -n "$licence" ] || die "no LICENSE found for the repository: it is not made without one"
cp "$licence" "$out/LICENSE"
# The repository's front page, with its own address in the links.
url=https://github.com/$repo
enc=$(printf %s "$url" | sed -e 's|:|%3A|g' -e 's|/|%2F|g')
sed -e "s|@REPO_URL_ENCODED@|$enc|g" -e "s|@REPO_URL@|$url|g" "$here/REPOSITORY.md" >"$out/README.md"
! grep -q '@[A-Z_]*@' "$out/README.md" || die "REPOSITORY.md has a placeholder make.sh does not fill"

if [ -n "$image" ]; then
	# A test build is never one to publish: its version is no release's.
	[ -z "$name" ] || die "$tag is not a release: only a release's app names an image to pull"
	printf '%s\n' "# Built ahead from the release's own files, and pulled: one name for both" "# architectures, the version its tag (0459)." "image: \"$image\"" >>"$out/aeolus/config.yaml"
	echo "aeolus-app: the app $app, pulled as $image:$app, is in $out/aeolus. Publish it only once that image is in the registry"
	exit 0
fi
echo "aeolus-app: the app $app, of $version, is in $out/aeolus"
