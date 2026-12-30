package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

// The beacon (0475): an AP with no manager, and the small package
// aeolus-find on it, finds this manager by its name and says that it is
// there. It is listed under New APs with those a search finds, wherever its
// network is. Nobody has signed in to say so, so what it says is taken for
// little: only that the address the call came from may have an AP, which is
// then asked for its SSH host key as a search asks it.

const (
	helloBody  = 8 << 10          // what a device says of itself, at the most
	helloKept  = 25 * time.Minute // a beacon calls each 10 minutes: it missed two
	helloMost  = 256              // devices kept at once
	helloAgain = time.Minute      // the least between two looks at one
	helloLooks = 4                // looks at once
	helloWords = 80               // characters of its model or release shown
)

// helloed is a device that has said it is there.
type helloed struct {
	at      time.Time // when it last did
	says    string    // the model and release it gives, in its own words
	looked  time.Time // when it was last asked for its host key
	looking bool
	found   *onboard.Found // what that gave; nil where nothing answered
}

// hello is POST /v1/hello, with what "ubus call system board" prints for a
// body. It needs no token. {heard: true}, by which a beacon knows a manager
// that lists it from one that does not know the call.
func (s *Server) hello(w http.ResponseWriter, r *http.Request) {
	if s.install == nil || s.agents == nil {
		s.fail(w, r, "", &apiError{http.StatusNotFound, "this manager hands out no agent"})
		return
	}
	addr, err := netip.ParseAddr(source(r))
	if addr = addr.Unmap(); err != nil || !addr.IsPrivate() {
		s.fail(w, r, "", &apiError{http.StatusForbidden, "a beacon is heard from a private network alone"})
		return
	}
	var board struct {
		Model   string `json:"model"`
		Release struct {
			Description string `json:"description"`
		} `json:"release"`
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, helloBody))
	if err != nil {
		s.fail(w, r, "", badRequest("more than a beacon has to say"))
		return
	}
	_ = json.Unmarshal(b, &board) // one that cannot say what it is, is there all the same
	says := []string{}
	for _, x := range []string{board.Model, board.Release.Description} {
		if x = plainWords(x); x != "" {
			says = append(says, x)
		}
	}
	if !s.adds.hear(addr, strings.Join(says, ", "), time.Now()) {
		s.fail(w, r, "", &apiError{http.StatusServiceUnavailable, "too many call at once: call again in a minute"})
		return
	}
	// 200, not 202: uclient-fetch, which a beacon asks with, takes 202 for a failure.
	writeJSON(w, http.StatusOK, map[string]bool{"heard": true})
}

// plainWords is s as it may be shown: printable, and no longer than a line.
func plainWords(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
	if rs := []rune(s); len(rs) > helloWords {
		s = string(rs[:helloWords])
	}
	return s
}

// hear notes a device that says it is there, and has it looked at unless it
// was just now. False where there is no room for another.
func (b *addBook) hear(addr netip.Addr, says string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	looks := 0
	for k, x := range b.heard {
		if x.looking {
			looks++
		} else if now.Sub(x.at) > helloKept {
			delete(b.heard, k)
		}
	}
	x := b.heard[addr]
	if x == nil {
		if len(b.heard) >= helloMost || looks >= helloLooks {
			return false
		}
		if b.heard == nil {
			b.heard = map[netip.Addr]*helloed{}
		}
		x = &helloed{}
		b.heard[addr] = x
		slog.Info("an AP's beacon is heard", "address", addr, "says", says)
	}
	x.at, x.says = now, says
	if x.looking || now.Sub(x.looked) < helloAgain || looks >= helloLooks {
		return true
	}
	x.looking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		f, ok := b.ask(ctx, netip.AddrPortFrom(addr, 22))
		b.mu.Lock()
		defer b.mu.Unlock()
		x.looking, x.looked, x.found = false, time.Now(), nil
		if ok {
			x.found = &f
		}
	}()
	return true
}

// ask is onboard.At, or a test's own.
func (b *addBook) ask(ctx context.Context, addr netip.AddrPort) (onboard.Found, bool) {
	if b.at1 != nil {
		return b.at1(ctx, addr)
	}
	return onboard.At(ctx, addr)
}

// withHeard is what a search found and the devices heard since that a look
// found too, each once, and what each of those heard says of itself, by
// address. The caller holds b.mu.
func (b *addBook) withHeard(now time.Time) ([]onboard.Found, map[string]string) {
	out := append([]onboard.Found{}, b.found...)
	there := map[string]bool{}
	for _, f := range out {
		there[f.Address] = true
	}
	says := map[string]string{}
	for _, x := range b.heard {
		if x.found == nil || now.Sub(x.at) > helloKept {
			continue
		}
		says[x.found.Address] = x.says
		if !there[x.found.Address] {
			out = append(out, *x.found)
		}
	}
	onboard.Sort(out)
	return out, says
}
