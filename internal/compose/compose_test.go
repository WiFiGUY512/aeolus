package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/radio"
	"github.com/WiFiGUY512/aeolus/internal/schema"
)

// site: House (office-ap) and Main Gate (gate-ap). The Home Wi-Fi network's
// primary transport is VXLAN over the tunnel "homelab", which is set only at
// the gate (0055); its fallback is VLAN 20.
func site(t *testing.T) (*change.State, *schema.Schema) {
	t.Helper()
	sch, err := schema.V1()
	must(t, err)
	L, S := change.Locations, change.Services
	set := func(tree change.TreeName, node, path string, v any) change.Op {
		raw, _ := json.Marshal(v)
		return change.Op{Kind: change.Set, Tree: tree, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}
	}
	var s *change.State
	for _, op := range []change.Op{
		{Kind: change.CreateOrg, Node: "example", Name: "Example", Account: "griff"},
		{Kind: change.AddBuiltins},
		{Kind: change.AddFolder, Tree: L, Node: "house", Name: "House", Parent: "example"},
		{Kind: change.AddFolder, Tree: L, Node: "gate", Name: "Main Gate", Parent: "example"},
		{Kind: change.AddAP, Tree: L, Node: "office-ap", Name: "OfficeOpenWrt", Parent: "house"},
		{Kind: change.AddAP, Tree: L, Node: "gate-ap", Name: "GateOpenWrt", Parent: "gate"},
		{Kind: change.AddAP, Tree: L, Node: "new-ap", Name: "NewAP", Parent: change.LandingZone},
		{Kind: change.AddFolder, Tree: S, Node: "household", Name: "Household", Parent: "example"},
		set(L, "gate", "concentrators.homelab.address", "1.1.1.2"),
		set(L, "gate", "concentrators.homelab.port", 4789),
		set(L, "gate", "concentrators.homelab.mtu", 1450),
		set(S, "household", "network.sweet.ssid", "Home Wi-Fi"),
		set(S, "household", "network.sweet.security", "open"),
		set(S, "household", "network.sweet.transport.primary.type", "vxlan"),
		set(S, "household", "network.sweet.transport.primary.concentrator", "homelab"),
		set(S, "household", "network.sweet.transport.primary.vni", 20),
		set(S, "household", "network.sweet.transport.fallback.type", "vlan"),
		set(S, "household", "network.sweet.transport.fallback.vlan", 20),
		{Kind: change.AssignServices, Node: "example", Services: []hierarchy.NodeID{"household"}},
	} {
		if s, _, err = change.Apply(s, op); err != nil {
			t.Fatalf("%+v: %v", op, err)
		}
	}
	return s, sch
}

func transport(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	return doc["network"].(map[string]any)["sweet"].(map[string]any)["transport"].(map[string]any)
}

func TestTransportOutsideItsScopeIsLeftOutAndTheFallbackPromoted(t *testing.T) {
	s, sch := site(t)
	res, err := AP(s, sch, "office-ap", nil)
	must(t, err)
	if len(res.Problems) != 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	tr := transport(t, res.Doc)
	primary := tr["primary"].(map[string]any)
	if primary["type"] != "vlan" || primary["vlan"] != float64(20) || tr["fallback"] != nil {
		t.Fatalf("office transport = %v", tr)
	}
	if res.Doc["concentrators"] != nil {
		t.Fatalf("office got concentrators: %v", res.Doc["concentrators"])
	}
}

func TestTransportInsideItsScopeIsKeptWithItsConcentrator(t *testing.T) {
	s, sch := site(t)
	res, err := AP(s, sch, "gate-ap", nil)
	must(t, err)
	if len(res.Problems) != 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	tr := transport(t, res.Doc)
	if tr["primary"].(map[string]any)["type"] != "vxlan" || tr["fallback"].(map[string]any)["type"] != "vlan" {
		t.Fatalf("gate transport = %v", tr)
	}
	homelab := res.Doc["concentrators"].(map[string]any)["homelab"].(map[string]any)
	if homelab["address"] != "1.1.1.2" || homelab["port"] != float64(4789) || homelab["mtu"] != float64(1450) {
		t.Fatalf("homelab = %v", homelab)
	}
}

func TestNoUsableTransportIsAProblem(t *testing.T) {
	s, sch := site(t)
	if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Services, Node: "household", Path: "network.sweet.transport.fallback.type"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Services, Node: "household", Path: "network.sweet.transport.fallback.vlan"}); err != nil {
		t.Fatal(err)
	}
	res, err := AP(s, sch, "office-ap", nil)
	must(t, err)
	if !contains(res.Problems, "no transport is usable") {
		t.Fatalf("problems = %v", res.Problems)
	}
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("gate should still work: %v", res.Problems)
	}
}

// A tunnel set at the Org reaches every AP; an AP can change its far end;
// and one nothing uses, even unfinished, holds no AP back (0055).
func TestTunnelsAreLocationSettings(t *testing.T) {
	s, sch := site(t)
	set := func(node, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("example", "concentrators.homelab.address", "1.1.1.9")
	set("example", "concentrators.homelab.port", 4789)
	set("example", "concentrators.homelab.mtu", 1400)
	set("office-ap", "concentrators.homelab.address", "1.1.1.10")
	set("office-ap", "concentrators.homelab.probe_interval", 10)
	set("example", "concentrators.spare.address", "1.1.1.11") // no port or MTU, and unused
	// What a tunnel leaves unset comes as its default (0056, 0059).
	for ap, want := range map[string]map[string]any{
		"office-ap": {"address": "1.1.1.10", "port": float64(4789), "mtu": float64(1400), "probe_interval": float64(10)},
		"gate-ap":   {"address": "1.1.1.2", "port": float64(4789), "mtu": float64(1450), "probe_interval": float64(30)},
	} {
		res, err := AP(s, sch, hierarchy.NodeID(ap), nil)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("%s problems: %v", ap, res.Problems)
		}
		concs := res.Doc["concentrators"].(map[string]any)
		if got := concs["homelab"].(map[string]any); fmt.Sprint(got) != fmt.Sprint(want) || len(concs) != 1 {
			t.Fatalf("%s tunnels = %v, want only homelab %v", ap, concs, want)
		}
		if tr := transport(t, res.Doc); tr["primary"].(map[string]any)["type"] != "vxlan" {
			t.Fatalf("%s transport = %v", ap, tr)
		}
	}
	// The folder's page shows the unfinished tunnel.
	if p := Node(s, sch, change.Locations, s.Org.Locations, "example", nil); !contains(p, "concentrators.spare") {
		t.Fatalf("node problems = %v", p)
	}
}

