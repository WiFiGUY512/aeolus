package api

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A number from the query: its default where it is not given, itself from 1
// to most, and a 400 that names it for anything else.
func TestIntParam(t *testing.T) {
	for _, c := range []struct {
		query string
		want  int
		bad   bool
	}{
		{"", 24, false}, {"?hours=1", 1, false}, {"?hours=720", 720, false},
		{"?hours=0", 0, true}, {"?hours=721", 0, true}, {"?hours=-3", 0, true}, {"?hours=2.5", 0, true}, {"?hours=day", 0, true},
	} {
		n, err := hoursOf(httptest.NewRequest("GET", "/v1/x"+c.query, nil), 24, 720)
		var ae *apiError
		if c.bad != (err != nil) || !c.bad && n != c.want || c.bad && (!errors.As(err, &ae) || ae.code != 400 || ae.msg != "hours: from 1 to 720") {
			t.Errorf("%q: %d, %v", c.query, n, err)
		}
	}
	if n, err := intParam(httptest.NewRequest("GET", "/v1/x?limit=7", nil), "limit", 20, 200); n != 7 || err != nil {
		t.Errorf("limit: %d, %v", n, err)
	}
}

// A node by its name, or by its ID where the tree has none.
func TestNamer(t *testing.T) {
	f := newFixture(t)
	name := namer(f.api.log.Snapshot().Org.Locations)
	if got := name("example"); got == "example" || got == "" {
		t.Errorf("the Org named %q", got)
	}
	if got := name(hierarchy.NodeID("ap-gone")); got != "ap-gone" {
		t.Errorf("a node no longer there named %q", got)
	}
}

// The part of a list a request asks for: 100 from the first unless said;
// how many from 1 to 500, how many to pass over from 0, and what to find,
// trimmed and in lower case, of 64 characters at most. A 400 that names the
// one that is wrong for anything else, as the lists of clients and of
// wired hosts each said for themselves before.
func TestPageOf(t *testing.T) {
	for _, c := range []struct {
		query         string
		limit, offset int
		find, bad     string
	}{
		{"", 100, 0, "", ""},
		{"?limit=1&offset=0", 1, 0, "", ""},
		{"?limit=500&offset=1200&q=%20Kitchen-PLUG%20", 500, 1200, "kitchen-plug", ""},
		{"?q=02:00:00:00:AA", 100, 0, "02:00:00:00:aa", ""},
		{"?q=" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", 100, 0, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", ""},
		{"?limit=0", 0, 0, "", "limit: from 1 to 500"},
		{"?limit=501", 0, 0, "", "limit: from 1 to 500"},
		{"?limit=x", 0, 0, "", "limit: from 1 to 500"},
		{"?offset=-1", 0, 0, "", "offset: 0 or more"},
		{"?offset=two", 0, 0, "", "offset: 0 or more"},
		{"?q=" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdefg", 0, 0, "", "q: at most 64 characters"},
	} {
		limit, offset, find, err := pageOf(httptest.NewRequest("GET", "/v1/x"+c.query, nil))
		var ae *apiError
		switch {
		case c.bad != "":
			if !errors.As(err, &ae) || ae.code != 400 || ae.msg != c.bad {
				t.Errorf("%q: %v, want a 400 saying %q", c.query, err, c.bad)
			}
		case err != nil || limit != c.limit || offset != c.offset || find != c.find:
			t.Errorf("%q: %d from %d of %q, %v", c.query, limit, offset, find, err)
		}
	}
}
