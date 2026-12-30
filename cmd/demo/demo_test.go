package main

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// nothing are routes the made-up Org has nothing for, each with why. A
// route the recorder asks with no answer to keep, and not here, fails the
// test: a new route is recorded, skipped with a reason, or named here.
var nothing = map[string]string{
	"/v1/aps/{ap}/actions/{id}":   "no AP has been asked to do anything",
	"/v1/bluetooth/devices/{mac}": "no AP has a Bluetooth radio",
	"/v1/install/line":            "the demo hands out no agent to join an AP with",
	"/v1/add":                     "nor signs in to one to add it",
	"/v1/recordings/{id}":         "nothing has been recorded",
	"/v1/switches/port":           "no switch is read",
}

// The demo is made once for the tests below: it runs a whole manager.
var made struct {
	dir string
	c   coverage
	err error
}

func demo(t *testing.T) (string, coverage) {
	t.Helper()
	if made.dir == "" && made.err == nil {
		dir, err := os.MkdirTemp("", "aeolus-demo-test-")
		if err != nil {
			t.Fatal(err)
		}
		made.dir = dir
		made.c, made.err = build(filepath.Join(dir, "demo"))
	}
	if made.err != nil {
		t.Fatal(made.err)
	}
	return filepath.Join(made.dir, "demo"), made.c
}

func TestMain(m *testing.M) {
	code := m.Run()
	if made.dir != "" {
		os.RemoveAll(made.dir)
	}
	os.Exit(code)
}

// Every GET route is recorded, skipped for a reason, or has nothing in the
// made-up Org.
func TestEveryRoute(t *testing.T) {
	_, c := demo(t)
	if c.Routes < 90 {
		t.Errorf("only %d routes: the API's own list was not read", c.Routes)
	}
	for _, r := range c.Empty {
		if nothing[r] == "" {
			t.Errorf("%s: asked, nothing kept, and nothing says why", r)
		}
	}
	for r := range nothing {
		for _, k := range c.Kept {
			if k == r {
				t.Errorf("%s is named as having nothing, but was recorded", r)
			}
		}
	}
	if len(c.Kept) < 60 {
		t.Errorf("only %d routes recorded", len(c.Kept))
	}
}

type index struct {
	Now    int64                          `json:"now"`
	Routes map[string][][]json.RawMessage `json:"routes"`
}

func readIndex(t *testing.T, dir string) index {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "demo-data", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var x index
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	return x
}

// answerOf is the recorded body a page asking path with q is given, as
// demo.js picks it: of those whose query q has all of, the one with most.
func answerOf(t *testing.T, dir string, x index, path string, q map[string]string) string {
	t.Helper()
	best, size := "", -1
	for _, e := range x.Routes[path] {
		var want map[string]string
		var file string
		if json.Unmarshal(e[0], &want) != nil || json.Unmarshal(e[1], &file) != nil {
			t.Fatalf("%s: an entry that is not a query and a file", path)
		}
		all := true
		for k, v := range want {
			if q[k] != v {
				all = false
			}
		}
		if all && len(want) > size {
			best, size = file, len(want)
		}
	}
	if best == "" {
		t.Fatalf("%s %v: nothing recorded answers it", path, q)
	}
	b, err := os.ReadFile(filepath.Join(dir, "demo-data", best))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every file the index names is there and is JSON; the pages people look
// at first have what they show.
func TestRecording(t *testing.T) {
	dir, _ := demo(t)
	x := readIndex(t, dir)
	if x.Now == 0 {
		t.Error("the index does not say when it was recorded")
	}
	for path, es := range x.Routes {
		for _, e := range es {
			var file string
			if len(e) != 2 || json.Unmarshal(e[1], &file) != nil {
				t.Fatalf("%s: an entry that is not a query and a file", path)
			}
			b, err := os.ReadFile(filepath.Join(dir, "demo-data", file))
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			if !json.Valid(b) {
				t.Errorf("%s: %s is not JSON", path, file)
			}
		}
	}
	for _, c := range []struct {
		path string
		q    map[string]string
		want []string
	}{
		{"/v1/whoami", nil, []string{account}},
		{"/v1/summary", map[string]string{"node": orgNode, "of": "overview", "band": "5g"}, []string{"Ballroom", "Lobby", "Stage"}},
		{"/v1/summary", map[string]string{"node": orgNode, "of": "clients"}, []string{"Banquet-iPad"}},
		{"/v1/summary", map[string]string{"node": orgNode, "of": "networks"}, []string{"Tideway Staff"}},
		{"/v1/summary", map[string]string{"node": orgNode, "of": "aps"}, []string{"Ballroom", "OpenWrt One", "Netgear R7800", "Arista C-360", "GL.iNet GL-MT6000", "Linksys E8450", "scan_radio"}},
		{"/v1/connections", map[string]string{"outcome": "failed", "under": orgNode}, []string{"wrong passphrase", "probes"}},
		{"/v1/aps", nil, []string{"Lobby", "Reception", "Ballroom", "Terrace", "Stage"}},
		{"/v1/clients", map[string]string{"under": orgNode, "q": "", "limit": "100", "offset": "0"}, []string{"Pixel-8", "ESP_1A2B3C", "Roku-Ultra"}},
		{"/v1/clients/02:00:00:00:01:01", map[string]string{"hours": "24"}, []string{"Pixel-8"}},
		{"/v1/minutes", map[string]string{"mac": "02:00:00:00:01:01", "hours": "24"}, []string{"Lobby"}},
		{"/v1/airspace", map[string]string{"under": orgNode, "hours": "24"}, []string{"Neighbor-Net", "Coffee Shop Guest"}},
		{"/v1/threats", map[string]string{"under": orgNode, "hours": "24"}, []string{"aa:bb:cc:94:00:01"}},
		{"/v1/clientmap", map[string]string{"under": orgNode, "band": "5g"}, []string{"02:00:00:00:01:01"}},
		// Usage shows only the ten busiest clients. Both streams make the
		// cut all day, while the phones trade places as the hours change.
		{"/v1/usage", map[string]string{"under": orgNode, "hours": "24"}, []string{"Roku-Ultra", "lobby-audio", "Ballroom"}},
		{"/v1/changes", nil, []string{"Tideway Staff"}},
		{"/v1/trees/locations", nil, []string{orgName, "Main building", "Pavilion"}},
	} {
		// Go's JSON writes &, < and > escaped.
		got := strings.NewReplacer(`\u0026`, "&", `\u003c`, "<", `\u003e`, ">").Replace(answerOf(t, dir, x, c.path, c.q))
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s %v: no %q in %.200s", c.path, c.q, w, got)
			}
		}
	}
}

