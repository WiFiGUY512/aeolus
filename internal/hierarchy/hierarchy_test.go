package hierarchy

import (
	"errors"
	"reflect"
	"testing"
)

// example builds the scenario from the UI mockup.
func example(t *testing.T) *Org {
	t.Helper()
	o := NewOrg("example", "Example")
	L, S := o.Locations, o.Services

	must(t, L.AddFolder("house", "House", "example"))
	must(t, L.AddFolder("office", "Office", "house"))
	must(t, L.AddAP("office-ap", "OfficeOpenWrt", "office"))
	must(t, L.AddFolder("pump", "Shed", "example"))
	must(t, L.AddAP("pump-ap", "ShedAP", "pump"))
	must(t, L.AddFolder("gate", "Main Gate", "example"))
	must(t, L.AddAP("gate-ap", "GateOpenWrt", "gate"))

	must(t, S.AddFolder("household", "Household", "example"))
	must(t, S.AddFolder("household-gate", "Gate", "household"))
	must(t, S.AddFolder("iot", "IoT", "example"))
	must(t, S.AddFolder("iot-gate", "Gate", "iot"))
	must(t, S.AddFolder("guest", "Guest", "example"))

	setAll(t, L, "example", map[Path]Value{
		"radio.2g.width":   "20",
		"radio.5g.channel": "auto",
		"radio.5g.width":   "80",
		"system.poll":      "60",
		"system.tz":        "America/Chicago",
	})
	if _, err := L.Lock("example", "system.poll"); err != nil {
		t.Fatal(err)
	}
	must(t, o.AssignServices("example", []NodeID{"household", "iot"}))
	must(t, L.Set("house", "radio.5g.width", "40"))
	must(t, L.Set("office-ap", "radio.5g.channel", "48"))
	must(t, o.AssignServices("pump", []NodeID{"iot"}))

	setAll(t, S, "household", map[Path]Value{
		"network.sweet.ssid":    "Home Wi-Fi",
		"network.sweet.segment": "vlan 20",
		"network.sweet.enabled": true,
	})
	must(t, S.Set("household-gate", "network.sweet.segment", "vxlan vx20"))
	setAll(t, S, "iot", map[Path]Value{
		"network.iot.ssid":    "Home_Wi-Fi_IoT",
		"network.iot.segment": "vlan 10",
		"network.iot.enabled": true,
	})
	must(t, S.Set("iot-gate", "network.iot.segment", "vxlan vx10"))
	setAll(t, S, "guest", map[Path]Value{
		"network.guest.ssid":      "Guest",
		"network.guest.isolation": true,
		"network.guest.enabled":   false,
	})
	if _, err := S.Lock("guest", "network.guest.isolation"); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestInheritancePerField(t *testing.T) {
	L := example(t).Locations
	want(t, L, "office-ap", "radio.5g.channel", Resolved{"48", "office-ap", OriginSelf})
	want(t, L, "office-ap", "radio.5g.width", Resolved{"40", "house", OriginInherited})
	want(t, L, "office-ap", "radio.2g.width", Resolved{"20", "example", OriginInherited})
}

func TestChangesAboveFlowPastFieldOverrides(t *testing.T) {
	L := example(t).Locations
	must(t, L.Set("example", "radio.2g.width", "40"))
	want(t, L, "office-ap", "radio.2g.width", Resolved{"40", "example", OriginInherited})
	want(t, L, "office-ap", "radio.5g.channel", Resolved{"48", "office-ap", OriginSelf})
}

func TestLockRefusesOverrideBelow(t *testing.T) {
	L := example(t).Locations
	var le *LockedError
	if err := L.Set("house", "system.poll", "30"); !errors.As(err, &le) || le.By != "example" {
		t.Fatalf("Set below lock: got %v, want LockedError by example", err)
	}
	want(t, L, "office-ap", "system.poll", Resolved{"60", "example", OriginLocked})
	want(t, L, "example", "system.poll", Resolved{"60", "example", OriginLocked})
}

func TestLockRemovesOverridesItWouldHide(t *testing.T) {
	L := example(t).Locations
	must(t, L.Set("house", "system.tz", "UTC"))
	removed, err := L.Lock("example", "system.tz")
	must(t, err)
	if !reflect.DeepEqual(removed, []Override{{"house", "system.tz", "UTC"}}) {
		t.Fatalf("removed = %v", removed)
	}
	must(t, L.Unlock("example", "system.tz"))
	want(t, L, "office-ap", "system.tz", Resolved{"America/Chicago", "example", OriginInherited})
}

func TestLockNeedsValueAtSameNode(t *testing.T) {
	L := example(t).Locations
	if _, err := L.Lock("house", "system.tz"); !errors.Is(err, ErrLockOnValue) {
		t.Fatalf("got %v, want ErrLockOnValue", err)
	}
}

func TestRevertToInherited(t *testing.T) {
	L := example(t).Locations
	must(t, L.Unset("office-ap", "radio.5g.channel"))
	want(t, L, "office-ap", "radio.5g.channel", Resolved{"auto", "example", OriginInherited})
	if err := L.Unset("office-ap", "radio.5g.channel"); !errors.Is(err, ErrNotSetHere) {
		t.Fatalf("second Unset: got %v, want ErrNotSetHere", err)
	}
}

func TestBreakHierarchyIsZeroImpact(t *testing.T) {
	L := example(t).Locations
	before := values(L.ResolveAll("gate-ap"))
	must(t, L.BreakHierarchy("gate"))
	if after := values(L.ResolveAll("gate-ap")); !reflect.DeepEqual(before, after) {
		t.Fatalf("break changed values:\nbefore %v\nafter  %v", before, after)
	}
	want(t, L, "gate-ap", "radio.5g.width", Resolved{"80", "gate", OriginBaseline})
}

func TestBreakHierarchyEscapesLocks(t *testing.T) {
	L := example(t).Locations
	if err := L.Set("gate", "system.poll", "300"); err == nil {
		t.Fatal("Set under the Org lock succeeded before the break")
	}
	must(t, L.BreakHierarchy("gate"))
	must(t, L.Set("gate", "system.poll", "300"))
	want(t, L, "gate-ap", "system.poll", Resolved{"300", "gate", OriginInherited})
	want(t, L, "office-ap", "system.poll", Resolved{"60", "example", OriginLocked})
	if got := L.LocksAbove("gate"); len(got) != 0 {
		t.Fatalf("LocksAbove(gate) after break = %v", got)
	}
}

func TestInheritedBeneathSetting(t *testing.T) {
	tree := example(t).Locations
	const path = "radio.5g.width"
	must(t, tree.Set("gate", path, "20"))
	before, ok := tree.Inherited("gate", path)
	if !ok || before != (Resolved{"80", "example", OriginInherited}) {
		t.Fatalf("before break = %+v", before)
	}
	must(t, tree.BreakHierarchy("gate"))
	must(t, tree.Set("example", path, "40"))
	must(t, tree.Set("example", "new.field", "never copied"))
	if _, ok := tree.Inherited("gate", "new.field"); ok {
		t.Fatal("inherited past a break")
	}
	if r, ok := tree.Inherited("gate", path); !ok || r != (Resolved{"80", "gate", OriginBaseline}) {
		t.Fatalf("after break = %+v", r)
	}
}

func TestBreakHierarchyStopsInheritance(t *testing.T) {
	L := example(t).Locations
	must(t, L.BreakHierarchy("gate"))
	must(t, L.Set("example", "radio.2g.width", "40"))
	want(t, L, "office-ap", "radio.2g.width", Resolved{"40", "example", OriginInherited})
	want(t, L, "gate-ap", "radio.2g.width", Resolved{"20", "gate", OriginBaseline})
}

func TestBreakKeepsExistingOverridesAsOverrides(t *testing.T) {
	L := example(t).Locations
	must(t, L.Set("gate", "radio.5g.width", "20"))
	must(t, L.BreakHierarchy("gate"))
	if got := L.OverridesInEffect("gate"); !reflect.DeepEqual(got, []Override{{"gate", "radio.5g.width", "20"}}) {
		t.Fatalf("OverridesInEffect(gate) = %v", got)
	}
	must(t, L.Unset("gate", "radio.5g.width"))
	want(t, L, "gate", "radio.5g.width", Resolved{"80", "gate", OriginBaseline})
}

func TestBreakHierarchyRules(t *testing.T) {
	L := example(t).Locations
	if err := L.BreakHierarchy("example"); !errors.Is(err, ErrBreakRoot) {
		t.Fatalf("break root: got %v", err)
	}
	must(t, L.BreakHierarchy("gate"))
	if err := L.BreakHierarchy("gate"); !errors.Is(err, ErrBroken) {
		t.Fatalf("break twice: got %v", err)
	}
}

func TestDisableInheritedNetwork(t *testing.T) {
	S := example(t).Services
	must(t, S.Set("household-gate", "network.sweet.enabled", false))
	want(t, S, "household-gate", "network.sweet.enabled", Resolved{false, "household-gate", OriginSelf})
	want(t, S, "household", "network.sweet.enabled", Resolved{true, "household", OriginSelf})
}

func TestOverridesMenu(t *testing.T) {
	o := example(t)
	L, S := o.Locations, o.Services

	gotIn := L.OverridesInEffect("office-ap")
	wantIn := []Override{{"office-ap", "radio.5g.channel", "48"}, {"house", "radio.5g.width", "40"}}
	if !reflect.DeepEqual(gotIn, wantIn) {
		t.Fatalf("OverridesInEffect(office-ap) =\n%v\nwant\n%v", gotIn, wantIn)
	}

	gotBelow := L.OverridesBelow("example")
	wantBelow := []Override{
		{"house", "radio.5g.width", "40"},
		{"office-ap", "radio.5g.channel", "48"},
		{"pump", ServicesPath, []NodeID{"iot"}},
	}
	if !reflect.DeepEqual(gotBelow, wantBelow) {
		t.Fatalf("OverridesBelow(example) =\n%v\nwant\n%v", gotBelow, wantBelow)
	}

	// Networks defined in a folder are definitions, not overrides.
	gotSvc := S.OverridesBelow("example")
	wantSvc := []Override{
		{"household-gate", "network.sweet.segment", "vxlan vx20"},
		{"iot-gate", "network.iot.segment", "vxlan vx10"},
	}
	if !reflect.DeepEqual(gotSvc, wantSvc) {
		t.Fatalf("Services OverridesBelow(example) =\n%v\nwant\n%v", gotSvc, wantSvc)
	}
}

func TestResolveAPNetworks(t *testing.T) {
	o := example(t)

	office, err := o.ResolveAP("office-ap")
	must(t, err)
	if !reflect.DeepEqual(office.Services, []NodeID{"household", "iot"}) {
		t.Fatalf("office services = %v", office.Services)
	}
	if !reflect.DeepEqual(office.NetworkIDs(), []string{"iot", "sweet"}) {
		t.Fatalf("office networks = %v", office.NetworkIDs())
	}
	if _, ok := office.Location[ServicesPath]; ok {
		t.Fatal("the services assignment leaked into the Location fields")
	}
	if got := office.Networks["sweet"].Fields["segment"]; got != (Resolved{"vlan 20", "household", OriginSelf}) {
		t.Fatalf("office sweet segment = %v", got)
	}

	pump, err := o.ResolveAP("pump-ap")
	must(t, err)
	if !reflect.DeepEqual(pump.NetworkIDs(), []string{"iot"}) {
		t.Fatalf("pump networks = %v", pump.NetworkIDs())
	}

	must(t, o.Locations.BreakHierarchy("gate"))
	must(t, o.AssignServices("gate", []NodeID{"household-gate", "iot-gate"}))
	gate, err := o.ResolveAP("gate-ap")
	must(t, err)
	sweet := gate.Networks["sweet"]
	if sweet.From != "household-gate" {
		t.Fatalf("gate sweet from %s", sweet.From)
	}
	if got := sweet.Fields["segment"]; got != (Resolved{"vxlan vx20", "household-gate", OriginSelf}) {
		t.Fatalf("gate sweet segment = %v", got)
	}
	if got := sweet.Fields["ssid"]; got != (Resolved{"Home Wi-Fi", "household", OriginInherited}) {
		t.Fatalf("gate sweet ssid = %v", got)
	}
}

// TestSiteNetworks: what a site sets of a network lies over its profile's
// (0442). It reaches the sites and APs below, and one below may set it
// again; a profile's lock wins; a network a site names the SSID of is its
// own; what a site sets of a network none of its profiles has reaches no
// AP; and a site that uses no profile has only its own.
func TestSiteNetworks(t *testing.T) {
	o := example(t)
	L := o.Locations
	must(t, L.Set("house", "network.sweet.hidden", true))
	must(t, L.Set("office-ap", "network.sweet.segment", "vlan 30"))

	office, err := o.ResolveAP("office-ap")
	must(t, err)
	sweet := office.Networks["sweet"]
	if sweet.From != "household" || sweet.Site {
		t.Fatalf("office sweet from %s, site %v", sweet.From, sweet.Site)
	}
	if got := sweet.Fields["hidden"]; got != (Resolved{true, "house", OriginInherited}) {
		t.Fatalf("office sweet hidden = %v", got)
	}
	if got := sweet.Fields["segment"]; got != (Resolved{"vlan 30", "office-ap", OriginSelf}) {
		t.Fatalf("office sweet segment = %v", got)
	}
	if got := sweet.Fields["ssid"]; got != (Resolved{"Home Wi-Fi", "household", OriginSelf}) {
		t.Fatalf("office sweet ssid = %v", got)
	}
	for p := range office.Location {
		if _, _, ok := splitNetworkPath(p); ok {
			t.Fatalf("a network's field %s stayed among the Location ones", p)
		}
	}

	// The profile's household, untouched, is what the pump house has.
	must(t, o.AssignServices("pump", []NodeID{"household", "guest"}))
	pump, err := o.ResolveAP("pump-ap")
	must(t, err)
	if _, ok := pump.Networks["sweet"].Fields["hidden"]; ok {
		t.Fatal("a site's setting reached a site beside it")
	}

	// A profile's lock wins over a site.
	must(t, L.Set("pump", "network.guest.isolation", false))
	pump, err = o.ResolveAP("pump-ap")
	must(t, err)
	if got := pump.Networks["guest"].Fields["isolation"]; got != (Resolved{true, "guest", OriginLocked}) {
		t.Fatalf("pump guest isolation = %v, want the profile's lock", got)
	}

	// A site's own network, and what a site sets of one no profile here has.
	setAll(t, L, "pump", map[Path]Value{
		"network.well.ssid":    "Well",
		"network.well.enabled": true,
	})
	must(t, L.Set("pump", "network.lost.hidden", true))
	pump, err = o.ResolveAP("pump-ap")
	must(t, err)
	well := pump.Networks["well"]
	if !well.Site || well.From != "pump" || well.Fields["ssid"] != (Resolved{"Well", "pump", OriginInherited}) {
		t.Fatalf("pump well = %+v", well)
	}
	if _, ok := pump.Networks["lost"]; ok {
		t.Fatal("a network no profile has and no site names reached an AP")
	}

	// No profile: only the site's own.
	must(t, o.AssignServices("pump", []NodeID{}))
	pump, err = o.ResolveAP("pump-ap")
	must(t, err)
	if !reflect.DeepEqual(pump.NetworkIDs(), []string{"well"}) {
		t.Fatalf("pump with no profile has %v", pump.NetworkIDs())
	}
}

func TestNetworkConflict(t *testing.T) {
	o := example(t)
	must(t, o.AssignServices("pump", []NodeID{"household", "household-gate"}))
	var ce *NetworkConflictError
	if _, err := o.ResolveAP("pump-ap"); !errors.As(err, &ce) || ce.Network != "sweet" {
		t.Fatalf("got %v, want NetworkConflictError for sweet", err)
	}
}

func TestAssignUnknownServiceFolder(t *testing.T) {
	o := example(t)
	if err := o.AssignServices("pump", []NodeID{"nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestMoveInheritsNewParent(t *testing.T) {
	o := example(t)
	removed, err := o.Locations.Move("office", "pump")
	must(t, err)
	if len(removed) != 0 {
		t.Fatalf("removed = %v", removed)
	}
	want(t, o.Locations, "office-ap", "radio.5g.width", Resolved{"80", "example", OriginInherited})
	cfg, err := o.ResolveAP("office-ap")
	must(t, err)
	if !reflect.DeepEqual(cfg.Services, []NodeID{"iot"}) {
		t.Fatalf("services after move = %v", cfg.Services)
	}
}

func TestMoveRemovesOverridesUnderNewLocks(t *testing.T) {
	L := example(t).Locations
	must(t, L.Set("office-ap", "system.tz", "UTC"))
	must(t, L.Set("pump", "system.tz", "America/Denver"))
	if _, err := L.Lock("pump", "system.tz"); err != nil {
		t.Fatal(err)
	}
	removed, err := L.Move("office", "pump")
	must(t, err)
	if !reflect.DeepEqual(removed, []Override{{"office-ap", "system.tz", "UTC"}}) {
		t.Fatalf("removed = %v", removed)
	}
	want(t, L, "office-ap", "system.tz", Resolved{"America/Denver", "pump", OriginLocked})
}

func TestMoveRules(t *testing.T) {
	L := example(t).Locations
	cases := []struct {
		id, parent NodeID
		err        error
	}{
		{"house", "office", ErrCycle},
		{"example", "house", ErrMoveRoot},
		{"office", "office-ap", ErrBadParent},
		{"office", "nope", ErrNotFound},
	}
	for _, c := range cases {
		if _, err := L.Move(c.id, c.parent); !errors.Is(err, c.err) {
			t.Errorf("Move(%s, %s) = %v, want %v", c.id, c.parent, err, c.err)
		}
	}
}

func TestServicesTreeHoldsNoAPs(t *testing.T) {
	S := example(t).Services
	if err := S.AddAP("x", "X", "household"); !errors.Is(err, ErrAPsNotHere) {
		t.Fatalf("got %v, want ErrAPsNotHere", err)
	}
}

func TestLocksAbove(t *testing.T) {
	L := example(t).Locations
	if got := L.LocksAbove("house"); !reflect.DeepEqual(got, []Override{{"example", "system.poll", "60"}}) {
		t.Fatalf("LocksAbove(house) = %v", got)
	}
}

func TestCloneIsIndependent(t *testing.T) {
	o := example(t)
	c := o.Clone()
	must(t, c.Locations.Set("house", "radio.5g.width", "20"))
	must(t, c.Locations.BreakHierarchy("gate"))
	must(t, c.Locations.AddFolder("barn", "Barn", "example"))
	want(t, o.Locations, "office-ap", "radio.5g.width", Resolved{"40", "house", OriginInherited})
	if n, _ := o.Locations.Node("gate"); n.Broken {
		t.Fatal("break on the clone reached the original")
	}
	if _, ok := o.Locations.Node("barn"); ok {
		t.Fatal("folder added to the clone reached the original")
	}
}

func TestAPsOwnAndIsLocked(t *testing.T) {
	L := example(t).Locations
	if got := L.APs(); !reflect.DeepEqual(got, []NodeID{"gate-ap", "office-ap", "pump-ap"}) {
		t.Fatalf("APs = %v", got)
	}
	if v, ok := L.Own("house", "radio.5g.width"); !ok || v != "40" {
		t.Fatalf("Own(house) = %v, %v", v, ok)
	}
	if _, ok := L.Own("office", "radio.5g.width"); ok {
		t.Fatal("Own reported an inherited value")
	}
	if !L.IsLocked("example", "system.poll") || L.IsLocked("house", "system.poll") {
		t.Fatal("IsLocked wrong")
	}
}

func TestAncestryIgnoresBreaks(t *testing.T) {
	L := example(t).Locations
	must(t, L.BreakHierarchy("gate"))
	if got := L.Ancestry("gate-ap"); !reflect.DeepEqual(got, []NodeID{"example", "gate", "gate-ap"}) {
		t.Fatalf("Ancestry(gate-ap) = %v", got)
	}
	if got := L.Ancestry("nope"); got != nil {
		t.Fatalf("Ancestry(nope) = %v", got)
	}
}

func TestIsolatedFolderGivesNothingAndTakesNothing(t *testing.T) {
	o := example(t)
	L := o.Locations
	must(t, L.AddIsolated("landing", "Landing Zone", "example"))
	must(t, L.AddAP("new-ap", "NewAP", "landing"))

	cfg, err := o.ResolveAP("new-ap")
	must(t, err)
	if !cfg.Unassigned || len(cfg.Location) != 0 || len(cfg.Networks) != 0 || cfg.Services != nil {
		t.Fatalf("AP in Landing Zone resolved to %+v", cfg)
	}
	if _, ok := L.Resolve("new-ap", "system.poll"); ok {
		t.Fatal("a locked Org value reached an AP in Landing Zone")
	}
	for name, err := range map[string]error{
		"set on the folder":        L.Set("landing", "radio.5g.width", "40"),
		"set on an AP inside":      L.Set("new-ap", "radio.5g.width", "40"),
		"assign services inside":   o.AssignServices("new-ap", []NodeID{"household"}),
		"break it":                 L.BreakHierarchy("landing"),
		"folder inside":            L.AddFolder("sub", "Sub", "landing"),
		"move a folder into it":    moveErr(L, "office", "landing"),
		"move the isolated folder": moveErr(L, "landing", "house"),
	} {
		if !errors.Is(err, ErrIsolated) {
			t.Errorf("%s: got %v, want ErrIsolated", name, err)
		}
	}
}

func TestAdoptionMovesAnAPOutOfIsolation(t *testing.T) {
	o := example(t)
	L := o.Locations
	must(t, L.AddIsolated("landing", "Landing Zone", "example"))
	must(t, L.AddAP("new-ap", "NewAP", "landing"))
	if _, err := L.Move("new-ap", "house"); err != nil {
		t.Fatal(err)
	}
	cfg, err := o.ResolveAP("new-ap")
	must(t, err)
	if cfg.Unassigned || cfg.Location["radio.5g.width"].Value != "40" || len(cfg.Networks) == 0 {
		t.Fatalf("adopted AP resolved to %+v", cfg)
	}
	if _, err := L.Move("new-ap", "landing"); err != nil {
		t.Fatalf("returning an AP to Landing Zone: %v", err)
	}
	if cfg, _ := o.ResolveAP("new-ap"); !cfg.Unassigned {
		t.Fatal("AP returned to Landing Zone still gets config")
	}
}

func TestRemoveAP(t *testing.T) {
	o := example(t)
	L := o.Locations
	must(t, L.Set("pump-ap", "radio.5g.channel", "36"))
	removed, err := L.RemoveAP("pump-ap")
	must(t, err)
	if len(removed) != 1 || removed[0].Path != "radio.5g.channel" || removed[0].Value != "36" {
		t.Fatalf("removed = %+v", removed)
	}
	if _, ok := L.Node("pump-ap"); ok || len(L.Descendants("pump")) != 0 {
		t.Fatal("AP still in the tree")
	}
	for _, ap := range L.APs() {
		if ap == "pump-ap" {
			t.Fatal("AP still listed")
		}
	}
	// The same ID can be added again, and starts clean.
	must(t, L.AddAP("pump-ap", "ShedAP", "pump"))
	if _, ok := L.Own("pump-ap", "radio.5g.channel"); ok {
		t.Fatal("re-added AP kept its old value")
	}
	if _, err := L.RemoveAP("pump"); !errors.Is(err, ErrNotAnAP) {
		t.Errorf("removing a folder: %v", err)
	}
	if _, err := L.RemoveAP("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing a missing AP: %v", err)
	}
}

func moveErr(t *Tree, id, parent NodeID) error {
	_, err := t.Move(id, parent)
	return err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setAll(t *testing.T, tr *Tree, id NodeID, vals map[Path]Value) {
	t.Helper()
	for p, v := range vals {
		must(t, tr.Set(id, p, v))
	}
}

func want(t *testing.T, tr *Tree, id NodeID, p Path, w Resolved) {
	t.Helper()
	got, ok := tr.Resolve(id, p)
	if !ok {
		t.Fatalf("%s %s: not resolved", id, p)
	}
	if !reflect.DeepEqual(got, w) {
		t.Fatalf("%s %s = %+v, want %+v", id, p, got, w)
	}
}

func values(m map[Path]Resolved) map[Path]Value {
	out := map[Path]Value{}
	for p, r := range m {
		out[p] = r.Value
	}
	return out
}

// A node the tree does not have, as an AP since removed that a record
// kept elsewhere still names (0465): nothing resolves there, and asking is
// not a failure. The manager asked, of every AP a client had come online
// at in the hour, and fell over on one that had been removed.
func TestResolveAtANodeThatIsGone(t *testing.T) {
	L := example(t).Locations
	if _, err := L.RemoveAP("gate-ap"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []NodeID{"gate-ap", "never-there", ""} {
		if r, ok := L.Resolve(id, "radio.5g.width"); ok {
			t.Fatalf("%q resolves radio.5g.width to %v", id, r)
		}
		if r, ok := L.Resolve(id, "system.poll"); ok {
			t.Fatalf("%q resolves a locked field to %v", id, r)
		}
		if c := L.Chain(id); len(c) != 0 {
			t.Fatalf("%q inherits from %v", id, c)
		}
	}
	// What is there is read as before.
	want(t, L, "pump-ap", "radio.5g.width", Resolved{"80", "example", OriginInherited})
	want(t, L, "pump-ap", "system.poll", Resolved{"60", "example", OriginLocked})
}
