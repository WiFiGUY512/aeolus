#!/bin/sh
# Builds the Home Assistant app of deploy/homeassistant/make.sh and starts
# it as Home Assistant would, WITHOUT Home Assistant: a volume as /data
# with an options.json in it, root's, and a made-up Supervisor where its
# answers are read. It shows that run.sh does what it says. It does not
# show that the app installs or runs on Home Assistant: that takes one.
#
#	sh deploy/homeassistant/check.sh [options] <the aeolus/ directory make.sh made>
#
#	--runtime <docker|podman>  which runs it; else whichever is here
#	--port <n>                 the loopback port; else 18444
#	--arch <amd64|aarch64>     the app's architecture; else this host's.
#	                           Another's runs emulated, where the host can
#	--keep                     leave the container, volumes and image behind
#
# It needs curl, openssl and jq.
set -eu

rt= port=18444 keep= app= arch=
while [ $# -gt 0 ]; do
	case $1 in
	--runtime | --port | --arch)
		[ $# -ge 2 ] || { echo "aeolus-app-check: $1 needs a value" >&2; exit 2; }
		case $1 in
		--runtime) rt=$2 ;;
		--port) port=$2 ;;
		--arch) arch=$2 ;;
		esac
		shift 2
		;;
	--keep) keep=1; shift ;;
	-*) echo "aeolus-app-check: no option $1" >&2; exit 2 ;;
	*) app=$1; shift ;;
	esac
done
[ -n "$app" ] && [ -f "$app/config.yaml" ] && [ -f "$app/Dockerfile" ] || { echo "aeolus-app-check: name the aeolus/ directory make.sh made" >&2; exit 2; }
if [ -z "$rt" ]; then
	for c in docker podman; do
		command -v "$c" >/dev/null 2>&1 && rt=$c && break
	done
fi
[ -n "$rt" ] && command -v "$rt" >/dev/null 2>&1 || { echo "aeolus-app-check: no Docker or podman here" >&2; exit 2; }
for c in curl openssl jq; do
	command -v "$c" >/dev/null 2>&1 || { echo "aeolus-app-check: it needs $c" >&2; exit 2; }
done
case ${arch:-$(uname -m)} in
x86_64 | amd64) arch=amd64 platform=linux/amd64 ;;
aarch64 | arm64) arch=aarch64 platform=linux/arm64 ;;
*) echo "aeolus-app-check: no app for ${arch:-$(uname -m)}" >&2; exit 2 ;;
esac

run=aeolus-app-check-$$
name=$run vol=$run-data vol2=$run-restored image=localhost/$run:check
url=https://127.0.0.1:$port
work=$(mktemp -d)
chmod 0700 "$work"
passed=0

say() { echo "aeolus-app-check: $*"; }
ok() { passed=$((passed + 1)); echo "  ok    $*"; }
die() {
	echo "  FAILED  $*" >&2
	if $rt inspect "$name" >/dev/null 2>&1; then
		echo "  the app's last lines:" >&2
		$rt logs --tail 15 "$name" 2>&1 | sed 's/^/    /' >&2 || true
	fi
	exit 1
}
tidy() {
	if [ -z "$keep" ]; then
		$rt rm -f "$name" >/dev/null 2>&1 || true
		$rt volume rm -f "$vol" "$vol2" >/dev/null 2>&1 || true
		$rt rmi -f "$image" >/dev/null 2>&1 || true
	fi
	rm -rf "$work"
}
trap tidy EXIT

version=$(sed -n 's/^version: "\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$app/config.yaml")
say "the app $version for $arch, with $rt ($($rt --version)), not on Home Assistant"
# The platform is named: a base image last pulled for another architecture
# is otherwise the one built on.
$rt build -q --platform "$platform" --build-arg "BUILD_ARCH=$arch" --build-arg "BUILD_VERSION=$version" -t "$image" "$app" >/dev/null || die "the app's image was not built"
[ "$($rt inspect -f '{{index .Config.Labels "io.hass.type"}} {{index .Config.Labels "io.hass.arch"}} {{index .Config.Labels "io.hass.version"}}' "$image")" = "app $arch $version" ] ||
	die "the image does not carry Home Assistant's labels"
[ "$($rt inspect -f '{{len .Config.Volumes}}' "$image" 2>/dev/null || echo 0)" = 0 ] || die "the image declares a volume: Home Assistant would keep it outside /data"
ok "the image is built, with Home Assistant's labels and no volume of its own"
case $arch in amd64) machine=x86_64 ;; *) machine=aarch64 ;; esac
[ "$($rt run --platform "$platform" --rm --entrypoint uname "$image" -m)" = "$machine" ] || die "the app's image does not run as $machine here"
[ "$machine" = "$(uname -m)" ] && ok "it runs as $machine, this host's own" || ok "it runs as $machine, EMULATED on $(uname -m): not a run on $machine hardware"