// A tunnel that carries a VNI into the AP's own bridge (0335) is kept, as
// one a network uses is, and is held where its VNI is a network's or a
// port's there, or another such, or its address is no IP address.
func TestBridgedVNIs(t *testing.T) {
	s, sch := site(t)
	set := func(node, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("example", "concentrators.helios.address", "192.168.1.44")
	set("example", "concentrators.helios.port", 4789)
	set("office-ap", "concentrators.helios.bridged.untagged.vni", 9003)
	res, err := AP(s, sch, "office-ap", nil)
	must(t, err)
	if len(res.Problems) != 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	c, _ := res.Doc["concentrators"].(map[string]any)["helios"].(map[string]any)
	if c["address"] != "192.168.1.44" || c["mtu"] == nil || fmt.Sprint(c["bridged"]) != "map[untagged:map[vni:9003]]" {
		t.Fatalf("tunnels = %v, want helios with its MTU written out and VNI 9003 untagged", res.Doc["concentrators"])
	}

	doc := map[string]any{
		"concentrators": map[string]any{
			"dc":  map[string]any{"address": "1.1.1.2", "bridged": map[string]any{"untagged": map[string]any{"vni": float64(50)}, "20": map[string]any{"vni": float64(9003)}}},
			"mon": map[string]any{"address": "1.1.1.3", "bridged": map[string]any{"untagged": map[string]any{"vni": float64(9003)}}},
			"bad": map[string]any{"address": "helios.lan", "bridged": map[string]any{"untagged": map[string]any{"vni": float64(9005)}}},
		},
		"network": map[string]any{
			"a": map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vxlan", "concentrator": "dc", "vni": float64(50)}}},
		},
	}
	got := strings.Join(tunnelProblems(doc), "\n")
	for _, want := range []string{
		"concentrators.dc.bridged.untagged: VNI 50 is network a's here",
		"concentrators.mon.bridged.untagged: VNI 9003 is carried into the AP's bridge by concentrators.dc.bridged.20 too",
		`concentrators.bad: its address "helios.lan" is not an IP address`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
}

// A tunnel port's VNIs are held where the AP could not carry them (0058).
// Above 9999, the AP's MAC on a segment ends in the VNI's last 16 bits, so
// two such VNIs that agree there are held at one AP (0060).
func TestSegmentMACsDoNotClash(t *testing.T) {
	doc := map[string]any{
		"concentrators": map[string]any{"dc": map[string]any{"address": "1.1.1.2", "port": float64(4789), "mtu": float64(1450)}},
		"network": map[string]any{
			"a": map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vxlan", "concentrator": "dc", "vni": float64(10050)}}},
			"b": map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vxlan", "concentrator": "dc", "vni": float64(10050 + 65536)}}},
			"c": map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vxlan", "concentrator": "dc", "vni": float64(50)}}},
		},
	}
	got := strings.Join(tunnelProblems(doc), "\n")
	if !strings.Contains(got, "VNI 10050 and VNI 75586 would give this AP one MAC on both segments") {
		t.Fatalf("problems: %s", got)
	}
	delete(doc["network"].(map[string]any), "b")
	if got := tunnelProblems(doc); len(got) != 0 {
		t.Fatalf("problems without the clash: %v", got)
	}
}

// A network with a fallback has its tunnel moved into and out of its own
// bridge (0061), so no port can carry that VNI as well.
func TestASwitchingNetworksTunnelIsItsOwn(t *testing.T) {
	doc := map[string]any{
		"concentrators": map[string]any{"dc": map[string]any{"address": "1.1.1.2", "port": float64(4789)}},
		"network": map[string]any{
			"lab": map[string]any{"transport": map[string]any{
				"primary":  map[string]any{"type": "vxlan", "concentrator": "dc", "vni": float64(50)},
				"fallback": map[string]any{"type": "vlan", "vlan": float64(20)},
			}},
		},
		"ports": map[string]any{"lan3": map[string]any{"mode": "tunnel", "vxlan": map[string]any{
			"untagged": map[string]any{"tunnel": "dc", "vni": float64(50)},
		}}},
	}
	want := "VNI 50: network lab has a fallback, so the AP moves its tunnel into and out of the network's own bridge (0061), and port lan3 cannot carry it"
	if got := strings.Join(tunnelProblems(doc), "\n"); got != want {
		t.Fatalf("problems: %s", got)
	}
	delete(doc["network"].(map[string]any)["lab"].(map[string]any)["transport"].(map[string]any), "fallback")
	if got := tunnelProblems(doc); len(got) != 0 {
		t.Fatalf("problems without the fallback: %v", got)
	}
}

// Automatic switching needs a fallback (0061). Where only one of a network's
// transports is usable, there is nothing to switch between: the AP gets no
// switching settings, and is not held.
func TestAutomaticSwitchingNeedsAFallback(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("network.sweet.transport.switching", "automatic")
	set("network.sweet.transport.holddown", 60)
	res, err := AP(s, sch, "gate-ap", nil)
	must(t, err)
	if tr := transport(t, res.Doc); len(res.Problems) != 0 || tr["switching"] != "automatic" || tr["holddown"] != float64(60) {
		t.Fatalf("gate: %v, problems %v", tr, res.Problems)
	}
	// The office is outside the tunnel's scope, so VLAN 20 is its only transport.
	res, err = AP(s, sch, "office-ap", nil)
	must(t, err)
	if tr := transport(t, res.Doc); len(res.Problems) != 0 || tr["switching"] != nil || tr["holddown"] != nil {
		t.Fatalf("office: %v, problems %v", tr, res.Problems)
	}
	for _, f := range []string{"network.sweet.transport.fallback.type", "network.sweet.transport.fallback.vlan"} {
		if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Services, Node: "household", Path: hierarchy.Path(f)}); err != nil {
			t.Fatal(err)
		}
	}
	want := "network.sweet.transport.switching: automatic switching needs a fallback (0061)"
	res, err = AP(s, sch, "gate-ap", nil)
	must(t, err)
	if !contains(res.Problems, want) {
		t.Fatalf("gate without a fallback: %v", res.Problems)
	}
	if p := Node(s, sch, change.Services, s.Org.Services, "household", nil); !contains(p, want) {
		t.Fatalf("the folder: %v", p)
	}
}

func TestTunnelPorts(t *testing.T) {
	s, sch := site(t)
	set := func(tree change.TreeName, node, path string, v any) {
		t.Helper()
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: tree, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	problems := func(ap string) (string, map[string]any) {
		t.Helper()
		res, err := AP(s, sch, hierarchy.NodeID(ap), nil)
		must(t, err)
		return strings.Join(res.Problems, "\n"), res.Doc
	}
	set(change.Locations, "gate-ap", "ports.lan3.mode", "tunnel")
	if got, _ := problems("gate-ap"); !strings.Contains(got, "ports.lan3: a tunnel port carries no VNIs yet") {
		t.Fatalf("no VNIs: %s", got)
	}
	// Sweet's VNI 20 is not for a port: sweet has a fallback, so the AP
	// moves its tunnel into and out of sweet's own bridge (0061).
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.untagged.tunnel", "homelab")
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.untagged.vni", 20)
	if got, _ := problems("gate-ap"); !strings.Contains(got, "VNI 20: network sweet has a fallback") {
		t.Fatalf("a switching network's VNI on a port: %s", got)
	}
	// Tagged VLAN 50 and untagged both over homelab.
	set(change.Locations, "gate", "ports.lan3.vxlan.50.tunnel", "homelab")
	set(change.Locations, "gate", "ports.lan3.vxlan.50.vni", 50)
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.untagged.vni", 30)
	got, doc := problems("gate-ap")
	if strings.Contains(got, "ports.") || strings.Contains(got, "VNI") {
		t.Fatalf("a good tunnel port: %s", got)
	}
	if doc["concentrators"].(map[string]any)["homelab"] == nil {
		t.Fatalf("the port's tunnel is not in the config: %v", doc["concentrators"])
	}
	// The office has no homelab tunnel.
	set(change.Locations, "office-ap", "ports.lan3.mode", "tunnel")
	set(change.Locations, "office-ap", "ports.lan3.vxlan.50.tunnel", "homelab")
	set(change.Locations, "office-ap", "ports.lan3.vxlan.50.vni", 50)
	if got, _ := problems("office-ap"); !strings.Contains(got, "ports.lan3.vxlan.50: tunnel homelab is not set where this AP is") {
		t.Fatalf("a tunnel not set here: %s", got)
	}
	// One VNI on two VLANs, and a mapping without its VNI.
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.60.tunnel", "homelab")
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.60.vni", 50)
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.70.tunnel", "homelab")
	got, _ = problems("gate-ap")
	for _, want := range []string{"ports.lan3.vxlan.60: VNI 50 is on VLAN 50 of this port already", "ports.lan3.vxlan.70: needs both its tunnel and its VNI"} {
		if !strings.Contains(got, want) {
			t.Fatalf("problems = %s, want %q", got, want)
		}
	}
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.60.vni", 60)
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.70.vni", 70)
	// A VNI that waits as a network's fallback, and one reaching two tunnels.
	set(change.Services, "household", "network.sweet.transport.fallback.type", "vxlan")
	set(change.Services, "household", "network.sweet.transport.fallback.concentrator", "homelab")
	set(change.Services, "household", "network.sweet.transport.fallback.vni", 60)
	set(change.Locations, "gate", "concentrators.other.address", "1.1.1.9")
	set(change.Locations, "gate", "concentrators.other.port", 4789)
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.70.tunnel", "other")
	set(change.Locations, "gate-ap", "ports.lan3.vxlan.70.vni", 20)
	got, _ = problems("gate-ap")
	for _, want := range []string{
		"VNI 60: it is network sweet's fallback here, which waits until switching starts it, so port lan3 cannot carry it",
		"VNI 20: it reaches tunnels homelab and other at this AP",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("problems = %s, want %q", got, want)
		}
	}
}

