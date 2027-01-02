#!/bin/sh
# Takes an image of the Aeolus manager (0456) through its life, on this
# host, with Docker or podman, and says what held:
#
#	sh deploy/container/check.sh [options] <image> [<next image>]
#
#	--runtime <docker|podman>  which runs it; else whichever is here
#	--port <n>                 the loopback port it is published on; else 18443
#	--platform <os/arch>       run the image as another architecture's, where
#	                           the host can (qemu, binfmt)
#	--keep                     leave the container and its volumes behind
#
# It checks the refusals of a first start with too little, a first start,
# signing in, the address APs are given, a clean stop, a restart, a start
# with another Org named, a kill, a backup put back in place and on a new
# volume, and, with a next image, moving to it and back. After each it
# checks that the manager is who it was: the same secret key, the same
# certificate and key, the same Org.
#
# Everything is on 127.0.0.1, in a container and volumes named for this
# run, and taken away at the end. The admin's password is made here, kept
# in a directory no one else reads, and never printed. It needs curl,
# openssl and jq.
set -eu

rt= port=18443 platform= keep= image= next=
while [ $# -gt 0 ]; do
	case $1 in
	--runtime | --port | --platform)
		[ $# -ge 2 ] || { echo "aeolus-check: $1 needs a value" >&2; exit 2; }
		case $1 in
		--runtime) rt=$2 ;;
		--port) port=$2 ;;
		--platform) platform=$2 ;;
		esac
		shift 2
		;;
	--keep) keep=1; shift ;;
	-*) echo "aeolus-check: no option $1: the options are at the top of deploy/container/check.sh" >&2; exit 2 ;;
	*)
		if [ -z "$image" ]; then image=$1; elif [ -z "$next" ]; then next=$1; else
			echo "aeolus-check: an image, and one to move to: no more" >&2; exit 2
		fi
		shift
		;;
	esac
done
[ -n "$image" ] || { echo "aeolus-check: name the image: sh deploy/container/check.sh <image>" >&2; exit 2; }
if [ -z "$rt" ]; then
	for c in docker podman; do
		command -v "$c" >/dev/null 2>&1 && rt=$c && break
	done
fi
[ -n "$rt" ] && command -v "$rt" >/dev/null 2>&1 || { echo "aeolus-check: no Docker or podman here" >&2; exit 2; }
for c in curl openssl jq; do
	command -v "$c" >/dev/null 2>&1 || { echo "aeolus-check: it needs $c" >&2; exit 2; }
done

run=aeolus-check-$$
name=$run vol=$run-state vol2=$run-moved
url=https://127.0.0.1:$port
work=$(mktemp -d)
chmod 0700 "$work"
passed=0

say() { echo "aeolus-check: $*"; }
ok() { passed=$((passed + 1)); echo "  ok    $*"; }
die() {
	echo "  FAILED  $*" >&2
	if $rt container exists "$name" 2>/dev/null || $rt inspect "$name" >/dev/null 2>&1; then
		echo "  the manager's last lines:" >&2
		$rt logs --tail 15 "$name" 2>&1 | sed 's/^/    /' >&2 || true
	fi
	exit 1
}
tidy() {
	if [ -z "$keep" ]; then
		$rt rm -f "$name" >/dev/null 2>&1 || true
		$rt volume rm -f "$vol" "$vol2" >/dev/null 2>&1 || true
	else
		say "kept: the container $name, the volumes $vol and $vol2"
	fi
	rm -rf "$work"
}
trap tidy EXIT

# plat is the platform, where one is named.
plat() { [ -z "$platform" ] || printf '%s\n' "--platform=$platform"; }

# The password, 24 characters, in a file the container's user reads: the
# file is for all to read, the directory it is in for this user alone.
(umask 077 && head -c 18 /dev/urandom | base64 | tr -d '\n' >"$work/admin.pw" && echo >>"$work/admin.pw")
chmod 0644 "$work/admin.pw"
jq -n --rawfile p "$work/admin.pw" '{account: "check", password: ($p | rtrimstr("\n"))}' >"$work/signin.json"
jq -n '{account: "check", password: "not the password, by design"}' >"$work/wrong.json"
chmod 0600 "$work/signin.json"

