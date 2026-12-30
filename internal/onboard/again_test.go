package onboard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

// An AP that comes back from its update at another address is found there by
// its host key, and the password goes to no other device on the way.
func TestFlashFindsItElsewhere(t *testing.T) {
	defer func(p, b, a, e time.Duration, n func(netip.Addr) []netip.AddrPort) {
		pollEvery, backLimit, seekAfter, seekEvery, near = p, b, a, e, n
	}(pollEvery, backLimit, seekAfter, seekEvery, near)
	pollEvery, backLimit, seekAfter, seekEvery = 10*time.Millisecond, 10*time.Second, 50*time.Millisecond, 20*time.Millisecond
	const image = "an image"
	h := sha256.Sum256([]byte(image))
	sum := hex.EncodeToString(h[:])
	stranger := serve(t, "another", func(string, string) (string, uint32, bool) { return "", 0, false })
	for _, taken := range []bool{false, true} {
		var mu sync.Mutex
		wrote := false
		f := serve(t, "secret", func(cmd, _ string) (string, uint32, bool) {
			mu.Lock()
			defer mu.Unlock()
			switch {
			case strings.HasPrefix(cmd, "cat /proc") && wrote:
				return "22222222-2222-2222-2222-222222222222\n", 0, false
			case strings.HasPrefix(cmd, "cat /proc"):
				return "11111111-1111-1111-1111-111111111111\n", 0, false
			case strings.Contains(cmd, "df -Pk"):
				return "90000\n", 0, false
			case strings.HasPrefix(cmd, "sha256sum"):
				return sum + "  /tmp/x\n", 0, false
			case strings.HasPrefix(cmd, "setsid sysupgrade"):
				wrote = true
			}
			return "", 0, false
		})
		at := f.target(t, "secret")
		// Where it was, once it is written: no one, or another device.
		old := netip.MustParseAddrPort("127.0.0.1:1")
		if taken {
			old = stranger.addr
		}
		near = func(netip.Addr) []netip.AddrPort { return []netip.AddrPort{old, stranger.addr, f.addr} }
		say := func(step, _ string) {
			if strings.HasPrefix(step, "updating") {
				at.Addr = old
			}
		}
		if err := Flash(context.Background(), &at, Image{R: strings.NewReader(image), Size: int64(len(image)), SHA256: sum, Release: "r2"}, say); err != nil {
			t.Fatalf("taken %v: %v", taken, err)
		}
		if at.Addr != f.addr {
			t.Errorf("taken %v: it is said to be at %s, not %s", taken, at.Addr, f.addr)
		}
	}
	stranger.mu.Lock()
	defer stranger.mu.Unlock()
	if len(stranger.tried) != 0 {
		t.Errorf("another device was given a password: %q", stranger.tried)
	}
}

// It is looked for on the /24 around where it was, and on no public network.
func TestNear(t *testing.T) {
	if n := near(netip.MustParseAddr("192.168.1.225")); len(n) != 254 || n[0].String() != "192.168.1.1:22" {
		t.Errorf("%d, %v", len(n), n[:min(1, len(n))])
	}
	for _, a := range []string{"8.8.8.8", "fd00::5"} {
		if n := near(netip.MustParseAddr(a)); n != nil {
			t.Errorf("%s: %d", a, len(n))
		}
	}
}
