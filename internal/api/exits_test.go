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
