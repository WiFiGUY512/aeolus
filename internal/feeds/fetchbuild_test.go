package feeds

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	aTag   = "v2026.10.17.1-274-g611f42c"
	aIndex = "/feeds/kmods/" + kernel + "/" + aTag + "/packages.adb"
)

type entry struct {
	name, body string
	kind       byte
}

// aFeed is what the port's builder makes for a target.
func aFeed(index string) []entry {
	return []entry{
		{"feed-ipq807x/", "", tar.TypeDir},
		{"feed-ipq807x/packages/", "", tar.TypeDir},
		{"feed-ipq807x/packages/packages.adb", index, tar.TypeReg},
		{"feed-ipq807x/packages/kernel-" + kernel + ".apk", "kernel", tar.TypeReg},
		{"feed-ipq807x/packages/kmod-veth-6.12.112-r1.apk", "veth", tar.TypeReg},
		{"feed-ipq807x/aarch64_cortex-a53/base/packages.adb", "base index", tar.TypeReg},
		{"feed-ipq807x/aarch64_cortex-a53/base/ucode-mod-uclient-1.apk", "uclient", tar.TypeReg},
	}
}

func pack(t *testing.T, entries []entry) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Mode: 0o644, Size: int64(len(e.body)), ModTime: time.Unix(1_790_000_000, 0)}
		if e.kind == tar.TypeSymlink {
			h.Size, h.Linkname = 0, e.body
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

// release is a repository's releases: each build's archive, under its tag.
type release struct {
	files map[string][]byte // by <tag>/<name>
	asks  atomic.Int32
	hold  chan struct{} // where set, an archive waits for it
	down  atomic.Bool
}

func (r *release) put(tag string, archive []byte, change func(*releaseFeed)) {
	f := releaseFeed{Target: "ipq807x", Kernel: kernel, Name: "feed-ipq807x.tar.gz", Size: int64(len(archive)), SHA256: fmt.Sprintf("%x", sha256.Sum256(archive))}
	if change != nil {
		change(&f)
	}
	idx, _ := json.Marshal(map[string]any{"models": map[string]any{}, "feeds": []releaseFeed{f}})
	r.files[tag+"/index.json"], r.files[tag+"/feed-ipq807x.tar.gz"] = idx, archive
}

func (r *release) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	r.asks.Add(1)
	if r.down.Load() {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	b, ok := r.files[strings.TrimPrefix(q.URL.Path, "/")]
	if !ok {
		http.NotFound(w, q)
		return
	}
	if r.hold != nil && strings.HasSuffix(q.URL.Path, ".tar.gz") {
		<-r.hold
	}
	w.Write(b)
}

func fetching(t *testing.T) (*Modules, *release, string) {
	t.Helper()
	rel := &release{files: map[string][]byte{}}
	srv := httptest.NewServer(rel)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	m, err := NewModules(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.FetchFrom([]string{srv.URL})
	return m, rel, dir
}

// An AP asks for its build's feed, which the manager has not: it is fetched
// from the build's release, and served whole, and is not fetched again.
func TestFetchesABuildsFeed(t *testing.T) {
	m, rel, dir := fetching(t)
	rel.put(aTag, pack(t, aFeed("its index")), nil)
	at := strings.TrimSuffix(aIndex, "packages.adb")
	for p, want := range map[string]string{
		"packages.adb": "its index", "kmod-veth-6.12.112-r1.apk": "veth",
		"aarch64_cortex-a53/base/packages.adb":            "base index",
		"aarch64_cortex-a53/base/ucode-mod-uclient-1.apk": "uclient",
	} {
		if p != "packages.adb" {
			modulesGet(t, m, "HEAD", aIndex)
		}
		if code, body := modulesGet(t, m, "GET", at+p); code != 200 || body != want {
			t.Errorf("%s: %d %q", p, code, body)
		}
	}
	if n := rel.asks.Load(); n != 2 {
		t.Errorf("asked %d times, not twice", n)
	}
	if b := m.Builds(); len(b) != 1 || b[0] != aTag+" "+kernel+" ipq807x" {
		t.Errorf("builds %v", b)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, fetchDir)); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if code, _ := modulesGet(t, m, "GET", at+marker); code != 404 {
		t.Errorf("the marker is served: %d", code)
	}
}

// While a feed is on its way the AP is told to ask again, and however many
// ask, it is fetched once.
func TestFetchingSaysSo(t *testing.T) {
	m, rel, _ := fetching(t)
	m.answer = 20 * time.Millisecond
	rel.hold = make(chan struct{})
	rel.put(aTag, pack(t, aFeed("its index")), nil)
	for range 3 {
		if code, _ := modulesGet(t, m, "HEAD", aIndex); code != 503 {
			t.Fatalf("while it is fetched: %d", code)
		}
	}
	close(rel.hold)
	m.mu.Lock()
	a := m.asked[kernel+"/"+aTag]
	m.mu.Unlock()
	<-a.done
	if code, body := modulesGet(t, m, "GET", aIndex); code != 200 || body != "its index" {
		t.Errorf("once here: %d %q", code, body)
	}
	if n := rel.asks.Load(); n != 2 {
		t.Errorf("asked %d times", n)
	}
}

// A build no release has is a 404, and is not looked for on every ask; one
// that could not be asked for is a 502, and is tried again soon. A manager
// told to fetch nothing asks nobody.
func TestFetchNotThere(t *testing.T) {
	m, rel, _ := fetching(t)
	clock := time.Now()
	m.now = func() time.Time { return clock }
	for range 2 {
		if code, _ := modulesGet(t, m, "GET", aIndex); code != 404 {
			t.Fatalf("not published: %d", code)
		}
	}
	if n := rel.asks.Load(); n != 1 {
		t.Errorf("asked %d times", n)
	}
	// Published since, and the hour over.
	rel.put(aTag, pack(t, aFeed("its index")), nil)
	clock = clock.Add(missingFresh)
	rel.down.Store(true)
	if code, _ := modulesGet(t, m, "GET", aIndex); code != 502 {
		t.Errorf("down: %d", code)
	}
	rel.down.Store(false)
	clock = clock.Add(failedFresh)
	if code, _ := modulesGet(t, m, "GET", aIndex); code != 200 {
		t.Errorf("up again: %d", code)
	}

	n := rel.asks.Load()
	other := "/feeds/kmods/" + kernel + "/v2026.10.17.1-1-g0000000"
	for _, p := range []string{other + "/x.apk", "/feeds/kmods/6.6.6-r1/packages.adb", "/feeds/kmods/" + kernel + "/not-a-tag/packages.adb"} {
		if code, _ := modulesGet(t, m, "GET", p); code != 404 {
			t.Errorf("%s: %d", p, code)
		}
	}
	m.FetchFrom(nil)
	if code, _ := modulesGet(t, m, "GET", other+"/packages.adb"); code != 404 {
		t.Errorf("off: %d", code)
	}
	if rel.asks.Load() != n {
		t.Errorf("asked for what it does not fetch")
	}
}

// Only a feed that is what its release says, and holds nothing else, is
// kept.
func TestFetchRefuses(t *testing.T) {
	with := func(e ...entry) []entry { return append(aFeed("x"), e...) }
	for name, c := range map[string]struct {
		in     []entry
		change func(*releaseFeed)
		code   int
	}{
		"another hash":     {aFeed("x"), func(f *releaseFeed) { f.SHA256 = strings.Repeat("0", 64) }, 502},
		"another size":     {aFeed("x"), func(f *releaseFeed) { f.Size-- }, 502},
		"another kernel":   {aFeed("x"), func(f *releaseFeed) { f.Kernel = "6.6.6-r1" }, 404},
		"a target outside": {aFeed("x"), func(f *releaseFeed) { f.Target = "../x" }, 502},
		"a name outside":   {aFeed("x"), func(f *releaseFeed) { f.Name = "../x" }, 502},
		"a way out":        {with(entry{"feed-ipq807x/packages/../../../x.apk", "x", tar.TypeReg}), nil, 502},
		"a rooted path":    {with(entry{"/x.apk", "x", tar.TypeReg}), nil, 502},
		"a link":           {with(entry{"feed-ipq807x/packages/x.apk", "/etc/passwd", tar.TypeSymlink}), nil, 502},
		"another file":     {with(entry{"feed-ipq807x/packages/notes.txt", "x", tar.TypeReg}), nil, 502},
		"a name twice":     {with(entry{"feed-ipq807x/packages/packages.adb", "y", tar.TypeReg}), nil, 502},
		"no kernel in it":  {aFeed("x")[:3], nil, 502},
	} {
		t.Run(name, func(t *testing.T) {
			m, rel, dir := fetching(t)
			rel.put(aTag, pack(t, c.in), c.change)
			if code, _ := modulesGet(t, m, "GET", aIndex); code != c.code {
				t.Errorf("answered %d, not %d", code, c.code)
			}
			if _, err := os.Stat(filepath.Join(dir, aTag)); err == nil {
				t.Error("kept")
			}
		})
	}
}

// The fetched feeds are held to a size: the least recently asked for goes,
// and one put there by hand stays.
func TestFetchedFeedsAreTrimmed(t *testing.T) {
	m, rel, dir := fetching(t)
	m.maxFetched = 100
	hand := "v2026.10.17.1-100-gaaaaaaa"
	feedAt(t, dir, hand+"/feed-ipq807x/packages", kernel, "by hand")
	tags := []string{"v2026.10.17.1-201-gaaaaaaa", "v2026.10.17.1-202-gaaaaaaa", "v2026.10.17.1-203-gaaaaaaa"}
	clock := time.Now()
	m.now = func() time.Time { return clock }
	get := func(tag string) int {
		code, _ := modulesGet(t, m, "GET", "/feeds/kmods/"+kernel+"/"+tag+"/packages.adb")
		clock = clock.Add(time.Second)
		return code
	}
	for i, tag := range tags {
		rel.put(tag, pack(t, aFeed(fmt.Sprint("index ", i))), nil)
		if i == 2 && get(tags[0]) != 200 { // asked for again since the second
			t.Fatal("the first has gone")
		}
		if code := get(tag); code != 200 {
			t.Fatalf("%s: %d", tag, code)
		}
	}
	for tag, want := range map[string]bool{hand: true, tags[0]: true, tags[1]: false, tags[2]: true} {
		if _, err := os.Stat(filepath.Join(dir, tag)); (err == nil) != want {
			t.Errorf("%s there: %v, not %v", tag, err == nil, want)
		}
	}
}

func TestParseFeedSources(t *testing.T) {
	got, err := ParseFeedSources(DefaultFeedSources)
	if err != nil || len(got) != 1 || got[0] != "https://github.com/WiFiGUY512/openwrt-arista-installer/releases/download" {
		t.Errorf("%v %v", got, err)
	}
	if got, err := ParseFeedSources("off"); err != nil || len(got) != 0 {
		t.Errorf("off: %v %v", got, err)
	}
	for _, bad := range []string{"openwrt", "github:x", "github:a/b/c", "https://example.com"} {
		if _, err := ParseFeedSources(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// Whether a build's packages are to be had is said without fetching them
// (0474).
func TestOffersFetchesNothing(t *testing.T) {
	m, rel, _ := fetching(t)
	archive := pack(t, aFeed("its index"))
	rel.put(aTag, archive, nil)
	if ok, err := m.Offers(t.Context(), kernel, aTag); !ok || err != nil {
		t.Errorf("a published build: %v %v", ok, err)
	}
	for _, c := range [][2]string{{kernel, "v1.2.3-4-gabcdef0"}, {"6.1.1~x-r1", aTag}, {kernel, "../" + aTag}, {kernel, ".."}} {
		if ok, err := m.Offers(t.Context(), c[0], c[1]); ok || err != nil {
			t.Errorf("%v: %v %v", c, ok, err)
		}
	}
	if n := rel.asks.Load(); n != 3 {
		t.Errorf("%d requests, want the three index.json alone", n)
	}
	if m.feed(kernel+"/"+aTag) != "" {
		t.Error("it was fetched")
	}
	rel.down.Store(true)
	if ok, err := m.Offers(t.Context(), kernel, aTag); ok || err == nil {
		t.Errorf("a release that cannot be asked: %v %v", ok, err)
	}
}
