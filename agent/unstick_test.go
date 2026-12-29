package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeSleep is a second that takes a thirtieth of one: the AP's uptime goes
// on by what was asked. At FREE the lock comes free, and at END the test
// is over, between two looks: a look cut short would leave its child behind.
const fakeSleep = `#!/bin/sh
read -r s _ <$ROOT/uptime
s=$((s + $1))
echo "$s 0" >$ROOT/uptime
if [ -n "$FREE" ] && [ $s -ge $FREE ] && [ -p $ROOT/net/lan1/speed ]; then
	rm $ROOT/net/lan1/speed
	echo 1000 >$ROOT/net/lan1/speed
fi
[ $1 -gt 1 ] || exec /bin/sleep 0.03
[ $s -lt $END ] || kill $PPID
`

// aeolus-unstick (0473) restarts an AP whose kernel's network lock stays
// stuck for five minutes, and no other: not while its ports answer, not
// where the lock comes free, not in a test window. After such a restart the
// next is given half an hour. A port whose speed waits on the lock is stood
// in for by a pipe nobody writes to.
func TestUnstick(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs named pipes")
	}
	script, err := Files.ReadFile("files/usr/sbin/aeolus-unstick")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name             string
		up, free, end    int
		stuck, ours, win bool
		runs             string // a program that runs on the AP meanwhile
		from, to         int    // when it restarts, by the uptime; 0 for never
		says             string
	}{
		{name: "answers", up: 5000, end: 9000},
		{name: "stuck", up: 5000, end: 9000, stuck: true, from: 5300, to: 5420, says: "restarting the AP"},
		{name: "stuck soon after an ordinary start", up: 60, end: 4000, stuck: true, from: 360, to: 480, says: "restarting the AP"},
		{name: "stuck again after its own restart", up: 60, end: 4000, stuck: true, ours: true, from: 1860, to: 1980, says: "the AP was restarted because"},
		{name: "comes free", up: 5000, free: 5200, end: 9000, stuck: true, says: "is free again"},
		{name: "while an image is written", up: 5000, end: 9000, stuck: true, runs: "mtd", from: 6800, to: 6920, says: "restarting the AP"},
		{name: "while something else runs", up: 5000, end: 9000, stuck: true, runs: "mtdblock0", from: 5300, to: 5420, says: "restarting the AP"},
		{name: "in a test window", up: 5000, end: 9000, stuck: true, win: true, says: "did not come free"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			for _, d := range []string{bin, root + "/net/lan1/device", root + "/net/lo", root + "/etc", root + "/proc/77"} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			window := "exit 1"
			if c.win {
				window = "echo 9999999999"
			}
			files := map[string]string{
				root + "/unstick": strings.NewReplacer("NET=/sys/class/net", "NET="+root+"/net", "RUN=/var/run/", "RUN="+root+"/run-",
					"KEPT=/etc/aeolus/", "KEPT="+root+"/etc/", "SYSRQ=/proc/sysrq-trigger", "SYSRQ="+root+"/sysrq", "/proc/uptime", root+"/uptime", "/proc/[0-9]", root+"/proc/[0-9]").Replace(string(script)),
				root + "/proc/77/comm": c.runs + "\n",
				root + "/etc/unstuck":  "the time before\n",
				root + "/uptime":       strconv.Itoa(c.up) + " 0\n",
				bin + "/sleep":         fakeSleep,
				bin + "/logger":        "#!/bin/sh\nshift 3\necho \"$@\" >>$ROOT/log\n",
				bin + "/uci":           "#!/bin/sh\n" + window + "\n",
				bin + "/dmesg":         "#!/bin/sh\necho blocked for more than\n",
				bin + "/sync":          "#!/bin/sh\n",
				bin + "/reboot":        "#!/bin/sh\ncat $ROOT/uptime >$ROOT/rebooted\nkill $PPID\n",
			}
			if c.ours {
				files[root+"/etc/unstuck.again"] = ""
			}
			if !c.stuck {
				files[root+"/net/lan1/speed"] = "1000\n"
			}
			for p, body := range files {
				if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if c.stuck {
				if out, err := exec.Command("mkfifo", root+"/net/lan1/speed").CombinedOutput(); err != nil {
					t.Skipf("no named pipes: %s", out)
				}
			}
			free := ""
			if c.free > 0 {
				free = strconv.Itoa(c.free)
			}
			cmd := exec.Command("sh", root+"/unstick")
			cmd.WaitDelay = 5 * time.Second
			cmd.Env = []string{"ROOT=" + root, "PATH=" + bin + ":/usr/bin:/bin", "END=" + strconv.Itoa(c.end), "FREE=" + free}
			out, _ := cmd.CombinedOutput() // it is killed, at the end or at the restart
			read := func(p string) string { b, _ := os.ReadFile(root + p); return string(b) }
			log := read("/log")
			if !strings.Contains(log, c.says) {
				t.Errorf("it does not say %q:\n%s%s", c.says, log, out)
			}
			at := 0
			if f := strings.Fields(read("/rebooted")); len(f) > 0 {
				at, _ = strconv.Atoi(f[0])
			}
			if c.from == 0 {
				if at != 0 || read("/sysrq") != "" {
					t.Fatalf("restarted the AP at %d s:\n%s", at, log)
				}
				return
			}
			if at < c.from || at > c.to {
				t.Errorf("restarted at %d s, want %d to %d:\n%s%s", at, c.from, c.to, log, out)
			}
			if got := strings.TrimSpace(read("/sysrq")); got != "b" {
				t.Errorf("last told the kernel %q, want b", got)
			}
			if !strings.Contains(read("/etc/unstuck"), "blocked for more than") {
				t.Errorf("what the kernel said is not kept: %q", read("/etc/unstuck"))
			}
			if got := read("/etc/unstuck.1"); got != "the time before\n" {
				t.Errorf("of the time before it keeps %q", got)
			}
			if _, err := os.Stat(root + "/etc/unstuck.again"); err != nil {
				t.Error("the next start is not told of the restart")
			}
		})
	}
}
