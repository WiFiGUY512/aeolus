package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/api"
)

// The recorder asks the manager every GET route of its API (0438), as the
// API itself registered them, and keeps the answers. It knows the API's
// words alone, never the UI's: which routes there are the API says, what
// fills a route's {params} it reads from the API's own answers, and which
// query parameters matter it finds by asking.

// skipped are routes the demo cannot answer, by pattern or, ending in /, by
// prefix, each with why.
var skipped = []struct{ route, why string }{
	{"/v1/ap/", "what APs ask, not people"},
	{"/v1/live", "held open, an answer a line at a time"},
	{"/v1/clients/{mac}/trace/live", "held open, an answer a line at a time"},
	{"/v1/terminal/{id}", "a terminal, over a socket"},
	{"/v1/map/tiles/{z}/{x}/{y}", "read from a map service outside"},
	{"/v1/map/find", "read from a map service outside"},
	{"/v1/map/suggest", "read from a map service outside"},
	{"/v1/firmware/catalog", "read from download sites outside"},
	{"/v1/backups/{name}", "a file to keep, not an answer"},
	{"/v1/pcaps/{id}/file", "a file to keep, not an answer"},
	{"/v1/connections/{id}/capture", "a file to keep, not an answer"},
	{"/v1/firmware/files/{sha256}", "an image, for the APs to fetch"},
	{"/v1/register/{code}", "an invite's own page: its code is its credential"},
}

func skipOf(route string) string {
	for _, s := range skipped {
		if route == s.route || strings.HasSuffix(s.route, "/") && strings.HasPrefix(route, s.route) {
			return s.why
		}
	}
	return ""
}

// A source gives the values a {param} or query parameter takes: the values
// of one field wherever it is in the answer to a path, or, where match is
// set, what its first group finds in the answer; the path itself filled
// from the params already bound. With no path, field is the value.
type source struct{ from, field, match string }

// params are where each {param} of a route comes from: by route and param
// first, then by param alone.
var params = map[string][]source{
	"tree":                            {{"", "locations", ""}, {"", "services", ""}},
	"node":                            {{"/v1/trees/{tree}", "id", ""}},
	"mac":                             {{"/v1/clients?limit=500", "mac", ""}},
	"ap":                              {{"/v1/aps", "id", ""}},
	"/v1/accounts/{id}#id":            {{"/v1/accounts", "account", ""}},
	"/v1/aps/{ap}/actions/{id}#id":    {{"/v1/aps/{ap}/actions", "id", ""}},
	"/v1/recordings/{id}#id":          {{"/v1/recordings", "id", ""}},
	"/v1/bluetooth/devices/{mac}#mac": {{"/v1/bluetooth", "mac", ""}},
}

// queries are the query parameters tried on every route, each with where
// its values come from. Those that change a route's answer are kept for
// it, with every value; two that both do are tried together too.
var queries = map[string][]source{
	"under":  {{"/v1/trees/locations", "id", ""}},
	"at":     {{"/v1/trees/locations", "id", ""}},
	"mac":    {{"/v1/clients?limit=500", "mac", ""}},
	"client": {{"/v1/clients?limit=500", "mac", ""}},
	"ap":     {{"/v1/aps", "id", ""}},
	"band":   {{"", "2g", ""}, {"", "5g", ""}, {"", "6g", ""}},
	"hours":  {{"", "24", ""}, {"", "168", ""}},
	"ports":  {{"/v1/library", "id", ""}},
}

// few is how many values a query parameter has at most to be tried with
// another.
const few = 3

// together are query parameters a route takes only as a pair: the second's
// values come from the first's.
var together = []struct {
	a, b   string
	as, bs []source
}{
	{"folder", "network", []source{{"/v1/trees/services", "id", ""}}, []source{{"/v1/trees/services/nodes/{folder}", "", `"network\.([a-z0-9_-]+)\.ssid"`}}},
}

// A recorded answer: the query it was asked with, and the file of its body.
type entry struct {
	Query map[string]string
	File  string
}

func (e entry) MarshalJSON() ([]byte, error) { return json.Marshal([]any{e.Query, e.File}) }

type recorder struct {
	privacyErr error
	m          *manager
	routes     map[string][]entry // by path, its params filled
	bodies     map[string][]byte  // by file name
	cache      map[string]answer  // what was asked, by target
	covered    map[string]bool    // routes with an answer kept
}

func newRecorder(m *manager) *recorder {
	return &recorder{m: m, routes: map[string][]entry{}, bodies: map[string][]byte{}, cache: map[string]answer{}, covered: map[string]bool{}}
}

// get asks the manager a target as the demo's account, once.
func (r *recorder) get(target string) answer {
	if a, ok := r.cache[target]; ok {
		return a
	}
	a := r.m.ask("GET", target, r.m.token, nil)
	r.cache[target] = a
	return a
}

