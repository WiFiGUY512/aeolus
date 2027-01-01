package api

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

type fakeFeeds struct {
	ok  bool
	err error
}

// Offers answers as it was told to.
func (f fakeFeeds) Offers(context.Context, string, string) (bool, error) { return f.ok, f.err }

// Adding APs (0474) is a shell as root on them: an operator of the whole
// Org has no part in it, and no address off a private network is signed in
// to, or one with no host key to know it by.
func TestAddAPsIsAnAdmins(t *testing.T) {
	f := newFixture(t)
	if code, _ := f.do("GET", "/v1/add", "griff", nil); code != 404 {
		t.Fatalf("a manager with no agent to hand out: %d", code)
	}
	f.agents()
	f.api.WithInstall(Install{Script: []byte("x"), CertPEM: []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n")})
	if code, b := f.do("GET", "/v1/add", "griff", nil); code != 200 || len(b["adding"].([]any)) != 0 {
		t.Fatalf("%d %v", code, b)
	}
	at := map[string]any{"address": "192.0.2.1", "host_key": "k", "user": "root", "password": "p"}
	for _, who := range []string{"claude", "office", "tenant"} {
		for _, r := range [][2]string{{"GET", "/v1/add"}, {"POST", "/v1/add/find"}, {"POST", "/v1/add/look"}, {"POST", "/v1/add/join"}} {
			if code, _ := f.do(r[0], r[1], who, at); code != 403 {
				t.Errorf("%s %s as %s: %d", r[0], r[1], who, code)
			}
		}
	}
	for _, a := range []string{"8.8.8.8", "127.0.0.1", "ap.lan", "8.8.8.0/24", "10.0.0.0/8"} {
		at["address"] = a
		for _, p := range []string{"look", "join"} {
			if code, _ := f.do("POST", "/v1/add/"+p, "griff", at); code != 400 {
				t.Errorf("%s at %s: %d", p, a, code)
			}
		}
		if code, _ := f.do("POST", "/v1/add/find", "griff", map[string]any{"address": a}); code != 400 {
			t.Errorf("find at %s: %d", a, code)
		}
	}
	if code, _ := f.do("POST", "/v1/add/look", "griff", map[string]any{"address": "10.0.0.5"}); code != 400 {
		t.Errorf("no host key: %d", code)
	}
}

func TestPackagesFor(t *testing.T) {
	port := onboard.AP{Build: "v1-2-gabc", Kernel: "6.18.64-r1"}
	for _, c := range []struct {
		feeds BuildFeeds
		ap    onboard.AP
		want  string
	}{
		{fakeFeeds{}, onboard.AP{}, packagesOwn},
		{nil, port, packagesUnknown},
		{fakeFeeds{ok: true}, port, packagesHere},
		{fakeFeeds{}, port, packagesNone},
		{fakeFeeds{err: errors.New("no internet")}, port, packagesUnknown},
	} {
		s := &Server{builds: c.feeds}
		if got := s.packagesFor(t.Context(), c.ap); got != c.want {
			t.Errorf("%+v: %s, want %s", c, got, c.want)
		}
	}
}

func TestAddBook(t *testing.T) {
	var b addBook
	at := func(n string) netip.AddrPort { return netip.MustParseAddrPort(n + ":22") }
	must(t, b.begin(at("10.0.0.1"), "griff", ""))
	if b.begin(at("10.0.0.1"), "griff", "") == nil {
		t.Error("one AP, added twice at once")
	}
	b.end(at("10.0.0.1"), &onboard.NeedPort{Ports: []string{"lan1", "lan2"}})
	if a := b.all(); len(a) != 1 || a[0].State != "failed" || strings.Join(a[0].Ports, " ") != "lan1 lan2" || a[0].Ended == nil {
		t.Errorf("%+v", a)
	}
	must(t, b.begin(at("10.0.0.1"), "griff", ""))
	b.end(at("10.0.0.1"), nil)
	if a := b.all(); len(a) != 1 || a[0].State != "done" || a[0].Error != "" {
		t.Errorf("%+v", a)
	}
	for _, n := range []string{"2", "3", "4", "5", "6", "7", "8", "9"} {
		must(t, b.begin(at("10.0.0."+n), "griff", ""))
	}
	if b.begin(at("10.0.0.10"), "griff", "") == nil {
		t.Error("a ninth at once")
	}
}

// An AP that has joined is moved into the site picked, in the name of who
// clicked; one adopted before is left where it is.
func TestAdoptAdded(t *testing.T) {
	f := newFixture(t)
	f.agents()
	f.api.WithInstall(Install{Script: []byte("x"), CertPEM: []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n")})
	ap, _ := f.enrolled()
	id := hierarchy.NodeID(ap)
	at := netip.MustParseAddrPort("10.0.0.1:22")
	parent := func() hierarchy.NodeID {
		n, _ := f.log.Snapshot().Org.Locations.Node(id)
		return n.Parent
	}
	macs := []string{"02:00:00:00:77:99", "bc:ff:4d:02:26:7a"}
	must(t, f.api.adds.begin(at, "griff", ""))
	must(t, f.api.adoptAdded(at, macs, "griff", "", "", nil, ""))
	if !f.log.Snapshot().Org.Locations.InIsolated(id) {
		t.Fatal("with no site it left New APs")
	}
	if err := f.api.adoptAdded(at, macs, "claude", "nowhere", "", nil, ""); err == nil {
		t.Error("adopted into a site that is not there")
	}
	site := f.log.Snapshot().Org.Locations.Root()
	must(t, f.api.adoptAdded(at, macs, "griff", site, "Kitchen AP", nil, ""))
	if parent() != site || f.api.adds.all()[0].AP != string(id) {
		t.Errorf("in %s, want %s: %+v", parent(), site, f.api.adds.all())
	}
	// It is named, and its hostname is what it came with (0476).
	st := f.log.Snapshot()
	n, _ := st.Org.Locations.Node(id)
	if h := change.HostnameOf(st.Org.Locations, id); n.Name != "Kitchen AP" || h == "" || strings.Contains(h, "Kitchen") {
		t.Errorf("named %q, its hostname %q", n.Name, h)
	}
	for name, want := range map[string]int{"kitchen ap": 409, "two\nlines": 400} {
		if code, _ := f.do("POST", "/v1/add/join", "griff", map[string]any{"address": "10.0.0.5", "host_key": "k", "site": string(site), "name": name}); code != want {
			t.Errorf("another named %q: %d, want %d", name, code, want)
		}
	}
	if err := f.api.adoptAdded(at, macs, "griff", site, "Kitchen AP", nil, ""); err == nil {
		t.Error("an AP adopted before was moved")
	}
	if err := f.api.adoptAdded(at, macs[:1], "griff", site, "", nil, ""); err == nil {
		t.Error("one that never enrolled")
	}
	for _, s := range []string{"nowhere", "landing-zone", string(id)} {
		if code, _ := f.do("POST", "/v1/add/join", "griff", map[string]any{"address": "10.0.0.5", "host_key": "k", "site": s}); code != 400 {
			t.Errorf("into %s: %d", s, code)
		}
	}
}

// The networks searched are those the manager's APs call from too.
func TestAPsAt(t *testing.T) {
	f := newFixture(t)
	if got := f.api.apsAt(); len(got) != 0 {
		t.Fatalf("before any called: %v", got)
	}
	ap := f.api.log.Snapshot().Org.Locations.APs()[0]
	for from, want := range map[string]int{"10.3.0.8": 1, "not an address": 0} {
		if err := f.conds.Seen(ap, from); err != nil {
			t.Fatal(err)
		}
		if got := f.api.apsAt(); len(got) != want || want == 1 && got[0] != netip.MustParseAddr(from) {
			t.Errorf("from %s: %v", from, got)
		}
	}
}
