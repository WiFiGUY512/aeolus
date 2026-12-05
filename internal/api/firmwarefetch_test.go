package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/firmware"
)

// Images fetched by model (0426): an admin at the Org is told what the
// manager's sources offer for a kind of AP, which of those it keeps, and
// has it fetch one, which then is a release its kind may be named to run;
// an operator may do neither; one no source offers is refused.
func TestFirmwareFetch(t *testing.T) {
	f := newFixture(t)
	store, err := firmware.Open(filepath.Join(f.dir, "firmware"))
	must(t, err)
	f.api.WithFirmware(store)
	img := sysupgradeImage("image 25.12.6", "25.12.6", "r33311-981c978eff", "netgear,r7800")
	h := sha256.Sum256(img)
	sum := hex.EncodeToString(h[:])
	const name = "openwrt-25.12.6-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin"
	files := map[string][]byte{"/releases/25.12.6/targets/ipq806x/generic/" + name: img}
	js := func(path string, v any) {
		b, err := json.Marshal(v)
		must(t, err)
		files[path] = b
	}
	js("/.versions.json", map[string]any{"stable_version": "25.12.6", "versions_list": []string{"25.12.6"}})
	js("/releases/25.12.6/targets/ipq806x/generic/profiles.json", map[string]any{"version_number": "25.12.6", "version_code": "r33311-981c978eff",
		"profiles": map[string]any{"netgear_r7800": map[string]any{"supported_devices": []string{"netgear,r7800"},
			"images": []any{map[string]any{"type": "sysupgrade", "name": name, "sha256": sum, "size": len(img)}}}}})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	// With no source, the manager fetches nothing, and says so.
	if code, got := f.do("GET", "/v1/firmware/catalog?board=netgear,r7800&target=ipq806x/generic", "griff", nil); code != 404 {
		t.Errorf("no source: %d %v", code, got)
	}
	f.api.WithFirmwareCatalog(firmware.NewCatalog([]firmware.Source{firmware.OpenWrt{Base: srv.URL}}, srv.Client(), "aeolus-test"))
	_, token, version := f.adopted()

	// The kinds at the office say the R7800's target, once it reports it,
	// and that griff may fetch.
	report := map[string]any{"version": version, "uptime": 100, "openwrt": "25.12.5",
		"firmware": map[string]any{"dist": "OpenWrt", "version": "25.12.5", "revision": "r33051-f5dae5ece4", "target": "ipq806x/generic", "board": "netgear,r7800"}}
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	code, got := f.do("GET", "/v1/firmware/kinds?at=office", "griff", nil)
	if code != 200 || got["may_fetch"] != true || got["kinds"].([]any)[0].(map[string]any)["target"] != "ipq806x/generic" {
		t.Fatalf("kinds: %d %v", code, got)
	}
	// The catalog: 25.12.6, not kept.
	code, got = f.do("GET", "/v1/firmware/catalog?board=netgear,r7800&target=ipq806x/generic", "griff", nil)
	offers, _ := got["offers"].([]any)
	if code != 200 || len(offers) != 1 || offers[0].(map[string]any)["release"] != "25.12.6-r33311-981c978eff" || offers[0].(map[string]any)["kept"] != false || offers[0].(map[string]any)["sha256"] != sum {
		t.Fatalf("catalog: %d %v", code, got)
	}
	// An operator may not ask, nor fetch.
	if code, got := f.do("GET", "/v1/firmware/catalog?board=netgear,r7800&target=ipq806x/generic", "claude", nil); code != 403 {
		t.Errorf("an operator reads the catalog: %d %v", code, got)
	}
	fetch := map[string]any{"board": "netgear,r7800", "target": "ipq806x/generic", "sha256": sum}
	if code, got := f.do("POST", "/v1/firmware/fetch", "claude", fetch); code != 403 {
		t.Errorf("an operator fetches: %d %v", code, got)
	}
	// One no source offers is refused.
	if code, got := f.do("POST", "/v1/firmware/fetch", "griff", map[string]any{"board": "netgear,r7800", "target": "ipq806x/generic", "sha256": strings.Repeat("ab", 32)}); code != 400 {
		t.Errorf("an image no source offers: %d %v", code, got)
	}
	// Fetched, it is kept, and is then a release the R7800s may be named
	// to run.
	code, got = f.do("POST", "/v1/firmware/fetch", "griff", fetch)
	if code != 200 || got["kept"] != true || got["image"].(map[string]any)["sha256"] != sum {
		t.Fatalf("fetch: %d %v", code, got)
	}
	if code, got := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": string(FirmwareKindPath("netgear,r7800")), "value": []string{"25.12.6-r33311-981c978eff"}}); code != 200 {
		t.Errorf("naming the fetched release: %d %v", code, got)
	}
	_, got = f.do("GET", "/v1/firmware/catalog?board=netgear,r7800&target=ipq806x/generic", "griff", nil)
	if got["offers"].([]any)[0].(map[string]any)["kept"] != true {
		t.Errorf("after the fetch, the catalog: %v", got)
	}
}
