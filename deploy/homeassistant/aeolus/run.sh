#!/bin/sh
# Starts the Aeolus manager as a Home Assistant app (0458): reads the app's
# options, on the first start makes the Org from them, then serves, as the
# manager's own user and never as root.
#
# Everything the manager keeps is in /data/aeolus, which Home Assistant
# keeps over updates and puts in its backups: the databases, and in etc/
# the secret key and the certificate access points pin. The options stay
# root's, in /data/options.json: the manager cannot read the password in
# them.
#
#	organization    the Org's name, read on the first start
#	admin           its first admin, its owner, read on the first start
#	admin_password  that admin's password, read on the first start, and
#	                handed to the manager on its standard input: it is in
#	                no argument, no file of the manager's and no log
#	address         where access points reach the manager, a name or an IP
#	                address, with a port or not; else this host's own
#	                address, asked of the Supervisor
#
# Once the Org is made, organization, admin and admin_password are read no
# more: changing them makes no second Org, no new key and no new
# certificate. Home Assistant asks for the password before every start, so
# it stays in the options; changed in Aeolus, it is a leftover there. The
# address is read at every start (0455).
#
# For trying it outside Home Assistant: AEOLUS_OPTIONS names the options
# file, AEOLUS_STATE the directory, AEOLUS_SUPERVISOR the Supervisor's
# host and port.
set -eu

options=${AEOLUS_OPTIONS:-/data/options.json}
state=${AEOLUS_STATE:-/data/aeolus}
etc=$state/etc
supervisor=${AEOLUS_SUPERVISOR:-supervisor:80}
port=8443

say() {
	echo "aeolus: $*" >&2
}
die() {
	say "$*"
	exit 1
}

[ -r "$options" ] || die "no options at $options: this image is the Home Assistant app's, started by Home Assistant. For Docker, use the image of deploy/container"
jq -e 'type == "object"' "$options" >/dev/null 2>&1 || die "the options at $options cannot be read as options"

# opt is an option as text; one unset or null is empty.
opt() {
	jq -r --arg k "$1" '.[$k] // "" | tostring' "$options"
}

# as runs a command as the manager's user; started as that user already, as
# it is. The -- ends su's own options: without it su takes the command's
# for its own, and mkdir -p loses its -p.
if [ "$(id -u)" = 0 ]; then
	as() {
		su -s /bin/sh -- aeolus -c 'exec "$@"' sh "$@"
	}
	mkdir -p "$state"
	# Home Assistant makes /data root's. What a backup put back is the
	# manager's already, and is left.
	[ "$(stat -c %u:%g "$state")" = 10001:10001 ] || chown -R aeolus:aeolus "$state"
	# Home Assistant's restore keeps the owner of what it puts back and
	# not the mode: every file comes back readable by all, the secret key
	# and the SSH key with them, and the manager refuses to start on such
	# a key. Nothing here is for anyone but the manager.
	chmod -R go-rwx "$state"
else
	as() {
		"$@"
	}
fi
as mkdir -p "$etc"

# ask reads one of the Supervisor's answers, as JSON, or nothing: over the
# socket Home Assistant gives the app, which needs no token; or, on a
# Supervisor from before it, over TCP with the token, which goes down the
# connection and is in no command's arguments.
ask() {
	if [ -S "${SUPERVISOR_SOCKET:-}" ]; then
		curl -sS -m 5 --unix-socket "$SUPERVISOR_SOCKET" "http://supervisor$1" 2>/dev/null
		return
	fi
	[ -n "${SUPERVISOR_TOKEN:-}" ] || return 1
	printf 'GET %s HTTP/1.0\r\nHost: supervisor\r\nAuthorization: Bearer %s\r\nAccept: application/json\r\n\r\n' "$1" "$SUPERVISOR_TOKEN" |
		nc -w 5 "${supervisor%:*}" "${supervisor##*:}" 2>/dev/null | tr -d '\r' | sed '1,/^$/d'
}

# The address access points are told: the option, else this host's own, on
# its first connected network. The port is the one Home Assistant
# publishes the manager's on, where that is not 8443.
address=$(opt address)
if [ -z "$address" ]; then
	address=$(ask /network/info | jq -r '
		[.data.interfaces[]? | select(.connected == true and (.primary // false))] as $primary
		| [.data.interfaces[]? | select(.connected == true)] as $connected
		| (($primary + $connected)[0].ipv4.address[0] // "") | split("/")[0]' 2>/dev/null) || address=
	[ -n "$address" ] ||
		die "this host's address could not be read from Home Assistant. Set \"Address for access points\" in the app's Configuration to the address your access points reach Home Assistant at"
	say "no address is set: access points are told this host's own, $address. Give Home Assistant a fixed address, for access points keep it"
fi
case $address in
*]:* | *]) ;;
*:*:*) address="[$address]" ;;
esac
case $address in
*]:* | [!\[]*:*) ;;
*)
	published=$(ask /addons/self/info | jq -r --arg p "$port/tcp" '.data.network[$p] // "" | tostring' 2>/dev/null) || published=
	case $published in
	'' | "$port") ;;
	null) say "the manager's port is switched off in the app's Network settings: access points cannot reach it" ;;
	*[!0-9]*) ;;
	*) address=$address:$published ;;
	esac
	;;
