package api

import (
	"sort"
	"strings"
	"testing"
)

// TestCampusExceptions (0442, 0444) is the outside review's North Campus, as
// the manager has it: a profile used at a campus, whose network's VLAN is
// set at the campus, then at a building, then at a floor, then on one AP;
// each change re-versions only the APs whose VLAN it changes, and taking the
// floor's away re-versions only the AP that had it from the floor: the AP
// with its own keeps it, and the other building keeps the campus's. Both
// buildings have a Floor 1, apart by ID. The preview says which APs a
// change touches before it is made, as the commit then does.
func TestCampusExceptions(t *testing.T) {
	f := newFixture(t)
	for _, op := range []map[string]any{
		{"kind": "add-folder", "tree": "services", "node": "campusp", "name": "Campus", "parent": "example"},
		{"kind": "set", "tree": "services", "node": "campusp", "path": "network.campus.ssid", "value": "Campus"},
		{"kind": "set", "tree": "services", "node": "campusp", "path": "network.campus.security", "value": "owe"},
		{"kind": "set", "tree": "services", "node": "campusp", "path": "network.campus.transport.primary.type", "value": "vlan"},
		{"kind": "set", "tree": "services", "node": "campusp", "path": "network.campus.transport.primary.vlan", "value": 30},
		{"kind": "add-folder", "tree": "locations", "node": "north", "name": "North Campus", "parent": "example"},
		{"kind": "add-folder", "tree": "locations", "node": "bldg-a", "name": "Building A", "parent": "north"},
		{"kind": "add-folder", "tree": "locations", "node": "a1", "name": "Floor 1", "parent": "bldg-a"},
		{"kind": "add-folder", "tree": "locations", "node": "bldg-b", "name": "Building B", "parent": "north"},
		{"kind": "add-folder", "tree": "locations", "node": "b1", "name": "Floor 1", "parent": "bldg-b"},
		{"kind": "add-ap", "tree": "locations", "node": "ap-a1", "name": "A1", "parent": "a1"},
		{"kind": "add-ap", "tree": "locations", "node": "ap-a2", "name": "A2", "parent": "a1"},
		{"kind": "add-ap", "tree": "locations", "node": "ap-b1", "name": "B1", "parent": "b1"},
		{"kind": "assign-services", "node": "north", "services": []string{"household", "campusp"}},
	} {
		if code, body := f.change("griff", op); code != 200 {
			t.Fatalf("%v: %d %v", op, code, body)
		}
	}
	const vlan = "network.campus.transport.primary.vlan"
	vlans := func() []any {
		var out []any
		for _, ap := range []string{"ap-a1", "ap-a2", "ap-b1"} {
			code, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
			if code != 200 {
				t.Fatalf("%s config: %d %v", ap, code, cfg)
			}
			n, _ := cfg["networks"].(map[string]any)["campus"].(map[string]any)
			v, _ := n["fields"].(map[string]any)["transport.primary.vlan"].(map[string]any)
			out = append(out, v["value"])
		}
		return out
	}
	names := func(v any) string {
		var s []string
		for _, x := range v.([]any) {
			s = append(s, x.(string))
		}
		sort.Strings(s)
		return strings.Join(s, " ")
	}
	same := func(got []any, want ...float64) bool {
		for i := range want {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	if got := vlans(); !same(got, 30, 30, 30) {
		t.Fatalf("at first, A1 A2 B1 = %v, want the profile's 30", got)
	}
	for _, step := range []struct {
		op      map[string]any
		touched string
		after   []float64
	}{
		{map[string]any{"kind": "set", "tree": "locations", "node": "north", "path": vlan, "value": 44}, "ap-a1 ap-a2 ap-b1", []float64{44, 44, 44}},
		{map[string]any{"kind": "set", "tree": "locations", "node": "bldg-a", "path": vlan, "value": 45}, "ap-a1 ap-a2", []float64{45, 45, 44}},
		{map[string]any{"kind": "set", "tree": "locations", "node": "a1", "path": vlan, "value": 46}, "ap-a1 ap-a2", []float64{46, 46, 44}},
		{map[string]any{"kind": "set", "tree": "locations", "node": "ap-a1", "path": vlan, "value": 47}, "ap-a1", []float64{47, 46, 44}},
		// The floor's taken away: A2 has Building A's again; A1 keeps its own.
		{map[string]any{"kind": "unset", "tree": "locations", "node": "a1", "paths": []string{vlan}}, "ap-a2", []float64{47, 45, 44}},
	} {
		code, p := f.do("POST", "/v1/preview", "griff", map[string]any{"op": step.op})
		if code != 200 {
			t.Fatalf("preview %v: %d %v", step.op, code, p)
		}
		if got := names(p["reversioned"]); got != step.touched {
			t.Fatalf("preview of %v re-versions %q, want %q", step.op, got, step.touched)
		}
		if code, body := f.change("griff", step.op); code != 200 {
			t.Fatalf("%v: %d %v", step.op, code, body)
		}
		if got := vlans(); !same(got, step.after...) {
			t.Fatalf("after %v, A1 A2 B1 = %v, want %v", step.op, got, step.after)
		}
	}
	// The profile is as it was throughout.
	_, page := f.do("GET", "/v1/trees/services/nodes/campusp", "griff", nil)
	if v := page["fields"].(map[string]any)[vlan].(map[string]any)["value"]; v != 30.0 {
		t.Fatalf("the profile's VLAN became %v", v)
	}
}
