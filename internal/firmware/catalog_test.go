package firmware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// meta is an image's metadata for a board, release and target.
func meta(board, version, revision, target string) string {
	return `{"metadata_version":"1.1","compat_version":"1.0","supported_devices":["` + board + `"],"version":{"dist":"OpenWrt","version":"` +
		version + `","revision":"` + revision + `","target":"` + target + `","board":"b"}}` + "\n"
}

func sumOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// sources is a fake of OpenWrt's downloads and a port's releases on GitHub,
// with the images they offer, and how many times each path was asked.
type sources struct {
	srv    *httptest.Server
	files  map[string][]byte
	asked  map[string]int
	r7800  []byte // 25.12.6's image for the R7800
	c360   []byte // the port's build -255 for the C-360
	tested []byte // the port's build -256, a pre-release
}

func newSources(t *testing.T) *sources {
	t.Helper()
	s := &sources{files: map[string][]byte{}, asked: map[string]int{}}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked[r.URL.Path]++
		b, ok := s.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(s.srv.Close)
	js := func(path string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		s.files[path] = b
	}
	js("/.versions.json", map[string]any{"stable_version": "25.12.6", "oldstable_version": "24.10.8",
		"versions_list": []string{"25.12.6", "25.12.5", "25.12.4", "25.12.3", "25.12.0-rc1", "25.12.0", "24.10.8", "24.10.7"}})
	profile := func(ver, rev string, img []byte) map[string]any {
		name := "openwrt-" + ver + "-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin"
		s.files["/releases/"+ver+"/targets/ipq806x/generic/"+name] = img
		return map[string]any{"version_number": ver, "version_code": rev, "target": "ipq806x/generic", "profiles": map[string]any{
			"netgear_r7800": map[string]any{"supported_devices": []string{"netgear,r7800", "r7800"}, "images": []any{
				map[string]any{"type": "factory", "name": "openwrt-" + ver + "-factory.img", "sha256": strings.Repeat("a", 64), "size": 10},
				map[string]any{"type": "sysupgrade", "filesystem": "squashfs", "name": name, "sha256": sumOf(img), "size": len(img)}}},
			"tplink_other": map[string]any{"supported_devices": []string{"tplink,other"}, "images": []any{}}}}
	}
	s.r7800 = made("image 25.12.6", meta("netgear,r7800", "25.12.6", "r33311-981c978eff", "ipq806x/generic"), false)
	js("/releases/25.12.6/targets/ipq806x/generic/profiles.json", profile("25.12.6", "r33311-981c978eff", s.r7800))
	js("/releases/25.12.5/targets/ipq806x/generic/profiles.json", profile("25.12.5", "r33051-f5dae5ece4", made("image 25.12.5", meta("netgear,r7800", "25.12.5", "r33051-f5dae5ece4", "ipq806x/generic"), false)))
	// 25.12.4 builds nothing for the target; 24.10.8 does.
	js("/releases/24.10.8/targets/ipq806x/generic/profiles.json", profile("24.10.8", "r28000-0123456789", made("image 24.10.8", meta("netgear,r7800", "24.10.8", "r28000-0123456789", "ipq806x/generic"), false)))

	// The port: a pre-release with the C-360 alone, and a release with the
	// C-360 under its old board name and the W-318, whose image GitHub says
	// is another than the index does.
	s.c360 = made("c360 -255", meta("arista,c-360", "SNAPSHOT", "r38634-899e928421", "qualcommax/ipq807x"), false)
	s.tested = made("c360 -256", meta("arista,c-360", "SNAPSHOT", "r38700-0011223344", "qualcommax/ipq807x"), false)
	w318 := made("w318 -255", meta("arista,w-318", "SNAPSHOT", "r38634-899e928421", "qualcommax/ipq60xx"), false)
	asset := func(tag, name string, b []byte, digest string) map[string]any {
		path := "/dl/" + tag + "/" + name
		s.files[path] = b
		return map[string]any{"name": name, "browser_download_url": s.srv.URL + path, "size": len(b), "digest": digest}
	}
	index := func(tag, rev string, models map[string]any) []byte {
		b, _ := json.Marshal(map[string]any{"schema": 1, "tag": tag, "openwrt": map[string]any{"version_number": "SNAPSHOT", "version_code": rev + " (arista " + tag + ")"}, "models": models})
		return b
	}
	model := func(boards []string, name string, b []byte) map[string]any {
		return map[string]any{"board_names": boards, "target": "qualcommax/ipq807x", "files": map[string]any{
			"sysupgrade": map[string]any{"name": name, "sha256": sumOf(b), "size": len(b)}}}
	}
	const t256, t255 = "v2026.10.17.1-256-g9386bbb", "v2026.10.17.1-255-g2b76dc0"
	c360name := "openwrt-qualcommax-ipq807x-arista_c-360-squashfs-sysupgrade.bin"
	w318name := "openwrt-qualcommax-ipq60xx-arista_w-318-squashfs-sysupgrade.bin"
	js("/repos/owner/port/releases", []any{
		map[string]any{"tag_name": t256, "prerelease": true, "published_at": "2026-11-30T19:25:41Z", "assets": []any{
			asset(t256, "index.json", index(t256, "r38700-0011223344", map[string]any{"c360": model([]string{"arista,c-360"}, c360name, s.tested)}), ""),
			asset(t256, c360name, s.tested, "sha256:"+sumOf(s.tested))}},
		map[string]any{"tag_name": "v-draft", "draft": true, "assets": []any{}},
		map[string]any{"tag_name": t255, "published_at": "2026-11-30T19:25:39Z", "assets": []any{
			asset(t255, "index.json", index(t255, "r38634-899e928421", map[string]any{
				"c360": model([]string{"arista,c360"}, c360name, s.c360),
				"w318": model([]string{"arista,w-318"}, w318name, w318)}), ""),
			asset(t255, c360name, s.c360, ""),
			asset(t255, w318name, w318, "sha256:"+strings.Repeat("0", 64))}},
	})
	return s
}

