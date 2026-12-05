package api

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A folder names the releases its APs run, and the manager flashes them in
// turn (0367): the one with the fewest clients first, the next only once
// the last is back on the release and well; an AP whose own checks refuse
// the image is said, and not asked again.
func TestFirmwareRollout(t *testing.T) {
	f := newFixture(t)
	store, err := firmware.Open(filepath.Join(f.dir, "firmware"))
	must(t, err)
	f.api.WithFirmware(store)
	one, token1, version1 := f.adopted()
	// A second AP of the same board, beside it.
	code, _, body := f.apDo("POST", "/v1/enroll", "", map[string]any{"mac": "02:00:00:00:00:02", "hostname": "Second", "board": "netgear,r7800"}, nil)
	if code != 201 {
		t.Fatalf("enroll: %d %v", code, body)
	}
	two, token2 := body["ap"].(string), body["token"].(string)
	if code, b := f.change("griff", map[string]any{"kind": "move", "tree": "locations", "node": two, "parent": "office"}); code != 200 {
		t.Fatalf("adopt: %d %v", code, b)
	}
	_, _, body = f.apDo("GET", "/v1/ap/config", token2, nil, nil)
	version2 := body["version"].(float64)

	const was, next = "25.12.5-r33051-f5dae5ece4", "25.12.6-r33100-0123456789"
	var sum string
	for _, v := range [][2]string{{"25.12.5", "r33051-f5dae5ece4"}, {"25.12.6", "r33100-0123456789"}} {
		code, got, _ := f.sendBytes("POST", "/v1/firmware?name=image.bin", "griff", sysupgradeImage("image "+v[0], v[0], v[1], "netgear,r7800"), nil)
		if code != 200 {
			t.Fatalf("image: %d %v", code, got)
		}
		sum = got["image"].(map[string]any)["sha256"].(string)
	}
	report := func(token string, version float64, rel string, uptime, clients int, up bool) {
		t.Helper()
		ver, rev, _ := strings.Cut(rel, "-")
		bss := 1
		if !up {
			bss = 0
		}
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": uptime, "openwrt": ver,
			"firmware": map[string]any{"dist": "OpenWrt", "version": ver, "revision": rev, "target": "ipq806x/generic", "board": "netgear,r7800"},
			"radios":   []any{map[string]any{"radio": "radio0", "band": "5g", "channel": 36, "width": 80, "clients": clients, "up": up, "bss": bss, "bss_want": 1}}}, nil); code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
	}
	report(token1, version1, was, 5000, 3, true)
	report(token2, version2, was, 5000, 0, true)
	stands := func() map[string]map[string]any {
		t.Helper()
		code, got := f.do("GET", "/v1/firmware/rollout?under=office", "griff", nil)
		if code != 200 {
			t.Fatalf("rollout: %d %v", code, got)
		}
		out := map[string]map[string]any{}
		for _, a := range got["aps"].([]any) {
			out[a.(map[string]any)["ap"].(string)] = a.(map[string]any)
		}
		return out
	}
	asked := func(token string) []any {
		t.Helper()
		_, _, body := f.apDo("GET", "/v1/ap/actions", token, nil, nil)
		list, _ := body["actions"].([]any)
		return list
	}
	set := func(values map[string]any) (int, map[string]any) {
		return f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": values})
	}

	// No folder names a release: no AP is in a rollout, and none is asked.
	f.api.rolloutStep(f.now())
	if got := stands(); len(got) != 0 || len(asked(token2)) != 0 {
		t.Fatalf("with no release named: %v", got)
	}
	// A release the manager keeps no image of is refused when it is named.
	if code, got := set(map[string]any{"system.firmware.releases": []string{"24.10.0-r1"}}); code != 400 || !strings.Contains(got["error"].(string), next) {
		t.Errorf("a release not kept: %d %v", code, got)
	}
	// Named, with hours that are the whole day: the manager's own setting,
	// which gives no AP a new config.
	if code, got := set(map[string]any{"system.firmware.releases": []string{next}, "system.firmware.windows": []string{"00:00-00:00"}}); code != 200 {
		t.Fatalf("set: %d %v", code, got)
	}
	if _, _, body := f.apDo("GET", "/v1/ap/config", token1, nil, nil); body["version"] != version1 {
		t.Errorf("naming a release gave the AP version %v, not %v", body["version"], version1)
	}
	got := stands()
	if got[one]["state"] != "waiting" || got[one]["why"] != nil || got[one]["release"] != next || got[one]["runs"] != was || got[one]["from"] != "office" || got[two]["state"] != "waiting" {
		t.Fatalf("named: %v", got)
	}

	// The one with the fewest clients is asked first, and the other waits
	// its turn.
	f.api.rolloutStep(f.now())
	f.api.rolloutStep(f.now())
	got = stands()
	if got[two]["state"] != "asked" || got[one]["state"] != "waiting" || got[one]["why"] != "its turn, after Second" {
		t.Fatalf("first step: %v", got)
	}
	acts := asked(token2)
	if len(acts) != 1 || len(asked(token1)) != 0 {
		t.Fatalf("asked of the second: %v", acts)
	}
	p := acts[0].(map[string]any)["params"].(map[string]any)
	if acts[0].(map[string]any)["kind"] != "firmware" || p["sha256"] != sum || p["release"] != next {
		t.Errorf("handed %v", acts[0])
	}
	if code, _, b := f.apDo("POST", "/v1/ap/actions/"+jsonNumber(acts[0].(map[string]any)["id"].(float64)), token2, map[string]any{"ok": true, "result": "it flashes"}, nil); code != 200 {
		t.Fatalf("done: %d %v", code, b)
	}
	// Flashing, then back on the release and not yet well: still no other.
	f.api.rolloutStep(f.now())
	if got = stands(); got[two]["state"] != "flashing" || len(asked(token1)) != 0 {
		t.Fatalf("flashing: %v", got)
	}
	*f.skew = 3 * time.Minute
	report(token2, version2, next, 60, 0, false)
	report(token1, version1, was, 5180, 3, true)
	f.api.rolloutStep(f.now())
	if got = stands(); got[two]["state"] != "settling" || len(asked(token1)) != 0 {
		t.Fatalf("just back: %v", got)
	}
	// Up long enough, its radio still without its network: not well.
	*f.skew = 14 * time.Minute
	report(token2, version2, next, 720, 0, false)
	report(token1, version1, was, 5840, 3, true)
	f.api.rolloutStep(f.now())
	if got = stands(); got[two]["state"] != "settling" || got[two]["why"] != "its radios are not all up with their networks" || len(asked(token1)) != 0 {
		t.Fatalf("back, not well: %v", got)
	}
	// Well: it is current, and the other is asked.
	report(token2, version2, next, 730, 0, true)
	f.api.rolloutStep(f.now())
	got = stands()
	acts = asked(token1)
	if got[two]["state"] != "current" || got[one]["state"] != "asked" || len(acts) != 1 {
		t.Fatalf("the second well: %v, asked %v", got, acts)
	}
	// Its page says so too.
	_, cfg := f.do("GET", "/v1/aps/"+two+"/config", "griff", nil)
	if r := cfg["firmware"].(map[string]any)["rollout"].(map[string]any); r["state"] != "current" || r["release"] != next || r["from"] != "office" {
		t.Errorf("the second's page: %v", r)
	}

	// The first's own checks refuse the image: an alert, with why, and it
	// is not asked again.
	if code, _, b := f.apDo("POST", "/v1/ap/actions/"+jsonNumber(acts[0].(map[string]any)["id"].(float64)), token1,
		map[string]any{"ok": false, "result": "this AP's sysupgrade does not take the image: Image check failed."}, nil); code != 200 {
		t.Fatalf("refused: %d %v", code, b)
	}
	f.api.rolloutStep(f.now())
	f.api.rolloutStep(f.now())
	if got = stands(); got[one]["state"] != "refused" || !strings.Contains(got[one]["why"].(string), "Image check failed") || len(asked(token1)) != 0 {
		t.Fatalf("refused: %v", got)
	}
	_, al := f.do("GET", "/v1/alerts?under=office", "griff", nil)
	raw, _ := json.Marshal(al)
	if !strings.Contains(string(raw), `"kind":"firmware-refused"`) || !strings.Contains(string(raw), "Image check failed") {
		t.Errorf("no alert of the refusal: %s", raw)
	}
	// Another image of the release for its board, and it is asked again.
	if code, got, _ := f.sendBytes("POST", "/v1/firmware?name=image.bin", "griff", sysupgradeImage("built again", "25.12.6", "r33100-0123456789", "netgear,r7800"), nil); code != 200 {
		t.Fatalf("another image: %d %v", code, got)
	}
	*f.skew = 15 * time.Minute
	f.api.rolloutStep(f.now())
	if got = stands(); got[one]["state"] != "asked" || len(asked(token1)) != 1 {
		t.Fatalf("with another image: %v", got)
	}

	// An AP that names none of its own keeps out of its folder's rollout.
	if code, got := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": two, "values": map[string]any{"system.firmware.releases": []string{}}}); code != 200 {
		t.Fatalf("an empty list: %d %v", code, got)
	}
	if got = stands(); got[two] != nil || got[one] == nil {
		t.Errorf("with none named at the second: %v", got)
	}
	// The folder's releases taken away: no AP is in a rollout.
	if code, got := f.change("griff", map[string]any{"kind": "unset", "tree": "locations", "node": "office", "paths": []string{"system.firmware.releases"}}); code != 200 {
		t.Fatalf("unset: %d %v", code, got)
	}
	if got = stands(); len(got) != 0 {
		t.Errorf("with the releases taken away: %v", got)
	}
}