# start runs the manager from an image on a volume, with the environment
# given after them.
start() {
	_image=$1 _vol=$2
	shift 2
	# shellcheck disable=SC2046
	$rt run -d --name "$name" $(plat) -p "127.0.0.1:$port:8443" -v "$_vol:/var/lib/aeolus" \
		-v "$work/admin.pw:/run/secrets/admin.pw:ro" "$@" "$_image" >/dev/null
}
first_env="-e AEOLUS_ORG=check-org -e AEOLUS_ORG_NAME=Check -e AEOLUS_ADMIN=check -e AEOLUS_ADMIN_PASSWORD_FILE=/run/secrets/admin.pw -e AEOLUS_ADVERTISE=127.0.0.1:$port"

# pin fetches the certificate the manager serves, and says its SHA-256. No
# request here goes unchecked: each is made against the certificate
# fetched, by name, as an AP's are.
pin() {
	openssl s_client -connect "127.0.0.1:$port" </dev/null 2>/dev/null | openssl x509 -outform PEM >"$work/served.crt" 2>/dev/null || return 1
	openssl x509 -in "$work/served.crt" -noout -fingerprint -sha256 | sed 's/.*=//' | tr -d ':' | tr 'A-F' 'a-f'
}
get() { curl -fsS --max-time 10 --cacert "$work/served.crt" "$@"; }

# up waits for the manager to answer, at most the seconds given.
up() {
	_n=0
	while [ "$_n" -lt "$1" ]; do
		if pin >/dev/null 2>&1 && get "$url/healthz" >/dev/null 2>&1; then return 0; fi
		[ "$($rt inspect -f '{{.State.Running}}' "$name" 2>/dev/null)" = true ] || return 1
		sleep 1
		_n=$((_n + 1))
	done
	return 1
}

# who is the manager's identity: what it keeps that APs and accounts hold
# it by, hashed in the container, and never read out of it.
who() {
	$rt exec "$name" sh -c 'cd /var/lib/aeolus/etc && sha256sum secret.key tls.crt tls.key' | cut -d' ' -f1 | tr '\n' ' '
}
seq() { get "$url/healthz" | jq -r .seq; }
signin() {
	rm -f "$work/jar"
	curl -sS --max-time 10 --cacert "$work/served.crt" -c "$work/jar" -o "$work/answer" -w '%{http_code}' \
		-H 'Content-Type: application/json' --data "@$1" "$url/v1/session"
}
as() { get -b "$work/jar" -H 'X-Aeolus-Session: 1' "$@"; }
same() {
	[ "$(who)" = "$identity" ] || die "$1: the secret key or the certificate is not what it was"
	[ "$(pin)" = "$served" ] || die "$1: the certificate served is another"
	[ "$(signin "$work/signin.json")" = 200 ] || die "$1: the admin no longer signs in"
	[ "$(as "$url/v1/whoami" | jq -r .account)" = check ] || die "$1: signed in, but not as the admin"
	ok "$1: the same key and certificate, and the admin signs in"
}
stop() {
	_t0=$(date +%s)
	$rt stop -t 30 "$name" >/dev/null
	_took=$(($(date +%s) - _t0))
	_code=$($rt inspect -f '{{.State.ExitCode}}' "$name")
	[ "$_code" = 0 ] || die "$1: stopped with exit $_code, not 0"
	[ "$_took" -lt 25 ] || die "$1: took ${_took}s to stop: it was killed, not stopped"
}

say "$image with $rt ($($rt --version)), on $url"

# 1. A first start with too little is refused, and makes nothing.
# shellcheck disable=SC2046
if out=$($rt run --rm $(plat) "$image" 2>&1); then die "a first start with no Org named ran"; fi
echo "$out" | grep -q 'AEOLUS_ORG' || die "a first start with no Org named did not say what to set: $out"
ok "a first start with no Org named is refused, and says what to set"
# shellcheck disable=SC2046
if out=$($rt run --rm $(plat) -e AEOLUS_ORG=check-org -e AEOLUS_ADMIN=check "$image" 2>&1); then die "a first start with no address ran"; fi
echo "$out" | grep -q 'AEOLUS_ADVERTISE' || die "a first start with no address did not say what to set: $out"
ok "a first start with no address for the certificate is refused"