// A tunnel without an MTU gets the default for its far end's family (0056).
func TestTunnelMTUDefault(t *testing.T) {
	s, sch := site(t)
	op := func(kind change.Kind, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: kind, Tree: change.Locations, Node: "gate", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	mtu := func() any {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("problems: %v", res.Problems)
		}
		return res.Doc["concentrators"].(map[string]any)["homelab"].(map[string]any)["mtu"]
	}
	if got := mtu(); got != float64(1450) {
		t.Fatalf("set: %v", got)
	}
	if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Locations, Node: "gate", Path: "concentrators.homelab.mtu"}); err != nil {
		t.Fatal(err)
	}
	if got := mtu(); got != float64(1450) {
		t.Fatalf("IPv4 default: %v", got)
	}
	op(change.Set, "concentrators.homelab.address", "2001:db8::2")
	if got := mtu(); got != float64(1430) {
		t.Fatalf("IPv6 default: %v", got)
	}
	op(change.Set, "concentrators.homelab.mtu", 9000)
	if got := mtu(); got != float64(9000) {
		t.Fatalf("custom: %v", got)
	}
}

func TestLandingZoneAPGetsNothing(t *testing.T) {
	s, sch := site(t)
	res, err := AP(s, sch, "new-ap", nil)
	must(t, err)
	if !res.Unassigned || res.Doc != nil {
		t.Fatalf("Landing Zone AP = %+v", res)
	}
}

func TestWidthTheRadioCannotDoIsAProblem(t *testing.T) {
	s, sch := site(t)
	s.Facts["gate-ap"] = json.RawMessage(`{"radios":[{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80","VHT80+80"]},{"radio":"radio1","band":"2g","htmodes":["HT20","HT40"]}]}`)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("radio.5g.width", 80)
	set("radio.2g.width", 40)
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("widths it can do: %v", res.Problems)
	}
	set("radio.5g.width", 160)
	res, err := AP(s, sch, "gate-ap", nil)
	must(t, err)
	if !contains(res.Problems, "radio.5g.width: this AP's radio cannot use 160 MHz; it can use 20, 40, 80 MHz") {
		t.Fatalf("problems = %v", res.Problems)
	}
	// A radio another service owns (0081) serves no one: what it can do is
	// not what the band can.
	s.Facts["gate-ap"] = json.RawMessage(`{"radios":[{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80"]},{"radio":"radio2","band":"5g","htmodes":["HE20","HE40","HE80","HE160"],"reserved":true}]}`)
	res, err = AP(s, sch, "gate-ap", nil)
	must(t, err)
	if !contains(res.Problems, "radio.5g.width: this AP's radio cannot use 160 MHz; it can use 20, 40, 80 MHz") {
		t.Fatalf("with a scan radio that can: %v", res.Problems)
	}
	// An AP that reported nothing about its radios is not judged.
	s.Facts["gate-ap"] = nil
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("without facts: %v", res.Problems)
	}
	// A C-360's 5 GHz radio reports 160 MHz, but its FCC grant covers 80
	// at most (0302); its 6 GHz is not held so.
	s.Facts["gate-ap"] = json.RawMessage(`{"board":"arista,c-360","radios":[{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80","VHT160","HE20","HE40","HE80","HE160"]},{"radio":"radio1","band":"2g","htmodes":["HT20","HT40","HE20","HE40"]},{"radio":"radio3","band":"6g","htmodes":["HE20","HE40","HE80","HE80+80","HE160"]}]}`)
	res, err = AP(s, sch, "gate-ap", nil)
	must(t, err)
	if !contains(res.Problems, "radio.5g.width: this AP's model is certified for at most 80 MHz on this band; it can use 20, 40, 80 MHz") {
		t.Fatalf("a C-360 at 160 MHz on 5 GHz: %v", res.Problems)
	}
	set("radio.5g.width", 80)
	set("radio.6g.width", 160)
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("a C-360 at 80 MHz on 5 GHz and 160 on 6 GHz: %v", res.Problems)
	}
	// A W-118's grant leaves out channel 144 (0302): an automatic channel
	// leaves it out on that AP, whether any may be picked or a set with it
	// (0477); a channel by hand whose block takes it in is refused.
	s.Facts["gate-ap"] = json.RawMessage(`{"board":"arista,w-118","radios":[{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80"]},{"radio":"radio1","band":"2g","htmodes":["HT20","HT40"]}]}`)
	given := func(what string) []int {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("%s: %v", what, res.Problems)
		}
		list, _ := res.Doc["radio"].(map[string]any)["5g"].(map[string]any)["channels"].([]any)
		var out []int
		for _, c := range list {
			out = append(out, int(c.(float64)))
		}
		return out
	}
	set("radio.5g.width", 40)
	if got := given("a W-118 on any channel"); len(got) != len(radio.Channels5)-1 || slices.Contains(got, 144) || !slices.Contains(got, 140) {
		t.Fatalf("a W-118 on any channel may be %v", got)
	}
	set("radio.5g.dfs", "avoid")
	if got := given("a W-118 with DFS avoided"); got != nil {
		t.Fatalf("a W-118 with DFS avoided is given a set: %v", got)
	}
	set("radio.5g.dfs", "allow")
	set("radio.5g.channels", []int{36, 40, 132, 136, 140, 144})
	if got := given("a W-118 with 144 in its set"); !slices.Equal(got, []int{36, 40, 132, 136, 140}) {
		t.Fatalf("a W-118 with 144 in its set may be %v", got)
	}
	// Another model under the same folder keeps the set as it was picked.
	was := s.Facts["gate-ap"]
	s.Facts["gate-ap"] = json.RawMessage(`{"board":"arista,c-360"}`)
	if got := given("a C-360 with the same set"); !slices.Contains(got, 144) {
		t.Fatalf("a C-360 lost 144: %v", got)
	}
	s.Facts["gate-ap"] = was
	set("radio.5g.channels", []int{140, 144})
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 1 || res.Problems[0] != "radio.5g.channels: this AP's model is not certified for channel 144, and without it none of the channels picked fits 40 MHz; pick more channels" {
		t.Fatalf("a W-118 with only 140 and 144: %v", res.Problems)
	}
	set("radio.5g.channels", []int{36, 40, 132, 136})
	given("a W-118 with a set without 144")
	set("radio.5g.channel", 144)
	if res, _ := AP(s, sch, "gate-ap", nil); !contains(res.Problems, "radio.5g.channel: this AP's model is not certified for channel 144; pick another, or automatic") {
		t.Fatalf("a W-118 on 144: %v", res.Problems)
	}
	set("radio.5g.channel", 140)
	if res, _ := AP(s, sch, "gate-ap", nil); !contains(res.Problems, "radio.5g.channel: 140 at 40 MHz also uses channel 144, which this AP's model is not certified for; pick another channel, a narrower width, or automatic") {
		t.Fatalf("a W-118 on 140 at 40 MHz: %v", res.Problems)
	}
	set("radio.5g.channel", 136)
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("a W-118 on 136 at 40 MHz: %v", res.Problems)
	}
	for _, p := range []string{"radio.5g.channel", "radio.5g.channels", "radio.5g.dfs"} {
		if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(p)}); err != nil {
			t.Fatal(err)
		}
	}
	// Let past its certification on the AP itself (0478), a W-118 may use
	// 144, set or picked, and a C-360 160 MHz; the AP is not sent the choice,
	// and a width its radio cannot do is refused all the same.
	set("radio.5g.certified", false)
	set("radio.5g.width", 40)
	set("radio.5g.channel", 144)
	res, err = AP(s, sch, "gate-ap", nil)
	must(t, err)
	if len(res.Problems) != 0 {
		t.Fatalf("a W-118 let on 144: %v", res.Problems)
	}
	if _, sent := res.Doc["radio"].(map[string]any)["5g"].(map[string]any)["certified"]; sent {
		t.Fatal("the AP is sent radio.5g.certified")
	}
	set("radio.5g.channel", "auto")
	if got := given("a W-118 let past its certification"); got != nil {
		t.Fatalf("it is still given a set: %v", got)
	}
	set("radio.5g.width", 160)
	if res, _ := AP(s, sch, "gate-ap", nil); !contains(res.Problems, "radio.5g.width: this AP's radio cannot use 160 MHz; it can use 20, 40, 80 MHz") {
		t.Fatalf("a W-118 at 160 MHz: %v", res.Problems)
	}
	s.Facts["gate-ap"] = json.RawMessage(`{"board":"arista,c-360","radios":[{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT80","VHT160","HE80","HE160"]}]}`)
	given("a C-360 let to 160 MHz")
	set("radio.5g.certified", true)
	if res, _ := AP(s, sch, "gate-ap", nil); !contains(res.Problems, "radio.5g.width: this AP's model is certified for at most 80 MHz on this band; it can use 20, 40, 80 MHz") {
		t.Fatalf("a C-360 held again: %v", res.Problems)
	}
	for _, p := range []string{"radio.5g.certified", "radio.5g.channel"} {
		if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(p)}); err != nil {
			t.Fatal(err)
		}
	}
	// Another board with the same radio is held only to what it reports.
	s.Facts["gate-ap"] = json.RawMessage(`{"board":"openwrt,one","radios":[{"radio":"radio1","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80","VHT160","HE20","HE40","HE80","HE160"]}]}`)
	set("radio.5g.width", 160)
	if res, _ := AP(s, sch, "gate-ap", nil); len(res.Problems) != 0 {
		t.Fatalf("an OpenWrt One at 160 MHz on 5 GHz: %v", res.Problems)
	}
}

