package api

import (
	"fmt"
	"testing"
	"time"
)

// The hosts on an AP's own ports (0378): what its report lists is kept and
// listed, those there now first; a host it lists no more is no longer
// there, an AP that reports no more has none there, and an agent that says
// nothing of them changes nothing. A host is named as a client is, by who
// may on its AP; and it is said where its MAC is another AP's, or a Wi-Fi
// client's.
func TestWiredHosts(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const camera, desk, phone = "02:00:00:00:00:41", "02:00:00:00:00:42", "02:00:00:00:00:43"
	host := func(port, mac string, vlan, ago int) map[string]any {
		return map[string]any{"port": port, "mac": mac, "vlan": vlan, "ago": ago}
	}
	state := func(body map[string]any) map[string]any {
		t.Helper()
		body["version"], body["uptime"] = version, 60
		code, _, b := f.apDo("POST", "/v1/ap/state", token, body, nil)
		if code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
		return b
	}
	list := func(who, query string) (int, map[string]any, []map[string]any) {
		t.Helper()
		code, b := f.do("GET", "/v1/wired"+query, who, nil)
		var hosts []map[string]any
		if l, ok := b["hosts"].([]any); ok {
			for _, h := range l {
				hosts = append(hosts, h.(map[string]any))
			}
		}
		return code, b, hosts
	}

	// Nothing yet.
	if code, b, hosts := list("griff", ""); code != 200 || len(hosts) != 0 || b["total"] != float64(0) {
		t.Fatalf("before any report: %d %v", code, b)
	}

	// Two hosts, and one the manager cannot read: left out, the rest kept.
	b := state(map[string]any{"wired": []any{host("lan3", desk, 1, 120), host("lan2", camera, 30, 5), host("LAN 2", "02:00:00:00:00:44", 30, 0)}})
	if lo, _ := b["left_out"].([]any); len(lo) != 1 || lo[0].(map[string]any)["field"] != "wired" || lo[0].(map[string]any)["dropped"] != float64(1) {
		t.Fatalf("left_out = %v", b["left_out"])
	}
	code, b, hosts := list("griff", "")
	if code != 200 || len(hosts) != 2 || b["total"] != float64(2) || b["here"] != float64(2) {
		t.Fatalf("listed: %d %v", code, b)
	}
	// The latest heard first.
	if h := hosts[0]; h["mac"] != camera || h["port"] != "lan2" || h["vlan"] != float64(30) || h["on"] != true || h["ap"] != ap || h["ap_name"] == "" || h["private"] != true {
		t.Errorf("the camera: %v", h)
	}
	if h := hosts[1]; h["mac"] != desk || h["port"] != "lan3" || h["on"] != true {
		t.Errorf("the desk: %v", h)
	}
	// Heard when its report says: two minutes before it came.
	first, _ := time.Parse(time.RFC3339Nano, hosts[1]["last_seen"].(string))
	if d := f.now().Sub(first); d < 119*time.Second || d > 130*time.Second {
		t.Errorf("the desk was heard %v ago, not two minutes", d)
	}
	// Below a folder its AP is not in, none; below its own, both.
	if _, _, hosts := list("griff", "?under=landing-zone"); len(hosts) != 0 {
		t.Errorf("under another folder: %v", hosts)
	}
	if _, _, hosts := list("griff", "?under=office"); len(hosts) != 2 {
		t.Errorf("under its folder: %v", hosts)
	}
	// Who may view no AP sees none.
	if code, _, hosts := list("tenant", ""); code != 200 || len(hosts) != 0 {
		t.Errorf("a viewer of services alone: %d %v", code, hosts)
	}

	// Named as a client is, though it was never on Wi-Fi; found by its
	// name, by part of its MAC, and by its port.
	name := func(who, mac, as string) int {
		code, _ := f.do("PUT", "/v1/clients/"+mac+"/name", who, map[string]any{"name": as})
		return code
	}
	if code := name("tenant", camera, "Mine"); code != 404 {
		t.Errorf("named by one who cannot see it: %d", code)
	}
	if code := name("griff", "02:00:00:00:00:4f", "No one"); code != 404 {
		t.Errorf("a MAC never seen named: %d", code)
	}
	if code := name("claude", camera, "Door camera"); code != 200 {
		t.Fatalf("naming a wired host: %d", code)
	}
	// The names the page reads have it, as a Wi-Fi client's.
	if _, names := f.do("GET", "/v1/client-names", "griff", nil); names["names"].(map[string]any)[camera] != "Door camera" {
		t.Errorf("names = %v", names["names"])
	}
	for _, q := range []string{"?q=DOOR", "?q=00:41", "?q=lan2"} {
		if _, _, hosts := list("griff", q); len(hosts) != 1 || hosts[0]["mac"] != camera || hosts[0]["name"] != "Door camera" {
			t.Errorf("%s found %v", q, hosts)
		}
	}

	// The camera moves to lan3, the desk is unplugged: one there, one not,
	// and the one there first.
	state(map[string]any{"wired": []any{host("lan3", camera, 30, 0)}})
	_, b, hosts = list("griff", "")
	if len(hosts) != 2 || b["here"] != float64(1) || hosts[0]["mac"] != camera || hosts[0]["port"] != "lan3" || hosts[0]["on"] != true ||
		hosts[1]["mac"] != desk || hosts[1]["on"] != false || hosts[1]["here"] != false || hosts[1]["port"] != "lan3" {
		t.Fatalf("after the move: %v", hosts)
	}

	// An agent that says nothing of its ports' hosts changes nothing.
	state(map[string]any{})
	if _, b, hosts := list("griff", ""); b["here"] != float64(1) || hosts[0]["on"] != true {
		t.Errorf("after a report without the list: %v", hosts)
	}

	// The same MAC on Wi-Fi, in the same report: it is said to be.
	state(map[string]any{
		"wired": []any{host("lan3", camera, 30, 0), host("lan2", phone, 1, 3)},
		"clients": []any{map[string]any{"mac": phone, "host": "a-phone", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -60, "signal_avg": -60,
			"tx_rate": 400, "rx_rate": 300, "connected": 60, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1}},
	})
	_, _, hosts = list("griff", "?q=00:43")
	if len(hosts) != 1 || hosts[0]["wifi_on"] == nil || hosts[0]["host"] != "a-phone" || hosts[0]["wifi_ap"] != nil {
		t.Errorf("a host that is on Wi-Fi too: %v", hosts)
	}

	// Another of the APs plugged into this one's port is said to be one:
	// an address made from the AP's own, as its ports' and radios' are.
	f.enrollAt("second", "02:00:00:00:77:50", "office", nil, nil)
	state(map[string]any{"wired": []any{host("lan2", "02:00:00:00:77:51", 1, 0)}})
	_, _, hosts = list("griff", "?q=77:51")
	if len(hosts) != 1 || hosts[0]["is_ap"] != "second" {
		t.Errorf("an AP on a port: %v", hosts)
	}

	// The list said empty: none is there.
	state(map[string]any{"wired": []any{}})
	if _, b, hosts := list("griff", ""); b["here"] != float64(0) || b["total"] != float64(4) || hosts[0]["on"] != false {
		t.Errorf("after an empty list: %v %v", b["here"], hosts)
	}

	// An AP that reports no more has none there, whatever it last listed.
	state(map[string]any{"wired": []any{host("lan3", camera, 30, 0)}})
	if _, _, hosts := list("griff", ""); hosts[0]["mac"] != camera || hosts[0]["on"] != true {
		t.Fatalf("back on: %v", hosts[0])
	}
	*f.skew += 20 * time.Minute
	if _, b, hosts := list("griff", ""); hosts[0]["mac"] != camera || hosts[0]["on"] != false || hosts[0]["here"] != true || b["here"] != float64(1) {
		t.Errorf("its AP silent for 20 minutes: %v", hosts[0])
	}
	*f.skew -= 20 * time.Minute

	// An agent that took a tunnel in its bridge for a port (v0.346.0) said
	// what the tunnel had learned as a host on it. One that knows better
	// says its ports without it: what was kept of it goes, and a host said
	// on what is none of the ports the report names is left out.
	port := func(name string, uplink bool) map[string]any {
		return map[string]any{"name": name, "up": true, "carrier": true, "speed": "1000F", "uplink": uplink}
	}
	state(map[string]any{"wired": []any{host("lan3", camera, 30, 0), host("aeolus_b9003", "02:00:00:00:00:45", 1, 0)}})
	if _, _, hosts := list("griff", "?q=aeolus_b9003"); len(hosts) != 1 {
		t.Fatalf("a tunnel's far end taken as a host: %v", hosts)
	}
	state(map[string]any{"ports": []any{port("lan1", true), port("lan2", false), port("lan3", false)},
		"wired": []any{host("lan3", camera, 30, 0), host("aeolus_b9003", "02:00:00:00:00:46", 1, 0)}})
	if _, _, hosts := list("griff", "?q=aeolus_b9003"); len(hosts) != 0 {
		t.Errorf("kept of a port the AP no longer has: %v", hosts)
	}
	if _, _, hosts := list("griff", "?q=00:46"); len(hosts) != 0 {
		t.Errorf("a host on no port of the report: %v", hosts)
	}
	if _, _, hosts := list("griff", ""); hosts[0]["mac"] != camera || hosts[0]["on"] != true {
		t.Errorf("the camera after: %v", hosts[0])
	}

	// The whole of a report is still held to: too many, and it is refused.
	var many []any
	for i := 0; i <= wiredMost; i++ {
		many = append(many, host("lan2", fmt.Sprintf("02:00:00:01:%02x:%02x", i/256, i%256), 1, 0))
	}
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "wired": many}, nil); code != 400 {
		t.Errorf("more hosts than a report may list: %d %v", code, b)
	}
	for _, q := range []string{"?limit=0", "?limit=501", "?offset=-1", "?limit=x"} {
		if code, _, _ := list("griff", q); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}
	// A page of them.
	if _, b, hosts := list("griff", "?limit=1&offset=1"); len(hosts) != 1 || b["total"] != float64(4) {
		t.Errorf("a page: %v", hosts)
	}
}