// How an AP stands in its rollout, from what the manager knows of it.
func TestRolloutStanding(t *testing.T) {
	now := time.Date(2026, 11, 14, 9, 30, 0, 0, time.UTC) // a Saturday, 03:30 in Chicago
	img := &firmware.Image{SHA256: "aa", Version: "25.12.6", Revision: "r2", Boards: []string{"b,1"}}
	runs := func(rev string) *firmwareState {
		return &firmwareState{Version: "25.12.6", Revision: rev, Board: "b,1"}
	}
	act := func(state, sha string, at, done time.Time) *conditions.Action {
		p, _ := json.Marshal(firmwareAsk{SHA256: sha, Release: "25.12.6-r2"})
		a := &conditions.Action{State: state, At: at, Params: p, Result: "its own word"}
		if !done.IsZero() {
			a.DoneAt = &done
		}
		return a
	}
	base := func() *rolloutAP {
		return &rolloutAP{Name: "AP", Want: firmwareWant{From: "office", Releases: []string{"25.12.6-r2"}, Windows: []string{"02:00-05:00"}, Zone: "America/Chicago"},
			Runs: runs("r1"), Named: "25.12.6-r2", Image: img, Seen: now.Add(-30 * time.Second), Reported: now.Add(-30 * time.Second), Up: time.Hour, Well: true}
	}
	for _, c := range []struct {
		name  string
		with  func(a *rolloutAP)
		state string
		why   string
		ready bool
	}{
		{"behind, in its hours", func(a *rolloutAP) {}, fwWaiting, "", true},
		{"runs the release", func(a *rolloutAP) { a.Runs = runs("r2") }, fwCurrent, "", false},
		// A port's builds on one revision, told apart by their tags (0427).
		{"a build named, another build of it runs", func(a *rolloutAP) {
			a.Named, a.Runs = "SNAPSHOT-r9-aa+v2026.10.17.1-159-ge6a703e", &firmwareState{Version: "SNAPSHOT", Revision: "r9-aa", Build: "v2026.10.17.1-208-g52922ac", Board: "b,1"}
		}, fwWaiting, "", true},
		{"a build named, it runs", func(a *rolloutAP) {
			a.Named, a.Runs = "SNAPSHOT-r9-aa+v2026.10.17.1-159-ge6a703e", &firmwareState{Version: "SNAPSHOT", Revision: "r9-aa", Build: "v2026.10.17.1-159-ge6a703e", Board: "b,1"}
		}, fwCurrent, "", false},
		{"a release named without a build, a build of it runs", func(a *rolloutAP) {
			a.Named, a.Runs = "SNAPSHOT-r9-aa", &firmwareState{Version: "SNAPSHOT", Revision: "r9-aa", Build: "v2026.10.17.1-208-g52922ac", Board: "b,1"}
		}, fwCurrent, "", false},
		{"a build named, its AP says none", func(a *rolloutAP) {
			a.Named, a.Runs = "SNAPSHOT-r9-aa+v2026.10.17.1-159-ge6a703e", &firmwareState{Version: "SNAPSHOT", Revision: "r9-aa", Board: "b,1"}
		}, fwCurrent, "", false},
		{"an older agent", func(a *rolloutAP) { a.Runs = nil }, fwUnknown, "its agent does not say which image it runs", false},
		{"no image for its board", func(a *rolloutAP) { a.Image = nil }, fwNoImage, "none of the releases has an image for its board, b,1", false},
		{"out of its hours", func(a *rolloutAP) { a.Want.Windows = []string{"04:00-05:00"} }, fwWaiting, "its hours: 04:00-05:00", false},
		{"its hours on other days", func(a *rolloutAP) { a.Want.Windows = []string{"mon-fri 02:00-05:00"} }, fwWaiting, "its hours: mon-fri 02:00-05:00", false},
		{"its hours by another zone", func(a *rolloutAP) { a.Want.Zone = "" }, fwWaiting, "its hours: 02:00-05:00", false},
		{"not heard lately", func(a *rolloutAP) { a.Seen = now.Add(-10 * time.Minute) }, fwWaiting, "it has not called lately", false},
		{"in a test window", func(a *rolloutAP) { a.Held = true }, fwWaiting, "it is in a test window, and holds still", false},
		{"in maintenance", func(a *rolloutAP) { a.Maint = true }, fwWaiting, "it is in maintenance", false},
		{"asked", func(a *rolloutAP) { a.Last = act("running", "aa", now.Add(-time.Minute), time.Time{}) }, fwAsked, "", false},
		{"flashing", func(a *rolloutAP) { a.Last = act("done", "aa", now.Add(-3*time.Minute), now.Add(-2*time.Minute)) }, fwFlashing, "", false},
		{"back, settling", func(a *rolloutAP) {
			a.Last, a.Runs, a.Up = act("done", "aa", now.Add(-6*time.Minute), now.Add(-5*time.Minute)), runs("r2"), 3*time.Minute
		}, fwSettling, "", false},
		{"back and well", func(a *rolloutAP) {
			a.Last, a.Runs, a.Up = act("done", "aa", now.Add(-16*time.Minute), now.Add(-15*time.Minute)), runs("r2"), 12*time.Minute
		}, fwCurrent, "", false},
		{"restarted a day after its flash", func(a *rolloutAP) {
			a.Last, a.Runs, a.Up, a.Well = act("done", "aa", now.Add(-24*time.Hour), now.Add(-24*time.Hour+time.Minute)), runs("r2"), 2*time.Minute, false
		}, fwCurrent, "", false},
		{"back, a radio without its networks", func(a *rolloutAP) {
			a.Last, a.Runs, a.Up, a.Well = act("done", "aa", now.Add(-31*time.Minute), now.Add(-30*time.Minute)), runs("r2"), 25*time.Minute, false
		}, fwSettling, "its radios are not all up with their networks", false},
		{"back on the old one", func(a *rolloutAP) {
			a.Last, a.Up = act("done", "aa", now.Add(-6*time.Minute), now.Add(-5*time.Minute)), 3*time.Minute
		}, fwNotTaken, "it runs 25.12.6-r1 after its flash", false},
		{"never restarted", func(a *rolloutAP) {
			a.Last = act("done", "aa", now.Add(-21*time.Minute), now.Add(-20*time.Minute))
		}, fwNotTaken, "it said it flashes, and never restarted", false},
		{"not back", func(a *rolloutAP) {
			a.Last, a.Seen, a.Reported = act("done", "aa", now.Add(-21*time.Minute), now.Add(-20*time.Minute)), now.Add(-20*time.Minute), now.Add(-21*time.Minute)
		}, fwNotBack, "it has not been heard from since it said it flashes", false},
		{"refused this image", func(a *rolloutAP) { a.Last = act("failed", "aa", now.Add(-time.Hour), now.Add(-time.Hour)) }, fwRefused, "its own word", false},
		{"refused another image", func(a *rolloutAP) { a.Last = act("failed", "bb", now.Add(-time.Hour), now.Add(-time.Hour)) }, fwWaiting, "", true},
		{"did not take it up, lately", func(a *rolloutAP) { a.Last = act("expired", "aa", now.Add(-15*time.Minute), now.Add(-5*time.Minute)) }, fwWaiting, "it did not take the last asking up; it is asked again later", false},
		{"did not take it up, a while ago", func(a *rolloutAP) { a.Last = act("expired", "aa", now.Add(-45*time.Minute), now.Add(-35*time.Minute)) }, fwWaiting, "", true},
		// A flash of another release, as one asked from its page, is let
		// finish; once done with, it says nothing of this one.
		{"another flash under way", func(a *rolloutAP) {
			p, _ := json.Marshal(firmwareAsk{SHA256: "cc", Release: "25.12.5-r0"})
			a.Last = &conditions.Action{State: "running", At: now.Add(-time.Minute), Params: p}
		}, fwAsked, "a flash with 25.12.5-r0, asked of it apart from its folders, is under way", false},
		{"its last flash was of another", func(a *rolloutAP) {
			p, _ := json.Marshal(firmwareAsk{SHA256: "cc", Release: "25.12.5-r0"})
			a.Last = &conditions.Action{State: "failed", At: now.Add(-time.Hour), Params: p}
		}, fwWaiting, "", true},
	} {
		a := base()
		c.with(a)
		a.stand(now)
		if a.State != c.state || a.Why != c.why || a.ready() != c.ready {
			t.Errorf("%s: %s %q ready %v, want %s %q ready %v", c.name, a.State, a.Why, a.ready(), c.state, c.why, c.ready)
		}
	}
}