func (s *sources) catalog() *Catalog {
	return NewCatalog([]Source{OpenWrt{Base: s.srv.URL}, GitHub{Repo: "owner/port", API: s.srv.URL}}, s.srv.Client(), "aeolus-test")
}

// What the sources offer for a board (0426): OpenWrt's newest releases of
// the stable series with an image for it and the newest of the series
// before, its sysupgrade image; a port's releases with one, by the board's
// name now, a pre-release said to be for testing, a draft left out, and an
// image whose hash GitHub and the index do not agree on left out.
func TestCatalogOffers(t *testing.T) {
	s := newSources(t)
	c := s.catalog()
	ctx := context.Background()
	offers, errs := c.Offers(ctx, "netgear,r7800", "ipq806x/generic")
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	var got []string
	for _, o := range offers {
		got = append(got, o.Release)
	}
	if strings.Join(got, " ") != "25.12.6-r33311-981c978eff 25.12.5-r33051-f5dae5ece4 24.10.8-r28000-0123456789" {
		t.Errorf("R7800 offers: %v", got)
	}
	if o := offers[0]; o.Source != "OpenWrt" || o.SHA256 != sumOf(s.r7800) || o.Size != int64(len(s.r7800)) || !strings.HasSuffix(o.URL, "/releases/25.12.6/targets/ipq806x/generic/openwrt-25.12.6-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin") || o.Testing {
		t.Errorf("first R7800 offer: %+v", o)
	}
	// Not knowing the target, OpenWrt offers nothing, and says nothing wrong.
	if offers, errs := c.Offers(ctx, "netgear,r7800", ""); len(offers) != 0 || len(errs) != 0 {
		t.Errorf("no target: %v %v", offers, errs)
	}
	offers, _ = c.Offers(ctx, "arista,c-360", "qualcommax/ipq807x")
	if len(offers) != 2 || offers[0].Build != "v2026.10.17.1-256-g9386bbb" || !offers[0].Testing || offers[0].Release != "SNAPSHOT-r38700-0011223344+v2026.10.17.1-256-g9386bbb" ||
		offers[1].Build != "v2026.10.17.1-255-g2b76dc0" || offers[1].Testing || offers[1].Release != "SNAPSHOT-r38634-899e928421+v2026.10.17.1-255-g2b76dc0" ||
		offers[1].Name != "v2026.10.17.1-255-g2b76dc0-openwrt-qualcommax-ipq807x-arista_c-360-squashfs-sysupgrade.bin" || offers[1].Source != "github.com/owner/port" {
		t.Errorf("C-360 offers: %+v", offers)
	}
	if offers, _ := c.Offers(ctx, "arista,w-318", "qualcommax/ipq60xx"); len(offers) != 0 {
		t.Errorf("an image GitHub and the index disagree on was offered: %+v", offers)
	}
	// What was read is kept: asked again, no source is asked again.
	before := s.asked["/releases/25.12.6/targets/ipq806x/generic/profiles.json"]
	c.Offers(ctx, "netgear,r7800", "ipq806x/generic")
	if after := s.asked["/releases/25.12.6/targets/ipq806x/generic/profiles.json"]; after != before || s.asked["/.versions.json"] != 1 {
		t.Errorf("asked again: profiles %d then %d, versions %d", before, after, s.asked["/.versions.json"])
	}
	// A list of releases is asked again once it is an hour old.
	later := time.Now().Add(2 * time.Hour)
	c.now = func() time.Time { return later }
	c.Offers(ctx, "netgear,r7800", "ipq806x/generic")
	if s.asked["/.versions.json"] != 2 {
		t.Errorf("an hour on, versions asked %d times", s.asked["/.versions.json"])
	}
}