# Two passwords, made here and never printed.
pass() { head -c 18 /dev/urandom | base64 | tr -d '\n/+='; }
(umask 077 && pass >"$work/pw1" && pass >"$work/pw2")

# options writes /data/options.json in a volume, root's and for root alone,
# as the Supervisor does, from a jq program over the two passwords.
options() {
	_vol=$1
	(umask 077 && jq -n --rawfile p1 "$work/pw1" --rawfile p2 "$work/pw2" "$2" >"$work/options.json")
	$rt run --platform "$platform" --rm -i -v "$_vol:/data" --entrypoint sh "$image" -c 'umask 077 && cat >/data/options.json && chown 0:0 /data/options.json' <"$work/options.json"
	rm -f "$work/options.json"
}
start() {
	_vol=$1
	shift
	$rt run --platform "$platform" -d --name "$name" -p "127.0.0.1:$port:8443" -v "$_vol:/data" "$@" "$image" >/dev/null
}
pin() {
	openssl s_client -connect "127.0.0.1:$port" </dev/null 2>/dev/null | openssl x509 -outform PEM >"$work/served.crt" 2>/dev/null || return 1
	openssl x509 -in "$work/served.crt" -noout -fingerprint -sha256 | sed 's/.*=//' | tr -d ':' | tr 'A-F' 'a-f'
}
get() { curl -fsS --max-time 10 --cacert "$work/served.crt" "$@"; }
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
who() { $rt exec "$name" sh -c 'cd /data/aeolus/etc && sha256sum secret.key tls.crt tls.key' | cut -d' ' -f1 | tr '\n' ' '; }
seq() { get "$url/healthz" | jq -r .seq; }
# signin tries an account with one of the passwords; says the HTTP status.
signin() {
	(umask 077 && jq -n --arg a "$1" --rawfile p "$work/$2" '{account: $a, password: $p}' >"$work/signin.json")
	rm -f "$work/jar"
	curl -sS --max-time 10 --cacert "$work/served.crt" -c "$work/jar" -o /dev/null -w '%{http_code}' \
		-H 'Content-Type: application/json' --data "@$work/signin.json" "$url/v1/session"
	rm -f "$work/signin.json"
}
refused() {
	_vol=$1 _want=$2
	shift 2
	if out=$($rt run --platform "$platform" --rm -v "$_vol:/data" "$@" "$image" 2>&1); then
		echo "  it ran, and said: $out" >&2
		return 1
	fi
	echo "$out" | grep -q "$_want" && return 0
	echo "  it said: $out" >&2
	return 1
}

# 1. A first start with no password, and with a short one, is refused.
$rt volume create "$vol" >/dev/null
options "$vol" '{organization: "Check House", admin: "griff", admin_password: null, address: "127.0.0.1:'"$port"'"}'
refused "$vol" 'Admin password' || die "a first start with no password was not refused, or did not say what to set"
options "$vol" '{organization: "Check House", admin: "griff", admin_password: "short", address: "127.0.0.1:'"$port"'"}'
refused "$vol" 'Admin password' || die "a first start with a short password was not refused"
[ "$($rt run --platform "$platform" --rm -v "$vol:/data" --entrypoint sh "$image" -c 'ls /data/aeolus/aeolus.db 2>/dev/null | wc -l')" = 0 ] || die "a refused first start left a database"
ok "a first start with no password, or a short one, is refused and makes nothing"

# 2. With no address and no Supervisor to ask, it is refused too.
options "$vol" '{organization: "Check House", admin: "griff", admin_password: $p1, address: null}'
refused "$vol" 'Address for access points' || die "a start with no address to give was not refused"
ok "with no address set and none to be read, it is refused and says what to set"