// A kind of AP's firmware (0425): the release named for its board goes in
// place of what is named for every kind on the same folder or above; one
// named on an AP itself is its own; a release with no image for the board
// is refused; and the kinds at a folder say what each runs, what it would
// with its own unset, and what there is to choose from.
func TestFirmwareByKind(t *testing.T) {
	f := newFixture(t)
	store, err := firmware.Open(filepath.Join(f.dir, "firmware"))
	must(t, err)
	f.api.WithFirmware(store)
	one, _, _ := f.adopted() // a netgear,r7800
	code, _, body := f.apDo("POST", "/v1/enroll", "", map[string]any{"mac": "02:00:00:00:00:02", "hostname": "Second", "board": "openwrt,one"}, nil)
	if code != 201 {
		t.Fatalf("enroll: %d %v", code, body)
	}
	two := body["ap"].(string)
	if code, b := f.change("griff", map[string]any{"kind": "move", "tree": "locations", "node": two, "parent": "office"}); code != 200 {
		t.Fatalf("adopt: %d %v", code, b)
	}
	// Release a has images for both kinds; b, for the R7800 alone.
	const a, b = "25.12.5-r33051-f5dae5ece4", "25.12.6-r33100-0123456789"
	for _, img := range [][3]string{{"25.12.5", "r33051-f5dae5ece4", "netgear,r7800"}, {"25.12.5", "r33051-f5dae5ece4", "openwrt,one"}, {"25.12.6", "r33100-0123456789", "netgear,r7800"}} {
		if code, got, _ := f.sendBytes("POST", "/v1/firmware?name=image.bin", "griff", sysupgradeImage("image "+img[0]+img[2], img[0], img[1], img[2]), nil); code != 200 {
			t.Fatalf("image: %d %v", code, got)
		}
	}
	r7800, oneKind := FirmwareKindPath("netgear,r7800"), FirmwareKindPath("openwrt,one")
	set := func(node string, values map[string]any) (int, map[string]any) {
		return f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": node, "values": values})
	}
	wants := func(ap string) (firmwareWant, bool) {
		t.Helper()
		return firmwareWants(f.api.log.Snapshot(), hierarchy.NodeID(ap))
	}

	// A release with no image for the kind is refused, saying what there is.
	if code, got := set("office", map[string]any{string(oneKind): []string{b}}); code != 400 || !strings.Contains(got["error"].(string), "for openwrt,one; for it, it has "+a) {
		t.Errorf("a release with no image for the kind: %d %v", code, got)
	}
	// Every kind runs a; the R7800s run b, named for them on the same folder.
	if code, got := set("office", map[string]any{"system.firmware.releases": []string{a}, string(r7800): []string{b}}); code != 200 {
		t.Fatalf("set: %d %v", code, got)
	}
	if w, ok := wants(one); !ok || len(w.Releases) != 1 || w.Releases[0] != b || w.From != "office" {
		t.Errorf("the R7800 wants %v %v, not %s from office", w, ok, b)
	}
	if w, ok := wants(two); !ok || len(w.Releases) != 1 || w.Releases[0] != a {
		t.Errorf("the One wants %v %v, not %s", w, ok, a)
	}
	// The kinds at the office: each with its APs, what it runs there, what
	// it would with its own unset, and what there is for its board.
	kinds := func(at string) map[string]map[string]any {
		t.Helper()
		code, got := f.do("GET", "/v1/firmware/kinds?at="+at, "griff", nil)
		if code != 200 {
			t.Fatalf("kinds: %d %v", code, got)
		}
		out := map[string]map[string]any{}
		for _, k := range got["kinds"].([]any) {
			out[k.(map[string]any)["board"].(string)] = k.(map[string]any)
		}
		return out
	}
	rel := func(v any) string {
		if v == nil {
			return "none"
		}
		m := v.(map[string]any)
		return strings.Trim(strings.Join(strings.Fields(strings.Trim(fmt.Sprint(m["releases"]), "[]")), ",")+"@"+m["from"].(string), "@")
	}
	k := kinds("office")
	if r := k["netgear,r7800"]; r == nil || r["aps"] != 1.0 || rel(r["now"]) != b+"@office" || rel(r["above"]) != a+"@office" || len(r["offers"].([]any)) != 2 || r["path"] != string(r7800) {
		t.Errorf("the R7800s at the office: %v", r)
	}
	if r := k["openwrt,one"]; r == nil || r["here"] != nil || rel(r["now"]) != a+"@office" || r["now"].(map[string]any)["release"] != a || len(r["offers"].([]any)) != 1 {
		t.Errorf("the Ones at the office: %v", r)
	}
	// One AP's own: named on the AP itself, it is its own, ahead of its
	// kind's; and the kinds at the AP say so.
	if code, got := set(one, map[string]any{string(r7800): []string{a}}); code != 200 {
		t.Fatalf("set on the AP: %d %v", code, got)
	}
	if w, ok := wants(one); !ok || w.Releases[0] != a || w.From != hierarchy.NodeID(one) {
		t.Errorf("the AP's own: %v %v", w, ok)
	}
	if r := kinds(one)["netgear,r7800"]; r == nil || rel(r["now"]) != a+"@"+one || rel(r["above"]) != b+"@office" || len(kinds(one)) != 1 {
		t.Errorf("the kinds at the AP: %v", kinds(one))
	}
	// Kept as it runs: an empty list named for the kind on the AP.
	if code, got := set(one, map[string]any{string(r7800): []string{}}); code != 200 {
		t.Fatalf("keep: %d %v", code, got)
	}
	if _, ok := wants(one); ok {
		t.Errorf("an AP set to keep what it runs still wants a release")
	}
	if r := kinds(one)["netgear,r7800"]; fmt.Sprint(r["here"]) != "[]" {
		t.Errorf("kept, here is %v", r["here"])
	}
}

