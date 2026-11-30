package api

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
)

// sysupgradeImage is an image as OpenWrt's build makes one: a body, then
// its metadata as fwtool appends it, a header of 8 bytes before it and a
// trailer of 16 after.
func sysupgradeImage(body, version, revision, board string) []byte {
	meta := `{"metadata_version":"1.1","compat_version":"1.0","supported_devices":["` + board + `"],"version":{"dist":"OpenWrt","version":"` +
		version + `","revision":"` + revision + `","target":"ipq806x/generic","board":"netgear_r7800"}}` + "\n"
	block := append(make([]byte, 8), meta...)
	t := make([]byte, 16)
	binary.BigEndian.PutUint32(t[0:4], 0x46577830)
	t[8] = 1
	binary.BigEndian.PutUint32(t[12:16], uint32(len(block)+16))
	return append(append([]byte(body), block...), t...)
}

// sendBytes sends bytes as an account and returns the status and the decoded
// answer, if it is JSON.
func (f *fixture) sendBytes(method, path, as string, data []byte, header map[string]string) (int, map[string]any, []byte) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.url+path, bytes.NewReader(data))
	must(f.t, err)
	if as != "" {
		req.Header.Set("Authorization", "Bearer "+f.tokens[as])
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	must(f.t, err)
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	must(f.t, err)
	var out map[string]any
	_ = json.Unmarshal(got, &out)
	return resp.StatusCode, out, got
}

