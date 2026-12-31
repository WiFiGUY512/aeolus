package compose

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A Gateway profile put on an interface (0481) is sent as the gateway and
// connections an AP has always known (0470), and never as it is set.
func TestGatewayProfile(t *testing.T) {
	s, sch := site(t)
	s.Facts["office-ap"] = json.RawMessage(`{"board":"inseego,fx4200"}`)
	do := func(op change.Op, v map[string]any) error {
		op.Values = map[hierarchy.Path]json.RawMessage{}
		for p, x := range v {
			raw, _ := json.Marshal(x)
			op.Values[hierarchy.Path(p)] = raw
		}
		_, _, err := change.Apply(s, op)
		return err
	}
	set := func(node string, v map[string]any) {
		t.Helper()
		must(t, do(change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node)}, v))
	}
	unset := func(node, p string) {
		t.Helper()
		_, _, err := change.Apply(s, change.Op{Kind: change.Unset, Tree: change.Locations, Node: hierarchy.NodeID(node), Path: hierarchy.Path(p)})
		must(t, err)
	}
	compose := func() Result {
		t.Helper()
		res, err := AP(s, sch, "office-ap", nil)
		must(t, err)
		for _, k := range []string{"gateways", "exits"} {
			if res.Doc[k] != nil {
				t.Fatalf("the AP is sent %s: %v", k, res.Doc[k])
			}
		}
		return res
	}
	gateway := func(want map[string]any) {
		t.Helper()
		res := compose()
		if len(res.Problems) != 0 || !reflect.DeepEqual(res.Doc["gateway"], any(want)) {
			t.Fatalf("gateway = %v, %v, not %v", res.Doc["gateway"], res.Problems, want)
		}
	}
	refused := func(want string) {
		t.Helper()
		res := compose()
		if !strings.Contains(strings.Join(res.Problems, "\n"), want) || len(Connections(res.Doc)) != 0 {
			t.Fatalf("%v, %v: not refused for %q", res.Doc["gateway"], res.Problems, want)
		}
	}
	type m = map[string]any
	root := string(s.Org.Locations.Root())

	// A profile alone makes no gateway.
	set(root, m{"gateways.cell.name": "Cellular", "gateways.cell.how": "cellular", "gateways.cell.apn": "fast.example", "gateways.cell.go_back": 30})
	if res := compose(); res.Doc["gateway"] != nil || len(res.Problems) != 0 {
		t.Fatalf("a profile nothing has: %v, %v", res.Doc["gateway"], res.Problems)
	}

	// 30 networks, each with its gateway: the template has it, the AP nothing.
	must(t, do(change.Op{Kind: change.AddTemplate, Template: "fx", Name: "FX4200", Parent: s.Org.Locations.Root(), Boards: []string{"inseego,fx4200"}, Default: true},
		m{"exits.wwan0.use": "gateway", "exits.wwan0.profile": "cell"}))
	cell := m{"name": "Cellular", "how": "cellular", "apn": "fast.example", "port": "wwan0", "order": float64(1)}
	gateway(m{"enabled": true, "go_back": float64(30), "connections": m{"wwan0": cell}})

	// A site may have the profile its own way.
	set("house", m{"gateways.cell.apn": "house.example"})
	cell["apn"] = "house.example"
	gateway(m{"enabled": true, "go_back": float64(30), "connections": m{"wwan0": cell}})
	unset("house", "gateways.cell.apn")
	cell["apn"] = "fast.example"

	// One network of many: the template says none, and the one has it.
	must(t, do(change.Op{Kind: change.SetTemplate, Template: "fx"}, m{"exits.wwan0.use": "none"}))
	if res := compose(); res.Doc["gateway"] != nil || len(res.Problems) != 0 {
		t.Fatalf("none in the template: %v, %v", res.Doc["gateway"], res.Problems)
	} else if !reflect.DeepEqual(res.Doc[ExitsOff], any([]any{"wwan0"})) {
		t.Fatalf("off: %v", res.Doc[ExitsOff])
	}
	set("office-ap", m{"exits.wwan0.use": "gateway"})
	gateway(m{"enabled": true, "go_back": float64(30), "connections": m{"wwan0": cell}})
	if off := compose().Doc[ExitsOff]; off != nil {
		t.Fatalf("the AP's own gateway is off: %v", off)
	}

	// Backups follow it in their order, those with none last; what is a
	// line's own is on the interface, and a port leaves the network.
	set("office-ap", m{"ports.lan2.mode": "access", "ports.lan2.untagged": 20,
		"exits.lan2.use": "backup", "exits.lan2.name": "Starlink", "exits.lan2.order": 2,
		"exits.lan1.use": "backup", "exits.lan1.id": "fiber", "exits.lan1.name": "Fiber", "exits.lan1.order": 1, "exits.lan1.how": "fixed",
		"exits.lan1.address": "203.0.113.10/29", "exits.lan1.router": "203.0.113.9", "exits.lan3.use": "backup"})
	gateway(m{"enabled": true, "go_back": float64(30), "connections": m{"wwan0": cell,
		"fiber": m{"name": "Fiber", "how": "fixed", "address": "203.0.113.10/29", "router": "203.0.113.9", "port": "lan1", "order": float64(2)},
		"lan2":  m{"name": "Starlink", "port": "lan2", "order": float64(3)},
		"lan3":  m{"name": "lan3", "port": "lan3", "order": float64(4)}}})
	if ports, _ := compose().Doc["ports"].(m); ports["lan2"] != nil {
		t.Fatalf("a way out still carries the network: %v", ports)
	}

	// What cannot be is refused, and says why.
	set("office-ap", m{"exits.lan3.use": "gateway", "exits.lan3.profile": "cell"})
	refused("lan3 is the gateway already, and an AP has one")
	set("office-ap", m{"exits.lan3.use": "none", "exits.wwan0.use": "none"})
	refused("it is a backup, and no interface is the gateway")
	set("office-ap", m{"exits.wwan0.use": "gateway", "exits.wwan0.profile": "gone"})
	refused("there is no Gateway profile gone here")
	set("office-ap", m{"exits.wwan0.profile": "cell"})
	set("office-ap", m{"gateway.enabled": true})
	if res := compose(); !strings.Contains(strings.Join(res.Problems, "\n"), "set one or the other") {
		t.Fatalf("both forms: %v", res.Problems)
	}

	if err := do(change.Op{Kind: change.Set, Tree: change.Locations, Node: "house"}, m{"exits.lan1.use": "gateway"}); err != change.ErrExitsAP {
		t.Fatalf("on a site: %v", err)
	}
	for _, f := range []string{"pin", "user", "password", "address", "router"} {
		if change.TemplateFieldOK(hierarchy.Path("exits.wwan0." + f)) {
			t.Errorf("a template may set a line's own %s", f)
		}
	}
}

// Two ports whose names make one ID each keep a connection.
func TestConnectionID(t *testing.T) {
	taken := map[string]any{"lan-1": true, "abcdefghijklmnop": true}
	for port, want := range map[string]string{"lan_1": "lan-1-2", "wan": "wan", "abcdefghijklmnop": "abcdefghijklmn-2"} {
		if got := connectionID(nil, port, taken); got != want {
			t.Errorf("%s: %s, not %s", port, got, want)
		}
	}
}