// Two builds of a port on one revision are two releases (0427): each kept
// and listed apart, with the APs on each; each offered for its kind and
// named by its build; a release named without its build stands, as names
// did before, for any build of it; and an AP on another build of the
// revision named waits to be flashed with the build named.
func TestFirmwareBuildsApart(t *testing.T) {
	f := newFixture(t)
	store, err := firmware.Open(filepath.Join(f.dir, "firmware"))
	must(t, err)
	f.api.WithFirmware(store)
	one, token, version := f.adopted() // a netgear,r7800
	const rel, b159, b208 = "SNAPSHOT-r38195-7edc67adad", "v2026.10.17.1-159-ge6a703e", "v2026.10.17.1-208-g52922ac"
	sums := map[string]string{}
	for _, b := range []string{b159, b208} {
		code, got, _ := f.sendBytes("POST", "/v1/firmware?name="+b+"-openwrt-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin", "griff",
			sysupgradeImage("build "+b, "SNAPSHOT", "r38195-7edc67adad", "netgear,r7800"), nil)
		if code != 200 || got["release"] != rel+"+"+b {
			t.Fatalf("image %s: %d %v", b, code, got)
		}
		sums[b] = got["image"].(map[string]any)["sha256"].(string)
	}
	// The AP runs build -159.
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 5000, "openwrt": "SNAPSHOT",
		"firmware": map[string]any{"dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r38195-7edc67adad", "target": "ipq806x/generic", "board": "netgear,r7800", "build": b159},
		"radios":   []any{map[string]any{"radio": "radio0", "band": "5g", "channel": 36, "width": 80, "clients": 0, "up": true, "bss": 1, "bss_want": 1}}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	code, got := f.do("GET", "/v1/firmware", "griff", nil)
	by := map[string]map[string]any{}
	for _, r := range got["releases"].([]any) {
		by[r.(map[string]any)["id"].(string)] = r.(map[string]any)
	}
	if code != 200 || len(by) != 2 || by[rel+"+"+b159]["aps"] != 1.0 || by[rel+"+"+b208]["aps"] != 0.0 || by[rel+"+"+b208]["build"] != b208 || len(got["running_only"].([]any)) != 0 {
		t.Fatalf("releases: %d %v", code, got)
	}
	// Its page: what it runs, by build, and each build there is an image of.
	_, cfg := f.do("GET", "/v1/aps/"+one+"/config", "griff", nil)
	fw := cfg["firmware"].(map[string]any)
	if fw["release"] != rel+"+"+b159 || len(fw["fits"].([]any)) != 2 {
		t.Fatalf("its firmware: %v", fw)
	}
	for _, x := range fw["fits"].([]any) {
		if x := x.(map[string]any); (x["release"] == rel+"+"+b159) != (x["runs"] == true) {
			t.Errorf("fit: %v", x)
		}
	}
	// Both builds are offered for its kind.
	_, kinds := f.do("GET", "/v1/firmware/kinds?at=office", "griff", nil)
	offers := map[string]bool{}
	for _, o := range kinds["kinds"].([]any)[0].(map[string]any)["offers"].([]any) {
		offers[o.(map[string]any)["id"].(string)] = true
	}
	if !offers[rel+"+"+b159] || !offers[rel+"+"+b208] || len(offers) != 2 {
		t.Errorf("offers: %v", offers)
	}
	set := func(releases ...string) (int, map[string]any) {
		return f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": string(FirmwareKindPath("netgear,r7800")), "value": releases})
	}
	stands := func() map[string]any {
		t.Helper()
		_, got := f.do("GET", "/v1/firmware/rollout?under=office", "griff", nil)
		return got["aps"].([]any)[0].(map[string]any)
	}
	// A build not kept is refused, saying what there is.
	if code, got := set(rel + "+v2026.10.17.1-239-g0123456"); code != 400 || !strings.Contains(got["error"].(string), rel+"+"+b208) {
		t.Errorf("a build not kept: %d %v", code, got)
	}
	// Named without its build, any build of it: the AP runs it.
	if code, got := set(rel); code != 200 {
		t.Fatalf("named without a build: %d %v", code, got)
	}
	if a := stands(); a["state"] != "current" || a["runs"] != rel+"+"+b159 {
		t.Errorf("named without a build: %v", a)
	}
	// Build -208 named: the AP on -159 waits, to be flashed with -208.
	if code, got := set(rel + "+" + b208); code != 200 {
		t.Fatalf("named by build: %d %v", code, got)
	}
	if a := stands(); a["state"] != "waiting" || a["release"] != rel+"+"+b208 {
		t.Errorf("named by build: %v", a)
	}
	// Flashed from its page with -208: asked by the build, of that image;
	// -159, which it runs, only asked again.
	if code, got := f.do("POST", "/v1/aps/"+one+"/firmware", "griff", map[string]any{"release": rel + "+" + b159}); code != 409 {
		t.Errorf("the build it runs: %d %v", code, got)
	}
	if code, got := f.do("POST", "/v1/aps/"+one+"/firmware", "griff", map[string]any{"release": rel + "+" + b208}); code != 200 {
		t.Fatalf("flash: %d %v", code, got)
	}
	_, _, body := f.apDo("GET", "/v1/ap/actions", token, nil, nil)
	acts, _ := body["actions"].([]any)
	if len(acts) != 1 {
		t.Fatalf("actions: %v", body["actions"])
	}
	p := acts[0].(map[string]any)["params"].(map[string]any)
	if p["release"] != rel+"+"+b208 || p["sha256"] != sums[b208] {
		t.Errorf("asked: %v", p)
	}
}
