package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

func fleetRead(t *testing.T, f *fixture, who, query string, into any) {
	t.Helper()
	code, b := f.do("GET", "/v1/summary?node=example&of="+query, who, nil)
	if code != 200 || b["warning"] != nil {
		t.Fatalf("%s: %d %v", query, code, b)
	}
	data, err := json.Marshal(b)
	must(t, err)
	for _, private := range []string{passphrase, "password", "fingerprint", "private client", "private process", "private key", "vendor_class", "neighbor_list", "unseen AP", "hidden SSID"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("%s leaked %q", query, private)
		}
	}
	must(t, json.Unmarshal(data, into))
}

func fleetReport(t *testing.T, f *fixture, id hierarchy.NodeID, raw string) {
	t.Helper()
	must(t, f.conds.Seen(id, "192.0.2.1"))
	must(t, f.conds.RecordState(id, 1, []byte(raw)))
}

func TestFleetScope(t *testing.T) {
	f := newFixture(t)
	for _, op := range []change.Op{
		{Kind: change.AddAP, Tree: change.Locations, Node: "hidden", Name: "unseen AP", Parent: "house"},
		{Kind: change.GrantRole, Account: "tenant", Tree: change.Locations, Node: "office", Role: "viewer"},
	} {
		_, err := f.log.Commit("griff", "fixture", op)
		must(t, err)
	}
	fleetReport(t, f, "hidden", `{"clients":[{"mac":"02:00:00:00:00:02","ssid":"hidden SSID","band":"2g"}],"others":[{"ssid":"hidden SSID"}],"vxlan":{"tunnels":[{"vni":9,"up":false}]},"steer":{"running":false}}`)
	var a overviewAnswer
	var n networkAnswer
	fleetRead(t, f, "tenant", "aps&band=5g", &a)
	fleetRead(t, f, "tenant", "networks", &n)
	if a.Coverage.Total != 1 || a.Coverage.Unheard != 1 || a.Counts.Clients != nil || len(a.Rows) != 1 || a.Rows[0].Clients != nil {
		t.Fatal(a)
	}
	if n.Coverage.Total != 1 || n.Counts.Clients != nil || n.Counts.Stopped != 0 || len(n.Paths) != 0 || len(n.Rows) != 1 || n.Rows[0].Configured != 1 || n.Rows[0].Clients != nil || n.Rows[0].Active != nil {
		t.Fatal(n)
	}
	for _, view := range []string{"aps", "networks"} {
		for _, node := range []string{"hidden", "unknown"} {
			code, body := f.do("GET", "/v1/summary?node="+node+"&of="+view, "tenant", nil)
			if code != 200 || body["coverage"].(map[string]any)["total"] != 0.0 || len(body["rows"].([]any)) != 0 {
				t.Fatalf("%s %d %v", view, code, body)
			}
		}
	}
	summaryReport(t, f, "office-ap")
	n = networkAnswer{}
	fleetRead(t, f, "tenant", "networks", &n)
	if *n.Counts.Clients != 0 || *n.Rows[0].Clients != 0 || n.Coverage.Heard != 1 {
		t.Fatal(n)
	}
	*f.skew = -time.Hour
	fleetReport(t, f, "office-ap", `{"others":[{"ssid":"hidden SSID"}],"steer":{"running":false}}`)
	n = networkAnswer{}
	fleetRead(t, f, "tenant", "networks", &n)
	if n.Coverage.Unheard != 1 || n.Counts.Clients != nil || len(n.Reports) > 0 {
		t.Fatal(n)
	}
	*f.skew = 0
	fleetReport(t, f, "office-ap", "{")
	n = networkAnswer{}
	fleetRead(t, f, "tenant", "networks", &n)
	if n.Coverage.Failed != 1 || n.Counts.Clients != nil {
		t.Fatal(n)
	}
}