// The manager keeps the images an admin gives it, says which releases it
// has for an AP's board, and asks an AP to flash itself with one; what came
// of it, the AP's reports tell (0361).
func TestFirmwareKeptAndFlashed(t *testing.T) {
	f := newFixture(t)
	// Without a store, it keeps none, and says so.
	if code, got := f.do("GET", "/v1/firmware", "griff", nil); code != 200 || got["kept"] != false || got["may_add"] != false {
		t.Fatalf("no store: %d %v", code, got)
	}
	store, err := firmware.Open(filepath.Join(f.dir, "firmware"))
	must(t, err)
	f.api.WithFirmware(store)
	ap, token, version := f.adopted()

	const was, next = "25.12.5-r33051-f5dae5ece4", "25.12.6-r33100-0123456789"
	state := func(ver, rev string, uptime int) map[string]any {
		return map[string]any{"version": version, "uptime": uptime, "openwrt": ver,
			"firmware": map[string]any{"dist": "OpenWrt", "version": ver, "revision": rev, "target": "ipq806x/generic", "board": "netgear,r7800", "kernel": "6.12.94"}}
	}
	report := func(body map[string]any) {
		t.Helper()
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, body, nil); code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
	}
	view := func() map[string]any {
		t.Helper()
		code, got := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
		if code != 200 {
			t.Fatalf("config: %d %v", code, got)
		}
		fw, _ := got["firmware"].(map[string]any)
		return fw
	}
	// Before the AP says which image it runs, nothing is known of it, and
	// no flash is asked.
	if fw := view(); fw != nil {
		t.Errorf("firmware before a report: %v", fw)
	}
	if code, got := f.do("POST", "/v1/aps/"+ap+"/firmware", "griff", map[string]any{"release": next}); code != 409 {
		t.Errorf("flash before a report: %d %v", code, got)
	}
	report(state("25.12.5", "r33051-f5dae5ece4", 5000))

	// An admin at the Org gives an image; what it is, it says itself.
	old := sysupgradeImage("the image it runs", "25.12.5", "r33051-f5dae5ece4", "netgear,r7800")
	img := sysupgradeImage("the image to come", "25.12.6", "r33100-0123456789", "netgear,r7800")
	other := sysupgradeImage("another board's", "25.12.6", "r33100-0123456789", "glinet,gl-mt6000")
	if code, got, _ := f.sendBytes("POST", "/v1/firmware?name=x.bin", "claude", img, nil); code != 403 {
		t.Errorf("an operator gives an image: %d %v", code, got)
	}
	if code, got, _ := f.sendBytes("POST", "/v1/firmware?name=factory.img", "griff", []byte("not a sysupgrade image"), nil); code != 400 || !strings.Contains(got["error"].(string), "sysupgrade image") {
		t.Errorf("a file that is no image: %d %v", code, got)
	}
	var sum string
	for i, data := range [][]byte{old, img, other, img} {
		code, got, _ := f.sendBytes("POST", "/v1/firmware?name=openwrt-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin", "griff", data, nil)
		if code != 200 || got["kept"] != (i < 3) {
			t.Fatalf("image %d: %d %v", i, code, got)
		}
		if i == 1 {
			one := got["image"].(map[string]any)
			sum = one["sha256"].(string)
			if one["by"] != "griff" || one["version"] != "25.12.6" || one["boards"].([]any)[0] != "netgear,r7800" || one["size"] != float64(len(img)) {
				t.Errorf("kept as %v", one)
			}
		}
	}
	code, got := f.do("GET", "/v1/firmware", "claude", nil)
	rel, _ := got["releases"].([]any)
	if code != 200 || len(rel) != 2 || got["kept"] != true || got["may_add"] != false {
		t.Fatalf("releases: %d %v", code, got)
	}
	by := map[string]map[string]any{}
	for _, r := range rel {
		by[r.(map[string]any)["id"].(string)] = r.(map[string]any)
	}
	if by[was]["aps"] != float64(1) || len(by[was]["images"].([]any)) != 1 || by[next]["aps"] != float64(0) || len(by[next]["images"].([]any)) != 2 {
		t.Errorf("releases = %v", by)
	}

	// The AP's page: what it runs, and the releases there is an image of
	// for its board.
	fw := view()
	fits, _ := fw["fits"].([]any)
	if fw["release"] != was || len(fits) != 2 || fw["asked"] != nil {
		t.Fatalf("firmware = %v", fw)
	}
	for _, x := range fits {
		x := x.(map[string]any)
		if (x["release"] == was) != (x["runs"] == true) || (x["release"] == next && x["sha256"] != sum) {
			t.Errorf("fit = %v", x)
		}
	}
	// And the fleet's list says what each runs.
	_, fleet := f.do("GET", "/v1/aps", "griff", nil)
	for _, a := range fleet["aps"].([]any) {
		if a := a.(map[string]any); a["id"] == ap && a["firmware"].(map[string]any)["release"] != was {
			t.Errorf("the fleet's = %v", a["firmware"])
		}
	}

	// A flash: of a release there is an image of for its board, by one
	// who may; not of the release it runs, unless asked again.
	flash := func(as string, body map[string]any) (int, map[string]any) {
		return f.do("POST", "/v1/aps/"+ap+"/firmware", as, body)
	}
	if code, got := flash("tenant", map[string]any{"release": next}); code != 404 {
		t.Errorf("a tenant's flash: %d %v", code, got)
	}
	if code, got := flash("griff", map[string]any{"release": "24.10.0-r1"}); code != 409 || !strings.Contains(got["error"].(string), "netgear,r7800") {
		t.Errorf("a release with no image: %d %v", code, got)
	}
	if code, got := flash("griff", map[string]any{"release": was}); code != 409 || !strings.Contains(got["error"].(string), "already") {
		t.Errorf("the release it runs: %d %v", code, got)
	}
	code, got = flash("claude", map[string]any{"release": next})
	if code != 200 {
		t.Fatalf("flash: %d %v", code, got)
	}
	id := got["action"].(map[string]any)["id"].(float64)
	// Asked again, it is that asking; another release meanwhile is told
	// that one waits.
	if code, got := flash("griff", map[string]any{"release": next}); code != 200 || got["action"].(map[string]any)["id"] != id {
		t.Errorf("asked again: %d %v", code, got)
	}
	if code, got := flash("griff", map[string]any{"release": was, "again": true}); code != 409 || !strings.Contains(got["error"].(string), "waits") {
		t.Errorf("another meanwhile: %d %v", code, got)
	}
	if fw := view(); fw["asked"].(map[string]any)["state"] != "asked" || fw["asked"].(map[string]any)["release"] != next {
		t.Errorf("asked = %v", fw["asked"])
	}

	// The AP is handed the image by its hash and size, fetches it whole
	// or from where a fetch stopped, and no one finds one by guessing.
	code, _, body := f.apDo("GET", "/v1/ap/actions", token, nil, nil)
	acts, _ := body["actions"].([]any)
	if code != 200 || len(acts) != 1 {
		t.Fatalf("the AP's actions: %d %v", code, body)
	}
	p := acts[0].(map[string]any)["params"].(map[string]any)
	if acts[0].(map[string]any)["kind"] != "firmware" || p["sha256"] != sum || p["size"] != float64(len(img)) || p["release"] != next {
		t.Errorf("handed %v", acts[0])
	}
	if code, _, served := f.sendBytes("GET", "/v1/firmware/files/"+sum, "", nil, nil); code != 200 || !bytes.Equal(served, img) {
		t.Errorf("the image: %d, %d bytes of %d", code, len(served), len(img))
	}
	if code, _, served := f.sendBytes("GET", "/v1/firmware/files/"+sum, "", nil, map[string]string{"Range": "bytes=10-"}); code != 206 || !bytes.Equal(served, img[10:]) {
		t.Errorf("the rest of the image: %d, %d bytes", code, len(served))
	}
	for _, miss := range []string{strings.Repeat("0", 64), "not-a-hash", sum[:63]} {
		if code, _, _ := f.sendBytes("GET", "/v1/firmware/files/"+miss, "", nil, nil); code != 404 {
			t.Errorf("an image named %q: %d", miss, code)
		}
	}

	// It says it flashes: flashing, until it has restarted and reported.
	if code, _, b := f.apDo("POST", "/v1/ap/actions/"+jsonNumber(id), token,
		map[string]any{"ok": true, "result": "the image is checked and the AP flashes it now"}, nil); code != 200 {
		t.Fatalf("done: %d %v", code, b)
	}
	// A report on its way as it went down is no word of the flash.
	*f.skew = time.Minute
	report(state("25.12.5", "r33051-f5dae5ece4", 5060))
	if a := view()["asked"].(map[string]any); a["state"] != "flashing" {
		t.Errorf("as it goes down: %v", a)
	}
	*f.skew = 4 * time.Minute
	report(state("25.12.6", "r33100-0123456789", 40))
	fw = view()
	if a := fw["asked"].(map[string]any); a["state"] != "flashed" || fw["release"] != next {
		t.Errorf("after the flash: %v", fw)
	}
	// Its timeline has the change, by build.
	_, act := f.do("GET", "/v1/aps/"+ap+"/activity", "griff", nil)
	if raw, _ := json.Marshal(act); !strings.Contains(string(raw), "firmware changed from "+was+" to "+next) {
		t.Errorf("no firmware change in its activity: %s", raw)
	}

	// An AP in a test window holds still: no flash is asked of it.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{
		"maintenance.on": true, "maintenance.until": "2099-01-01T12:00Z", "maintenance.hold": true}}); code != 200 {
		t.Fatalf("hold: %d %v", code, b)
	}
	if code, got := flash("griff", map[string]any{"release": was}); code != 409 || !strings.Contains(got["error"].(string), "test window") {
		t.Errorf("a flash in a test window: %d %v", code, got)
	}

	// An image is let go by an admin at the Org.
	if code, got := f.do("DELETE", "/v1/firmware/"+sum, "claude", nil); code != 403 {
		t.Errorf("an operator lets one go: %d %v", code, got)
	}
	if code, got := f.do("DELETE", "/v1/firmware/"+sum, "griff", nil); code != 200 {
		t.Errorf("let go: %d %v", code, got)
	}
	if code, _ := f.do("DELETE", "/v1/firmware/"+sum, "griff", nil); code != 404 {
		t.Errorf("let go twice: %d", code)
	}
	if fits := view()["fits"].([]any); len(fits) != 1 {
		t.Errorf("fits after letting one go: %v", fits)
	}
}

