package api

import (
	"reflect"
	"slices"
	"testing"
)

// TestSiteNetworks (0442): what a site sets of a network lies over its
// profile's for the APs below it, and the profile is untouched; a site's
// own network, its passphrase sealed, reaches its APs; a site that uses no
// profile has only its own; and a site's own SSID is the fleet's own.
func TestSiteNetworks(t *testing.T) {
	f := newFixture(t)
	site := map[string]any{"kind": "set", "tree": "locations", "node": "house", "values": map[string]any{
		"network.sweet.hidden": true, "network.sweet.transport.primary.vlan": 30,
	}}
	// A few fields of a network, at a site, are no network short of its
	// SSID: the preview finds nothing it breaks.
	if code, body := f.do("POST", "/v1/preview", "griff", map[string]any{"op": site}); code != 200 {
		t.Fatalf("preview: %d %v", code, body)
	} else if r, _ := body["rules"].([]any); len(r) != 0 {
		t.Fatalf("preview breaks %v", r)
	}
	code, body := f.change("griff", site)
	if code != 200 {
		t.Fatalf("a site's own setting of a profile's network: %d %v", code, body)
	}
	if rv, _ := body["reversioned"].([]any); len(rv) != 1 || rv[0] != "office-ap" {
		t.Fatalf("reversioned = %v", body["reversioned"])
	}
	network := func(id string) map[string]any {
		t.Helper()
		code, cfg := f.do("GET", "/v1/aps/office-ap/config", "griff", nil)
		if code != 200 {
			t.Fatalf("config: %d %v", code, cfg)
		}
		if cfg["check"].(map[string]any)["ok"] != true {
			t.Fatalf("check: %v", cfg["check"])
		}
		n, _ := cfg["networks"].(map[string]any)[id].(map[string]any)
		return n
	}
	field := func(n map[string]any, k string) map[string]any {
		t.Helper()
		v, _ := n["fields"].(map[string]any)[k].(map[string]any)
		return v
	}
	sweet := network("sweet")
	if sweet["from"] != "household" || sweet["site"] != nil {
		t.Fatalf("sweet from %v, site %v", sweet["from"], sweet["site"])
	}
	if h := field(sweet, "hidden"); h["value"] != true || h["from"] != "house" || h["origin"] != "inherited" {
		t.Fatalf("sweet hidden = %v", h)
	}
	if v := field(sweet, "transport.primary.vlan"); v["value"] != 30.0 || v["from"] != "house" {
		t.Fatalf("sweet vlan = %v", v)
	}
	if s := field(sweet, "ssid"); s["from"] != "household" {
		t.Fatalf("sweet ssid = %v", s)
	}
	// The profile is as it was.
	_, page := f.do("GET", "/v1/trees/services/nodes/household", "griff", nil)
	fields := page["fields"].(map[string]any)
	if v := fields["network.sweet.transport.primary.vlan"].(map[string]any)["value"]; v != 20.0 {
		t.Fatalf("the profile's VLAN became %v", v)
	}
	if _, ok := fields["network.sweet.hidden"]; ok {
		t.Fatal("the site's setting reached the profile")
	}

	// A site's own network, made at House.
	code, body = f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "house", "values": map[string]any{
		"network.well.ssid": "Well", "network.well.security": "wpa2-psk", "network.well.passphrase": passphrase,
		"network.well.transport.primary.type": "vlan", "network.well.transport.primary.vlan": 40,
	}})
	if code != 200 {
		t.Fatalf("a site's own network: %d %v", code, body)
	}
	well := network("well")
	if well["site"] != true || well["from"] != "house" {
		t.Fatalf("well from %v, site %v", well["from"], well["site"])
	}
	if p := field(well, "passphrase"); p["value"].(map[string]any)["sealed"] != true {
		t.Fatalf("well passphrase = %v", p)
	}
	if ssids := networkSSIDs(f.log.Snapshot()); ssids["well"] != "Well" || ssids["sweet"] != "Home Wi-Fi" {
		t.Fatalf("the fleet's SSIDs = %v", ssids)
	}

	// No profile: House has only its own.
	if code, body = f.change("griff", map[string]any{"kind": "assign-services", "node": "house", "services": []string{}}); code != 200 {
		t.Fatalf("no profile: %d %v", code, body)
	}
	code, cfg := f.do("GET", "/v1/aps/office-ap/config", "griff", nil)
	if code != 200 {
		t.Fatalf("config: %d %v", code, cfg)
	}
	ids := []string{}
	for id := range cfg["networks"].(map[string]any) {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if !reflect.DeepEqual(ids, []string{"well"}) {
		t.Fatalf("with no profile, networks %v", ids)
	}

	// A site admin of House may set its networks; a viewer may not.
	if code, body = f.change("office", map[string]any{"kind": "set", "tree": "locations", "node": "house", "path": "network.well.hidden", "value": true}); code != 403 && code != 404 {
		t.Fatalf("one who may not change House: %d %v", code, body)
	}
}