// A key's VLAN is an AP/VLAN interface: on a radio whose driver makes none,
// hostapd fails every network on it, so the config is refused (0082).
func TestKeyVLANsNeedAPVLANInterfaces(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("network.sweet.security", "wpa2-psk")
	set("network.sweet.keys.vlans", []int{50})
	keyProblems := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.HasPrefix(p, "network.sweet.keys.vlans:") {
				out = append(out, p)
			}
		}
		return out
	}
	// radio0 has no AP/VLAN interfaces (ath11k); radio1 has; radio2 is the
	// scan radio another service owns (0081); radio3 said nothing.
	s.Facts["gate-ap"] = json.RawMessage(`{"radios":[
		{"radio":"radio0","band":"5g","htmodes":["HE80"],"ap_vlan":false},
		{"radio":"radio1","band":"2g","htmodes":["HE20"],"ap_vlan":true},
		{"radio":"radio2","band":"6g","htmodes":["HE80"],"ap_vlan":false,"reserved":true},
		{"radio":"radio3","band":"6g","htmodes":["HE80"]}]}`)
	want := "network.sweet.keys.vlans: radio0 cannot put clients in VLANs of their own (the driver has no AP/VLAN interfaces); offer the network on other bands, or give its keys no VLANs"
	if got := keyProblems(); len(got) != 1 || got[0] != want {
		t.Fatalf("problems = %v", got)
	}
	// Offered only where every radio can, it is not a problem.
	set("network.sweet.bands", []string{"2g", "6g"})
	if got := keyProblems(); len(got) != 0 {
		t.Fatalf("on 2g and 6g: %v", got)
	}
	set("network.sweet.bands", []string{"5g"})
	if got := keyProblems(); len(got) != 1 {
		t.Fatalf("on 5g: %v", got)
	}
	// An AP that reported nothing about its radios is not judged.
	s.Facts["gate-ap"] = nil
	if got := keyProblems(); len(got) != 0 {
		t.Fatalf("without facts: %v", got)
	}
}

// The RADIUS server's VLANs (0111, 0112) are AP/VLAN interfaces too: on a
// radio whose driver makes none, the config is refused, as for keys (0082).
// Unrefused, it took the C-360's 2.4 and 5 GHz networks down (2026-10-10).
func TestRADIUSVLANsNeedAPVLANInterfaces(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	s.Facts["gate-ap"] = json.RawMessage(`{"radios":[
		{"radio":"radio0","band":"5g","htmodes":["HE80"],"ap_vlan":false},
		{"radio":"radio1","band":"2g","htmodes":["HE20"],"ap_vlan":false}],"eap":true}`)
	want := "network.sweet.radius.vlans: radio0, radio1 cannot put clients in VLANs of their own (the driver has no AP/VLAN interfaces); offer the network on other bands, or take them out of radius.vlans"
	// On WPA Enterprise.
	set("network.sweet.security", "wpa2-enterprise")
	set("network.sweet.radius.auth_server", "192.168.20.106")
	set("network.sweet.radius.auth_secret", "radius-secret")
	set("network.sweet.radius.vlans", []int{30})
	if got := problems(); !strings.Contains(got, want) {
		t.Fatalf("enterprise: %s", got)
	}
	// With MAC authentication on a passphrase network.
	set("network.sweet.security", "wpa2-psk")
	set("network.sweet.passphrase", "a passphrase for sweet")
	set("network.sweet.radius.mac_auth", true)
	if got := problems(); !strings.Contains(got, want) {
		t.Fatalf("mac auth: %s", got)
	}
	// Radios that can, are no problem.
	s.Facts["gate-ap"] = json.RawMessage(`{"radios":[
		{"radio":"radio0","band":"5g","htmodes":["HE80"],"ap_vlan":true},
		{"radio":"radio1","band":"2g","htmodes":["HE20"],"ap_vlan":true}],"eap":true}`)
	if got := problems(); strings.Contains(got, "AP/VLAN") {
		t.Fatalf("radios that can: %s", got)
	}
}

func TestSNMPNeedsAWayIn(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("system.snmp.enabled", true)
	if got := problems(); !strings.Contains(got, "neither a community nor a v3 user") {
		t.Fatalf("problems = %s", got)
	}
	set("system.snmp.v3.user", "monitor")
	if got := problems(); !strings.Contains(got, "needs both an auth and a privacy passphrase") {
		t.Fatalf("problems = %s", got)
	}
	set("system.snmp.v3.auth", "auth-passphrase")
	set("system.snmp.v3.privacy", "privacy-passphrase")
	if got := problems(); strings.Contains(got, "system.snmp") {
		t.Fatalf("a v3 user with both passphrases: %s", got)
	}
}