// jsonNumber is a number as an address has it.
func jsonNumber(n float64) string {
	b, _ := json.Marshal(int64(n))
	return string(b)
}

// What an AP says of its image in other words than such things are written
// with is left unsaid, and the rest of its report taken (0290).
func TestFirmwareSaidOddlyIsLeftOut(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "openwrt": "25.12.5",
		"firmware": map[string]any{"version": "25.12.5", "revision": "r1 or so", "board": "netgear,r7800"}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	_, got := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
	if got["firmware"] != nil {
		t.Errorf("firmware = %v", got["firmware"])
	}
	if got["condition"].(map[string]any)["state"] == nil {
		t.Error("the report was not taken")
	}
}

// How a flash stands, from the action and the AP's latest report.
func TestFlashState(t *testing.T) {
	done := time.Date(2026, 11, 14, 3, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return done.Add(time.Duration(m) * time.Minute) }
	a := func(state string) conditions.Action {
		x := conditions.Action{State: state, At: done.Add(-time.Minute)}
		if state == "done" {
			x.DoneAt = &done
		}
		return x
	}
	for _, c := range []struct {
		name     string
		a        conditions.Action
		runs     string
		reported time.Time
		up       time.Duration
		now      time.Time
		want     string
	}{
		{"not taken up", a("pending"), "old", at(-1), time.Hour, at(0), "asked"},
		{"taken up", a("running"), "old", at(-1), time.Hour, at(0), "asked"},
		{"never taken up", a("expired"), "old", at(20), time.Hour, at(20), "expired"},
		// Its word that it flashes never came, and it runs the release.
		{"flashed without a word", a("expired"), "new", at(20), 15 * time.Minute, at(20), "flashed"},
		{"flashed, its word still awaited", a("running"), "new", at(5), 2 * time.Minute, at(5), "flashed"},
		{"expired, restarted on the old one", a("expired"), "old", at(20), 15 * time.Minute, at(20), "expired"},
		// It ran the release already, and has not restarted.
		{"asked again, not yet done", a("running"), "new", at(0), time.Hour, at(0), "asked"},
		{"turned down", a("failed"), "old", at(1), time.Hour, at(1), "refused"},
		{"no report since", a("done"), "old", at(-1), time.Hour, at(3), "flashing"},
		{"a report as it goes down", a("done"), "old", at(1), 2 * time.Hour, at(2), "flashing"},
		{"back on the release", a("done"), "new", at(4), time.Minute, at(4), "flashed"},
		{"back on another", a("done"), "old", at(4), time.Minute, at(4), "not-taken"},
		{"never restarted", a("done"), "old", at(16), 3 * time.Hour, at(16), "not-taken"},
		{"not heard from since", a("done"), "old", at(-1), time.Hour, at(16), "not-back"},
		// Its clock a little behind the manager's.
		{"back, its clock behind", a("done"), "new", at(3), 3*time.Minute + 20*time.Second, at(3), "flashed"},
	} {
		if got := flashState(c.a, "new", c.runs, c.reported, c.up, c.now); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
