package onboard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// An AP is flashed only with an image that came whole and that its own
// sysupgrade takes, and the update is over once it has restarted.
func TestFlash(t *testing.T) {
	defer func(p, b, s time.Duration) { pollEvery, backLimit, stayLimit = p, b, s }(pollEvery, backLimit, stayLimit)
	pollEvery, backLimit, stayLimit = 10*time.Millisecond, 5*time.Second, 300*time.Millisecond
	const image = "an image"
	h := sha256.Sum256([]byte(image))
	sum := hex.EncodeToString(h[:])
	const old, renewed = "11111111-1111-1111-1111-111111111111\n", "22222222-2222-2222-2222-222222222222\n"
	for _, c := range []struct {
		name, free, sum, refuses string
		restarts, writes         bool
		want                     string
	}{
		{name: "flashed", free: "90000", sum: sum, restarts: true, writes: true},
		{name: "no room", free: "4000", sum: sum, want: "too little memory"},
		{name: "cut short", free: "90000", sum: strings.Repeat("0", 64), want: "nothing was written"},
		{name: "refused", free: "90000", sum: sum, refuses: "Image check failed.", want: "Image check failed."},
		{name: "it stays up", free: "90000", sum: sum, writes: true, want: "it did not flash itself: no space"},
	} {
		boot, got, wrote, polls := old, "", false, 0
		var mu sync.Mutex // each connection answers in a goroutine of its own
		f := serve(t, "", func(cmd, in string) (string, uint32, bool) {
			mu.Lock()
			defer mu.Unlock()
			switch {
			case strings.HasPrefix(cmd, "cat /proc"):
				if wrote && c.restarts {
					if polls++; polls < 3 {
						return "", 0, true // it is down
					}
					boot = renewed
				}
				return boot, 0, false
			case strings.Contains(cmd, "df -Pk"):
				return c.free + "\n", 0, false
			case strings.HasPrefix(cmd, "cat >"):
				got = in
			case strings.HasPrefix(cmd, "sha256sum"):
				return c.sum + "  /tmp/x\n", 0, false
			case strings.HasPrefix(cmd, "sysupgrade -T"):
				if c.refuses != "" {
					return c.refuses + "\n", 1, false
				}
			case strings.HasPrefix(cmd, "setsid sysupgrade"):
				wrote = true
			case strings.HasPrefix(cmd, "tail"):
				return "no space\n", 0, false
			}
			return "", 0, false
		})
		var steps []string
		at := f.target(t, "")
		err := Flash(context.Background(), &at, Image{R: strings.NewReader(image), Size: int64(len(image)), SHA256: sum, Release: "r2"},
			func(s, _ string) { steps = append(steps, s) })
		mu.Lock()
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
		if wrote != c.writes {
			t.Errorf("%s: written: %v", c.name, wrote)
		}
		if c.want == "" && (got != image || !slices.Contains(steps, "updating to r2, and restarting")) {
			t.Errorf("%s: %q %v", c.name, got, steps)
		}
		mu.Unlock()
	}
}
