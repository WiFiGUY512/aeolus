package api

import (
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

func TestDHCPAcrossDiagnosticPages(t *testing.T) {
	f := newFixture(t)
	for _, op := range []change.Op{
		{Kind: change.AddAP, Tree: change.Locations, Node: "z", Name: "Zed", Parent: "house"},
		{Kind: change.GrantRole, Account: "tenant", Tree: change.Locations, Node: "office", Role: "viewer"},
	} {
		_, err := f.log.Commit("griff", "test", op)
		must(t, err)
	}
	// The healthy AP sorts first on the normal diagnostics page.
	fleetReport(t, f, "office-ap", `{"dhcp":{"sweet":{"servers":[{"id":"192.0.2.1"},{"id":"192.0.2.2"}],"answered":4,"without":[{"mac":"02:00:00:00:00:01"},{"mac":"02:00:00:00:00:02","address":"192.0.2.50"}]}}}`)
	fleetReport(t, f, "z", `{"dhcp":{"sweet":{"servers":[{"id":"192.0.2.1"}],"unanswered":2,"duplicates":[{"servers":["192.0.2.1","192.0.2.2"]}],"unanswered_clients":["02:00:00:00:00:03"]}}}`)
	const q = "networks&limit=1"
	var all networkAnswer
	fleetRead(t, f, "griff", q+"&q=nomatch", &all)
	if len(all.Rows) != 0 || len(all.Reports) != 1 || all.Reports[0].ID != "office-ap" || len(all.DHCP) != 1 {
		t.Fatal(all)
	}
	n := all.DHCP[0]
	if n.Network != "sweet" || n.SSID != "Home Wi-Fi" || n.APs != 2 || n.Answered != 4 || n.Unanswered != 2 || n.Silent != 1 || n.Conflicts != 1 || len(n.Servers) != 2 {
		t.Fatal(n)
	}
	const details = q + "&dhcpNetwork=sweet&dhcpSSID=Home+Wi-Fi"
	var p dhcpPage
	fleetRead(t, f, "griff", details, &p)
	if p.Total != 2 || p.Next != 1 || len(p.Rows) != 1 || p.Rows[0].ID != "z" || len(p.Rows[0].UnansweredClients) != 1 || len(p.Rows[0].Duplicates) != 1 {
		t.Fatal(p)
	}
	p = dhcpPage{}
	fleetRead(t, f, "griff", details+"&cursor=1", &p)
	if p.Offset != 1 || p.Next != 0 || p.Rows[0].ID != "office-ap" || len(p.Rows[0].Without) != 2 || p.Rows[0].Without[0].Address != nil || p.Rows[0].Without[1].Address == nil {
		t.Fatal(p)
	}
	var scoped networkAnswer
	fleetRead(t, f, "tenant", q, &scoped)
	if len(scoped.DHCP) != 1 || scoped.DHCP[0].APs != 1 || scoped.DHCP[0].Unanswered != 0 || scoped.DHCP[0].Conflicts != 0 {
		t.Fatal(scoped)
	}
	p = dhcpPage{}
	fleetRead(t, f, "tenant", details, &p)
	if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].ID != "office-ap" {
		t.Fatal(p)
	}
	p = dhcpPage{}
	fleetRead(t, f, "griff", q+"&dhcpNetwork=sweet&dhcpSSID=Elsewhere", &p)
	if p.Total != 0 || len(p.Rows) != 0 {
		t.Fatal(p)
	}
	for _, bad := range []string{"&dhcpNetwork=sweet", "&dhcpSSID=Office", "&dhcpNetwork=.&dhcpSSID=Office"} {
		if code, _ := f.do("GET", "/v1/summary?node=example&of="+q+bad, "griff", nil); code != 400 {
			t.Fatal(code, bad)
		}
	}
}

func TestDHCPGroups(t *testing.T) {
	r := dhcpRead{nets: map[networkKey]*dhcpNetwork{}, servers: map[networkKey]map[string]bool{}}
	for _, k := range []networkKey{{"a", "Shared"}, {"b", "Shared"}, {"a", "Other"}} {
		ap := networkDetail{networkObservations: networkObservations{DHCP: map[string]dhcpState{k.Network: {
			Answered: 3, Unanswered: 1, Duplicates: []dhcpDuplicate{{Servers: []string{"192.0.2.1", "192.0.2.1"}}},
		}}}}
		nets := map[string]hierarchy.Network{k.Network: {Fields: map[string]hierarchy.Resolved{"ssid": {Value: k.SSID}}}}
		r.add(&ap, nets)
	}
	if len(r.summary()) != 3 {
		t.Fatal(r.nets)
	}
	for _, n := range r.summary() {
		if n.Silent != 0 || n.Conflicts != 0 || n.Unanswered != 1 || n.APs != 1 {
			t.Fatal(n)
		}
	}
}
