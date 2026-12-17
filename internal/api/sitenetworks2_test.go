package api

import (
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// barn adds, beside House, a site Barn with an AP of its own, and a second
// AP in House's Office: places a change at House must leave as they were.
func barn(t *testing.T, f *fixture) {
	t.Helper()
	L := change.Locations
	for _, op := range []change.Op{
		{Kind: change.AddFolder, Tree: L, Node: "barn", Name: "Barn", Parent: "example"},
		{Kind: change.AddAP, Tree: L, Node: "barn-ap", Name: "BarnOpenWrt", Parent: "barn"},
		{Kind: change.AddAP, Tree: L, Node: "office-ap2", Name: "OfficeTwo", Parent: "office"},
	} {
		if _, err := f.log.Commit("griff", "fixture", op); err != nil {
			t.Fatal(err)
		}
	}
}

// sweetOf is a field of the network sweet in an AP's config: its value and
// where it is from.
func sweetOf(t *testing.T, f *fixture, ap, field string) (any, any) {
	t.Helper()
	code, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
	if code != 200 {
		t.Fatalf("%s config: %d %v", ap, code, cfg)
	}
	n, _ := cfg["networks"].(map[string]any)["sweet"].(map[string]any)
	v, _ := n["fields"].(map[string]any)[field].(map[string]any)
	return v["value"], v["from"]
}

// TestUseTheProfiles (0442, 0443): what a site sets of a profile's network
// is taken away again, Use the profile's, in one unset at the site: its APs
// have the profile's value once more, a site apart keeps what it sets of
// its own, and the profile is as it was throughout.
func TestUseTheProfiles(t *testing.T) {
	f := newFixture(t)
	barn(t, f)
	const vlan = "network.sweet.transport.primary.vlan"
	for node, v := range map[string]int{"house": 30, "barn": 50} {
		if code, body := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": node, "path": vlan, "value": v}); code != 200 {
			t.Fatalf("%s sets its VLAN: %d %v", node, code, body)
		}
	}
	if v, from := sweetOf(t, f, "office-ap", "transport.primary.vlan"); v != 30.0 || from != "house" {
		t.Fatalf("office-ap VLAN = %v from %v", v, from)
	}
	// Use the profile's, at House: previewed, then made.
	back := map[string]any{"kind": "unset", "tree": "locations", "node": "house", "paths": []string{vlan}}
	code, p := f.do("POST", "/v1/preview", "griff", map[string]any{"op": back})
	if code != 200 {
		t.Fatalf("preview: %d %v", code, p)
	}
	rv, _ := p["reversioned"].([]any)
	if len(rv) != 2 || !(rv[0] == "office-ap" && rv[1] == "office-ap2" || rv[0] == "office-ap2" && rv[1] == "office-ap") {
		t.Fatalf("reversioned = %v, want House's two APs alone", p["reversioned"])
	}
	if code, body := f.change("griff", back); code != 200 {
		t.Fatalf("use the profile's: %d %v", code, body)
	}
	for _, ap := range []string{"office-ap", "office-ap2"} {
		if v, from := sweetOf(t, f, ap, "transport.primary.vlan"); v != 20.0 || from != "household" {
			t.Fatalf("%s VLAN = %v from %v, want the profile's", ap, v, from)
		}
	}
	if v, from := sweetOf(t, f, "barn-ap", "transport.primary.vlan"); v != 50.0 || from != "barn" {
		t.Fatalf("barn-ap VLAN = %v from %v, want Barn's own", v, from)
	}
	_, page := f.do("GET", "/v1/trees/services/nodes/household", "griff", nil)
	if v := page["fields"].(map[string]any)[vlan].(map[string]any)["value"]; v != 20.0 {
		t.Fatalf("the profile's VLAN became %v", v)
	}
}