func TestPortVLANsMustFitTheMode(t *testing.T) {
	s, sch := site(t)
	set := func(node, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("gate-ap", "ports.lan2.tagged", []int{10})
	if got := problems(); !strings.Contains(got, "ports.lan2: VLANs are set, but not the mode") {
		t.Fatalf("problems = %s", got)
	}
	// The folder sets the mode, the AP its VLANs.
	set("gate", "ports.lan2.mode", "access")
	got := problems()
	for _, want := range []string{"ports.lan2: an access port needs its untagged VLAN", "ports.lan2: an access port carries no tagged VLANs"} {
		if !strings.Contains(got, want) {
			t.Fatalf("problems = %s, want %q", got, want)
		}
	}
	set("gate-ap", "ports.lan2.mode", "trunk")
	set("gate-ap", "ports.lan2.untagged", 10)
	if got := problems(); !strings.Contains(got, "ports.lan2: VLAN 10 is both untagged and tagged") {
		t.Fatalf("problems = %s", got)
	}
	set("gate-ap", "ports.lan2.untagged", 30)
	set("gate-ap", "ports.lan2.enabled", false)
	if got := problems(); strings.Contains(got, "ports.") {
		t.Fatalf("a trunk with untagged 30 and tagged 10: %s", got)
	}
	set("gate-ap", "ports.lan3.mode", "lacp")
	set("gate-ap", "ports.lan3.bond", "bond0")
	if got := problems(); !strings.Contains(got, "ports.lan3: LACP is not applied yet") {
		t.Fatalf("problems = %s", got)
	}
	// Sign-in (0383): only on a port in the AP's network, with a server
	// for the ports to ask.
	set("gate-ap", "ports.lan2.sign_in", "802.1x")
	set("gate-ap", "ports.lan4.sign_in", "802.1x")
	got = problems()
	for _, want := range []string{"ports.lan2.sign_in: no RADIUS server is set for the ports", "ports.lan4.sign_in: sign-in needs the port in the AP's network"} {
		if !strings.Contains(got, want) {
			t.Fatalf("problems = %s, want %q", got, want)
		}
	}
	set("gate", "wired.radius.auth_server", "192.0.2.10")
	set("gate", "wired.radius.auth_secret", "made-up-secret")
	set("gate-ap", "ports.lan4.mode", "native")
	if got := problems(); strings.Contains(got, "sign_in") {
		t.Fatalf("a trunk and a native port with sign-in, and a server: %s", got)
	}
	// An AP that said it cannot hold a port.
	res, err := AP(s, sch, "gate-ap", nil)
	must(t, err)
	no, yes := false, true
	if got := strings.Join(ReportedProblems(res.Doc, Reported{PortAuth: &no}), "\n"); !strings.Contains(got, "ports.lan2.sign_in: this AP cannot hold a port for sign-in") || !strings.Contains(got, "ports.lan4.sign_in") {
		t.Fatalf("an AP that cannot: %s", got)
	}
	if got := ReportedProblems(res.Doc, Reported{PortAuth: &yes}); len(got) != 0 {
		t.Fatalf("an AP that can: %v", got)
	}
	if got := ReportedProblems(res.Doc, Reported{}); len(got) != 0 {
		t.Fatalf("an AP that has not said: %v", got)
	}
}

func TestTunnelsAnAPCannotRun(t *testing.T) {
	s, sch := site(t)
	apply := func(op change.Op) {
		t.Helper()
		if _, _, err := change.Apply(s, op); err != nil {
			t.Fatalf("%+v: %v", op, err)
		}
	}
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		apply(change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw})
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	if got := problems(); strings.Contains(got, "VNI") || strings.Contains(got, "address") {
		t.Fatalf("one tunnel: %s", got)
	}
	// A second network on VNI 20 would join the two.
	set("network.guest.ssid", "Guest")
	set("network.guest.security", "open")
	set("network.guest.transport.primary.type", "vxlan")
	set("network.guest.transport.primary.concentrator", "homelab")
	set("network.guest.transport.primary.vni", 20)
	if got := problems(); !strings.Contains(got, "VNI 20: networks guest and sweet would share one tunnel at this AP") {
		t.Fatalf("problems = %s", got)
	}
	// Turned off, it is not rendered, so it shares nothing.
	set("network.guest.enabled", false)
	if got := problems(); strings.Contains(got, "VNI 20") {
		t.Fatalf("guest off: %s", got)
	}
	// A primary and a fallback on one VNI.
	set("network.sweet.transport.fallback.type", "vxlan")
	set("network.sweet.transport.fallback.concentrator", "homelab")
	set("network.sweet.transport.fallback.vni", 20)
	if got := problems(); !strings.Contains(got, "network.sweet.transport: the primary and the fallback both use VNI 20") {
		t.Fatalf("problems = %s", got)
	}
	// An address the schema lets through but that is no IP address.
	set("network.sweet.transport.fallback.type", "vlan")
	tunnel := func(addr string) {
		raw, _ := json.Marshal(addr)
		apply(change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate", Path: "concentrators.homelab.address", Value: raw})
	}
	tunnel("999.1.1.2")
	if got := problems(); !strings.Contains(got, `network.sweet.transport.primary: tunnel homelab's address "999.1.1.2" is not an IP address`) {
		t.Fatalf("problems = %s", got)
	}
	tunnel("2001:db8::2")
	if got := problems(); strings.Contains(got, "is not an IP address") {
		t.Fatalf("an IPv6 address: %s", got)
	}
}

func TestChannelThatCannotCarryTheWidthIsAProblem(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	set("radio.5g.width", 160)
	set("radio.5g.channel", 36)
	if res, _ := AP(s, sch, "gate-ap", nil); contains(res.Problems, "radio.5g.channel") {
		t.Fatalf("36 carries 160 MHz: %v", res.Problems)
	}
	set("radio.5g.channel", 149)
	res, err := AP(s, sch, "gate-ap", nil)
	must(t, err)
	if !contains(res.Problems, "radio.5g.channel: channel 149 cannot use a 160 MHz width") {
		t.Fatalf("problems = %v", res.Problems)
	}
	// A channel the AP picks itself is not known here.
	set("radio.5g.channel", "auto")
	if res, _ := AP(s, sch, "gate-ap", nil); contains(res.Problems, "radio.5g.channel") {
		t.Fatalf("auto: %v", res.Problems)
	}
}

// With DFS avoided, a channel or width that needs DFS channels is held, not
// quietly ignored (0071).
func TestAvoidingDFSRefusesWhatNeedsIt(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("radio.5g.dfs", "avoid")
	set("radio.5g.width", 80)
	set("radio.5g.channel", 48)
	if p := problems(); strings.Contains(p, "dfs") {
		t.Fatalf("48 at 80 MHz is outside DFS: %s", p)
	}
	set("radio.5g.channel", 108)
	if p := problems(); !strings.Contains(p, "radio.5g.channel: channel 108 uses DFS channels, but radio.5g.dfs is avoid") {
		t.Fatalf("108: %s", p)
	}
	set("radio.5g.channel", "auto")
	if p := problems(); strings.Contains(p, "dfs") {
		t.Fatalf("auto at 80 MHz: %s", p)
	}
	// Every 160 MHz block holds DFS channels; the width is the problem,
	// not the channel within it.
	set("radio.5g.width", 160)
	set("radio.5g.channel", 36)
	p := problems()
	if !strings.Contains(p, "radio.5g.width: every 160 MHz channel uses DFS channels, but radio.5g.dfs is avoid") || strings.Contains(p, "radio.5g.channel: channel 36") {
		t.Fatalf("160: %s", p)
	}
	set("radio.5g.dfs", "allow")
	if p := problems(); strings.Contains(p, "dfs") {
		t.Fatalf("allow: %s", p)
	}
}

// Allowed (0328), as look-first, its name from before, is, a width or a
// set of channels that leaves a radio nowhere outside DFS to start is not
// held: the radio picks a channel for itself, DFS or not. Only avoid holds
// what needs DFS channels.
func TestAllowNeedsNowhereToStart(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	for _, dfs := range []string{"allow", "look-first"} {
		set("radio.5g.dfs", dfs)
		set("radio.5g.channel", "auto")
		set("radio.5g.width", 160)
		if p := problems(); strings.Contains(p, "dfs") || strings.Contains(p, "DFS") {
			t.Fatalf("%s at 160 MHz: %s", dfs, p)
		}
		set("radio.5g.width", 40)
		set("radio.5g.channels", []int{52, 56, 60, 64})
		if p := problems(); strings.Contains(p, "channels") {
			t.Fatalf("%s, only DFS channels in the set: %s", dfs, p)
		}
		set("radio.5g.channel", 108)
		if p := problems(); strings.Contains(p, "dfs") {
			t.Fatalf("%s, a channel set is used as set: %s", dfs, p)
		}
	}
}

// A set of channels an automatic channel may be (0075) that leaves the
// radio no whole block at its width, or none outside DFS while it is
// avoided, is held.
func TestChannelSetsNeedAWholeBlock(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("radio.5g.width", 80)
	set("radio.5g.channels", []int{36, 40, 44, 48, 149, 153})
	if p := problems(); strings.Contains(p, "channels") {
		t.Fatalf("36–48 is a whole 80 MHz block: %s", p)
	}
	set("radio.5g.channels", []int{36, 40, 149, 153})
	if p := problems(); !strings.Contains(p, "radio.5g.channels: no 80 MHz block is wholly in the set") {
		t.Fatalf("no whole block: %s", p)
	}
	set("radio.5g.width", 40)
	if p := problems(); strings.Contains(p, "channels") {
		t.Fatalf("at 40 MHz, 36/40 and 149/153 are whole: %s", p)
	}
	set("radio.5g.dfs", "avoid")
	set("radio.5g.channels", []int{52, 56, 60, 64})
	if p := problems(); !strings.Contains(p, "radio.5g.channels: no 40 MHz block outside DFS is wholly in the set, and radio.5g.dfs is avoid") {
		t.Fatalf("only DFS: %s", p)
	}
}

// Power control (0077) works from RRM's neighbours: on without RRM, the
// config is held.
func TestPowerControlNeedsRRM(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("apc.enabled", true)
	if p := problems(); strings.Contains(p, "apc") {
		t.Fatalf("with RRM, on as nothing is set (0482): %s", p)
	}
	set("rrm.enabled", false)
	if p := problems(); !strings.Contains(p, "apc.enabled: power control needs rrm.enabled") {
		t.Fatalf("without RRM: %s", p)
	}
}

// AP coordination is on unless it is turned off (0482), and the AP's config
// says it, as its agent takes unset for off.
func TestCoordinationIsOnUnlessTurnedOff(t *testing.T) {
	s, sch := site(t)
	on := func() any {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		rrm, _ := res.Doc["rrm"].(map[string]any)
		return rrm["enabled"]
	}
	if got := on(); got != true {
		t.Errorf("nothing set: %v", got)
	}
	if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: "rrm.enabled", Value: json.RawMessage("false")}); err != nil {
		t.Fatal(err)
	}
	if got := on(); got != false {
		t.Errorf("turned off: %v", got)
	}
}

