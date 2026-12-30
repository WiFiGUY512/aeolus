package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

// beacon calls as an AP at from does.
func (f *fixture) beacon(from, body string) int {
	r := httptest.NewRequest("POST", "/v1/hello", strings.NewReader(body))
	r.RemoteAddr = from
	w := httptest.NewRecorder()
	f.api.Handler().ServeHTTP(w, r)
	return w.Code
}

// eventually waits for what a look in the background does.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

// An AP with no manager says it is there (0475), and is listed with those a
// search finds, by what it says and the host key a look at it gave.
func TestBeacon(t *testing.T) {
	f := newFixture(t)
	if code := f.beacon("10.9.0.5:4000", "{}"); code != http.StatusNotFound {
		t.Fatalf("a manager with no agent to hand out: %d", code)
	}
	f.agents()
	f.api.WithInstall(Install{Script: []byte("x"), CertPEM: []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n")})
	f.api.adds.at1 = func(_ context.Context, a netip.AddrPort) (onboard.Found, bool) {
		return onboard.Found{Address: a.Addr().String(), HostKey: "k", OpenWrt: true}, a.Addr() != netip.MustParseAddr("10.9.0.6")
	}
	found := func() []any {
		code, b := f.do("GET", "/v1/add", "griff", nil)
		if code != 200 {
			t.Fatalf("%d %v", code, b)
		}
		return b["found"].([]any)
	}
	for from, want := range map[string]int{
		"10.9.0.5:4000":          http.StatusOK,
		"[::ffff:10.9.0.7]:4000": http.StatusOK,
		"10.9.0.6:4000":          http.StatusOK, // where nothing answers SSH
		"8.8.8.8:4000":           http.StatusForbidden,
		"127.0.0.1:4000":         http.StatusForbidden,
	} {
		if code := f.beacon(from, `{"model":"Arista C-360\u0007","release":{"description":"OpenWrt 25.12"}}`); code != want {
			t.Errorf("from %s: %d, want %d", from, code, want)
		}
	}
	eventually(t, "the two that answer are not listed", func() bool { return len(found()) == 2 })
	a := found()[0].(map[string]any)
	if a["address"] != "10.9.0.5" || a["host_key"] != "k" || a["says"] != "Arista C-360, OpenWrt 25.12" || a["ap"] != "" {
		t.Errorf("%v", a)
	}
	// What it says need not be sense, but is not without end.
	if code := f.beacon("10.9.0.5:4000", "not JSON"); code != http.StatusOK {
		t.Errorf("not JSON: %d", code)
	}
	if code := f.beacon("10.9.0.5:4000", strings.Repeat("x", helloBody+1)); code != http.StatusBadRequest {
		t.Errorf("too long: %d", code)
	}
}

// One that calls no more is gone from the list, and there is room for so
// many and no more.
func TestBeaconsKept(t *testing.T) {
	now := time.Now()
	b := &addBook{at1: func(_ context.Context, a netip.AddrPort) (onboard.Found, bool) {
		return onboard.Found{Address: a.Addr().String()}, true
	}}
	listed := func(at time.Time) int {
		b.mu.Lock()
		defer b.mu.Unlock()
		l, _ := b.withHeard(at)
		return len(l)
	}
	one := netip.MustParseAddr("10.9.0.5")
	if !b.hear(one, "", now) {
		t.Fatal("not heard")
	}
	eventually(t, "not listed", func() bool { return listed(now) == 1 })
	b.found = []onboard.Found{{Address: "10.9.0.5"}}
	if n := listed(now); n != 1 {
		t.Errorf("found by a search too: listed %d times", n)
	}
	b.found = nil
	if n := listed(now.Add(helloKept + time.Second)); n != 0 {
		t.Errorf("%d listed long after it called", n)
	}
	b.mu.Lock()
	for a := netip.MustParseAddr("10.10.0.1"); len(b.heard) < helloMost; a = a.Next() {
		b.heard[a] = &helloed{at: now}
	}
	b.mu.Unlock()
	if b.hear(netip.MustParseAddr("10.9.0.9"), "", now) {
		t.Error("more are kept than there is room for")
	}
	if !b.hear(one, "", now) {
		t.Error("one known is not heard when all the room is taken")
	}
	if !b.hear(netip.MustParseAddr("10.9.0.9"), "", now.Add(helloKept+time.Second)) {
		t.Error("the room of those long gone is not given back")
	}
}