// The copy of the UI names nothing under /ui/, so it works under any path,
// and each page runs demo.js.
func TestSite(t *testing.T) {
	dir, _ := demo(t)
	for _, f := range []string{"index.html", "app.js", "demo.js", "demo.css"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !rewritten[filepath.Ext(p)] || strings.Contains(filepath.ToSlash(p), "/vendor/") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !utf8.Valid(b) {
			t.Errorf("%s is not UTF-8", p)
		}
		for _, q := range []string{"url(/ui/", `"/ui/`, `'/ui/`, "`/ui/"} {
			if strings.Contains(string(b), q) {
				t.Errorf("%s still names %s", p, q)
			}
		}
		if filepath.Ext(p) == ".html" && !strings.Contains(string(b), `<script src="./demo.js"></script>`) {
			t.Errorf("%s does not run demo.js", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOfflineViews(t *testing.T) {
	dir, _ := demo(t)
	for name, want := range map[string]string{"advisor.js": "Advisor reviews Wi-Fi issues", "placemap.js": "Map tiles are offline"} {
		b, err := os.ReadFile(filepath.Join(dir, "views", name))
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("missing offline explanation in %s", name)
		}
	}
}

// rules are publishing's: what must never be in what is published, and the
// MACs it leaves as they are.
func rules(t *testing.T) (denied []string, literal []string, patterns []*regexp.Regexp, keep []*regexp.Regexp) {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "publish", "rules.txt"))
	if os.IsNotExist(err) {
		t.Skip("no publishing rules here: this is the published tree")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		kind, rest, ok := strings.Cut(sc.Text(), "\t")
		if !ok || strings.HasPrefix(kind, "#") {
			continue
		}
		what, _, _ := strings.Cut(rest, "\t")
		switch kind {
		case "deny":
			denied = append(denied, strings.ToLower(what))
		case "literal":
			literal = append(literal, strings.ToLower(what))
		case "regex":
			patterns = append(patterns, regexp.MustCompile(what))
		case "keepmac":
			keep = append(keep, regexp.MustCompile(what))
		}
	}
	if len(denied) == 0 || len(keep) == 0 {
		t.Fatal("publishing's rules were not read")
	}
	return denied, literal, patterns, keep
}

// colonHex is a run of hex bytes with colons between: a MAC where it is
// six of them, a fingerprint where it is more.
var colonHex = regexp.MustCompile(`[0-9a-f]{2}(?::[0-9a-f]{2})+`)

// Nothing publishing denies or replaces is in what the demo recorded or in
// its own files beside the UI, and every MAC recorded is one publishing
// leaves alone. What the seeding says, it says in the recording. The copy
// of the UI is not looked at: publishing sees to the UI's files.
func TestNothingDenied(t *testing.T) {
	dir, _ := demo(t)
	denied, literal, patterns, keep := rules(t)
	var files []string
	for _, glob := range []string{filepath.Join(dir, "demo-data", "*"), filepath.Join(dir, "demo.*"), filepath.Join("web", "*")} {
		m, err := filepath.Glob(glob)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) < 10 {
		t.Fatalf("only %d files to look at", len(files))
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		low := strings.ToLower(string(b))
		for _, x := range denied {
			if strings.Contains(low, x) {
				t.Errorf("%s holds %q, which publishing denies", p, x)
			}
		}
		for _, x := range literal {
			if strings.Contains(low, x) {
				t.Errorf("%s holds %q, which publishing replaces", p, x)
			}
		}
		for _, re := range patterns {
			if re.Match(b) {
				t.Errorf("%s matches %s, which publishing replaces", p, re)
			}
		}
		for _, mac := range colonHex.FindAllString(low, -1) {
			if len(mac) != 17 {
				continue
			}
			kept := false
			for _, re := range keep {
				if re.MatchString(mac) {
					kept = true
					break
				}
			}
			if !kept {
				t.Errorf("%s holds %s, a MAC publishing would change", p, mac)
			}
		}
	}
}

// The events shown for the recovered tablet account for its elapsed time.
func TestHotel(t *testing.T) {
	dir, _ := demo(t)
	idx := readIndex(t, dir)
	var result struct {
		Connections []struct {
			MAC, Outcome string
			Took         int `json:"took_ms"`
			Way          []struct{ MS int }
		}
	}
	if err := json.Unmarshal([]byte(answerOf(t, dir, idx, "/v1/connections", nil)), &result); err != nil {
		t.Fatal(err)
	}
	for _, c := range result.Connections {
		if c.MAC != "02:00:00:00:01:04" || c.Outcome != "online" {
			continue
		}
		total := 0
		for _, step := range c.Way {
			total += step.MS
		}
		if total != 423 || total != c.Took {
			t.Errorf("tablet steps total %d, headline %d", total, c.Took)
		}
		return
	}
	t.Error("no successful tablet connection")
}