esac
export AEOLUS_ADVERTISE="$address"
# The sidebar (0464): Home Assistant shows the manager's pages inside its
# own, through the Supervisor, which calls this port from its own address;
# no other address is answered. Everything that arrives there is a viewer,
# with no sign-in, and nothing is changed through it. AEOLUS_VIEWING_FROM
# is for trying it outside Home Assistant.
export AEOLUS_VIEWING=:8099
export AEOLUS_VIEWING_FROM="${AEOLUS_VIEWING_FROM:-172.30.32.2}"

# The networks new access points are looked for on (0474): this host's. The
# manager's own is Home Assistant's inner one, with the other apps on it and
# no access point. Where they cannot be read, New APs still takes an address
# or a network by hand.
networks=$(ask /network/info | jq -r '
	[.data.interfaces[]? | select(.connected == true) | .ipv4.address[]?] | join(",")' 2>/dev/null) || networks=
[ -z "$networks" ] || export AEOLUS_FIND_NETWORKS="$networks"
# The manager is not handed the Supervisor's token; its socket is root's
# alone.
unset SUPERVISOR_TOKEN HASSIO_TOKEN
# As a URL's: an address with no port is on the manager's own, 8443, not
# on a browser's 443.
case $address in
*]:* | [!\[]*:*) at=$address ;;
*) at=$address:$port ;;
esac

# first_start makes the Org, and takes away what it made where that fails.
first_start() {
	name=$(opt organization)
	admin=$(opt admin)
	[ -n "$name" ] || name=Home
	[ -n "$admin" ] || admin=admin
	# The Org's ID is its name in lower case letters, digits and hyphens.
	id=$(printf '%s' "$name" | tr 'A-Z' 'a-z' | sed 's/[^a-z0-9]\{1,\}/-/g; s/^-//; s/-$//')
	[ -n "$id" ] || id=home
	length=$(jq -r '.admin_password // "" | length' "$options")
	[ "$length" -ge 12 ] ||
		die "the first start makes your account: set \"Admin password\" in the app's Configuration, at least 12 characters, and start the app again"
	[ "$(opt admin_password)" != "$admin" ] || die "the admin's password cannot be the account's own name"
	if jq -j '.admin_password' "$options" | as aeolus init -db "$state/aeolus.db" -key "$etc/secret.key" \
		-mcp-token "$etc/mcp.token" -org "$id" -org-name "$name" -admin "$admin" -password-stdin >&2; then
		say "the Org \"$name\" is made, and its admin $admin. Sign in with the password of the app's Configuration, then change it in Aeolus: the one in the Configuration is not read again"
		return
	fi
	rm -f "$state/aeolus.db" "$state/aeolus.db-wal" "$state/aeolus.db-shm"
	die "the Org was not made"
}

[ -f "$state/aeolus.db" ] || first_start

say "access points are told to reach the manager at https://$at"

# The line an access point is joined with, as the installer prints it
# elsewhere. On the first start the manager makes its certificate as it
# comes up, so the line waits for it, apart from the manager: Home
# Assistant's init takes the waiter in when it is done.
join() {
	fp=$(as aeolus fingerprint -cert "$etc/tls.crt" 2>/dev/null) || return 0
	say "to add an OpenWrt access point, 24.10 or later, run this on it as root:"
	say "  wget -qO- --no-check-certificate https://$at/install | sh -s -- -f $fp"
}
if [ -s "$etc/tls.crt" ]; then
	join
else
	(
		(
			n=0
			until [ -s "$etc/tls.crt" ] || [ "$n" -ge 60 ]; do
				sleep 1
				n=$((n + 1))
			done
			sleep 1
			join
		) &
	)
fi
set -- aeolus serve -db "$state/aeolus.db" -key "$etc/secret.key" -cert "$etc/tls.crt" -tls-key "$etc/tls.key"
if [ "$(id -u)" = 0 ]; then
	exec su -s /bin/sh -- aeolus -c 'exec "$@"' sh "$@"
fi
exec "$@"
