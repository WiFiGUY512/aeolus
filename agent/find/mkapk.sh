#!/bin/sh
# Makes the Aeolus beacon's package (0475) with apk alone, no OpenWrt
# buildroot: the same files and the same scripts openwrt/aeolus-find/Makefile
# gives it. The package is not signed: it is fetched by its checksum, and
# installed with apk add --allow-untrusted --no-network.
#
#	mkapk.sh <version> <the .apk to write>
#
# SOURCE_DATE_EPOCH, where set, is the time of every file in it, so that the
# same files make the same package. APK names an apk-tools 3 of OpenWrt's (staging_dir/host/bin/apk).

set -e
[ $# = 2 ] || { sed -n 's/^#	\(mkapk.sh.*\)/usage: \1/p' "$0" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$root/f/lib/apk/packages" "$root/s"
cp -R "$here/files/." "$root/f/"
find "$root/f/etc" "$root/f/usr" -type f -exec chmod 0755 {} +
# What OpenWrt's own scripts read to know which services are the package's.
(cd "$root/f" && find etc usr -type f | sort | sed 's|^|/|') >"$root/list"
mv "$root/list" "$root/f/lib/apk/packages/aeolus-find.list"
find "$root/f" -type d -exec chmod 0755 {} +
chmod 0644 "$root/f/lib/apk/packages/aeolus-find.list"
[ -z "${SOURCE_DATE_EPOCH:-}" ] || find "$root/f" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +

for s in post-install:default_postinst pre-deinstall:default_prerm; do
	cat >"$root/s/${s%%:*}" <<-EOF
		#!/bin/sh
		[ -s "\${IPKG_INSTROOT}/lib/functions.sh" ] || exit 0
		. "\${IPKG_INSTROOT}/lib/functions.sh"
		export root="\${IPKG_INSTROOT}"
		export pkgname="aeolus-find"
		${s##*:}
	EOF
	chmod 0755 "$root/s/${s%%:*}"
done

"${APK:-apk}" mkpkg \
	--info "name:aeolus-find" --info "version:$1" --info "arch:noarch" \
	--info "description:Aeolus beacon: tells an Aeolus manager that this AP is there" \
	--info "license:AGPL-3.0-only" --info "url:https://github.com/WiFiGUY512/aeolus" \
	--info "depends:ucode" \
	--script "post-install:$root/s/post-install" --script "pre-deinstall:$root/s/pre-deinstall" \
	--files "$root/f" --output "$2"