# 3. The first start.
options "$vol" '{organization: "Check House", admin: "griff", admin_password: $p1, address: "127.0.0.1:'"$port"'"}'
start "$vol"
up 60 || die "the first start did not come up"
ok "the first start came up: $($rt exec "$name" aeolus version)"
[ "$($rt exec "$name" sed -n 's/^Uid:[[:space:]]*\([0-9]*\).*/\1/p' /proc/1/status)" = 10001 ] || die "the manager runs as another user than its own, uid 10001"
# Emulated, the first process's command line starts with the emulator's
# own name, and the manager's path follows it.
case " $($rt exec "$name" sh -c 'cat /proc/1/cmdline | tr "\0" " "')" in
" aeolus serve "* | " /usr/bin/qemu-"*"/aeolus serve "*) ;;
*) die "the container's first process is not the manager" ;;
esac
ok "the manager is the container's first process, as uid 10001, not root"
[ "$($rt exec "$name" stat -c '%u:%g %a' /data/options.json)" = "0:0 600" ] || die "the options are no longer root's alone"
if $rt exec "$name" su -s /bin/sh aeolus -c 'cat /data/options.json' >/dev/null 2>&1; then die "the manager's user can read the options, and the password in them"; fi
[ "$($rt exec "$name" stat -c '%u:%g %a' /data/aeolus)" = "10001:10001 700" ] || die "/data/aeolus is not the manager's alone"
ok "the options stay root's alone; the manager's state is its own, in /data/aeolus"
served=$(pin)
[ "$served" = "$($rt exec "$name" aeolus fingerprint | tr -d ':' | tr 'A-F' 'a-f')" ] || die "aeolus fingerprint, by its default paths, does not name the certificate served"
identity=$(who)
[ "$(signin griff pw1)" = 200 ] || die "the admin does not sign in with the password of the options"
[ "$(signin griff pw2)" = 401 ] || die "a wrong password was not refused"
get "$url/install" | grep -q "https://127.0.0.1:$port" || die "/install does not name the address of the options"
ok "the admin signs in with the options' password; /install names the options' address"
sleep 3
line=$($rt logs "$name" 2>&1 | grep -F "https://127.0.0.1:$port/install | sh -s -- -f " | tail -n1)
[ -n "$line" ] || die "the log does not say how to add an access point"
[ "$(echo "${line##* -f }" | tr -d ':' | tr 'A-F' 'a-f')" = "$served" ] || die "the line to add an access point names another certificate than the one served"
ok "the log says the line to add an access point, with the certificate's own fingerprint"
if $rt logs "$name" 2>&1 | grep -qF -f "$work/pw1"; then die "the password is in the log"; fi
if $rt inspect "$name" | grep -qF -f "$work/pw1"; then die "the password is in the container's settings"; fi
# Read as the manager's own user: root in a container may not read it.
$rt exec "$name" su -s /bin/sh -- aeolus -c 'cat /proc/1/environ /proc/1/cmdline' | tr '\0' '\n' >"$work/process" || die "the manager's environment could not be read"
grep -q '^AEOLUS_ADVERTISE=' "$work/process" || die "the manager's environment was not read"
if grep -qF -f "$work/pw1" "$work/process"; then die "the password is in the manager's environment or arguments"; fi
rm -f "$work/process"
ok "the password is in no log, setting, argument or environment"
before=$(seq)

# 4. The options changed: another Org, another admin, another password.
$rt stop -t 30 "$name" >/dev/null
[ "$($rt inspect -f '{{.State.ExitCode}}' "$name")" = 0 ] || die "stopped with exit $($rt inspect -f '{{.State.ExitCode}}' "$name"), not 0"
$rt rm "$name" >/dev/null
options "$vol" '{organization: "Another", admin: "someone", admin_password: $p2, address: "127.0.0.1:'"$port"'"}'
start "$vol"
up 60 || die "it did not come up with the options changed"
[ "$(who)" = "$identity" ] && [ "$(pin)" = "$served" ] || die "changed options changed the key or the certificate"
[ "$(seq)" = "$before" ] || die "changed options changed the change log"
[ "$(signin griff pw1)" = 200 ] || die "the admin no longer signs in after the options changed"
[ "$(signin someone pw2)" = 401 ] || die "changed options made a second admin"
ok "another Org, admin and password in the options change nothing: one Org, the same key and certificate"

# 5. An address with no port: the line to add an access point names the
#    manager's own port, not a browser's 443.
$rt stop -t 30 "$name" >/dev/null
$rt rm "$name" >/dev/null
options "$vol" '{organization: "Check House", admin: "griff", admin_password: $p2, address: "127.0.0.1"}'
start "$vol"
up 60 || die "it did not come up with an address that has no port"
[ "$(who)" = "$identity" ] && [ "$(signin griff pw1)" = 200 ] || die "an address with no port changed the manager"
sleep 2
$rt logs "$name" 2>&1 | grep -qF "https://127.0.0.1:8443/install | sh -s -- -f " || die "with no port in the address, the line to add an access point does not name port 8443"
ok "an address with no port is said with the manager's port, 8443"

# 6. /data copied at rest to a new volume, as a cold backup put back on a
#    replacement host is. Home Assistant's restore (Supervisor 2026.12.4)
#    keeps each file's owner and gives every file mode 0644: so does this.
$rt stop -t 30 "$name" >/dev/null
$rt rm "$name" >/dev/null
$rt volume create "$vol2" >/dev/null
$rt run --platform "$platform" --rm -v "$vol:/from:ro" -v "$vol2:/data" --entrypoint sh "$image" -c 'cd /from && tar -cf - . | tar -xpf - -C /data && find /data/aeolus -type f -exec chmod 0644 {} + && find /data/aeolus -type d -exec chmod 0700 {} +' || die "/data was not copied"
start "$vol2"
up 60 || die "it did not come up on the copy of /data, its files readable by all as a restore leaves them"
[ "$($rt exec "$name" stat -c %a /data/aeolus/etc/secret.key /data/aeolus/ssh/manager_ed25519 | tr '\n' ' ')" = "600 600 " ] ||
	die "after a restore the secret key or the SSH key is still readable by others"
[ "$(who)" = "$identity" ] && [ "$(pin)" = "$served" ] && [ "$(seq)" = "$before" ] && [ "$(signin griff pw1)" = 200 ] ||
	die "on a copy of /data the manager is not who it was"
ok "on a copy of /data made at rest, its modes lost as a restore loses them, it is the same manager and its keys are private again (a made-up restore, not Home Assistant's)"
$rt rm -f "$name" >/dev/null

# 7. No address set: a made-up Supervisor says this host's, and the port
#    the manager is published on.
$rt volume rm -f "$vol" >/dev/null
$rt volume create "$vol" >/dev/null
options "$vol" '{organization: "Check House", admin: "griff", admin_password: $p1, address: null}'
cat >"$work/supervisor.sh" <<'EOF'
#!/bin/sh
# A made-up Supervisor: two answers, to the token it gave alone.
read -r _ path _
auth=
while read -r line; do
	line=$(printf '%s' "$line" | tr -d '\r')
	[ -n "$line" ] || break
	case $line in Authorization:*) auth=${line#Authorization: } ;; esac
done
if [ "$auth" != "Bearer made-up-token" ]; then
	printf 'HTTP/1.0 401 Unauthorized\r\n\r\n'
	exit
fi
case $path in
/network/info) body='{"result":"ok","data":{"interfaces":[{"interface":"lo0","connected":false,"primary":false,"ipv4":{"address":["198.51.100.9/24"]}},{"interface":"end0","connected":true,"primary":true,"ipv4":{"address":["127.0.0.1/8"]}},{"interface":"wlan0","connected":true,"primary":false,"ipv4":{"address":["192.168.77.5/24"]}}]}}' ;;
/addons/self/info) body='{"result":"ok","data":{"network":{"8443/tcp":PORT}}}' ;;
*) body='{"result":"error"}' ;;
esac
printf 'HTTP/1.0 200 OK\r\nContent-Type: application/json\r\n\r\n%s' "$body"
EOF
sed -i "s/PORT/$port/" "$work/supervisor.sh"
chmod 0755 "$work/supervisor.sh"
# -lk keeps it listening: the app asks a few times, one straight after the
# other, and a listener started again for each is closed in between.
$rt run --platform "$platform" -d --name "$name" -p "127.0.0.1:$port:8443" -v "$vol:/data" -v "$work/supervisor.sh:/supervisor.sh:ro" \
	-e SUPERVISOR_TOKEN=made-up-token -e AEOLUS_SUPERVISOR=127.0.0.1:8098 --entrypoint sh "$image" \
	-c 'nc -lk -p 8098 -e /supervisor.sh & exec /usr/local/bin/aeolus-homeassistant' >/dev/null ||
	die "the app did not start beside a made-up Supervisor"