// A fetched image is kept only where it has the hash its source gives (0426),
// under its build's tag where a port's, so it says its build; one that has
// another hash is not kept.
func TestCatalogFetch(t *testing.T) {
	s := newSources(t)
	c := s.catalog()
	store, _ := open(t)
	ctx := context.Background()
	o, ok := c.Find(ctx, "arista,c-360", "", sumOf(s.c360))
	if !ok {
		t.Fatal("the C-360's build -255 is not found")
	}
	img, kept, err := c.Fetch(ctx, o, store, "griff")
	if err != nil || !kept || img.Build != "v2026.10.17.1-255-g2b76dc0" || img.Release() != o.Release || o.Release != "SNAPSHOT-r38634-899e928421+v2026.10.17.1-255-g2b76dc0" || img.By != "griff" || !img.For("arista,c-360") {
		t.Fatalf("fetched: %+v %v %v", img, kept, err)
	}
	// Fetched again, it is the one kept.
	if _, kept, err := c.Fetch(ctx, o, store, "griff"); err != nil || kept {
		t.Errorf("again: kept %v, %v", kept, err)
	}
	// An image that is not what its source says is not kept.
	bad := o
	bad.SHA256 = strings.Repeat("1", 64)
	bad.URL = strings.Replace(o.URL, "-255-g2b76dc0", "-256-g9386bbb", 1)
	if _, _, err := c.Fetch(ctx, bad, store, "griff"); !errors.Is(err, ErrNotAsSaid) {
		t.Errorf("an image with another hash: %v", err)
	}
	if list, _ := store.List(); len(list) != 1 {
		t.Errorf("kept %d images, want 1", len(list))
	}
	// One the source does not have is said so.
	gone := o
	gone.URL = s.srv.URL + "/dl/nothing.bin"
	if _, _, err := c.Fetch(ctx, gone, store, "griff"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("an image not there: %v", err)
	}
}

// The sources a manager is told to fetch from (0426).
func TestParseSources(t *testing.T) {
	list, err := ParseSources(DefaultSources)
	if err != nil || len(list) != 2 || list[0].Name() != "OpenWrt" || list[1].Name() != "github.com/WiFiGUY512/openwrt-arista-installer" {
		t.Errorf("default: %v %v", list, err)
	}
	if list, err := ParseSources("off"); err != nil || len(list) != 0 {
		t.Errorf("off: %v %v", list, err)
	}
	if list, err := ParseSources("openwrt=https://mirror.example/openwrt"); err != nil || list[0].(OpenWrt).Base != "https://mirror.example/openwrt" {
		t.Errorf("a mirror: %v %v", list, err)
	}
	for _, bad := range []string{"ftp", "openwrt=mirror", "github:no-slash", "github:a/b/c"} {
		if _, err := ParseSources(bad); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}