# 2. The first start: the Org, the admin, the certificate.
$rt volume create "$vol" >/dev/null
# shellcheck disable=SC2086
start "$image" "$vol" $first_env
up 60 || die "the first start did not come up in 60 s"
version=$($rt exec "$name" aeolus version)
ok "the first start came up: $version"
[ "$($rt exec "$name" id -u)" = 10001 ] || die "the manager does not run as its own user, uid 10001"
ok "it runs as uid 10001, not root"
served=$(pin)
told=$($rt exec "$name" aeolus fingerprint | tr -d ':' | tr 'A-F' 'a-f')
[ "$served" = "$told" ] || die "the certificate served ($served) is not the one aeolus fingerprint names ($told)"
ok "the certificate served is the one 'aeolus fingerprint' names"
identity=$(who)

# 3. Signing in, and what a wrong password gets.
[ "$(signin "$work/wrong.json")" = 401 ] || die "a wrong password was not refused 401"
[ "$(signin "$work/signin.json")" = 200 ] || die "the admin's password was refused: $(cat "$work/answer")"
[ "$(as "$url/v1/whoami" | jq -r .account)" = check ] || die "signed in, but not as the admin"
ok "the admin signs in with the password; a wrong one is refused"
pw=$(head -n1 "$work/admin.pw")
if $rt logs "$name" 2>&1 | grep -qF -- "$pw"; then die "the admin's password is in the log"; fi
if $rt inspect "$name" | grep -qF -- "$pw"; then die "the admin's password is in the container's settings"; fi
unset pw
ok "the password is in neither the log nor the container's settings"

# 4. The address APs are given, and that the certificate holds it.
get "$url/install" | grep -q "https://127.0.0.1:$port" || die "/install does not name the advertised address"
$rt exec "$name" aeolus fingerprint -covers 127.0.0.1 >/dev/null || die "the certificate does not name the advertised address"
ok "/install names the advertised address, and the certificate holds it"

# 5. A clean stop, and a start again.
before=$(seq)
stop "a stop"
ok "stopped by SIGTERM: exit 0"
$rt start "$name" >/dev/null
up 60 || die "it did not come up again"
same "after a restart"
[ "$(seq)" = "$before" ] || die "after a restart the change log is at $(seq), not $before"

# 6. A new container on the volume, told of another Org: none is made.
stop "a stop"
$rt rm "$name" >/dev/null
start "$image" "$vol" -e AEOLUS_ORG=another -e AEOLUS_ADMIN=someone -e AEOLUS_ADMIN_PASSWORD_FILE=/run/secrets/admin.pw -e "AEOLUS_ADVERTISE=127.0.0.1:$port"
up 60 || die "a new container on the volume did not come up"
same "a new container on the volume, another Org named"
[ "$(seq)" = "$before" ] || die "naming another Org changed the change log: $(seq), not $before"
[ "$(as "$url/v1/tree?tree=locations" 2>/dev/null | jq -r '.. | objects | select(.id? == "another") | .id' | head -n1)" = "" ] || die "a second Org was made"
ok "naming another Org on a volume that has one makes nothing"

# 7. Killed, not stopped.
$rt kill -s KILL "$name" >/dev/null
sleep 1
$rt start "$name" >/dev/null
up 60 || die "it did not come up after being killed"
same "after being killed"