// What a host on a port must be to be taken (0378).
func TestWiredHostCheck(t *testing.T) {
	good := wiredHost{Port: "lan2", MAC: "02:00:00:00:00:41", VLAN: 30, Ago: 5}
	if err := good.check(); err != nil {
		t.Fatalf("a good host: %v", err)
	}
	for name, h := range map[string]wiredHost{
		"no port":          {MAC: good.MAC},
		"a port in caps":   {Port: "LAN2", MAC: good.MAC},
		"a MAC in caps":    {Port: "lan2", MAC: "02:00:00:00:00:4F"},
		"no MAC":           {Port: "lan2"},
		"a VLAN below 0":   {Port: "lan2", MAC: good.MAC, VLAN: -1},
		"a VLAN past 4094": {Port: "lan2", MAC: good.MAC, VLAN: 4095},
		"heard to come":    {Port: "lan2", MAC: good.MAC, Ago: -1},
		"heard days ago":   {Port: "lan2", MAC: good.MAC, Ago: wiredAgoMost + 1},
	} {
		if h.check() == nil {
			t.Errorf("%s: taken", name)
		}
	}
	// Two alike in one report are one, the first.
	st := stateReport{Wired: []wiredHost{good, {Port: "lan3", MAC: good.MAC, VLAN: 30, Ago: 9}, {Port: "lan3", MAC: good.MAC, VLAN: 31}}}
	if seen := st.wiredSeen(); len(seen) != 2 || seen[0].Port != "lan2" || seen[0].Ago != 5*time.Second || seen[1].VLAN != 31 {
		t.Errorf("seen = %+v", seen)
	}
}
