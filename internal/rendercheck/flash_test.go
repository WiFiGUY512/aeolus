package rendercheck

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The flash script (0361), run against a directory of its own with a fetch
// and a sysupgrade of the test's: an image that came whole, is the one
// asked for, and that sysupgrade takes is flashed, after the copies of the
// packages were brought up to date; anything else is not, and says why.
func TestFlashChecksBeforeItWrites(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	script, err := filepath.Abs(filepath.Join(agentDir, "files", "usr", "libexec", "aeolus-firmware"))
	if err != nil {
		t.Fatal(err)
	}
	image := []byte(strings.Repeat("a sysupgrade image, as the manager keeps it. ", 400))
	sum := sha256.Sum256(image)
	sha := hex.EncodeToString(sum[:])

	type result struct {
		code    int
		said    string // the first line of its result: ok or failed
		why     string // the second
		flashed bool
		kept    bool // the copies of the packages were asked for
		image   bool // the image still lies in its directory
		tries   int
	}
	// run runs the script for an image of the size and hash given, with a
	// fetch that hands over served, a piece of it each try where short is
	// set, and a sysupgrade whose test says refuse where that is set.
	run := func(t *testing.T, sha string, size int, served []byte, short int, refuse string) result {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "work")
		write := func(name, text string) string {
			p := filepath.Join(root, name)
			if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
			return filepath.ToSlash(p)
		}
		src := write("served", string(served))
		// The fetch: the last argument is the address, -O names the file;
		// with -c it goes on from what the file holds.
		fetch := write("fetch", `#!/bin/sh
echo try >>"`+filepath.ToSlash(root)+`/tries"
while [ $# -gt 0 ]; do
	case $1 in -O) out=$2; shift ;; esac
	last=$1; shift
done
case $last in */v1/firmware/files/*) ;; *) exit 1 ;; esac
have=$(wc -c <"$out" 2>/dev/null | tr -d ' ')
have=${have:-0}
if [ "`+strconv.Itoa(short)+`" -gt 0 ]; then
	tail -c +$((have + 1)) "`+src+`" | head -c `+strconv.Itoa(short)+` >>"$out"
else
	tail -c +$((have + 1)) "`+src+`" >>"$out"
fi
`)
		upgrade := write("sysupgrade", `#!/bin/sh
if [ "$1" = -T ]; then
	[ -z "`+refuse+`" ] && exit 0
	echo "`+refuse+`"
	exit 1
fi
cp "$1" "`+filepath.ToSlash(root)+`/flashed"
`)
		packages := write("packages", `#!/bin/sh
echo "$1" >"`+filepath.ToSlash(root)+`/kept"
`)
		cmd := exec.Command(sh, script, "flash", sha, strconv.Itoa(size))
		cmd.Env = append(os.Environ(), "AEOLUS_FIRMWARE_DIR="+filepath.ToSlash(dir), "AEOLUS_URL=https://manager.example:8443/",
			"AEOLUS_FETCH=sh "+fetch, "AEOLUS_SYSUPGRADE=sh "+upgrade, "AEOLUS_PACKAGES="+packages,
			"AEOLUS_SAID_WAIT=1", "AEOLUS_RETRY_WAIT=0", "AEOLUS_KEEP_WAIT=20")
		out, err := cmd.CombinedOutput()
		r := result{}
		if ee, ok := err.(*exec.ExitError); ok {
			r.code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if raw, err := os.ReadFile(filepath.Join(dir, "result")); err == nil {
			lines := strings.SplitN(string(raw), "\n", 3)
			r.said = lines[0]
			if len(lines) > 1 {
				r.why = lines[1]
			}
		}
		_, err = os.Stat(filepath.Join(root, "flashed"))
		r.flashed = err == nil
		if raw, err := os.ReadFile(filepath.Join(root, "kept")); err == nil {
			r.kept = strings.TrimSpace(string(raw)) == "keep"
		}
		_, err = os.Stat(filepath.Join(dir, "image.bin"))
		r.image = err == nil
		if raw, err := os.ReadFile(filepath.Join(root, "tries")); err == nil {
			r.tries = strings.Count(string(raw), "try")
		}
		if t.Failed() {
			t.Logf("output:\n%s", out)
		}
		return r
	}

	t.Run("checked, kept, said, flashed", func(t *testing.T) {
		r := run(t, sha, len(image), image, 0, "")
		if r.said != "ok" || !r.flashed || !r.kept || r.tries != 1 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("a fetch cut short goes on from where it stopped", func(t *testing.T) {
		r := run(t, sha, len(image), image, len(image)/2+1, "")
		if r.said != "ok" || !r.flashed || r.tries != 2 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("an image that never comes whole", func(t *testing.T) {
		r := run(t, sha, len(image), image, 100, "")
		if r.said != "failed" || r.flashed || r.image || r.tries != 4 || !strings.Contains(r.why, "did not come whole") || r.code == 0 {
			t.Errorf("%+v", r)
		}
	})
	t.Run("another file of the same size", func(t *testing.T) {
		other := []byte(strings.Repeat("b", len(image)))
		r := run(t, sha, len(image), other, 0, "")
		if r.said != "failed" || r.flashed || r.kept || r.image || !strings.Contains(r.why, "SHA-256") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("more than the image", func(t *testing.T) {
		r := run(t, sha, len(image)-10, image, 0, "")
		if r.said != "failed" || r.flashed || !strings.Contains(r.why, "not the size") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("an image the AP's sysupgrade turns down", func(t *testing.T) {
		r := run(t, sha, len(image), image, 0, "Device netgear,r7800 not supported by this image")
		if r.said != "failed" || r.flashed || r.kept || r.image || !strings.Contains(r.why, "Device netgear,r7800 not supported by this image") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("no room for it", func(t *testing.T) {
		r := run(t, sha, 1<<50, image, 0, "")
		if r.said != "failed" || r.flashed || r.tries != 0 || !strings.Contains(r.why, "too little room") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("not asked as it is asked", func(t *testing.T) {
		for _, bad := range [][2]string{{"nothex", "10"}, {sha, "ten"}, {sha[:63], "10"}, {sha, ""}} {
			cmd := exec.Command(sh, script, "flash", bad[0], bad[1])
			cmd.Env = append(os.Environ(), "AEOLUS_FIRMWARE_DIR="+filepath.ToSlash(filepath.Join(t.TempDir(), "work")))
			if err := cmd.Run(); err == nil {
				t.Errorf("flash %q %q ran", bad[0], bad[1])
			}
		}
	})
}