# 8. A backup, a change after it, and the backup put back in place.
backup=$(as -X POST -H 'Content-Type: application/json' --data '{}' "$url/v1/backups" | jq -r .name)
[ -n "$backup" ] && [ "$backup" != null ] || die "no backup was made"
at_backup=$(seq)
as -X POST -H 'Content-Type: application/json' --data '{"reason":"aeolus-check: a change after the backup"}' "$url/v1/tokens" >/dev/null
[ "$(seq)" -gt "$at_backup" ] || die "a change after the backup did not move the change log"
ok "a backup made ($backup), and a change after it"
stop "a stop"
# shellcheck disable=SC2046
$rt run --rm $(plat) -v "$vol:/var/lib/aeolus" "$image" aeolus restore -from "/var/lib/aeolus/backups/$backup" -force >"$work/restore.out" 2>&1 ||
	die "the backup was not put back: $(cat "$work/restore.out")"
$rt start "$name" >/dev/null
up 60 || die "it did not come up on the backup put back"
same "the backup put back in place"
[ "$(seq)" = "$at_backup" ] || die "the change log is at $(seq), not the backup's $at_backup"
ok "the change log is where the backup left it"

# 9. The backup on a new volume, as on another host: no Org named at all.
stop "a stop"
$rt volume create "$vol2" >/dev/null
# shellcheck disable=SC2046
$rt run --rm $(plat) -v "$vol:/from:ro" -v "$vol2:/var/lib/aeolus" "$image" \
	sh -c "mkdir -p /var/lib/aeolus/etc && aeolus restore -from /from/backups/$backup" >"$work/restore.out" 2>&1 ||
	die "the backup was not put back on a new volume: $(cat "$work/restore.out")"
$rt rm "$name" >/dev/null
start "$image" "$vol2" -e "AEOLUS_ADVERTISE=127.0.0.1:$port"
up 60 || die "it did not come up on the new volume"
same "the backup on a new volume"
[ "$(seq)" = "$at_backup" ] || die "on the new volume the change log is at $(seq), not $at_backup"

# 10. The next image on the first volume, and back.
if [ -n "$next" ]; then
	# One with the records, as the guide says to make before a move: one
	# without leaves the next release's in place, which a release before
	# v0.459.0 does not start on.
	# It is made after the answer, so it is waited for.
	as -X POST -H 'Content-Type: application/json' --data '{"records":true}' "$url/v1/backups" >/dev/null || die "a backup with the records was refused"
	before='' _n=0
	while [ -z "$before" ] && [ "$_n" -lt 60 ]; do
		sleep 1
		_n=$((_n + 1))
		before=$(as "$url/v1/backups" | jq -r 'if .making then empty else [.backups[] | select(.records)][0].name // empty end')
	done
	[ -n "$before" ] || die "no backup with the records was made"
	stop "a stop"
	$rt rm "$name" >/dev/null
	start "$next" "$vol" -e "AEOLUS_ADVERTISE=127.0.0.1:$port"
	up 90 || die "the next image did not come up on the volume"
	newer=$($rt exec "$name" aeolus version)
	[ "$newer" != "$version" ] || die "the next image is the same release, $version"
	same "moved to $newer"
	[ "$(seq)" -ge "$at_backup" ] || die "the next image lost changes: $(seq), under $at_backup"
	stop "a stop"
	$rt rm "$name" >/dev/null
	start "$image" "$vol" -e "AEOLUS_ADVERTISE=127.0.0.1:$port"
	if up 60; then
		same "back on $version, on what $newer left"
		say "note: $version started on what $newer left. A release that changes what the manager keeps will not let it: then the backup made before the move is put back"
	else
		say "note: $version does not start on what $newer left:"
		$rt logs --tail 5 "$name" 2>&1 | sed 's/^/    /'
		$rt rm -f "$name" >/dev/null
		# shellcheck disable=SC2046
		$rt run --rm $(plat) -v "$vol:/var/lib/aeolus" "$image" aeolus restore -from "/var/lib/aeolus/backups/$before" -force >"$work/restore.out" 2>&1 ||
			die "back on $version the backup was not put back: $(cat "$work/restore.out")"
		start "$image" "$vol" -e "AEOLUS_ADVERTISE=127.0.0.1:$port"
		up 60 || die "back on $version, with its backup put back, it did not come up"
		same "back on $version, with the backup made before the move"
	fi
fi

say "$passed checks passed"