// values is a source's values, the params bound so far filled in.
func (r *recorder) values(srcs []source, bound map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range srcs {
		if s.from == "" {
			out = append(out, s.field)
			continue
		}
		a := r.get(fill(s.from, bound, true))
		if a.status != 200 {
			continue
		}
		var found []string
		if s.match != "" {
			for _, m := range regexp.MustCompile(s.match).FindAllSubmatch(a.body, -1) {
				found = append(found, string(m[1]))
			}
		} else {
			var v any
			if json.Unmarshal(a.body, &v) != nil {
				continue
			}
			found = fieldValues(v, s.field)
		}
		for _, x := range found {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	return out
}

// fieldValues is every value of a field, wherever it is, as text.
func fieldValues(v any, field string) []string {
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if k == field {
					switch x := t[k].(type) {
					case string:
						if x != "" {
							out = append(out, x)
						}
					case float64:
						out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
					}
				}
				walk(t[k])
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		}
	}
	walk(v)
	return out
}

var paramRE = regexp.MustCompile(`\{([a-z0-9]+)\}`)

// fill puts bound params into a route, escaped for a request where escape.
func fill(route string, bound map[string]string, escape bool) string {
	return paramRE.ReplaceAllStringFunc(route, func(p string) string {
		v := bound[p[1:len(p)-1]]
		if escape {
			return url.PathEscape(v)
		}
		return v
	})
}

// expand is every way a route's params can be filled.
func (r *recorder) expand(route string) ([]map[string]string, error) {
	out := []map[string]string{{}}
	for _, m := range paramRE.FindAllStringSubmatch(route, -1) {
		p := m[1]
		srcs, ok := params[route+"#"+p]
		if !ok {
			srcs, ok = params[p]
		}
		if !ok {
			return nil, fmt.Errorf("%s: nothing says where {%s} comes from", route, p)
		}
		var next []map[string]string
		for _, b := range out {
			for _, v := range r.values(srcs, b) {
				nb := map[string]string{p: v}
				for k, x := range b {
					nb[k] = x
				}
				next = append(next, nb)
			}
		}
		out = next
	}
	return out, nil
}

// keep records an answer for a path and query, if it is JSON that came.
func (r *recorder) keep(route, path string, q map[string]string, a answer) bool {
	if a.status != 200 || !strings.HasPrefix(a.ctype, "application/json") {
		return false
	}
	// The About dialog in a public demo must always point to the public tree.
	a.body = bytes.ReplaceAll(a.body, []byte(api.Source), []byte("https://github.com/WiFiGUY512/aeolus"))
	var err error
	a.body, err = demoDetails(path, a.body)
	if err != nil {
		r.privacyErr = err
		return false
	}
	sum := sha256.Sum256(a.body)
	name := hex.EncodeToString(sum[:8]) + ".json"
	r.bodies[name] = a.body
	for _, e := range r.routes[path] {
		if sameQuery(e.Query, q) {
			return true
		}
	}
	r.routes[path] = append(r.routes[path], entry{Query: q, File: name})
	r.covered[route] = true
	return true
}

// same says two answers say the same: their JSON alike, lists in any
// order, as the manager gives some in no set order.
func same(a, b answer) bool {
	if a.status != b.status {
		return false
	}
	return bytes.Equal(a.body, b.body) || canon(a.body) == canon(b.body)
}

// canon is a JSON body with every list sorted, for comparing.
func canon(b []byte) string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return string(b)
	}
	var walk func(any) any
	walk = func(v any) any {
		switch t := v.(type) {
		case map[string]any:
			for k, x := range t {
				t[k] = walk(x)
			}
		case []any:
			keys := make([]string, len(t))
			for i, x := range t {
				t[i] = walk(x)
				k, _ := json.Marshal(t[i])
				keys[i] = string(k)
			}
			sort.Strings(keys)
			out := make([]any, len(keys))
			for i, k := range keys {
				out[i] = json.RawMessage(k)
			}
			return out
		}
		return v
	}
	out, _ := json.Marshal(walk(v))
	return string(out)
}