func TestAPSummary(t *testing.T) {
	f := newFixture(t)
	_, err := f.log.Commit("griff", "fixture", change.Op{Kind: change.AddAP, Tree: change.Locations, Node: "east", Name: "East Wing", Parent: "house"})
	must(t, err)
	fleetReport(t, f, "office-ap", `{"health":{"cpu":41,"top_mem":[{"name":"private process"}]},"ports":[{"name":"lan1"},{"name":"eth0","uplink":true,"carrier":true,"speed":"1000F"}],"scan_radio":{"state":"idle","networks":3},"rrm":{"apc":[{"radio":"radio1","power":19,"private":"private client"}]},"radios":[{"radio":"radio1","band":"5g","channel":36,"txpower":0,"clients":1},{"radio":"radio2","band":"5g","channel":0},{"radio":"radio3","band":"6g","channel":149}],"clients":[{"mac":"02:00:00:00:00:01","band":"5g","signal":-85,"host":"private client","vendor_class":"fingerprint"},{"mac":"02:00:00:00:00:02","band":"2g"}]}`)
	fleetReport(t, f, "east", `{"radios":[{"radio":"r","band":"2g","channel":6}],"clients":[{"mac":"02:00:00:00:00:01","inactive_ms":120000,"band":"2g"}]}`)
	dbm := -87
	must(t, f.conds.RecordMinutes([]conditions.RadioMinute{{AP: "office-ap", At: time.Now().Add(-time.Minute), Radio: "radio1", Band: "5g", Noise: &dbm}}, nil))
	const q = "aps&band=5g&limit=1&sort=clients&dir=desc"
	var a overviewAnswer
	fleetRead(t, f, "griff", q, &a)
	if *a.Matching != 2 || a.Next != 1 || len(a.Rows) != 1 || *a.Counts.Clients != 2 || a.Noise.Thermal != noiseThermal || a.Air != nil {
		t.Fatal(a)
	}
	r := a.Rows[0]
	if r.ID != "office-ap" || *r.Clients != 2 || len(r.Radios) != 1 || r.Radios[0].Floor.DBm != dbm || *r.Radios[0].Power != 0 || r.Detail.RadioClients["radio1"] != 1 || len(r.Detail.Ports) != 1 || r.Detail.Ports[0].Name != "eth0" || *r.Detail.Health.CPU != 41 || *r.Detail.Scan.Networks != 3 {
		t.Fatal(r)
	}
	for _, extra := range []string{"&cursor=1", "&q=EAST"} {
		a = overviewAnswer{}
		fleetRead(t, f, "griff", q+extra, &a)
		if a.Next != 0 || a.Rows[0].ID != "east" || *a.Rows[0].Clients != 0 || len(a.Rows[0].Radios) != 0 || *a.Counts.Clients != 2 {
			t.Fatal(a)
		}
	}
	a = overviewAnswer{}
	fleetRead(t, f, "griff", "aps&sort=reported&q=nothing", &a)
	if *a.Matching != 0 || len(a.Rows) != 0 || a.Coverage.Total != 2 {
		t.Fatal(a)
	}
}