// A VXLAN transport needs a tunnel and a VNI; one without is held, not
// left out quietly. And a VXLAN fallback can't go to the primary's far end,
// by its tunnel or another to the same address (Griff, 2026-10-06).
func TestVXLANTransportsNeedATunnelAndAnotherFarEnd(t *testing.T) {
	s, sch := site(t)
	set := func(tree change.TreeName, node hierarchy.NodeID, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: tree, Node: node, Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	unset := func(path string) {
		if _, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Services, Node: "household", Path: hierarchy.Path(path)}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	unset("network.sweet.transport.fallback.vlan")
	set(change.Services, "household", "network.sweet.transport.fallback.type", "vxlan")
	set(change.Services, "household", "network.sweet.transport.fallback.vni", 77)
	if p := problems(); !strings.Contains(p, "network.sweet.transport.fallback: a VXLAN transport needs a tunnel and a VNI") {
		t.Fatalf("no tunnel: %s", p)
	}
	set(change.Services, "household", "network.sweet.transport.fallback.concentrator", "homelab")
	if p := problems(); !strings.Contains(p, "network.sweet.transport.fallback: it uses tunnel homelab, as the primary does") {
		t.Fatalf("the primary's tunnel: %s", p)
	}
	// Another tunnel, to the same address.
	set(change.Locations, "gate", "concentrators.twin.address", "1.1.1.2")
	set(change.Locations, "gate", "concentrators.twin.port", 4789)
	set(change.Services, "household", "network.sweet.transport.fallback.concentrator", "twin")
	if p := problems(); !strings.Contains(p, "tunnel twin goes to 1.1.1.2, as the primary's tunnel homelab does") {
		t.Fatalf("the primary's address: %s", p)
	}
	set(change.Locations, "gate", "concentrators.twin.address", "1.1.1.3")
	if p := problems(); strings.Contains(p, "far end") || strings.Contains(p, "needs a tunnel") {
		t.Fatalf("another far end: %s", p)
	}
}

func contains(list []string, sub string) bool {
	return strings.Contains(strings.Join(list, "\n"), sub)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// An AP's config carries its hostname in ap.hostname: its name's, made one,
// until it has its own (0076, 0476).
func TestTheAPsHostname(t *testing.T) {
	s, sch := site(t)
	host := func() any {
		t.Helper()
		res, err := AP(s, sch, "office-ap", nil)
		must(t, err)
		if sys, _ := res.Doc["system"].(map[string]any); sys["hostname"] != nil {
			t.Error("system.hostname is sent")
		}
		return res.Doc["ap"].(map[string]any)["hostname"]
	}
	if got := host(); got != "OfficeOpenWrt" {
		t.Fatalf("by its name: %v", got)
	}
	op := change.Complete(s, change.Op{Kind: change.Rename, Tree: change.Locations, Node: "office-ap", Name: "Office AP"})
	if _, _, err := change.Apply(s, op); err != nil {
		t.Fatal(err)
	}
	if got := host(); got != "OfficeOpenWrt" {
		t.Fatalf("renamed: %v", got)
	}
}

// Protected management frames are a network's own to set where it takes
// WPA2 (0227); WPA3 alone and OWE always require them, and an open network
// has no keys to protect them with, so set there they are a problem.
func TestPMFOnlyWhereWPA2(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	pmfProblems := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.Contains(p, "pmf") {
				out = append(out, p)
			}
		}
		return out
	}
	set("network.sweet.pmf", "optional")
	for _, ok := range []string{"wpa2-psk", "wpa2-wpa3"} {
		set("network.sweet.security", ok)
		if got := pmfProblems(); len(got) != 0 {
			t.Fatalf("pmf on %s: %v", ok, got)
		}
	}
	for sec, want := range map[string]string{
		"wpa3-sae": "network.sweet: pmf is for a network that takes WPA2; wpa3-sae has them required always",
		"owe":      "network.sweet: pmf is for a network that takes WPA2; owe has them required always",
		"open":     "network.sweet: pmf is for a network that takes WPA2; open has no keys to protect them with",
	} {
		set("network.sweet.security", sec)
		if got := pmfProblems(); len(got) != 1 || got[0] != want {
			t.Fatalf("pmf on %s: %v", sec, got)
		}
	}
}

// Channel compatibility (0232), on unless turned off, keeps every radio
// off the upper channels, 165-177: one set by hand is refused, and a set of
// nothing else leaves a radio nowhere to go; off, they are channels like
// any other.
func TestChannelCompatibility(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	upper := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.Contains(p, "upper") {
				out = append(out, p)
			}
		}
		return out
	}
	set("radio.5g.channel", 169)
	if got := upper(); len(got) != 1 || !strings.Contains(got[0], "radio.5g.channel: 169 is an upper channel") {
		t.Fatalf("169 by hand: %v", got)
	}
	set("radio.5g.compatible", false)
	if got := upper(); len(got) != 0 {
		t.Fatalf("169 by hand, compatibility off: %v", got)
	}
	set("radio.5g.channel", "auto")
	set("radio.5g.compatible", true)
	set("radio.5g.channels", []int{165, 169})
	if got := upper(); len(got) != 1 || !strings.Contains(got[0], "every channel of the set is an upper one") {
		t.Fatalf("a set of upper channels: %v", got)
	}
	set("radio.5g.channels", []int{36, 40, 165, 169})
	if got := upper(); len(got) != 0 {
		t.Fatalf("a set with others too: %v", got)
	}
}

