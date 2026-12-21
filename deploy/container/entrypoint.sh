#!/bin/sh
# Runs the Aeolus manager in a container (0456): on the first start it makes
# the Org from the environment, then it serves. Everything it keeps is in
# AEOLUS_STATE, the volume, else /var/lib/aeolus: the databases, and in etc/
# the secret key and the certificate APs pin.
#
#	AEOLUS_ORG                  the Org, made on the first start
#	AEOLUS_ORG_NAME             its display name; else its ID
#	AEOLUS_ADMIN                its first admin, its super admin
#	AEOLUS_ADMIN_PASSWORD_FILE  a file whose first line is that admin's
#	                            password, such as a mounted secret; else an
#	                            API token is written to first-admin.token in
#	                            the volume, and never to the log
#	AEOLUS_ADVERTISE            the address APs reach the manager at, a name
#	                            or an IP with a port or not (8443) (0455)
#	AEOLUS_HOSTS                more names and addresses for its certificate
#
# and any of aeolus serve's other AEOLUS_ settings, as serve.env takes them.
# Arguments are aeolus serve's; one that is not a flag is a command run
# instead, such as "aeolus password -account <id>", with the manager stopped.
set -eu

case ${1:-} in
'' | -*) ;;
*) exec "$@" ;;
esac

state=${AEOLUS_STATE:-/var/lib/aeolus}
etc=$state/etc

say() {
	echo "aeolus-container: $*" >&2
}
die() {
	say "$*"
	exit 1
}

# first_start makes the Org, and takes away what it made where that fails:
# a token it made was never shown.
first_start() {
	[ -n "${AEOLUS_ORG:-}" ] && [ -n "${AEOLUS_ADMIN:-}" ] ||
		die "the first start makes the Org: set AEOLUS_ORG and AEOLUS_ADMIN, and AEOLUS_ADMIN_PASSWORD_FILE to a file that holds the admin's password"
	[ -f "$etc/tls.crt" ] || [ -n "${AEOLUS_ADVERTISE:-}${AEOLUS_HOSTS:-}" ] ||
		die "the first start makes the certificate APs pin: set AEOLUS_ADVERTISE to the address APs reach this manager at"
	set -- -db "$state/aeolus.db" -key "$etc/secret.key" -mcp-token "$etc/mcp.token" -org "$AEOLUS_ORG" -admin "$AEOLUS_ADMIN"
	[ -z "${AEOLUS_ORG_NAME:-}" ] || set -- "$@" -org-name "$AEOLUS_ORG_NAME"
	if [ -n "${AEOLUS_ADMIN_PASSWORD_FILE:-}" ]; then
		[ -r "$AEOLUS_ADMIN_PASSWORD_FILE" ] || die "AEOLUS_ADMIN_PASSWORD_FILE names $AEOLUS_ADMIN_PASSWORD_FILE, which cannot be read"
		aeolus init "$@" -password-stdin <"$AEOLUS_ADMIN_PASSWORD_FILE" >&2 && return
	elif (umask 077 && aeolus init "$@" -token >"$state/first-admin.token"); then
		say "the Org $AEOLUS_ORG is made: $AEOLUS_ADMIN's API token is in $state/first-admin.token, readable by this container's user alone. Sign in with it, set a password, and delete the file"
		return
	fi
	rm -f "$state/aeolus.db" "$state/aeolus.db-wal" "$state/aeolus.db-shm" "$state/first-admin.token"
	die "the Org was not made"
}

mkdir -p "$etc"
[ -f "$state/aeolus.db" ] || first_start
exec aeolus serve -db "$state/aeolus.db" -key "$etc/secret.key" -cert "$etc/tls.crt" -tls-key "$etc/tls.key" "$@"
