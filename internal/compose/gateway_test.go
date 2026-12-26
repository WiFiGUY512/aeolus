package compose

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// An internet gateway's connections (0470) come in their order, each port
// carrying nothing of the network whatever its site says of it, and what
// cannot work is refused.
func TestGateway(t *testing.T) {
	s, sch := site(t)
	set := func(node string, v map[string]any) {
		t.Helper()
		values := map[hierarchy.Path]json.RawMessage{}
		for p, x := range v {
			raw, _ := json.Marshal(x)
			values[hierarchy.Path(p)] = raw
		}
		_, _, err := change.Apply(s, change.Op{Kind: change.Set, Tree: change.Locations, Node: hierarchy.NodeID(node), Values: values})
		must(t, err)
	}
	set("house", map[string]any{"ports.lan4.mode": "access", "ports.lan4.untagged": 20, "ports.lan3.mode": "access", "ports.lan3.untagged": 20})
	set("office-ap", map[string]any{
		"gateway.connections.fiber.name": "Fiber", "gateway.connections.fiber.order": 2, "gateway.connections.fiber.port": "lan2",
		"gateway.connections.starlink.name": "Starlink", "gateway.connections.starlink.order": 1, "gateway.connections.starlink.port": "lan4",
	})
	ap := func() Result {
		t.Helper()
		res, err := AP(s, sch, "office-ap", nil)
		must(t, err)
		return res
	}
	// Written down and not turned on, they do nothing, and the port is as
	// its site has it.
	res := ap()
	ports := func(d map[string]any) []string { return sortedKeys(d["ports"].(map[string]any)) }
	if len(res.Problems) != 0 || len(Connections(res.Doc)) != 0 || !reflect.DeepEqual(ports(res.Doc), []string{"lan3", "lan4"}) {
		t.Fatalf("not turned on: %v, %v, ports %v", res.Problems, Connections(res.Doc), res.Doc["ports"])
	}
	set("office-ap", map[string]any{"gateway.enabled": true})
	res = ap()
	var ids []string
	for _, c := range Connections(res.Doc) {
		ids = append(ids, c.ID)
	}
	if len(res.Problems) != 0 || !reflect.DeepEqual(ids, []string{"starlink", "fiber"}) || !reflect.DeepEqual(ports(res.Doc), []string{"lan3"}) {
		t.Fatalf("on: %v, %v, ports %v", res.Problems, ids, res.Doc["ports"])
	}

	for _, c := range []struct {
		name string
		with map[string]any
		want string
	}{
		{"one port twice", map[string]any{"gateway.connections.fiber.port": "lan4"}, "gateway.connections.fiber: port lan4 is already the connection starlink's"},
		{"one place twice", map[string]any{"gateway.connections.fiber.port": "lan2", "gateway.connections.fiber.order": 1}, "its place, 1, is already the connection"},
		{"PPPoE with no password", map[string]any{"gateway.connections.fiber.order": 2, "gateway.connections.fiber.how": "pppoe", "gateway.connections.fiber.user": "x"}, "PPPoE needs the provider's user name and password"},
		{"a fixed address alone", map[string]any{"gateway.connections.fiber.how": "fixed", "gateway.connections.fiber.address": "203.0.113.10/29"}, "a fixed address needs the address and the provider's router"},
		{"a router elsewhere", map[string]any{"gateway.connections.fiber.router": "203.0.113.20"}, "the provider's router, 203.0.113.20, is not in 203.0.113.8/29"},
		{"the router itself", map[string]any{"gateway.connections.fiber.router": "203.0.113.10"}, "are the same, 203.0.113.10"},
		{"no address", map[string]any{"gateway.connections.fiber.address": "203.0.113.999/29", "gateway.connections.fiber.router": "203.0.113.9"}, "is no address and prefix length"},
		{"checked against the network", map[string]any{"gateway.connections.fiber.address": "203.0.113.10/29", "gateway.check": []string{"192.168.1.1", "1.1.1.1"}}, "gateway.check: 192.168.1.1 is not an address on the internet"},
		{"another with nothing said", map[string]any{"gateway.check": []string{"8.8.8.8", "1.1.1.1"}, "gateway.connections.cell.user": "x"}, "gateway.connections.cell: it has no port"},
	} {
		set("office-ap", c.with)
		if p := ap().Problems; !strings.Contains(strings.Join(p, "\n"), c.want) {
			t.Errorf("%s: %v, want %q", c.name, p, c.want)
		}
	}
}

// What an AP said it lacks for the job is a problem before it is asked.
func TestGatewayMeans(t *testing.T) {
	doc := map[string]any{"gateway": map[string]any{"enabled": true, "connections": map[string]any{
		"dsl": map[string]any{"name": "DSL", "order": float64(1), "port": "wan", "how": "pppoe", "user": "x", "password": "y"}}}}
	for _, c := range []struct {
		has  *GatewayMeans
		want []string
	}{
		{nil, nil},
		{&GatewayMeans{Firewall: true, PPPoE: true, Ports: []string{"lan2", "wan"}}, nil},
		{&GatewayMeans{Ports: []string{"lan2"}}, []string{"firewall is off", "no port wan free for it: it has lan2", "cannot use PPPoE"}},
	} {
		got := ReportedProblems(doc, Reported{Gateway: c.has})
		if len(got) != len(c.want) {
			t.Fatalf("%+v: %v, want %v", c.has, got, c.want)
		}
		for i, w := range c.want {
			if !strings.Contains(got[i], w) {
				t.Errorf("%q, want %q in it", got[i], w)
			}
		}
	}
	cell := map[string]any{"gateway": map[string]any{"enabled": true, "connections": map[string]any{
		"cell": map[string]any{"name": "Cellular", "order": float64(1), "port": "wwan0", "how": "cellular"}}}}
	if got := ReportedProblems(cell, Reported{Gateway: &GatewayMeans{Firewall: true, Ports: []string{"wwan0"}}}); len(got) != 1 || !strings.Contains(got[0], "no modem wwan0 it can use: it has none") {
		t.Errorf("a modem the AP lacks: %v", got)
	}
	if got := ReportedProblems(cell, Reported{Gateway: &GatewayMeans{Firewall: true, Modems: []string{"wwan0"}}}); len(got) != 0 {
		t.Errorf("a modem the AP has: %v", got)
	}
	if got := ReportedProblems(map[string]any{}, Reported{Gateway: &GatewayMeans{}}); len(got) != 0 {
		t.Errorf("an AP that is no gateway: %v", got)
	}
}