func TestNetworkSummary(t *testing.T) {
	f := newFixture(t)
	_, err := f.log.Commit("griff", "fixture", change.Op{Kind: change.AddAP, Tree: change.Locations, Node: "east", Name: "East", Parent: "house"})
	must(t, err)
	fleetReport(t, f, "east", `{"clients":[{"mac":"02:00:00:00:00:01","network":"sweet","ssid":"Home Wi-Fi","band":"5g","host":"private client","vendor_class":"fingerprint"}],"transports":{"sweet":{"primary":"up","active":"primary"}},"vlan_probes":[{"vlan":20,"probe":{"lease":{"address":"192.0.2.1"}}}],"vxlan":{"tunnels":[{"vni":44,"up":true,"probe":{"verdict":"up","underlay":true}}]},"others":[{"ssid":"Other"},{"ssid":"Other"}],"steer":{"running":false}}`)
	fleetReport(t, f, "office-ap", `{"clients":[{"mac":"02:00:00:00:00:01","network":"sweet","ssid":"Home Wi-Fi","band":"5g","inactive_ms":90000},{"mac":"02:00:00:00:00:02","network":"sweet","ssid":"Other","band":"6g"}],"vxlan":{"tunnels":[{"vni":44,"up":false,"from_shared":["br1"],"probe":{"verdict":"down","underlay":false}}]},"radius":[{"network":"sweet","verdict":"silent"}],"dhcp":{"sweet":{"answered":3}},"others":[{"ssid":"Other"}],"steer":{"running":true,"networks":[{"network":"sweet","hold":true}]},"iot_radio":{"enabled":true,"thread":{"enabled":true,"network_name":"mesh","neighbor_list":[{}]}}}`)
	var n networkAnswer
	fleetRead(t, f, "griff", "networks&sort=configured&dir=desc&limit=1&hours=168", &n)
	if n.Counts.Networks != 2 || n.Counts.Matching != 2 || *n.Counts.Clients != 2 || n.Next != 1 || n.Until.Sub(n.Since) != 168*time.Hour || len(n.Rows) != 1 {
		t.Fatal(n)
	}
	row := n.Rows[0]
	if row.SSID != "Home Wi-Fi" || row.Configured != 2 || *row.Clients != 1 || *row.Active != 1 || row.Band["5g"] != 1 {
		t.Fatal(row)
	}
	if n.Own["Other"] != 2 || n.Counts.Stopped != 1 || n.Counts.Details != 2 || n.DetailNext != 1 || len(n.Reports) != 1 || n.Steering["sweet"][0] != "hold" {
		t.Fatal(n)
	}
	d := n.Reports[0]
	if d.ID != "east" || d.Networks["sweet"].SSID != "Home Wi-Fi" || d.Networks["sweet"].Transport["primary"].VLAN != 20.0 || d.Leases["vlan20"].Address != "192.0.2.1" {
		t.Fatal(d)
	}
	p := n.Paths[44]
	if p.Start != "bad" || p.VNI != "bad" || p.Far != "bad" || p.From != "warn" || p.Reach != "ok" {
		t.Fatal(p)
	}
	n = networkAnswer{}
	fleetRead(t, f, "griff", "networks&sort=configured&dir=desc&cursor=1&detail=1&limit=1", &n)
	if n.Next != 0 || n.DetailNext != 0 || n.Rows[0].SSID != "Other" || n.Rows[0].Band["6g"] != 1 || n.Reports[0].ID != "office-ap" || n.Reports[0].IoT.Thread.NetworkName != "mesh" || len(n.Reports[0].Radius) != 1 || n.Reports[0].DHCP["sweet"].Answered != 3 {
		t.Fatal(n)
	}
	n = networkAnswer{}
	fleetRead(t, f, "griff", "networks&q=otHer&cursor=999", &n)
	if n.Counts.Matching != 1 || n.Counts.Networks != 2 || n.Offset != 0 || n.Rows[0].SSID != "Other" {
		t.Fatal(n)
	}
}

func TestNetworkSummaryBeyondFirstPage(t *testing.T) {
	f := newFixture(t)
	// The made-up SSIDs sort before the fixture's own, whatever it is
	// called: the public copy names it otherwise (0326).
	var clients []wifiClient
	for i := 0; i < 241; i++ {
		clients = append(clients, wifiClient{MAC: fmt.Sprintf("02:00:00:00:00:%02x", i), SSID: fmt.Sprintf("a-ssid-%03d", i), Band: "5g"})
	}
	summaryReport(t, f, "office-ap", clients...)
	var n networkAnswer
	fleetRead(t, f, "griff", "networks&sort=ssid&limit=200&cursor=200", &n)
	if n.Counts.Networks != 242 || len(n.Rows) != 42 || n.Next != 0 || n.Rows[0].SSID != "a-ssid-200" || n.Rows[40].SSID != "a-ssid-240" || n.Rows[41].SSID != "Home Wi-Fi" {
		t.Fatal(n.Counts, len(n.Rows))
	}
	n = networkAnswer{}
	fleetRead(t, f, "griff", "networks&q=ssid-240", &n)
	if len(n.Rows) != 1 || *n.Counts.Clients != 241 || n.Counts.Matching != 1 {
		t.Fatal(n.Counts)
	}
}

func TestFleetRequest(t *testing.T) {
	f := newFixture(t)
	for _, kind := range []string{"aps", "networks"} {
		path := "/v1/summary?of=" + kind
		if code, _ := f.do("GET", path, "griff", nil); code != 400 {
			t.Fatal(code)
		}
		path += "&node=example"
		if code, _ := f.do("GET", path, "", nil); code != 401 {
			t.Fatal(code)
		}
		invalid := []string{"&limit=201", "&limit=-1", "&cursor=-1", "&offset=10", "&sort=bogus", "&hours=0", "&since=today", "&band=7g", "&dir=down", "&q=" + strings.Repeat("s", 65)}
		if kind == "networks" {
			invalid = append(invalid, "&detail=-1", "&hours=721")
		}
		for _, extra := range invalid {
			if code, _ := f.do("GET", path+extra, "griff", nil); code != 400 {
				t.Errorf("%s %s: %d", kind, extra, code)
			}
		}
	}
}
