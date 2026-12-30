package agent

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// uci as far as aeolus-remove and aeolus-setup ask it, over the files of a
// config directory as uci writes them: show's lines, get (a list's values
// on one line, and by its exit whether there is one), del_list, and commit,
// which says it ran. set and the rest do nothing.
const fakeRemoveUci = `#!/bin/sh
dir=$ROOT/etc/config
while :; do case $1 in -c) dir=$2; shift 2 ;; -q) shift ;; *) break ;; esac; done
cmd=$1; shift
show() {
	[ -f "$dir/$1" ] || return 1
	awk -v p="$1" '
		function unq(s) { gsub(/\047/, "", s); return s }
		$1 == "config" { n[$2]++; s = (NF > 2 ? unq($3) : "@" $2 "[" (n[$2] - 1) "]"); print p "." s "=" $2; next }
		$1 == "option" || $1 == "list" { v = $0; sub(/^[ \t]*[a-z]+[ \t]+[^ \t]+[ \t]+/, "", v); print p "." s "." $2 "=" v }
	' "$dir/$1"
}
case $cmd in
show) show "$1" ;;
get)
	p=${1%%.*} rest=${1#*.}
	show "$p" | sed -n "s/^$p\.${rest%%.*}\.${rest#*.}=//p" | tr -d "'" | tr '\n' ' ' | sed 's/ $//' | grep . ;;
del_list)
	k=${1%%=*} v=${1#*=}
	p=${k%%.*}
	grep -v "list ${k##*.} '$v'" "$dir/$p" >"$dir/$p.new"
	mv "$dir/$p.new" "$dir/$p" ;;
set)
	k=${1%%=*} v=${1#*=}
	p=${k%%.*} rest=${k#*.}
	awk -v s="${rest%%.*}" -v o="${rest#*.}" -v v="$v" '
		function flush() { if (in_s && !done) { print "\toption " o " \047" v "\047"; done = 1 } }
		$1 == "config" { flush(); name = $3; gsub(/\047/, "", name); in_s = (name == s) }
		in_s && $1 == "option" && $2 == o { print "\toption " o " \047" v "\047"; done = 1; next }
		{ print }
		END { flush() }
	' "$dir/$p" >"$dir/$p.new"
	mv "$dir/$p.new" "$dir/$p" ;;
commit) echo "uci commit $*" >>$ROOT/calls ;;
esac
`

// netifd's radios as aeolus-remove asks for them: those that are up; or
// those on and not up, which are the ones in radios-down while the wireless
// config is the one from before the join.
const fakeRadios = `#!/bin/sh
case $2 in
*'!s[r].up'*) grep -q before-join $ROOT/etc/config/wireless 2>/dev/null && cat $ROOT/radios-down 2>/dev/null ;;
*) cat $ROOT/radios-up 2>/dev/null ;;
esac
exit 0
`

// The gateway answers, but where the test cut the wire for the settings
// from before the join.
const fakePing = `#!/bin/sh
[ -f $ROOT/cut ] && grep -q before-join $ROOT/etc/config/network && exit 1
exit 0
`

const fakeRemoveApk = `#!/bin/sh
case $1 in
info)
	[ "$2" = -e ] || { cat $ROOT/installed; exit 0; }
	grep -qx "$3" $ROOT/installed ;;
del)
	echo "apk del $2" >>$ROOT/calls
	grep -vx "$2" $ROOT/installed >$ROOT/installed.new
	mv $ROOT/installed.new $ROOT/installed ;;
esac
`

const fakeNft = `#!/bin/sh
case "$1 $2" in
"list tables") cat $ROOT/nft-tables 2>/dev/null ;;
*) echo "nft $*" >>$ROOT/calls ;;
esac
`

const managerURL = "https://192.0.2.10:8443"

// A manager's certificate, as far as anything here reads one.
const managerCert = "-----BEGIN CERTIFICATE-----\nMIIBmanagerAAAA\nBBBB\n-----END CERTIFICATE-----\n"

const aeolusConfig = `config agent 'agent'
	option url '` + managerURL + `'
	option uplink 'eth0'
	list rebind 'aeolus.example'
`

// The configs Aeolus gave, and those from before the join, which name
// themselves so the stand-ins can tell them.
const (
	wirelessNow    = "config wifi-device 'radio0'\n\toption channel '36'\n\nconfig wifi-iface 'aeolus_home_radio0'\n\toption device 'radio0'\n\toption mode 'ap'\n\toption ssid 'home'\n"
	wirelessBefore = "config wifi-device 'radio0'\n\toption channel 'auto'\n\nconfig wifi-iface 'default_radio0'\n\toption device 'radio0'\n\toption mode 'ap'\n\toption ssid 'before-join'\n"
	networkNow     = "config interface 'lan'\n\toption device 'br-lan.1'\n\toption proto 'dhcp'\n"
	networkBefore  = "config interface 'lan'\n\toption device 'br-lan'\n\toption proto 'dhcp'\n\toption hostname 'before-join'\n"
	dhcpNow        = "config dnsmasq 'cfg01411c'\n\toption domainneeded '1'\n\tlist rebind_domain 'aeolus.example'\n\tlist rebind_domain 'plex.direct'\n"
)