// 6 GHz takes WPA3 and OWE only (0086): a network named on 6 GHz that is
// WPA2 or open is a problem; one whose bands are unset is simply not
// offered there, and nothing is said.
func TestSixGHzTakesWPA3OrOWE(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	sixProblems := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.Contains(p, "6 GHz") {
				out = append(out, p)
			}
		}
		return out
	}
	set("network.sweet.security", "wpa2-psk")
	if got := sixProblems(); len(got) != 0 {
		t.Fatalf("bands unset: %v", got)
	}
	set("network.sweet.bands", []string{"5g", "6g"})
	want := "network.sweet: 6 GHz takes WPA3 or OWE only, not wpa2-psk; take 6g out of its bands, or make it wpa3-sae, wpa2-wpa3 or owe"
	if got := sixProblems(); len(got) != 1 || got[0] != want {
		t.Fatalf("WPA2 named on 6 GHz: %v", got)
	}
	for _, ok := range []string{"wpa2-wpa3", "wpa3-sae", "owe"} {
		set("network.sweet.security", ok)
		if got := sixProblems(); len(got) != 0 {
			t.Fatalf("%s on 6 GHz: %v", ok, got)
		}
	}
	set("network.sweet.security", "open")
	if got := sixProblems(); len(got) != 1 {
		t.Fatalf("open named on 6 GHz: %v", got)
	}
}

// 6 GHz channels (0087): with preferred scanning channels only, a channel
// set by hand must be one, and the set must leave one in a whole block.
func TestSixGHzChannels(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.HasPrefix(p, "radio.6g.") {
				out = append(out, p)
			}
		}
		return out
	}
	set("radio.6g.width", 160)
	set("radio.6g.channel", 1)
	if got := problems(); len(got) != 0 {
		t.Fatalf("channel 1 at 160 MHz: %v", got)
	}
	set("radio.6g.psc", true)
	if got := problems(); len(got) != 1 || !strings.Contains(got[0], "1 is not a preferred scanning channel") {
		t.Fatalf("channel 1, psc: %v", got)
	}
	set("radio.6g.channel", "auto")
	set("radio.6g.non_overlapping", true)
	if got := problems(); len(got) != 0 {
		t.Fatalf("automatic, psc, one to a block: %v", got)
	}
	// 1-13 is no whole 160 MHz block.
	set("radio.6g.channels", []int{1, 5, 9, 13})
	if got := problems(); len(got) != 1 || !strings.Contains(got[0], "no preferred scanning channel is in a whole 160 MHz block") {
		t.Fatalf("a set with no whole block: %v", got)
	}
	set("radio.6g.width", 80)
	if got := problems(); len(got) != 0 {
		t.Fatalf("1-13 at 80 MHz: %v", got)
	}
}

// The 802.11 generations a band allows (0089): one unbroken run, not
// 802.11be alone, a width the newest carries, an oldest the radio serves,
// and 802.11ax required only on OpenWrt 25.12 and later.
func TestModes(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "gate-ap", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() []string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		var out []string
		for _, p := range res.Problems {
			if strings.HasPrefix(p, "radio.") {
				out = append(out, p)
			}
		}
		return out
	}
	s.Facts["gate-ap"] = json.RawMessage(`{"openwrt":"25.12.2","radios":[
		{"radio":"radio0","band":"5g","htmodes":["HT20","HT40","VHT20","VHT40","VHT80"]},
		{"radio":"radio1","band":"2g","htmodes":["HE20","HE40"]},
		{"radio":"radio2","band":"6g","htmodes":["HE80"],"reserved":true}]}`)
	set("radio.2g.modes", []string{"g", "n", "ax"})
	set("radio.5g.modes", []string{"n", "ac"})
	set("radio.5g.width", 80)
	if got := problems(); len(got) != 0 {
		t.Fatalf("modes the radios serve: %v", got)
	}
	set("radio.2g.modes", []string{"b", "n"})
	set("radio.5g.modes", []string{"ax"})
	set("radio.6g.modes", []string{"be"})
	want := []string{
		"radio.2g.modes: 802.11b and 802.11n are allowed, but not 802.11g between them",
		"radio.5g.modes: this AP's 5 GHz radio serves up to 802.11ac, so no client could join with 802.11ax the least it allows",
		"radio.6g.modes: OpenWrt cannot require 802.11be; allow 802.11ax too",
	}
	if got := problems(); !slices.Equal(got, want) {
		t.Errorf("problems = %q\nwant %q", got, want)
	}
	set("radio.2g.modes", []string{"ax"})
	set("radio.5g.modes", []string{"a", "n"})
	set("radio.6g.modes", []string{"ax"})
	if got := problems(); !slices.Equal(got, []string{"radio.5g.width: 80 MHz is wider than 802.11n goes (40 MHz), the newest radio.5g.modes allows"}) {
		t.Errorf("80 MHz with 802.11n at most: %q", got)
	}
	set("radio.5g.width", 40)
	s.Facts["gate-ap"] = json.RawMessage(`{"openwrt":"24.10.5","radios":[{"radio":"radio1","band":"2g","htmodes":["HE20","HE40"]}]}`)
	if got := problems(); !slices.Equal(got, []string{"radio.2g.modes: OpenWrt 24.10.5 cannot require 802.11ax (25.12 can); allow an older generation too"}) {
		t.Errorf("802.11ax required on 24.10: %q", got)
	}
}

// A bond taken apart needs spanning tree, or its ports loop (0096).
func TestUnbondingNeedsSpanningTree(t *testing.T) {
	s, sch := site(t)
	set := func(node, path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node), Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("gate", "uplink.bond", false)
	if got := problems(); !strings.Contains(got, "uplink.bond: taking the bond apart needs spanning tree on") {
		t.Fatalf("problems = %s", got)
	}
	set("gate-ap", "uplink.stp", true)
	if got := problems(); strings.Contains(got, "uplink.") {
		t.Fatalf("with spanning tree on: %s", got)
	}
}

// A WPA Enterprise network needs its RADIUS server, and neither per-user
// keys nor 802.11r yet (0098).
func TestEnterpriseNeedsItsServer(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("network.sweet.security", "wpa3-enterprise")
	if got := problems(); !strings.Contains(got, "network.sweet: WPA Enterprise needs a RADIUS server") {
		t.Fatalf("problems = %s", got)
	}
	set("network.sweet.radius.auth_server", "192.168.20.5")
	set("network.sweet.radius.auth_secret", "radius-secret")
	// 802.11r is rendered with it, its keys pushed over the wire (0224).
	set("network.sweet.roaming.ft", true)
	if got := problems(); got != "" {
		t.Fatalf("problems = %s", got)
	}
	// Disconnects need the server's address (0111).
	set("network.sweet.roaming.ft", false)
	set("network.sweet.radius.das.port", 3799)
	if got := problems(); !strings.Contains(got, "radius.das needs the address its Disconnect-Requests come from") {
		t.Fatalf("problems = %s", got)
	}
	set("network.sweet.radius.das.client", "192.168.20.106")
	// A VLAN required, with none offered, would let every client in.
	set("network.sweet.radius.vlan_required", true)
	if got := problems(); !strings.Contains(got, "radius.vlan_required needs the VLANs the server may put clients in") {
		t.Fatalf("problems = %s", got)
	}
	set("network.sweet.radius.vlans", []int{30, 40})
	if got := problems(); strings.Contains(got, "radius") || strings.Contains(got, "RADIUS") {
		t.Fatalf("problems = %s", got)
	}
	// On a PSK network, nothing asks the server, so they have no use.
	set("network.sweet.security", "wpa2-psk")
	got := problems()
	if !strings.Contains(got, "the RADIUS server's VLANs are for WPA Enterprise, or a network with MAC authentication") {
		t.Fatalf("problems = %s", got)
	}
	// Emptied, as the network form does when it hides them, they are no
	// problem; nor are the disconnects left set, which are unused here.
	set("network.sweet.radius.vlans", []int{})
	set("network.sweet.radius.vlan_required", false)
	if got := problems(); strings.Contains(got, "radius") || strings.Contains(got, "RADIUS") {
		t.Fatalf("problems = %s", got)
	}
}