// TestOneAPsNetwork (0442, 0443): an AP sets a field of a profile's network
// for itself alone: the AP beside it, its site and the profile keep theirs,
// and unset, the AP has its site's again.
func TestOneAPsNetwork(t *testing.T) {
	f := newFixture(t)
	barn(t, f)
	one := map[string]any{"kind": "set", "tree": "locations", "node": "office-ap", "path": "network.sweet.hidden", "value": true}
	code, p := f.do("POST", "/v1/preview", "griff", map[string]any{"op": one})
	if code != 200 {
		t.Fatalf("preview: %d %v", code, p)
	}
	if rv, _ := p["reversioned"].([]any); len(rv) != 1 || rv[0] != "office-ap" {
		t.Fatalf("reversioned = %v, want the AP alone", p["reversioned"])
	}
	if code, body := f.change("griff", one); code != 200 {
		t.Fatalf("an AP's own setting: %d %v", code, body)
	}
	if v, from := sweetOf(t, f, "office-ap", "hidden"); v != true || from != "office-ap" {
		t.Fatalf("office-ap hidden = %v from %v", v, from)
	}
	for _, ap := range []string{"office-ap2", "barn-ap"} {
		if v, _ := sweetOf(t, f, ap, "hidden"); v == true {
			t.Fatalf("%s is hidden too", ap)
		}
	}
	if code, body := f.change("griff", map[string]any{"kind": "unset", "tree": "locations", "node": "office-ap", "path": "network.sweet.hidden"}); code != 200 {
		t.Fatalf("unset: %d %v", code, body)
	}
	if v, _ := sweetOf(t, f, "office-ap", "hidden"); v == true {
		t.Fatal("office-ap still hidden")
	}
}

// TestNewNetworkID (0443): a set that makes a network, network naming it,
// is refused where its ID would be laid together with another's: a
// profile's anywhere, or what a site above, at or below sets, for a site's
// own; what a profile above, at or below, or any site, sets, for a
// profile's. Two sites apart, or two profiles apart, may each make one of
// an ID. A set that makes a network sets its fields alone.
func TestNewNetworkID(t *testing.T) {
	f := newFixture(t)
	barn(t, f)
	S := change.Services
	for _, op := range []change.Op{
		{Kind: change.AddFolder, Tree: S, Node: "garden", Name: "Garden", Parent: "example"},
		{Kind: change.AddFolder, Tree: S, Node: "household-vip", Name: "Household VIP", Parent: "household"},
	} {
		if _, err := f.log.Commit("griff", "fixture", op); err != nil {
			t.Fatal(err)
		}
	}
	made := func(tree, node, id string) map[string]any {
		return map[string]any{"kind": "set", "tree": tree, "node": node, "network": id, "values": map[string]any{
			"network." + id + ".ssid": "New " + id, "network." + id + ".security": "owe",
			"network." + id + ".transport.primary.type": "vlan", "network." + id + ".transport.primary.vlan": 60,
		}}
	}
	for _, c := range []struct {
		say              string
		tree, node, id   string
		preview, applied int
	}{
		{"a site's own with a profile's ID", "locations", "house", "sweet", 409, 409},
		{"a site's own, new", "locations", "house", "well", 200, 200},
		{"again, below the site that has it", "locations", "office", "well", 409, 409},
		{"again, at an AP below", "locations", "office-ap", "well", 409, 409},
		{"again, at a site apart", "locations", "barn", "well", 200, 200},
		{"a profile's, with a site's ID", "services", "garden", "well", 409, 409},
		{"a profile's, below one that has it", "services", "household-vip", "sweet", 409, 409},
		{"a profile's, apart from one that has it", "services", "garden", "sweet", 200, 200},
	} {
		op := made(c.tree, c.node, c.id)
		if code, body := f.do("POST", "/v1/preview", "griff", map[string]any{"op": op}); code != c.preview {
			t.Fatalf("%s: preview %d %v, want %d", c.say, code, body, c.preview)
		}
		if code, body := f.change("griff", op); code != c.applied {
			t.Fatalf("%s: %d %v, want %d", c.say, code, body, c.applied)
		}
	}
	// A set that makes a network sets its fields alone.
	mixed := map[string]any{"kind": "set", "tree": "locations", "node": "barn", "network": "pond", "values": map[string]any{
		"network.pond.ssid": "Pond", "radio.5g.width": 40,
	}}
	if code, body := f.change("griff", mixed); code != 400 {
		t.Fatalf("a new network's set with another field: %d %v", code, body)
	}
	// Nothing makes the fixture's profile hold two of one ID.
	if _, ok := f.log.Snapshot().Org.Services.Own(hierarchy.NodeID("household-vip"), "network.sweet.ssid"); ok {
		t.Fatal("household-vip made a second sweet")
	}
}