// agentPlaces is every file the agent and LuCI's page put on an AP, by its
// place there.
func agentPlaces(t *testing.T) []string {
	t.Helper()
	var places []string
	for _, tree := range []struct {
		fsys fs.FS
		root string
	}{{Files, "files"}, {LuCI, "luci"}} {
		err := fs.WalkDir(tree.fsys, tree.root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				places = append(places, strings.TrimPrefix(p, tree.root))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(places) < 40 {
		t.Fatalf("only %d agent files found", len(places))
	}
	return places
}

// removeRig makes an AP that has joined a manager, in the test's directory:
// every file of the agent's and of LuCI's page at its place, what the agent
// keeps and leaves as it runs, the finder an image may carry, the configs
// Aeolus gave, and the stand-ins on PATH. run runs aeolus-remove there.
func removeRig(t *testing.T) (root string, run func(args ...string) (string, error)) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	root = filepath.ToSlash(t.TempDir())
	put := func(place, body string) {
		t.Helper()
		p := root + place
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tree := range []struct {
		fsys fs.FS
		root string
	}{{Files, "files"}, {LuCI, "luci"}} {
		for _, place := range agentPlaces(t) {
			if b, err := fs.ReadFile(tree.fsys, tree.root+place); err == nil {
				put(place, string(b))
			}
		}
	}
	// The finder, which is the image's (0151), from its own tree.
	err = filepath.WalkDir("find/files", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err == nil {
			put(strings.TrimPrefix(filepath.ToSlash(p), "find/files"), string(b))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for place, body := range map[string]string{
		"/etc/openwrt_release": "DISTRIB_RELEASE='25.12.0'\n",
		// What the agent keeps, and leaves as it runs.
		"/etc/aeolus/token":                         "aeolusap1.secret\n",
		"/etc/aeolus/manager.crt":                   managerCert,
		"/etc/aeolus/packages":                      "usteer\nsnmpd-ssl\nvxlan\n",
		"/etc/aeolus/pkgs/usteer-1.apk":             "copy",
		"/etc/aeolus/backup/wireless":               "the config before the last apply",
		"/etc/aeolus/.hidden":                       "",
		"/usr/lib/aeolus/packages":                  "",
		"/var/run/aeolus/steer.json":                "{}",
		"/var/run/aeolus-ft.sock":                   "",
		"/tmp/aeolus-enroll.log":                    "joining",
		"/tmp/.uci/aeolus":                          "",
		"/etc/rc.d/S99aeolus":                       "",
		"/etc/rc.d/S11aeolus-early":                 "",
		"/etc/rc.d/S99aeolus-find":                  "",
		"/etc/ssl/certs/aeolus-manager.crt":         managerCert,
		"/etc/apk/repositories.d/aeolus-kmods.list": managerURL + "/feeds/kmods/6.12.1/packages.adb\n",
		"/etc/apk/repositories.d/distfeeds.list":    managerURL + "/feeds/25.12.0/packages/aarch64_cortex-a53/base/packages.adb\n" + managerURL + "/feeds/snapshots/packages/aarch64_cortex-a53/luci/packages.adb\nhttps://feeds.example.org/feeds/mine/packages.adb\n",
		"/etc/apk/ca.pem":                           "-----BEGIN CERTIFICATE-----\nMIIBbundle\n-----END CERTIFICATE-----\n\n" + managerCert,
		"/etc/dropbear/authorized_keys":             "ssh-ed25519 AAAAmine me@laptop\nssh-ed25519 AAAAmanager aeolus-manager\nssh-rsa AAAAset set-through-aeolus\n",
		"/tmp/luci-indexcache.1":                    "",
		"/etc/config/aeolus":                        aeolusConfig,
		"/etc/config/wireless":                      wirelessNow,
		"/etc/config/network":                       networkNow,
		"/etc/config/dhcp":                          dhcpNow,
		"/etc/config/firewall":                      "config defaults\n\toption input 'REJECT'\n",
		"/etc/config/system":                        "config system\n\toption hostname 'ap'\n",
		"/usr/sbin/hostapd":                         "not Aeolus's",
		"/etc/init.d/network":                       fakeCalls,
		"/installed":                                "wpad-mbedtls\nusteer\nsnmpd-ssl\n",
		"/radios-up":                                "radio0\n",
		"/calls":                                    "",
		"/bin/uci":                                  fakeRemoveUci,
		"/bin/ucode":                                fakeRadios,
		"/bin/ping":                                 fakePing,
		"/bin/apk":                                  fakeRemoveApk,
		"/bin/nft":                                  fakeNft,
		"/bin/ip":                                   "#!/bin/sh\necho 'default via 192.0.2.1 dev br-lan.1 proto dhcp'\n",
		"/bin/sleep":                                "#!/bin/sh\n",
		"/bin/reload_config":                        fakeCalls,
		"/bin/logger":                               "#!/bin/sh\n",
	} {
		put(place, body)
	}
	// The services, which say what was asked of them.
	for _, s := range []string{"aeolus", "aeolus-find", "firewall", "dnsmasq", "rpcd", "usteer", "snmpd", "ustpd"} {
		put("/etc/init.d/"+s, fakeCalls)
	}
	script, err := Files.ReadFile("files/usr/libexec/aeolus-remove")
	if err != nil {
		t.Fatal(err)
	}
	put("/aeolus-remove", string(script))
	return root, func(args ...string) (string, error) {
		cmd := exec.Command(sh, append([]string{root + "/aeolus-remove"}, args...)...)
		cmd.Env = []string{"ROOT=" + root, "AEOLUS_ROOT=" + root, "PATH=" + shellPath(sh, filepath.FromSlash(root+"/bin"))}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

// tree is every file under root with what it holds, to tell whether a run
// changed anything.
func tree(t *testing.T, root string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out = append(out, fmt.Sprintf("%s %x", filepath.ToSlash(p), sha256.Sum256(b)))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exitCode(err error) int {
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}

// keepBefore keeps the settings from before the join in the rig, as
// aeolus-setup does at a first join: an archive of the config files by
// their names, and the names of the packages there were.
func keepBefore(t *testing.T, root string, configs map[string]string, packages string) {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for name, body := range configs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, "./"+name)
	}
	out, err := os.Create(root + "/etc/aeolus/before-join.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd := exec.Command("tar", append([]string{"-czf", "-", "-C", filepath.ToSlash(dir)}, names...)...)
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		t.Fatalf("tar: %v", err)
	}
	if err := os.WriteFile(root+"/etc/aeolus/before-join.packages", []byte(packages), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Every file the agent puts on an AP is taken off it again (0467), and so
// is what the agent keeps and leaves as it runs: one the agent gains that
// aeolus-remove has no place for is left behind on every AP it is taken
// off, and fails here. Nothing that is not Aeolus's goes; the finder, the
// image's, is turned off and stays; and with the config staying as it is,
// nothing of the network, the firewall or the Wi-Fi is reloaded.
func TestRemoveTakesEveryFile(t *testing.T) {
	root, run := removeRig(t)
	out, err := run("-y")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, place := range agentPlaces(t) {
		if exists(root + place) {
			t.Errorf("%s is left on the AP: give aeolus-remove's PLACES a line that takes it", place)
		}
	}
	for _, place := range []string{"/etc/aeolus", "/etc/config/aeolus", "/usr/lib/aeolus", "/var/run/aeolus", "/var/run/aeolus-ft.sock",
		"/tmp/aeolus-enroll.log", "/tmp/.uci/aeolus", "/etc/rc.d/S99aeolus", "/etc/rc.d/S11aeolus-early", "/etc/ssl/certs/aeolus-manager.crt",
		"/etc/apk/repositories.d/aeolus-kmods.list", "/tmp/luci-indexcache.1", "/usr/share/ucode/aeolus", "/www/luci-static/resources/view/aeolus"} {
		if exists(root + place) {
			t.Errorf("%s is left on the AP", place)
		}
	}
	for place, want := range map[string]string{
		"/etc/config/wireless": wirelessNow, "/etc/config/network": networkNow, "/usr/sbin/hostapd": "not Aeolus's",
		"/etc/init.d/network": fakeCalls, "/installed": "wpad-mbedtls\nusteer\nsnmpd-ssl\n",
	} {
		if got := read(t, root+place); got != want {
			t.Errorf("%s was changed: %q", place, got)
		}
	}
	for _, place := range []string{"/etc/init.d/aeolus-find", "/usr/sbin/aeolus-find", "/usr/libexec/aeolus-find-mdns", "/etc/rc.d/S99aeolus-find"} {
		if !exists(root + place) {
			t.Errorf("the finder's %s was taken away: it is the image's", place)
		}
	}
	c := calls(root)
	for _, want := range []string{"aeolus stop", "aeolus-find stop", "aeolus-find disable", "rpcd reload"} {
		if !strings.Contains(c, want+"\n") {
			t.Errorf("no %q:\n%s", want, c)
		}
	}
	for _, never := range []string{"reload_config", "network", "firewall", "usteer", "apk del", "nft"} {
		if strings.Contains(c, never) {
			t.Errorf("%q was run, with the config staying as it is:\n%s", never, c)
		}
	}
	if !strings.Contains(out, "The Aeolus agent is off this AP.") || !strings.Contains(out, "At the manager, "+managerURL+", remove this AP too") {
		t.Errorf("it does not say how it ended:\n%s", out)
	}
	if !strings.Contains(out, "Left installed, the packages the join put in: usteer snmpd-ssl vxlan.") {
		t.Errorf("it does not name the packages left:\n%s", out)
	}
	if log := read(t, root+"/tmp/aeolus-removed.log"); !strings.Contains(log, "The Aeolus agent is off this AP.") {
		t.Errorf("its log does not say what it did:\n%s", log)
	}
	// Run again, there is nothing to take off.
	out, err = run("-y")
	if err != nil || !strings.Contains(out, "No Aeolus agent is on this AP") {
		t.Errorf("a second run: %v: %s", err, out)
	}
}

// -n names everything a run would take away, and changes nothing: no file,
// no service, no log of its own.
func TestRemoveDryRun(t *testing.T) {
	root, run := removeRig(t)
	before := tree(t, root)
	out, err := run("-n")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if after := tree(t, root); after != before {
		t.Errorf("-n changed the AP")
	}
	if !strings.Contains(out, "nothing is changed") {
		t.Errorf("it does not say nothing is changed:\n%s", out)
	}
	listed := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "  /") {
			listed[strings.TrimSpace(l)] = true
		}
	}
	for _, place := range agentPlaces(t) {
		ok := listed[place]
		for l := range listed {
			if strings.HasSuffix(l, "/") && strings.HasPrefix(place, l) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("-n does not list %s", place)
		}
	}
	for _, want := range []string{
		"joined to " + managerURL,
		"It keeps running the config Aeolus last gave it.",
		"  /etc/aeolus/\n",
		"/etc/apk/repositories.d/distfeeds.list names OpenWrt's own feeds again",
		"/etc/apk/ca.pem, which held the manager's certificate",
		"dnsmasq's rebind_domain loses aeolus.example",
		"authorized_keys loses the manager's key",
		"the image's finder",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("-n does not say %q:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "aeolus-find") && strings.HasPrefix(l, "  /") {
			t.Errorf("-n lists the finder among what is removed: %s", l)
		}
	}
}

// What it is asked wrongly, it does not do: an option it has not, a word
// too many, -w without -r, nobody to ask and no -y, -r on an AP that kept
// no copy of its settings. Each leaves the AP as it was.
func TestRemoveRefuses(t *testing.T) {
	root, run := removeRig(t)
	before := tree(t, root)
	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"-x"}, 2, "aeolus-setup remove [-n] [-r [-w]] [-y]"},
		{[]string{"-y", "now"}, 2, "aeolus-setup remove [-n] [-r [-w]] [-y]"},
		{[]string{"-w", "-y"}, 1, "-w goes with -r"},
		{nil, 1, "nobody to ask: add -y"},
		{[]string{"-r", "-y"}, 1, "no copy of its settings from before it joined"},
		{[]string{"-r", "-n"}, 1, "no copy of its settings from before it joined"},
	} {
		out, err := run(c.args...)
		if exitCode(err) != c.code || !strings.Contains(out, c.says) {
			t.Errorf("%v: exit %d, want %d and %q:\n%s", c.args, exitCode(err), c.code, c.says, out)
		}
		if after := tree(t, root); after != before {
			t.Fatalf("%v changed the AP", c.args)
		}
	}
	// Not OpenWrt: nothing is looked at.
	os.Remove(root + "/etc/openwrt_release")
	if out, err := run("-y"); exitCode(err) != 1 || !strings.Contains(out, "this is not OpenWrt") {
		t.Errorf("not OpenWrt: %v: %s", err, out)
	}
}

// The AP's feeds name OpenWrt again, as they did before aeolus-packages
// turned them to the manager (0069), release and snapshot each; a feed of
// the person's own is left as it is, whatever its path. apk's ca.pem, which
// held the manager's certificate, is the image's again, or gone where the
// image has none; one that does not hold it is not Aeolus's, and stays.
// The manager's key leaves authorized_keys, and no other; its name leaves
// dnsmasq's rebind_domain, and no other.
func TestRemoveTurnsBackWhatTheJoinTurned(t *testing.T) {
	root, run := removeRig(t)
	if out, err := run("-y"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := "https://downloads.openwrt.org/releases/25.12.0/packages/aarch64_cortex-a53/base/packages.adb\n" +
		"https://downloads.openwrt.org/snapshots/packages/aarch64_cortex-a53/luci/packages.adb\n" +
		"https://feeds.example.org/feeds/mine/packages.adb\n"
	if got := read(t, root+"/etc/apk/repositories.d/distfeeds.list"); got != want {
		t.Errorf("the feeds are\n%s", got)
	}
	if exists(root + "/etc/apk/ca.pem") {
		t.Errorf("apk's ca.pem, Aeolus's, is left where the image has none")
	}
	if got := read(t, root+"/etc/dropbear/authorized_keys"); got != "ssh-ed25519 AAAAmine me@laptop\nssh-rsa AAAAset set-through-aeolus\n" {
		t.Errorf("authorized_keys is\n%s", got)
	}
	if got := read(t, root+"/etc/config/dhcp"); got != "config dnsmasq 'cfg01411c'\n\toption domainneeded '1'\n\tlist rebind_domain 'plex.direct'\n" {
		t.Errorf("dhcp is\n%s", got)
	}
	if c := calls(root); !strings.Contains(c, "uci commit dhcp\n") || !strings.Contains(c, "dnsmasq reload\n") {
		t.Errorf("dnsmasq was not told:\n%s", c)
	}

	// The image's own ca.pem goes back; opkg's feeds, and a manager
	// reached at an IPv6 address, whose brackets are no pattern.
	root, run = removeRig(t)
	os.MkdirAll(root+"/rom/etc/apk", 0o755)
	os.WriteFile(root+"/rom/etc/apk/ca.pem", []byte("the image's\n"), 0o644)
	os.WriteFile(root+"/etc/config/aeolus", []byte("config agent 'agent'\n\toption url 'https://[fd00::10]:8443/'\n"), 0o644)
	os.MkdirAll(root+"/etc/opkg", 0o755)
	os.WriteFile(root+"/etc/opkg/distfeeds.conf", []byte("src/gz openwrt_base https://[fd00::10]:8443/feeds/24.10.0/packages/mips_24kc/base\n"), 0o644)
	if out, err := run("-y"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := read(t, root+"/rom/etc/apk/ca.pem"); got != read(t, root+"/etc/apk/ca.pem") {
		t.Errorf("apk's ca.pem is not the image's")
	}
	if got := read(t, root+"/etc/opkg/distfeeds.conf"); got != "src/gz openwrt_base https://downloads.openwrt.org/releases/24.10.0/packages/mips_24kc/base\n" {
		t.Errorf("opkg's feeds are\n%s", got)
	}
	// The other manager's feeds are not this AP's manager's: left.
	if got := read(t, root+"/etc/apk/repositories.d/distfeeds.list"); !strings.Contains(got, managerURL+"/feeds/25.12.0/") {
		t.Errorf("feeds of a manager the AP is not joined to were turned:\n%s", got)
	}

	// A ca.pem without the manager's certificate is not Aeolus's.
	root, run = removeRig(t)
	os.WriteFile(root+"/etc/apk/ca.pem", []byte("someone else's\n"), 0o644)
	if out, err := run("-y"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := read(t, root+"/etc/apk/ca.pem"); got != "someone else's\n" {
		t.Errorf("a ca.pem that is not Aeolus's was changed: %q", got)
	}
}

// The config that stays names files of Aeolus's: what the firewall loads
// for it (what a network's clients may reach, among them) and the key
// holders of a network with 802.11r. Those stay, and are kept over a
// sysupgrade, so nothing Aeolus had closed is opened; everything else in
// /etc/aeolus goes, the token first. So stays what is the person's own and
// has no other copy: the AP's own Wi-Fi networks that Aeolus's took the
// place of (0137), and its settings from before it joined. What the agent
// did for that config is said to stop. A file the config does not name goes
// with the rest.
func TestRemoveLeavesWhatTheConfigNames(t *testing.T) {
	root, run := removeRig(t)
	for p, body := range map[string]string{
		"/etc/aeolus/reach.nft":             "table bridge aeolus_reach {}\n",
		"/etc/aeolus/clamp.nft":             "the clamp\n",
		"/etc/aeolus/portal.nft":            "no config names this\n",
		"/etc/aeolus-ft/aeolus_home_radio0": "holders\n",
		"/etc/aeolus/removed/1-own.uci":     "the AP's own network, as it was\n",
		"/etc/config/firewall":              "config include 'aeolus_reach'\n\toption path '/etc/aeolus/reach.nft'\n\nconfig include 'aeolus_clamp'\n\toption path '/etc/aeolus/clamp.nft'\n",
		"/etc/config/wireless":              wirelessNow + "\toption aeolus_ft 'home'\n\tlist hostapd_bss_options 'rxkh_file=/etc/aeolus-ft/aeolus_home_radio0'\n\toption aeolus_portal 'home'\n\nconfig wifi-station\n\toption key 'one'\n",
		"/etc/config/network":               networkNow + "\nconfig interface 'aeolus_100'\n\toption proto 'vxlan'\n",
		"/etc/config/aeolus":                aeolusConfig + "\nconfig steer 'aeolus_steer'\n\nconfig rrm 'aeolus_rrm'\n\nconfig wired 'aeolus_wired'\n\nconfig power 'aeolus_power'\n\nconfig gi 'aeolus_gi'\n",
	} {
		os.MkdirAll(filepath.Dir(root+p), 0o755)
		if err := os.WriteFile(root+p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keepBefore(t, root, map[string]string{"wireless": wirelessBefore}, "wpad-basic-mbedtls\n")
	dry, err := run("-n")
	if err != nil {
		t.Fatalf("%v: %s", err, dry)
	}
	out, err := run("-y")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, o := range []string{dry, out} {
		for _, want := range []string{
			"Left: /etc/aeolus/reach.nft, the config that stays names it.",
			"Left: /etc/aeolus/clamp.nft, the config that stays names it.",
			"Left: /etc/aeolus-ft, the config that stays names it.",
			"Left: /etc/aeolus/removed, the AP's own Wi-Fi networks that Aeolus's took the place of, as they were.",
			"Left: /etc/aeolus/before-join.tar.gz, the AP's settings from before it joined: tar -xzf /etc/aeolus/before-join.tar.gz -C /etc/config, then a reboot",
			"  /etc/aeolus/ but what is left, below",
			"Stops with the agent: Steering of clients",
			"Stops with the agent: Channels and power",
			"Stops with the agent: Sign-in on the Ethernet ports",
			"Stops with the agent: A guest portal",
			"Stops with the agent: Per-user keys",
			"Stops with the agent: Fast roaming",
			"Stops with the agent: Tunnels stay up",
			"Stops with the agent: The 802.11ax guard interval",
			"a sysupgrade does not bring them back",
		} {
			if !strings.Contains(o, want) {
				t.Errorf("it does not say %q:\n%s", want, o)
			}
		}
	}
	for _, p := range []string{"/etc/aeolus/reach.nft", "/etc/aeolus/clamp.nft", "/etc/aeolus-ft/aeolus_home_radio0",
		"/etc/aeolus/removed/1-own.uci", "/etc/aeolus/before-join.tar.gz", "/etc/aeolus/before-join.packages"} {
		if !exists(root + p) {
			t.Errorf("%s is gone", p)
		}
	}
	for _, p := range []string{"/etc/aeolus/token", "/etc/aeolus/manager.crt", "/etc/aeolus/portal.nft", "/etc/aeolus/pkgs", "/etc/aeolus/.hidden", "/lib/upgrade/keep.d/aeolus"} {
		if exists(root + p) {
			t.Errorf("%s is left", p)
		}
	}
	if log := read(t, root+"/tmp/aeolus-removed.log"); !strings.Contains(log, "Left: /etc/aeolus/reach.nft") || !strings.Contains(log, "Stops with the agent: Steering") {
		t.Errorf("its log does not say what was left, and what stops:\n%s", log)
	}
	if got := read(t, root+"/lib/upgrade/keep.d/aeolus-left"); got != "/etc/aeolus/clamp.nft\n/etc/aeolus/reach.nft\n/etc/aeolus-ft/\n/etc/aeolus/removed/\n/etc/aeolus/before-join.tar.gz\n/etc/aeolus/before-join.packages\n/lib/upgrade/keep.d/aeolus-left\n" {
		t.Errorf("what is left is kept over a sysupgrade as\n%s", got)
	}
}

// Where all that stays is outside /etc/aeolus, that directory goes whole.
func TestRemoveLeavesNoEmptyDirectory(t *testing.T) {
	root, run := removeRig(t)
	os.MkdirAll(root+"/etc/aeolus-ft", 0o755)
	os.WriteFile(root+"/etc/aeolus-ft/aeolus_home_radio0", []byte("holders\n"), 0o644)
	os.WriteFile(root+"/etc/config/wireless", []byte(wirelessNow+"\tlist hostapd_bss_options 'rxkh_file=/etc/aeolus-ft/aeolus_home_radio0'\n"), 0o644)
	out, err := run("-y")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if exists(root+"/etc/aeolus") || !exists(root+"/etc/aeolus-ft/aeolus_home_radio0") || !strings.Contains(out, "  /etc/aeolus/\n") {
		t.Errorf("/etc/aeolus should go and /etc/aeolus-ft stay:\n%s", out)
	}
	if got := read(t, root+"/lib/upgrade/keep.d/aeolus-left"); got != "/etc/aeolus-ft/\n/lib/upgrade/keep.d/aeolus-left\n" {
		t.Errorf("kept over a sysupgrade:\n%s", got)
	}
}

// The port's dfs-look, which the agent stops and keeps from starting where
// RRM moves the channels (0261), is turned on again where the agent's note
// says it was the agent that turned it off: at the AP's next start, not
// now, so no channel moves under the run. Seen on the bench C-360
// (2026-12-23), where it stayed off after the agent was gone. One with no
// note was turned off by a person, or never ran, and is left as it is.
func TestRemoveTurnsThePortsDfsLookBackOn(t *testing.T) {
	for _, c := range []struct {
		name string
		note bool
		args []string
		want bool
	}{
		{"the agent stopped it", true, []string{"-y"}, true},
		{"a dry run", true, []string{"-n"}, false},
		{"no note of the agent's", false, []string{"-y"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, run := removeRig(t)
			os.WriteFile(root+"/etc/init.d/dfs-look", []byte(fakeCalls), 0o755)
			if c.note {
				os.WriteFile(root+"/etc/aeolus/dfs-look-off", []byte("1793000000\n"), 0o644)
			}
			out, err := run(c.args...)
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			got := calls(root)
			if on := strings.Contains(got, "dfs-look enable\n"); on != c.want {
				t.Errorf("dfs-look enabled: %v, want %v:\n%s", on, c.want, got)
			}
			if strings.Contains(got, "dfs-look start") {
				t.Errorf("dfs-look was started under the run, which may move a channel:\n%s", got)
			}
			if said := strings.Contains(out, "Turned on again, from the AP's next start: the image's dfs-look"); said != c.note {
				t.Errorf("says dfs-look is turned on again: %v, want %v:\n%s", said, c.note, out)
			}
		})
	}
}

// A transmit power set in Aeolus is held on the running radio by the agent
// and is in no config of the AP's own (0349): with the agent gone, a radio
// that restarts would send at its driver's power, 8 to 12 dB louder on the
// bench AP. So a removal that keeps the config writes it into wireless,
// committed and not loaded, as loading it sets a radio up again.
func TestRemoveWritesTheSetPowerIntoTheConfig(t *testing.T) {
	wireless := "config wifi-device 'radio0'\n\toption channel '36'\n\nconfig wifi-iface 'aeolus_home_radio0'\n\toption device 'radio0'\n\toption mode 'ap'\n\toption ssid 'home'\n" +
		"\nconfig wifi-device 'radio1'\n\toption channel '1'\n\toption txpower '20'\n" +
		"\nconfig wifi-device 'radio2'\n\toption channel '37'\n\toption txpower '19'\n" +
		"\nconfig wifi-device 'radio3'\n\toption channel '149'\n"
	// radio0 has none and gains it, radio1 has another and is given
	// Aeolus's, radio2 has it already, radio3's is no power the schema
	// takes, and the AP has no radio9.
	power := "\nconfig power 'aeolus_power'\n\toption radio0 '17'\n\toption radio1 '15'\n\toption radio2 '19'\n\toption radio3 '99'\n\toption radio9 '12'\n"
	rig := func(aeolus string) (string, func(args ...string) (string, error)) {
		root, run := removeRig(t)
		for p, body := range map[string]string{"/etc/config/wireless": wireless, "/etc/config/aeolus": aeolus} {
			if err := os.WriteFile(root+p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return root, run
	}
	const says = "Changed: /etc/config/wireless gains the transmit power set in Aeolus (radio0 17 dBm, radio1 15 dBm), so that a radio keeps it when it restarts."

	t.Run("said and not done by -n", func(t *testing.T) {
		root, run := rig(aeolusConfig + power)
		out, err := run("-n")
		if err != nil || !strings.Contains(out, says) || !strings.Contains(out, "It is not loaded now.") {
			t.Fatalf("%v: it does not say the power it would write:\n%s", err, out)
		}
		if got := read(t, root+"/etc/config/wireless"); got != wireless {
			t.Errorf("-n changed the wireless config:\n%s", got)
		}
	})
	t.Run("written, committed and not loaded", func(t *testing.T) {
		root, run := rig(aeolusConfig + power)
		out, err := run("-y")
		if err != nil || !strings.Contains(out, says) {
			t.Fatalf("%v: it does not say the power it wrote:\n%s", err, out)
		}
		// Each option by its section, as the stand-in for uci puts a new
		// one at its section's end, past the empty line.
		options := func(text string) map[string]string {
			out, sec := map[string]string{}, ""
			for _, line := range strings.Split(text, "\n") {
				f := strings.Fields(line)
				switch {
				case len(f) == 3 && f[0] == "config":
					sec = strings.Trim(f[2], "'")
				case len(f) >= 3 && f[0] == "option":
					out[sec+"."+f[1]] = strings.Trim(strings.Join(f[2:], " "), "'")
				}
			}
			return out
		}
		want := options(wireless)
		want["radio0.txpower"], want["radio1.txpower"] = "17", "15"
		if got := options(read(t, root+"/etc/config/wireless")); !reflect.DeepEqual(got, want) {
			t.Errorf("the wireless config has\n%v\nwant\n%v", got, want)
		}
		c := calls(root)
		if !strings.Contains(c, "uci commit wireless\n") {
			t.Errorf("the power is not committed:\n%s", c)
		}
		for _, no := range []string{"reload_config", "network reload", "network restart"} {
			if strings.Contains(c, no) {
				t.Errorf("writing the power loaded the Wi-Fi (%s):\n%s", no, c)
			}
		}
		if strings.Contains(read(t, root+"/tmp/aeolus-removed.log"), "could not be written") {
			t.Error("it says the power could not be written")
		}
	})
	t.Run("none set, none written", func(t *testing.T) {
		root, run := rig(aeolusConfig)
		out, err := run("-y")
		if err != nil || strings.Contains(out, "transmit power") {
			t.Fatalf("%v: it speaks of a power where none is set:\n%s", err, out)
		}
		if got := read(t, root+"/etc/config/wireless"); got != wireless {
			t.Errorf("the wireless config changed:\n%s", got)
		}
		if strings.Contains(calls(root), "uci commit wireless") {
			t.Error("wireless is committed with nothing written")
		}
	})
	t.Run("not with -r, where the settings from before say", func(t *testing.T) {
		root, run := rig(aeolusConfig + power)
		keepBefore(t, root, map[string]string{"wireless": wirelessBefore}, "wpad-basic-mbedtls\n")
		out, err := run("-r", "-y")
		if err != nil || strings.Contains(out, "transmit power") {
			t.Fatalf("%v: it speaks of a power with -r:\n%s", err, out)
		}
		if got := read(t, root+"/etc/config/wireless"); got != wirelessBefore {
			t.Errorf("the wireless config is not the one from before the join:\n%s", got)
		}
	})
}

// With -r the settings from before the join go back, each config the copy
// has, and stay once the gateway answers and the radios are back: then the
// agent is taken off as without -r, with nothing of Aeolus's left for a
// config to name, the tables its files made deleted, and the services of
// packages the join installed turned off, where one the AP had before is
// left running.
func TestRemovePutsBackTheSettingsFromBefore(t *testing.T) {
	root, run := removeRig(t)
	os.WriteFile(root+"/etc/aeolus/reach.nft", []byte("table bridge aeolus_reach {}\n"), 0o644)
	os.WriteFile(root+"/etc/config/firewall", []byte("config include 'aeolus_reach'\n\toption path '/etc/aeolus/reach.nft'\n"), 0o644)
	os.WriteFile(root+"/nft-tables", []byte("table inet fw4\ntable bridge aeolus_reach\n"), 0o644)
	firewallBefore := "config defaults\n\toption input 'ACCEPT'\n"
	keepBefore(t, root, map[string]string{"wireless": wirelessBefore, "network": networkBefore, "firewall": firewallBefore, "aeolus": "never put back", "luci": "nor this"}, "wpad-basic-mbedtls\nsnmpd-ssl\n")
	dry, err := run("-r", "-n")
	if err != nil {
		t.Fatalf("%v: %s", err, dry)
	}
	if !strings.Contains(dry, ", go back: wireless network firewall.") ||
		!strings.Contains(dry, "the AP must still reach 192.0.2.1 by wire") || !strings.Contains(dry, "Turned off: usteer") ||
		strings.Contains(dry, "Turned off: snmpd") || strings.Contains(dry, "Left: /etc") {
		t.Errorf("-r -n says:\n%s", dry)
	}
	if got := read(t, root+"/etc/config/wireless"); got != wirelessNow {
		t.Fatalf("-r -n changed the Wi-Fi")
	}
	out, err := run("-r", "-y")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for p, want := range map[string]string{"wireless": wirelessBefore, "network": networkBefore, "firewall": firewallBefore, "system": "config system\n\toption hostname 'ap'\n"} {
		if got := read(t, root+"/etc/config/"+p); got != want {
			t.Errorf("%s is\n%s", p, got)
		}
	}
	for _, p := range []string{"/etc/config/aeolus", "/etc/config/luci", "/etc/aeolus", "/etc/aeolus-ft", "/usr/sbin/aeolus-agent", "/lib/upgrade/keep.d/aeolus-left", "/etc/config/wireless.aeolus-new"} {
		if exists(root + p) {
			t.Errorf("%s is there", p)
		}
	}
	c := calls(root)
	for _, want := range []string{"aeolus stop\n", "reload_config \n", "firewall reload\n", "nft delete table bridge aeolus_reach\n", "usteer stop\n", "usteer disable\n"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q:\n%s", want, c)
		}
	}
	for _, never := range []string{"aeolus start", "snmpd", "fw4"} {
		if strings.Contains(c, never) {
			t.Errorf("%q was run:\n%s", never, c)
		}
	}
	if strings.Index(c, "aeolus stop") > strings.Index(c, "reload_config") {
		t.Errorf("the settings were loaded with the agent running, which would put its own back:\n%s", c)
	}
	if !strings.Contains(out, "The AP reaches 192.0.2.1 and its Wi-Fi is back: the settings from before the join stay.") {
		t.Errorf("it says:\n%s", out)
	}
}

// With -r, an AP the settings from before the join would cut off from its
// wired network, or whose Wi-Fi does not come back on them, gets the config
// Aeolus gave back, its agent started again, and nothing removed: it is as
// it was, and says why.
func TestRemovePutsBackNothingThatCutsTheAPOff(t *testing.T) {
	for _, c := range []struct {
		name, mark, body, says string
	}{
		{"wire", "/cut", "", "192.0.2.1 did not answer within 90 seconds"},
		{"wifi", "/radios-down", "radio0\n", "the Wi-Fi did not come back within 150 seconds (radio0)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, run := removeRig(t)
			keepBefore(t, root, map[string]string{"wireless": wirelessBefore, "network": networkBefore}, "")
			before := tree(t, root)
			os.WriteFile(root+c.mark, []byte(c.body), 0o644)
			out, err := run("-r", "-y")
			if exitCode(err) != 1 || !strings.Contains(out, c.says) ||
				!strings.Contains(out, "the config Aeolus gave is back, the agent runs, and nothing is removed") {
				t.Fatalf("exit %d:\n%s", exitCode(err), out)
			}
			os.Remove(root + c.mark)
			os.Remove(root + "/tmp/aeolus-removed.log")
			os.WriteFile(root+"/calls", nil, 0o644)
			if after := tree(t, root); after != before {
				t.Errorf("the AP is not as it was")
			}
		})
	}
	// And the agent was started again, after the config went back.
	root, run := removeRig(t)
	keepBefore(t, root, map[string]string{"wireless": wirelessBefore, "network": networkBefore}, "")
	touch(t, root+"/cut")
	run("-r", "-y")
	c := calls(root)
	if strings.Count(c, "reload_config") != 2 || !strings.HasSuffix(strings.TrimSpace(c), "aeolus start") {
		t.Errorf("the config Aeolus gave was not loaded again, and then the agent started:\n%s", c)
	}
	if strings.Contains(c, "aeolus-find") || strings.Contains(c, "rpcd") {
		t.Errorf("something was removed all the same:\n%s", c)
	}
}

// An AP that served no Wi-Fi before it joined, as OpenWrt comes, would have
// its Wi-Fi turned off by -r: that is refused, and nothing changed, unless
// -w says it is wanted. A radio that is off is then not waited for.
func TestRemoveLeavesNoRadioDownUnasked(t *testing.T) {
	off := "config wifi-device 'radio0'\n\toption disabled '1'\n\nconfig wifi-iface 'default_radio0'\n\toption device 'radio0'\n\toption mode 'ap'\n\toption ssid 'before-join'\n"
	for _, wireless := range []string{
		off,
		"config wifi-device 'radio0'\n\nconfig wifi-iface 'default_radio0'\n\toption device 'radio0'\n\toption mode 'ap'\n\toption disabled '1'\n",
		"config wifi-device 'radio0'\n\nconfig wifi-iface 'wwan'\n\toption device 'radio0'\n\toption mode 'sta'\n",
		"config wifi-device 'radio0'\n",
	} {
		root, run := removeRig(t)
		keepBefore(t, root, map[string]string{"wireless": wireless, "network": networkBefore}, "")
		before := tree(t, root)
		out, err := run("-r", "-y")
		if exitCode(err) != 1 || !strings.Contains(out, "served no Wi-Fi: putting those settings back turns its Wi-Fi off") {
			t.Errorf("exit %d:\n%s", exitCode(err), out)
		}
		if after := tree(t, root); after != before {
			t.Errorf("a run refused changed the AP")
		}
	}
	root, run := removeRig(t)
	keepBefore(t, root, map[string]string{"wireless": off, "network": networkBefore}, "")
	out, err := run("-r", "-w", "-y")
	if err != nil || !strings.Contains(out, "its Wi-Fi goes off (-w)") {
		t.Fatalf("%v: %s", err, out)
	}
	if got := read(t, root+"/etc/config/wireless"); got != off {
		t.Errorf("wireless is\n%s", got)
	}
	// One that did serve is not refused for a second radio that was off.
	root, run = removeRig(t)
	keepBefore(t, root, map[string]string{"wireless": wirelessBefore + "\nconfig wifi-device 'radio1'\n\toption disabled '1'\n", "network": networkBefore}, "")
	if out, err := run("-r", "-y"); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}

// An agent installed as a package is removed as one, and LuCI's page.
func TestRemoveThePackage(t *testing.T) {
	root, run := removeRig(t)
	os.WriteFile(root+"/installed", []byte("aeolus-agent\nluci-app-aeolus\nusteer\n"), 0o644)
	out, err := run("-y")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	c := calls(root)
	if !strings.Contains(c, "apk del aeolus-agent\n") || !strings.Contains(c, "apk del luci-app-aeolus\n") || strings.Contains(c, "apk del usteer") {
		t.Errorf("the packages removed:\n%s", c)
	}
	if !strings.Contains(out, "Removed as a package: aeolus-agent.") {
		t.Errorf("it says:\n%s", out)
	}
}

var (
	renderPackages = regexp.MustCompile(`(?m)^const PACKAGES = \[(.*)\];$`)
	removeRendered = regexp.MustCompile(`(?m)^\tRENDERED="(.*)"$`)
)

// -r puts back every config the renderer writes, but the agent's own: a
// package the renderer gains that aeolus-remove does not know would stay
// as Aeolus gave it after the others went back.
func TestRemovePutsBackWhatTheRendererWrites(t *testing.T) {
	render, err := Files.ReadFile("files/usr/share/ucode/aeolus/render.uc")
	if err != nil {
		t.Fatal(err)
	}
	remove, err := Files.ReadFile("files/usr/libexec/aeolus-remove")
	if err != nil {
		t.Fatal(err)
	}
	m, r := renderPackages.FindSubmatch(render), removeRendered.FindSubmatch(remove)
	if m == nil || r == nil {
		t.Fatal("the renderer's PACKAGES or aeolus-remove's RENDERED is not where it was")
	}
	var want []string
	for _, p := range strings.Split(string(m[1]), ",") {
		if p = strings.Trim(strings.TrimSpace(p), "'"); p != "aeolus" {
			want = append(want, p)
		}
	}
	if got := strings.Fields(string(r[1])); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("aeolus-remove puts back %v; the renderer writes %v", got, want)
	}
}

// setupRig is an AP about to join, for aeolus-setup with its paths moved
// into the test's directory: its configs, an uplink port, and the programs
// setup runs, which say they ran.
func setupRig(t *testing.T) (root string, run func(args ...string) (string, error)) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	root = filepath.ToSlash(t.TempDir())
	script, err := Files.ReadFile("files/usr/sbin/aeolus-setup")
	if err != nil {
		t.Fatal(err)
	}
	var moves []string
	for _, d := range []string{"/etc/aeolus/", "/etc/config/", "/etc/init.d/", "/usr/libexec/", "/usr/sbin/", "/sys/class/net/", "/lib/upgrade/keep.d/"} {
		moves = append(moves, d, root+d)
	}
	s := strings.NewReplacer(moves...).Replace(string(script))
	s = strings.Replace(s, "mkdir -p /etc/aeolus\nchmod 0700 /etc/aeolus\n", "mkdir -p "+root+"/etc/aeolus\n", 1)
	remove, err := Files.ReadFile("files/usr/libexec/aeolus-remove")
	if err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{
		"/aeolus-setup":                s,
		"/manager.crt":                 managerCert,
		"/sys/class/net/eth0/mtu":      "1500\n",
		"/etc/openwrt_release":         "DISTRIB_RELEASE='25.12.0'\n",
		"/etc/config/wireless":         wirelessBefore,
		"/etc/config/network":          networkBefore,
		"/etc/config/dhcp":             dhcpNow,
		"/etc/config/luci":             "config core 'main'\n",
		"/etc/init.d/aeolus":           fakeCalls,
		"/etc/init.d/firewall":         fakeCalls,
		"/usr/libexec/aeolus-packages": fakeCalls,
		"/usr/libexec/aeolus-remove":   string(remove),
		"/usr/sbin/aeolus-agent":       fakeCalls,
		"/installed":                   "wpad-basic-mbedtls\ndnsmasq\n",
		"/radios-up":                   "radio0\n",
		"/calls":                       "",
		"/bin/uci":                     fakeRemoveUci,
		"/bin/apk":                     fakeRemoveApk,
		"/bin/ucode":                   fakeRadios,
		"/bin/ping":                    fakePing,
		"/bin/ip":                      "#!/bin/sh\necho 'default via 192.0.2.1 dev br-lan'\n",
		"/bin/sleep":                   "#!/bin/sh\n",
		"/bin/reload_config":           fakeCalls,
		"/bin/logger":                  "#!/bin/sh\n",
	} {
		if err := os.MkdirAll(filepath.Dir(root+p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, func(args ...string) (string, error) {
		cmd := exec.Command(sh, append([]string{root + "/aeolus-setup"}, args...)...)
		cmd.Env = []string{"ROOT=" + root, "AEOLUS_ROOT=" + root, "PATH=" + shellPath(sh, filepath.FromSlash(root+"/bin"))}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

// A removal that keeps the config leaves a list of what it left, for a
// sysupgrade to keep. Found on the bench AP on 2026-12-24: the list stayed
// after the AP joined again. A join takes it away, the agent's own keep
// list naming all of it; with no such list on the AP, it stays.
func TestSetupClearsTheListARemovalLeft(t *testing.T) {
	const left, own = "/lib/upgrade/keep.d/aeolus-left", "/lib/upgrade/keep.d/aeolus"
	for _, c := range []struct {
		name     string
		keepList bool
	}{{"the agent's keep list is there", true}, {"no keep list of the agent's", false}} {
		t.Run(c.name, func(t *testing.T) {
			root, run := setupRig(t)
			os.MkdirAll(root+"/lib/upgrade/keep.d", 0o755)
			os.WriteFile(root+left, []byte("/etc/aeolus-ft/\n"+left+"\n"), 0o644)
			if c.keepList {
				b, err := Files.ReadFile("files" + own)
				if err != nil {
					t.Fatal(err)
				}
				for _, covered := range []string{"/etc/aeolus/\n", "/etc/aeolus-ft/\n"} {
					if !strings.Contains(string(b), covered) {
						t.Fatalf("the agent's keep list does not name %q, which a removal's list may", covered)
					}
				}
				os.WriteFile(root+own, b, 0o644)
			}
			if out, err := run(managerURL, "eth0", root+"/manager.crt"); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if got := exists(root + left); got == c.keepList {
				t.Errorf("after the join the removal's list is there: %v", got)
			}
			if c.keepList && !exists(root+own) {
				t.Error("the agent's own keep list is gone")
			}
		})
	}
}

// The first time an AP joins, aeolus-setup keeps its settings as they are
// then (0467), before anything of the join changes them; an AP that has
// joined before, whose settings are Aeolus's already, keeps none, and a
// copy once kept is never written over. With that copy, aeolus-setup
// remove -r puts the AP's settings back as they were: the two ends of it,
// one after the other.
func TestSetupKeepsTheSettingsFromBeforeTheJoin(t *testing.T) {
	root, run := setupRig(t)
	out, err := run(managerURL, "eth0", root+"/manager.crt")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !strings.Contains(out, "Kept this AP's settings as they are now") {
		t.Errorf("it does not say it kept them:\n%s", out)
	}
	if got := read(t, root+"/etc/aeolus/before-join.packages"); got != "wpad-basic-mbedtls\ndnsmasq\n" {
		t.Errorf("the packages from before are\n%s", got)
	}
	list, err := exec.Command("sh", "-c", "tar -tzf - <"+root+"/etc/aeolus/before-join.tar.gz").Output()
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(string(list))
	sort.Strings(names)
	if got := strings.Join(names, " "); got != "./dhcp ./luci ./network ./wireless" {
		t.Errorf("the copy holds %s", got)
	}
	if c := calls(root); !strings.Contains(c, "aeolus-packages required\n") || !strings.Contains(c, "aeolus start\n") {
		t.Errorf("the join did not go on:\n%s", c)
	}

	// Aeolus gives the AP its config, and the AP is joined again: the copy
	// from before the first join stays.
	kept := read(t, root+"/etc/aeolus/before-join.tar.gz")
	os.WriteFile(root+"/etc/config/wireless", []byte(wirelessNow), 0o644)
	os.WriteFile(root+"/etc/config/network", []byte(networkNow), 0o644)
	os.WriteFile(root+"/etc/aeolus/token", []byte("aeolusap1.secret\n"), 0o600)
	if out, err := run(managerURL, "eth0", root+"/manager.crt"); err != nil || strings.Contains(out, "Kept this AP's settings") {
		t.Fatalf("%v: %s", err, out)
	}
	os.Remove(root + "/etc/aeolus/token")
	if out, err := run(managerURL, "eth0", root+"/manager.crt"); err != nil || strings.Contains(out, "Kept this AP's settings") {
		t.Fatalf("%v: %s", err, out)
	}
	if read(t, root+"/etc/aeolus/before-join.tar.gz") != kept {
		t.Errorf("the copy from before the first join was written over")
	}

	// And remove -r, through aeolus-setup, puts them back.
	os.WriteFile(root+"/etc/config/aeolus", []byte(aeolusConfig), 0o644)
	if out, err := run("remove", "-r", "-y"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for p, want := range map[string]string{"wireless": wirelessBefore, "network": networkBefore} {
		if got := read(t, root+"/etc/config/"+p); got != want {
			t.Errorf("%s is\n%s", p, got)
		}
	}
	if exists(root+"/etc/aeolus") || exists(root+"/usr/sbin/aeolus-agent") {
		t.Errorf("the agent is still there")
	}

	// An AP that has a token when setup first sees it joined before
	// copies were kept: none is made, of settings that are Aeolus's.
	root, run = setupRig(t)
	os.MkdirAll(root+"/etc/aeolus", 0o755)
	os.WriteFile(root+"/etc/aeolus/token", []byte("aeolusap1.secret\n"), 0o600)
	if out, err := run(managerURL, "eth0", root+"/manager.crt"); err != nil || exists(root+"/etc/aeolus/before-join.tar.gz") {
		t.Fatalf("%v: %s", err, out)
	}
}