up 60 || die "it did not come up with its address read from a made-up Supervisor"
$rt logs "$name" 2>&1 | grep -q "reach the manager at https://127.0.0.1:$port\$" || die "it did not take the address and the port a made-up Supervisor gave"
get "$url/install" | grep -q "https://127.0.0.1:$port" || die "/install does not name the address read"
ok "with no address set it takes this host's, and the published port, from a made-up Supervisor"
$rt exec "$name" su -s /bin/sh -- aeolus -c 'cat /proc/1/environ' | tr '\0' '\n' >"$work/process" || die "the manager's environment could not be read"
grep -q '^AEOLUS_ADVERTISE=' "$work/process" || die "the manager's environment was not read"
if grep -q 'SUPERVISOR_TOKEN\|made-up-token' "$work/process"; then die "the manager was handed the Supervisor's token"; fi
grep -qx 'AEOLUS_FIND_NETWORKS=127.0.0.1/8,192.168.77.5/24' "$work/process" || die "the manager was not told this host's networks to look for access points on"
ok "it is told this host's connected networks, and no others, to look for access points on"
rm -f "$work/process"
ok "the manager is not handed the Supervisor's token"

# 8. The sidebar's port (0464). It answers the Supervisor's address alone:
#    not this container's own, which stands here for another app's on the
#    same network. Told to answer the container itself, in the Supervisor's
#    place, everything there is a viewer: no sign-in, nothing changed, no
#    installer.
seen() { $rt exec "$name" curl -sS --max-time 10 -o /dev/null -w '%{http_code}' "$@"; }
[ "$(seen http://127.0.0.1:8099/v1/whoami)" = 403 ] || die "the sidebar's port answers an address that is not the Supervisor's"
[ "$(seen http://127.0.0.1:8099/healthz)" = 403 ] || die "the sidebar's port says its health to an address that is not the Supervisor's"
ok "the sidebar's port refuses every address but the Supervisor's"
$rt rm -f "$name" >/dev/null
options "$vol" '{organization: "Check House", admin: "griff", admin_password: $p1, address: "127.0.0.1:'"$port"'"}'
start "$vol" -e AEOLUS_VIEWING_FROM=127.0.0.1
up 60 || die "it did not come up with the sidebar's port told to answer the container itself"
[ "$($rt exec "$name" curl -sS --max-time 10 http://127.0.0.1:8099/v1/whoami | jq -r '.account + " " + (.viewing.manage // "")')" = "(viewing) https://127.0.0.1:$port" ] ||
	die "on the sidebar's port the caller is not the viewer, or is not told where the manager's own pages are"
before=$(seq)
[ "$(seen -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:8099/v1/changes)" = 405 ] || die "a change was not refused on the sidebar's port"
[ "$(seen -X POST -H 'Content-Type: application/json' -d '{}' http://127.0.0.1:8099/v1/session)" = 405 ] || die "a sign-in was not refused on the sidebar's port"
[ "$(seen http://127.0.0.1:8099/install)" = 404 ] || die "the sidebar's port hands out the installer"
[ "$(seen http://127.0.0.1:8099/v1/accounts/griff)" = 404 ] || die "the sidebar's port shows an account"
$rt exec "$name" curl -sS --max-time 10 -H 'Accept: text/html' http://127.0.0.1:8099/ | grep -q 'src="ui/app.js"' || die "the sidebar's page does not name its files from beside itself"
[ "$(seq)" = "$before" ] || die "the change log moved by what was sent to the sidebar's port"
[ "$(signin griff pw1)" = 200 ] || die "the manager's own pages do not sign the admin in beside the sidebar's port"
ok "on the sidebar's port everything is a viewer: no sign-in, no change, no installer; the manager's own pages are as they were"

say "$passed checks passed: the adapter does what it says. None of this is a test on Home Assistant"
