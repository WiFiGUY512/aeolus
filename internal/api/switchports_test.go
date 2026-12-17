package api

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/eapi"
)

// The switches' ports are listed with their part in the APs' way out, a
// port's minutes are charted, and what is wrong on a port that matters is
// an alert of the node the switches are set at (0357).
func TestSwitchesListedAndAlerted(t *testing.T) {
	const pass = "Read-Only.Pass1"
	f := newFixture(t)
	ap, token, version := f.adopted()
	ctx := context.Background()
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60,
		"uplink_neighbor": map[string]any{"system": "sw1.example.com", "port": "Ethernet1", "port_kind": "interface name", "ago": 10}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{
		"system.switches.addresses": []any{"sw1.example.com", "sw2.example.com"}, "system.switches.user": "aeolus", "system.switches.password": pass}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	up := func(name string, speed int, desc string) eapi.Port {
		return eapi.Port{Name: name, Description: desc, Up: true, Speed: speed, Full: true}
	}
	f.api.switches.read = func(_ context.Context, host string, _ switchHow) (*eapi.Switch, error) {
		if host == "sw2.example.com" {
			return &eapi.Switch{Address: host, Hostname: "sw2", FQDN: host, At: time.Now(), Ports: []eapi.Port{up("Ethernet5", 10000, "")}}, nil
		}
		return &eapi.Switch{Address: host, Hostname: "sw1", FQDN: host, Model: "A switch", At: time.Now(),
			Ports:     []eapi.Port{up("Ethernet1", 2500, "an AP"), {Name: "Ethernet2"}, up("Ethernet10", 10000, "core"), up("Ethernet11", 10000, ""), up("Ethernet12", 1000, "")},
			Neighbors: []eapi.Neighbor{{Port: "Ethernet10", Device: "core.example.com"}, {Port: "Ethernet11", Device: "sw2.example.com"}, {Port: "Ethernet12", Device: "nas"}},
			Default:   []eapi.NextHop{{Address: "10.0.0.1", Interface: "Vlan2"}},
			ARP:       []eapi.ARP{{Address: "10.0.0.1", MAC: "02:00:00:00:00:01", Interface: "Vlan2", Port: "Ethernet10"}}}, nil
	}
	f.api.readSwitchPorts(ctx)

	// Four minutes: the way out at 80% out and discarding, the AP's port
	// with errors, and a port that matters to no AP with more of both.
	base := time.Now().Add(-6 * time.Minute).Truncate(time.Minute)
	fl := func(v float64) *float64 { return &v }
	var ms []conditions.SwitchMinute
	for i := 0; i < 4; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		m := func(port string, speed int, rx, tx float64, errs, drops int64) conditions.SwitchMinute {
			full := true
			return conditions.SwitchMinute{Device: "sw1.example.com", At: at, Port: port, Up: true, Speed: &speed, Full: &full, Secs: 60, Rx: fl(rx), Tx: fl(tx), Errors: errs, TxDrops: drops}
		}
		ms = append(ms, m("Ethernet10", 10000, 100+float64(i), 8000+float64(i), 0, 50), m("Ethernet1", 2500, 5, 6, 5, 0), m("Ethernet12", 1000, 990, 990, 100, 1000))
	}
	if err := f.conds.RecordSwitchMinutes(ms); err != nil {
		t.Fatal(err)
	}

	code, got := f.do("GET", "/v1/switches?under=office", "griff", nil)
	if code != 200 || len(got["switches"].([]any)) != 2 || got["hours"] != float64(1) {
		t.Fatalf("switches: %d %v", code, got)
	}
	one := got["switches"].([]any)[0].(map[string]any)
	if one["address"] != "sw1.example.com" || one["name"] != "sw1" || one["node"] != "office" || one["model"] != "A switch" || one["error"] != nil || one["at"] == nil {
		t.Errorf("sw1 = %v", one)
	}
	var said []string
	ports := map[string]map[string]any{}
	for _, p := range one["ports"].([]any) {
		p := p.(map[string]any)
		ports[p["port"].(string)] = p
		role, _ := p["role"].(string)
		peer, _ := p["peer"].(string)
		if role == "ap" {
			peer = "the AP"
		}
		said = append(said, p["port"].(string)+"="+role+":"+peer)
	}
	// Those that matter first: the AP's, the way out, the link to the other
	// switch; then the rest. The port with no link and no minute is not
	// listed.
	if got, want := strings.Join(said, " "), "Ethernet1=ap:the AP Ethernet10=gateway:core.example.com Ethernet11=switch:sw2 Ethernet12=:nas"; got != want {
		t.Errorf("ports = %s, want %s", got, want)
	}
	if p := ports["Ethernet1"]; p["ap"] != ap || p["description"] != "an AP" || p["errors"] != float64(20) || p["speed"] != float64(2500) {
		t.Errorf("Ethernet1 = %v", p)
	}
	if p := ports["Ethernet10"]; p["tx_most"] != float64(8003) || p["rx_most"] != float64(103) || p["tx"] != float64(8003) || p["tx_drops"] != float64(200) || p["minutes"] != float64(4) || p["lost"] != float64(0) || p["up"] != true {
		t.Errorf("Ethernet10 = %v", p)
	}
	if p := ports["Ethernet11"]; p["minutes"] != float64(0) || p["rx"] != nil {
		t.Errorf("Ethernet11 = %v", p)
	}

	// One port's chart.
	code, got = f.do("GET", "/v1/switches/port?switch=sw1.example.com&port=Ethernet10&hours=1", "griff", nil)
	if pts, _ := got["points"].([]any); code != 200 || len(pts) != 4 || pts[0].(map[string]any)["tx"] != float64(8000) || pts[3].(map[string]any)["tx_drops"] != float64(50) || got["port"] != "Ethernet10" {
		t.Errorf("chart: %d %v", code, got)
	}
	for _, q := range []string{"switch=sw9.example.com&port=Ethernet10", "switch=sw1.example.com", "port=Ethernet1"} {
		if code, _ := f.do("GET", "/v1/switches/port?"+q, "griff", nil); code != 404 && code != 400 {
			t.Errorf("chart of %s: %d", q, code)
		}
	}

	// The alerts: the office's, named by the switch; of the ports that
	// matter alone.
	keys := func(who, under string) string {
		t.Helper()
		code, got := f.do("GET", "/v1/alerts?under="+under, who, nil)
		if code != 200 {
			t.Fatalf("alerts: %d %v", code, got)
		}
		var out []string
		for _, a := range got["alerts"].([]any) {
			a := a.(map[string]any)
			if k := a["key"].(string); strings.HasPrefix(k, "switch-") {
				if a["ap"] != "office" || (a["name"] != "sw1" && a["name"] != "sw2.example.com") {
					t.Errorf("%s is of %v, named %v", k, a["ap"], a["name"])
				}
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	want := "switch-port-drops:sw1.example.com/Ethernet10 switch-port-errors:sw1.example.com/Ethernet1 switch-port-full:sw1.example.com/Ethernet10"
	if got := keys("griff", "office"); got != want {
		t.Errorf("alerts = %s, want %s", got, want)
	}
	if got := keys("griff", ""); got != want {
		t.Errorf("alerts of all = %s", got)
	}
	// Not an AP's own, nor anyone's who may view none of the APs.
	if got := keys("griff", ap); got != "" {
		t.Errorf("alerts under the AP = %s", got)
	}
	if got := keys("tenant", ""); got != "" {
		t.Errorf("a tenant's alerts = %s", got)
	}
	if code, got := f.do("GET", "/v1/switches", "tenant", nil); code != 200 || len(got["switches"].([]any)) != 0 {
		t.Errorf("a tenant's switches: %d %v", code, got)
	}
	if code, _ := f.do("GET", "/v1/switches/port?switch=sw1.example.com&port=Ethernet10", "tenant", nil); code != 404 {
		t.Errorf("a tenant's chart: %d", code)
	}

	// A switch that was never read, and has not been for six minutes, is
	// said by its address, with why.
	f.api.switches.Lock()
	f.api.switches.seen["sw2.example.com"].sw = nil
	f.api.switches.seen["sw2.example.com"].err = "sw2.example.com refuses the user or password"
	f.api.switches.seen["sw2.example.com"].failing = time.Now().Add(-6 * time.Minute)
	f.api.switches.Unlock()
	if got := keys("griff", "office"); !strings.Contains(got, "switch-unread:sw2.example.com") {
		t.Errorf("alerts with one unread = %s", got)
	}
	_, got = f.do("GET", "/v1/switches?under=office", "griff", nil)
	if two := got["switches"].([]any)[1].(map[string]any); two["error"] != "sw2.example.com refuses the user or password" || two["failing_since"] == nil || two["name"] != "sw2.example.com" {
		t.Errorf("sw2 = %v", two)
	}
}