// MAC authentication (0112): on a network that is not WPA Enterprise, with
// a server to ask; the server may offer VLANs there, but not ones the keys
// have, and no client is blocked on the AP as well.
func TestMACAuthentication(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("network.sweet.security", "wpa2-psk")
	set("network.sweet.passphrase", "a passphrase for sweet")
	set("network.sweet.radius.mac_auth", true)
	if got := problems(); !strings.Contains(got, "MAC authentication needs a RADIUS server to ask") {
		t.Fatalf("problems = %s", got)
	}
	set("network.sweet.radius.auth_server", "192.168.20.106")
	set("network.sweet.radius.auth_secret", "radius-secret")
	set("network.sweet.radius.vlans", []int{30, 40})
	if got := problems(); strings.Contains(got, "radius") || strings.Contains(got, "RADIUS") || strings.Contains(got, "MAC") {
		t.Fatalf("problems = %s", got)
	}
	set("network.sweet.keys.vlans", []int{40, 101})
	set("network.sweet.blocked", []string{"7e:2a:ea:04:b1:8f"})
	got := problems()
	if !strings.Contains(got, "VLAN 40 is offered to per-user keys and to the RADIUS server") || strings.Contains(got, "VLAN 30 is offered") ||
		!strings.Contains(got, "refuse a device at the RADIUS server, not in blocked") {
		t.Fatalf("problems = %s", got)
	}
	// WPA Enterprise signs each client in already.
	set("network.sweet.security", "wpa3-enterprise")
	if got := problems(); !strings.Contains(got, "MAC authentication is for a network that is not WPA Enterprise") {
		t.Fatalf("problems = %s", got)
	}
}

// Passphrases from the RADIUS server (0115) go with MAC authentication on a
// WPA2 network, without per-user keys or 802.11r.
func TestPassphrasesFromRADIUS(t *testing.T) {
	s, sch := site(t)
	set := func(path string, v any) {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Services, Node: "household", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	problems := func() string {
		t.Helper()
		res, err := AP(s, sch, "gate-ap", nil)
		must(t, err)
		return strings.Join(res.Problems, "\n")
	}
	set("network.sweet.security", "wpa2-psk")
	set("network.sweet.passphrase", "a passphrase for sweet")
	set("network.sweet.radius.passphrases", true)
	if got := problems(); !strings.Contains(got, "passphrases from the RADIUS server need MAC authentication") {
		t.Fatalf("without MAC authentication: %s", got)
	}
	set("network.sweet.radius.mac_auth", true)
	set("network.sweet.radius.auth_server", "192.168.20.106")
	set("network.sweet.radius.auth_secret", "radius-secret")
	if got := problems(); strings.Contains(got, "passphrases") || strings.Contains(got, "RADIUS") {
		t.Fatalf("as it should be: %s", got)
	}
	set("network.sweet.keys.vlans", []int{101})
	set("network.sweet.roaming.ft", true)
	got := problems()
	if !strings.Contains(got, "keys.vlans offers VLANs to per-user keys, and a network that takes each device's passphrase from the RADIUS server has none") || !strings.Contains(got, "802.11r with passphrases from the RADIUS server is not rendered yet") {
		t.Fatalf("with keys' VLANs and 802.11r: %s", got)
	}
	// An empty list left behind offers nothing.
	set("network.sweet.keys.vlans", []int{})
	if got := problems(); strings.Contains(got, "keys.vlans") {
		t.Fatalf("with an empty list of keys' VLANs: %s", got)
	}
	set("network.sweet.security", "wpa2-wpa3")
	if got := problems(); !strings.Contains(got, "passphrases from the RADIUS server are for a WPA2 network (wpa2-psk); wpa2-wpa3 is not rendered with them") {
		t.Fatalf("WPA3: %s", got)
	}
}

// Where a client belongs (0319) goes to every AP below where it is set, and
// the APs it belongs on are marked here, as no AP knows its own ID; the
// schema's check of the document knows no such field, and finds nothing.
func TestHomesAreMarkedWhereTheyAre(t *testing.T) {
	s, sch := site(t)
	const office, gate = "ap-00000000000a", "ap-00000000000b"
	for _, op := range []change.Op{
		{Kind: change.AddAP, Tree: change.Locations, Node: office, Name: "Office", Parent: "house"},
		{Kind: change.AddAP, Tree: change.Locations, Node: gate, Name: "Gate", Parent: "gate"},
	} {
		if _, _, err := change.Apply(s, op); err != nil {
			t.Fatal(err)
		}
	}
	for path, v := range map[string]any{
		"homes.02:00:00:00:00:0a.aps":   []string{office},
		"homes.02:00:00:00:00:0a.bands": []string{"5g"},
		"homes.02:00:00:00:00:0b.aps":   []string{gate, office},
		"homes.02:00:00:00:00:0b.hold":  20,
	} {
		raw, _ := json.Marshal(v)
		if _, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: "example", Path: hierarchy.Path(path), Value: raw}); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	here := func(ap hierarchy.NodeID) map[string]any {
		t.Helper()
		res, err := AP(s, sch, ap, nil)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("%s: problems: %v", ap, res.Problems)
		}
		out := map[string]any{}
		for mac, h := range res.Doc["homes"].(map[string]any) {
			out[mac] = h.(map[string]any)["here"]
		}
		return out
	}
	if got := here(office); got["02:00:00:00:00:0a"] != true || got["02:00:00:00:00:0b"] != true {
		t.Errorf("the office is home to both: %v", got)
	}
	if got := here(gate); got["02:00:00:00:00:0a"] != nil || got["02:00:00:00:00:0b"] != true {
		t.Errorf("the gate is home to 0b alone: %v", got)
	}
	// Composed again, the marks are this AP's alone: none is left over from
	// another's.
	if got := here(gate); got["02:00:00:00:00:0a"] != nil {
		t.Errorf("a mark left over: %v", got)
	}
	// A MAC not as a rule names it, a field it has not, an AP not by its
	// ID, one too many, or a hold too long, is not a rule the schema takes.
	for path, v := range map[string]any{
		"homes.02:00:00:00:00:0C.aps":    []any{office},
		"homes.02:00:00:00:00:0c.colour": float64(3),
		"homes.02:00:00:00:00:0c.aps":    []any{"office-ap"},
		"homes.02:00:00:00:00:0d.aps": []any{office, gate, "ap-00000000000c", "ap-00000000000d", "ap-00000000000e",
			"ap-00000000000f", "ap-000000000010", "ap-000000000011", "ap-000000000012"},
		"homes.02:00:00:00:00:0e.hold": float64(301),
	} {
		if err := sch.Check(hierarchy.Path(path), v); err == nil {
			t.Errorf("%s %v was taken", path, v)
		}
	}
	if err := sch.Check("homes.02:00:00:00:00:0e.hold", float64(300)); err != nil {
		t.Errorf("a hold of 300: %v", err)
	}
}
