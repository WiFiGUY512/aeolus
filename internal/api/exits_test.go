package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A gateway set up under 0470 becomes a profile and its interfaces once the
// manager starts, its secrets sealed anew, and its AP is sent the very same
// (0481). A second start moves nothing.
func TestMoveGateways(t *testing.T) {
	f := newFixture(t)
	ap, _, _ := f.adopted()
	set := func(v map[string]any) {
		t.Helper()
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "values": v}); code != 200 {
			t.Fatalf("set: %d %v", code, b)
		}
	}
	set(map[string]any{"gateway.enabled": true, "gateway.go_back": 30,
		"gateway.connections.cell.name": "Cell 5G", "gateway.connections.cell.order": 1, "gateway.connections.cell.port": "wwan0",
		"gateway.connections.cell.how": "cellular", "gateway.connections.cell.pin": "1234",
		"gateway.connections.dsl.name": "DSL", "gateway.connections.dsl.order": 2, "gateway.connections.dsl.port": "lan2",
		"gateway.connections.dsl.how": "pppoe", "gateway.connections.dsl.user": "me", "gateway.connections.dsl.password": "a password"})
	sent := func() map[string]any {
		t.Helper()
		res, err := compose.AP(f.log.Snapshot(), f.api.schema, hierarchy.NodeID(ap), f.api.reveal)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("problems: %v", res.Problems)
		}
		return res.Doc
	}
	before := sent()
	f.api.MoveGateways()
	if after := sent(); !reflect.DeepEqual(before, after) {
		t.Fatalf("sent %v, not %v", after["gateway"], before["gateway"])
	}
	tr := f.log.Snapshot().Org.Locations
	own := func(node hierarchy.NodeID, p hierarchy.Path) any { v, _ := tr.Own(node, p); return v }
	if own(hierarchy.NodeID(ap), "gateway.enabled") != nil || own(hierarchy.NodeID(ap), "exits.wwan0.profile") != "cell-5g" ||
		own(tr.Root(), "gateways.cell-5g.how") != "cellular" || own(hierarchy.NodeID(ap), "exits.lan2.use") != "backup" {
		t.Fatalf("not moved: %v", tr.ResolveAll(hierarchy.NodeID(ap)))
	}
	seq := f.log.Seq()
	f.api.MoveGateways()
	if f.log.Seq() != seq {
		t.Fatal("moved again")
	}

	// The same connection set up again takes the profile there is.
	set(map[string]any{"exits.wwan0.use": "none", "exits.lan2.use": "none", "gateway.enabled": true, "gateway.go_back": 30,
		"gateway.connections.c.name": "Cell 5G", "gateway.connections.c.order": 1, "gateway.connections.c.port": "wwan0", "gateway.connections.c.how": "cellular"})
	if id, there := gatewayProfileFor(f.log.Snapshot().Org.Locations, map[string]any{"name": "Cell 5G", "how": "cellular", "go_back": float64(30)}); id != "cell-5g" || !there {
		t.Fatalf("profile %s, there %v", id, there)
	}

	// On a site it is refused, and says why.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{"exits.lan1.use": "gateway"}}); code/100 != 4 || !strings.Contains(fmt.Sprint(b), "not on a site") {
		t.Fatalf("on a site: %d %v", code, b)
	}

	// In its own name the manager changes no profile, nor an AP that is no
	// such gateway.
	raw := func(v string) json.RawMessage { return json.RawMessage(v) }
	for node, v := range map[hierarchy.NodeID]map[hierarchy.Path]json.RawMessage{
		tr.Root():   {"gateways.cell-5g.apn": raw(`"x"`)},
		"office-ap": {"exits.lan1.use": raw(`"gateway"`)},
	} {
		if _, err := f.log.Commit(change.SystemActor, "test", change.Op{Kind: change.Set, Tree: change.Locations, Node: node, Values: v}); !errors.Is(err, change.ErrForbidden) {
			t.Errorf("%s: %v", node, err)
		}
	}
}