func sameQuery(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func target(path string, q map[string]string) string {
	if len(q) == 0 {
		return path
	}
	v := url.Values{}
	for k, x := range q {
		v.Set(k, x)
	}
	return path + "?" + v.Encode()
}

// record asks one route every way its params fill, bare and with the query
// parameters that change its answer.
func (r *recorder) record(route string) error {
	// The Org pages require both a view and a node. Their timestamps
	// change on every read, so record these combinations explicitly.
	if route == "/v1/summary" {
		for _, view := range []string{"overview", "aps", "clients", "networks"} {
			for _, band := range []string{"", "2g", "5g", "6g"} {
				if view == "networks" && band != "" {
					continue
				}
				q := map[string]string{"of": view, "node": orgNode}
				if band != "" {
					q["band"] = band
				}
				a := r.get(target(route, q))
				if !r.keep(route, route, q, a) {
					return fmt.Errorf("record %s: %d %s", q, a.status, a.body)
				}
			}
		}
		return nil
	}
	if route == "/v1/connections" {
		for _, node := range r.values(queries["under"], nil) {
			q := map[string]string{"outcome": "failed", "under": node}
			r.keep(route, route, q, r.get(target(route, q)))
		}
	}
	fills, err := r.expand(route)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(queries))
	for k := range queries {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, b := range fills {
		path, req := fill(route, b, false), fill(route, b, true)
		bare := r.get(req)
		r.keep(route, path, map[string]string{}, bare)
		// An answer that differs each time it is asked (the manager's own
		// memory, a list in no set order) says nothing of what a query
		// changes: it is kept bare.
		if again := r.m.ask("GET", req, r.m.token, nil); !same(again, bare) {
			continue
		}
		// differs asks t, then each it is held against, at once: an answer
		// that says how long ago something was changes as the seconds pass,
		// so it is held against one asked with it, not long before.
		differs := func(t string, against ...string) (answer, bool) {
			a := r.m.ask("GET", t, r.m.token, nil)
			if a.status != 200 {
				return a, false
			}
			for _, x := range against {
				if !same(a, r.m.ask("GET", x, r.m.token, nil)) {
					return a, true
				}
			}
			return a, false
		}
		for _, t := range together {
			for _, v := range r.values(t.as, nil) {
				for _, w := range r.values(t.bs, map[string]string{t.a: v}) {
					qq := map[string]string{t.a: v, t.b: w}
					if a, ok := differs(target(req, qq), req); ok {
						r.keep(route, path, qq, a)
					}
				}
			}
		}
		// A query parameter matters where its first or last value changes
		// the answer; then every value of it that does is kept.
		var matter []string
		vals := map[string][]string{}
		for _, q := range names {
			vs := r.values(queries[q], nil)
			if len(vs) == 0 {
				continue
			}
			_, first := differs(target(req, map[string]string{q: vs[0]}), req)
			if _, last := differs(target(req, map[string]string{q: vs[len(vs)-1]}), req); !first && !last {
				continue
			}
			matter = append(matter, q)
			vals[q] = vs
			for _, v := range vs {
				qq := map[string]string{q: v}
				if a, ok := differs(target(req, qq), req); ok {
					r.keep(route, path, qq, a)
				}
			}
		}
		// Two that matter are tried together where one of them has but a
		// few values (a band, a span of hours): two of many each would be
		// every client in every folder. A pair is kept where it differs
		// from either alone: the page picks the answer whose query is most
		// like its own.
		for i := 0; i < len(matter); i++ {
			for j := i + 1; j < len(matter); j++ {
				if len(vals[matter[i]]) > few && len(vals[matter[j]]) > few {
					continue
				}
				for _, v := range vals[matter[i]] {
					for _, w := range vals[matter[j]] {
						qq := map[string]string{matter[i]: v, matter[j]: w}
						one, other := target(req, map[string]string{matter[i]: v}), target(req, map[string]string{matter[j]: w})
						if a, ok := differs(target(req, qq), one, other); ok {
							r.keep(route, path, qq, a)
						}
					}
				}
			}
		}
	}
	return nil
}

// getRoutes are the API's GET routes, of its own (/v1/) and its health,
// from the patterns it registered.
func getRoutes(patterns []string) []string {
	var out []string
	for _, p := range patterns {
		if r, ok := strings.CutPrefix(p, "GET "); ok && (strings.HasPrefix(r, "/v1/") || r == "/healthz") && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

// later is where a route comes in the recording: 0 for the first ones.
func later(route string) int {
	if route == "/v1/summary" {
		return 0
	}
	return 1
}

// coverage is what became of each route: kept, skipped and why, or asked
// with no answer to keep.
type coverage struct {
	Routes  int               `json:"routes"`
	Kept    []string          `json:"kept"`
	Skipped map[string]string `json:"skipped"`
	Empty   []string          `json:"empty"`
}

// recordAll records every route; a route the recorder cannot fill fails it.
// The Org pages' summaries come first: they leave out an AP not heard from
// for some minutes, each AP reports but once here, and recording the rest
// takes longer than that on a slow machine, as under the race detector.
func (r *recorder) recordAll(routes []string) (coverage, error) {
	c := coverage{Routes: len(routes), Skipped: map[string]string{}}
	routes = slices.Clone(routes)
	slices.SortStableFunc(routes, func(a, b string) int {
		return cmp.Compare(later(a), later(b))
	})
	for _, rt := range routes {
		if why := skipOf(rt); why != "" {
			c.Skipped[rt] = why
			continue
		}
		if err := r.record(rt); err != nil {
			return c, err
		}
		if r.privacyErr != nil {
			return c, r.privacyErr
		}
		if r.covered[rt] {
			c.Kept = append(c.Kept, rt)
		} else {
			c.Empty = append(c.Empty, rt)
		}
	}
	return c, nil
}

// write puts the recording in dir: index.json, the paths and their
// answers' files, with the time it was made, and each body once.
func (r *recorder) write(dir string, now int64, c coverage) error {
	for _, es := range r.routes {
		sort.Slice(es, func(i, j int) bool { return target("", es[i].Query) < target("", es[j].Query) })
	}
	b, err := json.Marshal(map[string]any{"now": now, "routes": r.routes, "coverage": c})
	if err != nil {
		return err
	}
	if err := checkRecording(b); err != nil {
		return fmt.Errorf("index: %w", err)
	}
	for name, data := range r.bodies {
		if err := checkRecording(data); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, b := range r.bodies {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, "index.json"), b, 0o644)
}
