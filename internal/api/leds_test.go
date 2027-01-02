package api

import (
	"fmt"
	"strings"
	"testing"
)

// The LEDs (0491): a folder's setting is its APs', and an AP may have its
// own. The flashing is asked for and ended as any action.
func TestLEDs(t *testing.T) {
	f := newFixture(t)
	ap, token, _ := f.adopted()
	for _, c := range []struct {
		node string
		v    any
		want any
		code int
	}{{"example", false, false, 2}, {ap, true, true, 2}, {ap, "dark", true, 4}} {
		code, b := f.do("POST", "/v1/changes", "griff", map[string]any{"op": map[string]any{"kind": "set", "tree": "locations", "node": c.node, "values": map[string]any{"system.leds": c.v}}})
		if code/100 != c.code {
			t.Errorf("%s to %v: %d %v", c.node, c.v, code, b)
		}
		_, b = f.do("GET", "/v1/trees/locations/nodes/"+ap, "griff", nil)
		fields, _ := b["fields"].(map[string]any)
		if v, _ := fields["system.leds"].(map[string]any); v["value"] != c.want {
			t.Errorf("%s to %v: the AP has %v, want %v", c.node, c.v, v["value"], c.want)
		}
	}
	// For a day at most, and only the flashing takes a time.
	for _, bad := range []map[string]any{{"kind": "locate", "minutes": 0}, {"kind": "locate", "minutes": 1441}, {"kind": "locate-stop", "minutes": 5}, {"kind": "reboot", "minutes": 5}, {"kind": "locate-stop", "target": "aa:bb:cc:dd:ee:01"}} {
		if code, b := f.do("POST", "/v1/aps/"+ap+"/actions", "griff", bad); code != 400 {
			t.Errorf("%v: %d %v", bad, code, b)
		}
	}
	for _, c := range []struct {
		body map[string]any
		want string
	}{{map[string]any{"kind": "locate", "minutes": 150}, "locate map[minutes:150]"}, {map[string]any{"kind": "locate-stop"}, "locate-stop <nil>"}, {map[string]any{"kind": "locate"}, "locate map[minutes:60]"}} {
		if code, b := f.do("POST", "/v1/aps/"+ap+"/actions", "griff", c.body); code != 200 {
			t.Errorf("%v: %d %v", c.body, code, b)
		}
		// What the AP is handed, its time with it.
		_, _, got := f.apDo("GET", "/v1/ap/actions", token, nil, nil)
		var said []string
		for _, a := range got["actions"].([]any) {
			said = append(said, fmt.Sprint(a.(map[string]any)["kind"], " ", a.(map[string]any)["params"]))
			f.apDo("POST", fmt.Sprintf("/v1/ap/actions/%.0f", a.(map[string]any)["id"]), token, map[string]any{"ok": true, "result": "done"}, nil)
		}
		if strings.Join(said, ", ") != c.want {
			t.Errorf("the AP is handed %q, want %q", said, c.want)
		}
	}
}