// A template says what its APs' interfaces are (0481): its page is told the
// ports and modems they have, and the gateway moves from one to another as
// one change. The preview says which AP cannot take it.
func TestTemplateInterfaces(t *testing.T) {
	f := newFixture(t)
	ap, token, _ := f.adopted()
	ok := func(op map[string]any) map[string]any {
		t.Helper()
		code, b := f.change("griff", op)
		if code != 200 {
			t.Fatalf("%v: %d %v", op["kind"], code, b)
		}
		return b
	}
	mine := func(q string) map[string]any {
		t.Helper()
		_, b := f.do("GET", "/v1/library"+q, "griff", nil)
		for _, x := range b["templates"].([]any) {
			for _, a := range x.(map[string]any)["aps"].([]any) {
				if a.(map[string]any)["ap"] == ap {
					return x.(map[string]any)
				}
			}
		}
		t.Fatalf("no template for %s: %v", ap, b)
		return nil
	}
	id := mine("")["id"].(string)
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": 1, "could_gateway": map[string]any{"firewall": true, "pppoe": false,
		"modems": []any{map[string]any{"name": "wwan0", "roaming": false}}, "ports": []any{map[string]any{"name": "lan2", "on": true, "link": true, "speed": 1000}}}}, nil); code/100 != 2 {
		t.Fatalf("state: %d %v", code, b)
	}
	if mine("")["ports"] != nil {
		t.Fatal("ports said unasked")
	}
	got, _ := json.Marshal([]any{mine("?ports=" + id)["ports"], mine("?ports=" + id)["ports_from"]})
	if string(got) != `[[{"aps":1,"modem":true,"name":"wwan0"},{"aps":1,"name":"lan2"}],1]` {
		t.Fatalf("ports: %s", got)
	}

	ok(map[string]any{"kind": "set", "tree": "locations", "node": "example", "values": map[string]any{"gateways.modem.name": "Modem", "gateways.modem.how": "cellular", "gateways.fiber.name": "Fiber"}})
	ok(map[string]any{"kind": "set-template", "template": id, "values": map[string]any{"exits.wwan0.use": "gateway", "exits.wwan0.profile": "modem", "exits.lan2.use": "backup", "exits.lan2.order": 1}})
	port := func() any {
		t.Helper()
		res, err := compose.AP(f.log.Snapshot(), f.api.schema, hierarchy.NodeID(ap), f.api.reveal)
		must(t, err)
		if len(res.Problems) != 0 {
			t.Fatalf("problems: %v", res.Problems)
		}
		for _, c := range res.Doc["gateway"].(map[string]any)["connections"].(map[string]any) {
			if c := c.(map[string]any); c["order"] == 1.0 {
				return c["port"]
			}
		}
		return nil
	}
	if port() != "wwan0" {
		t.Fatalf("the gateway is on %v", port())
	}
	move := map[string]any{"kind": "batch", "ops": []any{
		map[string]any{"kind": "unset-template", "template": id, "paths": []string{"exits.wwan0.profile", "exits.lan2.order"}},
		map[string]any{"kind": "set-template", "template": id, "values": map[string]any{"exits.wwan0.use": "none", "exits.lan2.use": "gateway", "exits.lan2.profile": "fiber"}}}}
	if code, b := f.change("office", move); code != 403 {
		t.Fatalf("one with no role there: %d %v", code, b)
	}
	if ok(move); port() != "lan2" {
		t.Fatalf("moved to %v", port())
	}

	// A port the AP has not is said in the preview.
	_, b := f.do("POST", "/v1/preview", "griff", map[string]any{"op": map[string]any{"kind": "batch", "ops": []any{
		map[string]any{"kind": "set-template", "template": id, "values": map[string]any{"exits.lan2.use": "none", "exits.lan9.use": "gateway", "exits.lan9.profile": "fiber"}}}}})
	if s := fmt.Sprint(b); !strings.Contains(s, "lan9") || !strings.Contains(s, ap) || !strings.Contains(fmt.Sprint(b["checks"]), "lan9") {
		t.Fatalf("preview: %v", b)
	}
}

// What an AP says of a modem's radio is kept as it says it, and only in the
// words there are (0481): else the part is left out, and the rest kept.
func TestModemRadio(t *testing.T) {
	f := newFixture(t)
	ap, token, _ := f.adopted()
	for _, c := range []struct {
		modem map[string]any
		want  string
	}{
		{map[string]any{"name": "wwan0", "roaming": false}, `[{"name":"wwan0","roaming":false}]`},
		{map[string]any{"name": "wwan0", "roaming": false, "can_off": true, "radio": "failed", "why": "the modem gave no answer"},
			`[{"can_off":true,"name":"wwan0","radio":"failed","roaming":false,"why":"the modem gave no answer"}]`},
		{map[string]any{"name": "wwan0", "radio": "asleep"}, "null"},
		{map[string]any{"name": "wwan0", "radio": "failed", "why": strings.Repeat("x", 241)}, "null"},
	} {
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": 1, "could_gateway": map[string]any{"firewall": true, "pppoe": false, "modems": []any{c.modem}, "ports": []any{}}}, nil); code/100 != 2 {
			t.Fatalf("%v: %d %v", c.modem, code, b)
		}
		st, err := f.api.conds.LatestState(hierarchy.NodeID(ap))
		must(t, err)
		var kept struct {
			Could *struct{ Modems any } `json:"could_gateway"`
		}
		must(t, json.Unmarshal(st.Report, &kept))
		var got any
		if kept.Could != nil {
			got = kept.Could.Modems
		}
		if b, _ := json.Marshal(got); string(b) != c.want {
			t.Errorf("%v: kept %s, not %s", c.modem, b, c.want)
		}
	}
}
