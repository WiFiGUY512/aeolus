package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// An AP's Thread and Zigbee radio as the agent writes it (0379,
// agent/test/iotradio.out): attached to a Thread network as its leader,
// with a neighbour, and lent to Home Assistant by both doors.
const iotRadioAttached = `{
	"chip": "EFR32MG24", "enabled": true,
	"firmware": {"mode": "multiprotocol", "version": "SL-OPENTHREAD/2.4.6.0_GitHub-bdb394eb3; EFR32; Nov 14 2026 11:08:34"},
	"services": {
		"cpcd": {"up": true, "since": 1794710468, "link": true, "version": "4.4.6.0"},
		"hci_bridge": {"up": true, "since": 1794710468},
		"otbr": {"up": true, "since": 1794710468, "version": "OPENTHREAD/gsdk-4.4.6; POSIX; Nov 10 2026 23:31:52"},
		"zigbeed": {"up": false, "waiting": true}
	},
	"bluetooth": {"hci": "hci0", "address": "02:00:00:00:0c:60"},
	"radio": {"since": 1794792441, "resets": 1, "last_reset": 1794792441, "last_reset_by": "radio", "last_reset_reason": 120, "last_reset_reason_name": "watchdog"},
	"thread": {
		"enabled": true, "backbone": "br-lan.1", "rest": {"enabled": true, "allowed": ["192.0.2.10"], "port": 8081},
		"state": "leader", "channel": 22, "network_name": "example-net", "panid": "1a2b", "extpanid": "1122334455667788",
		"provisioned": true, "rloc16": "7000", "partition_id": 255826337, "border_router": true, "neighbors": 1,
		"neighbor_list": [{"role": "child", "rloc16": "7001", "age": 12, "rssi": -61, "extaddr": "aabbccddeeff0011"}]
	},
	"zigbee": {"enabled": true, "coordinator": true, "tcp": {"enabled": true, "allowed": ["192.0.2.10"], "port": 6638, "client": "192.0.2.10"}}
}`

// The radio switched off: its firmware's word stops after Bluetooth.
const iotRadioOff = `{"chip": "EFR32MG24", "enabled": false, "firmware": {"mode": "ble"},
	"services": {"cpcd": {"up": true, "since": 1794710468, "link": true}, "hci_bridge": {"up": true, "since": 1794710468}, "otbr": {"up": false}, "zigbeed": {"up": false}},
	"bluetooth": {"hci": "hci0"}}`

func iotRadio(t *testing.T, text string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// What an AP says of its Thread and Zigbee radio is kept with its report
// (0379). One the manager cannot take is left out, and said, and the rest
// of the report kept: the radio's word is its firmware's to shape, and no
// AP's report is refused for it.
func TestIoTRadioReported(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	client := map[string]any{"mac": "02:00:00:00:00:61", "host": "a-phone", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -60, "signal_avg": -60,
		"tx_rate": 400, "rx_rate": 300, "connected": 60, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1}
	state := func(radio any) map[string]any {
		t.Helper()
		body := map[string]any{"version": version, "uptime": 60, "clients": []any{client}}
		if radio != nil {
			body["iot_radio"] = radio
		}
		code, _, b := f.apDo("POST", "/v1/ap/state", token, body, nil)
		if code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
		return b
	}
	kept := func() (map[string]any, int) {
		t.Helper()
		_, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
		report := cfg["condition"].(map[string]any)["state"].(map[string]any)["report"].(map[string]any)
		radio, _ := report["iot_radio"].(map[string]any)
		clients, _ := report["clients"].([]any)
		return radio, len(clients)
	}

	// As the agent writes it: taken whole, nothing left out.
	if b := state(iotRadio(t, iotRadioAttached)); b["left_out"] != nil {
		t.Fatalf("left out of a good report: %v", b["left_out"])
	}
	radio, clients := kept()
	if radio == nil || clients != 1 {
		t.Fatalf("kept: %v, %d clients", radio, clients)
	}
	th := radio["thread"].(map[string]any)
	if th["state"] != "leader" || th["panid"] != "1a2b" || th["partition_id"] != float64(255826337) || th["border_router"] != true ||
		th["rest"].(map[string]any)["port"] != float64(8081) || len(th["neighbor_list"].([]any)) != 1 {
		t.Errorf("thread = %v", th)
	}
	if s := radio["services"].(map[string]any); s["zigbeed"].(map[string]any)["waiting"] != true || s["cpcd"].(map[string]any)["link"] != true {
		t.Errorf("services = %v", s)
	}
	if z := radio["zigbee"].(map[string]any); z["tcp"].(map[string]any)["client"] != "192.0.2.10" {
		t.Errorf("zigbee = %v", z)
	}

	// Switched off.
	if b := state(iotRadio(t, iotRadioOff)); b["left_out"] != nil {
		t.Fatalf("left out of the radio off: %v", b["left_out"])
	}
	if radio, _ := kept(); radio["enabled"] != false || radio["thread"] != nil || radio["zigbee"] != nil {
		t.Errorf("off = %v", radio)
	}

	// A field the manager does not know, as a firmware's word grown past
	// its agent: the radio is left out, said, and the clients kept.
	grown := iotRadio(t, iotRadioAttached)
	grown["matter"] = map[string]any{"enabled": true}
	for i := 0; i < 2; i++ {
		b := state(grown)
		lo, _ := b["left_out"].([]any)
		if len(lo) != 1 || lo[0].(map[string]any)["field"] != "iot_radio" || lo[0].(map[string]any)["part"] != true || lo[0].(map[string]any)["whole"] != true {
			t.Fatalf("left_out = %v", b["left_out"])
		}
	}
	if radio, clients := kept(); radio != nil || clients != 1 {
		t.Errorf("after one the manager cannot read: %v, %d clients", radio, clients)
	}
	_, alerts := f.do("GET", "/v1/alerts", "griff", nil)
	var said string
	for _, a := range alerts["alerts"].([]any) {
		if m := a.(map[string]any); m["key"] == "report-trimmed:iot_radio" {
			said, _ = m["message"].(string)
		}
	}
	if !strings.Contains(said, "not as the manager knows it") || !strings.Contains(said, "in 2 reports") {
		t.Errorf("the alert says %q", said)
	}

	// No list, no object, and null: the first two are left out, and null
	// is nothing said.
	for _, bad := range []any{[]any{}, "on"} {
		if b := state(bad); b["left_out"] == nil {
			t.Errorf("%v taken as a radio", bad)
		}
	}
	// An AP with no such radio says nothing, and nothing is left out.
	if b := state(nil); b["left_out"] != nil {
		t.Errorf("left out of a report with no radio: %v", b["left_out"])
	}
	if radio, _ := kept(); radio != nil {
		t.Errorf("a radio kept from a report without one: %v", radio)
	}
}

// What an AP's Thread and Zigbee radio must be to be taken (0379).
func TestIoTRadioCheck(t *testing.T) {
	read := func(text string) iotRadioState {
		t.Helper()
		var r iotRadioState
		if err := json.Unmarshal([]byte(text), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	// The border router up and not answering: Thread in its short form.
	const frozen = `{"chip": "EFR32MG24", "enabled": true, "firmware": {"mode": "multiprotocol"},
		"services": {"otbr": {"up": true, "since": 1794719278, "answering": false}},
		"thread": {"enabled": true, "rest": {"enabled": false, "allowed": [], "port": 8081}}}`
	if r := read(frozen); r.Services["otbr"].Answering == nil || *r.Services["otbr"].Answering {
		t.Errorf("not answering, read as %+v", r.Services["otbr"])
	}
	for _, good := range []string{iotRadioAttached, iotRadioOff, frozen,
		`{"chip": "x", "enabled": true, "thread": {"enabled": true, "rest": {"enabled": false, "allowed": [], "port": 8081}}, "zigbee": {"enabled": false}}`} {
		if err := read(good).check(); err != nil {
			t.Errorf("a good radio refused: %v\n%s", err, good)
		}
	}
	n := func() *int { v := 0; return &v }
	for name, spoil := range map[string]func(*iotRadioState){
		"no chip":                    func(r *iotRadioState) { r.Chip = "" },
		"a chip that is not text":    func(r *iotRadioState) { r.Chip = "EFR32\x01" },
		"a mode not known":           func(r *iotRadioState) { r.Firmware.Mode = "zigbee" },
		"a version too long":         func(r *iotRadioState) { r.Firmware.Version = strings.Repeat("v", 129) },
		"a service not known":        func(r *iotRadioState) { r.Services["matterd"] = iotService{Up: true} },
		"a service up and waiting":   func(r *iotRadioState) { r.Services["otbr"] = iotService{Up: true, Waiting: true} },
		"a service up before 1970":   func(r *iotRadioState) { r.Services["otbr"] = iotService{Up: true, Since: -1} },
		"one not up that answers":    func(r *iotRadioState) { yes := true; r.Services["otbr"] = iotService{Answering: &yes} },
		"an address that is no MAC":  func(r *iotRadioState) { r.Bluetooth.Address = "XX:XX:XX:XX:XX:XX" },
		"a state not known":          func(r *iotRadioState) { r.Thread.State = "sleeping" },
		"resets below none":          func(r *iotRadioState) { r.Radio.Resets = -1 },
		"reset by no one known":      func(r *iotRadioState) { r.Radio.LastResetBy = "someone" },
		"a daemon's reason":          func(r *iotRadioState) { r.Radio.LastResetBy = "daemon" },
		"a reason with no resetter":  func(r *iotRadioState) { r.Radio.LastResetBy = "" },
		"a reason past a byte":       func(r *iotRadioState) { n := 256; r.Radio.LastResetReason = &n },
		"a reason of two lines":      func(r *iotRadioState) { r.Radio.LastResetReasonName = "watchdog\nmore" },
		"a reason ending in a space": func(r *iotRadioState) { r.Radio.LastResetReasonName = "watchdog " },
		"a backbone no device":       func(r *iotRadioState) { r.Thread.Backbone = "br-lan.1\nx" },
		"a channel Thread has not":   func(r *iotRadioState) { r.Thread.Channel = 9 },
		"a PAN ID with its 0x":       func(r *iotRadioState) { r.Thread.PANID = "0x1a2b" },
		"an extended PAN ID short":   func(r *iotRadioState) { r.Thread.ExtPANID = "1122" },
		"an RLOC16 in capitals":      func(r *iotRadioState) { r.Thread.RLOC16 = "7C00" },
		"a partition below 0":        func(r *iotRadioState) { v := int64(-1); r.Thread.PartitionID = &v },
		"neighbours below 0":         func(r *iotRadioState) { v := -1; r.Thread.Neighbors = &v },
		"too many neighbours listed": func(r *iotRadioState) { r.Thread.NeighborList = make([]iotNeighbor, 65) },
		"a neighbour no one":         func(r *iotRadioState) { r.Thread.NeighborList = []iotNeighbor{{Role: "child", Age: n()}} },
		"a neighbour's role":         func(r *iotRadioState) { r.Thread.NeighborList[0].Role = "leader" },
		"a neighbour too loud":       func(r *iotRadioState) { v := 21; r.Thread.NeighborList[0].RSSI = &v },
		"a neighbour heard to come":  func(r *iotRadioState) { v := -1; r.Thread.NeighborList[0].Age = &v },
		"a door's port":              func(r *iotRadioState) { r.Thread.REST.Port = 65536 },
		"an allowed address empty":   func(r *iotRadioState) { r.Thread.REST.Allowed = []string{""} },
		"too many allowed":           func(r *iotRadioState) { r.Zigbee.TCP.Allowed = make([]string, 17) },
		"a client that is not text":  func(r *iotRadioState) { r.Zigbee.TCP.Client = "192.0.2.10\n" },
	} {
		r := read(iotRadioAttached)
		spoil(&r)
		if r.check() == nil {
			t.Errorf("%s: taken", name)
		}
	}
}

// The Thread network an AP's border router is in, as the agent writes it
// (0389, agent/test/iotradio.out): with a second router, two children and
// a Matter device registered.
const iotThreadFull = `{
	"answering": true, "at": 1794788281, "state": "leader",
	"routers": [
		{"id": 12, "rloc16": "3000", "extaddr": "aabbccddeeff0001", "age": 0, "lq_in": 0, "next_hop": 63, "path_cost": 0, "lq_out": 0, "self": true},
		{"id": 5, "rloc16": "1400", "extaddr": "aabbccddeeff0002", "age": 4, "lq_in": 3, "avg_rssi": -58, "last_rssi": -60, "next_hop": 5, "path_cost": 1, "lq_out": 3}
	],
	"children": [{"id": 1, "rloc16": "3001", "extaddr": "aabbccddeeff0011", "age": 12, "lq_in": 3, "avg_rssi": -61, "last_rssi": -63, "timeout": 240, "version": 4, "rx_on_idle": false, "ftd": false}],
	"srp": {"state": "running",
		"hosts": [{"name": "A1B2C3D4E5F60708", "addresses": ["fd00:db8:1:1:1234:5678:9abc:def0"]}],
		"services": [{"instance": "0123456789ABCDEF-00000000000000A1", "type": "_matter._tcp", "host": "A1B2C3D4E5F60708", "port": 5540, "ttl": 7200, "subtypes": ["_I0123456789ABCDEF"], "txt_keys": ["SII", "SAI", "T"]}]},
	"prefixes": {"omr": "fd00:db8:1:1::/64", "onlink": "fd00:db8:2:2::/64"}
}`

// What an AP says of its Thread network is kept with its report (0389);
// one the manager cannot take is left out and said, and the rest kept.
func TestIoTThreadNet(t *testing.T) {
	read := func(text string) iotThreadNet {
		t.Helper()
		var n iotThreadNet
		if err := json.Unmarshal([]byte(text), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, good := range []string{iotThreadFull, `{"answering": false, "at": 1794788281}`,
		`{"answering": true, "state": "leader", "routers": [], "children": [], "srp": {"state": "disabled", "hosts": [], "services": []}}`} {
		if err := read(good).check(); err != nil {
			t.Errorf("a good network refused: %v\n%s", err, good)
		}
	}
	v := func(n int) *int { return &n }
	for name, spoil := range map[string]func(*iotThreadNet){
		"a state not known":          func(n *iotThreadNet) { n.State = "sleeping" },
		"too many routers":           func(n *iotThreadNet) { n.Routers = make([]iotMeshNode, 65) },
		"a router with no address":   func(n *iotThreadNet) { n.Routers[0].RLOC16, n.Routers[0].ExtAddr = "", "" },
		"an RLOC16 with its 0x":      func(n *iotThreadNet) { n.Routers[0].RLOC16 = "0x3000" },
		"a link quality of 4":        func(n *iotThreadNet) { n.Routers[1].LQIn = v(4) },
		"a child too loud":           func(n *iotThreadNet) { n.Children[0].AvgRSSI = v(21) },
		"a child heard to come":      func(n *iotThreadNet) { n.Children[0].Age = v(-1) },
		"a state of the registrar":   func(n *iotThreadNet) { n.SRP.State = "asleep" },
		"a host with no name":        func(n *iotThreadNet) { n.SRP.Hosts[0].Name = "" },
		"a host's name not text":     func(n *iotThreadNet) { n.SRP.Hosts[0].Name = "a\nb" },
		"an address that is none":    func(n *iotThreadNet) { n.SRP.Hosts[0].Addresses = []string{"not an address"} },
		"too many addresses":         func(n *iotThreadNet) { n.SRP.Hosts[0].Addresses = make([]string, 9) },
		"a service with no instance": func(n *iotThreadNet) { n.SRP.Services[0].Instance = "" },
		"a service's port":           func(n *iotThreadNet) { n.SRP.Services[0].Port = v(65536) },
		"too many keys":              func(n *iotThreadNet) { n.SRP.Services[0].TXTKeys = make([]string, 17) },
		"a prefix that is none":      func(n *iotThreadNet) { n.Prefixes.OMR = "fd00::/64 and more" },
	} {
		n := read(iotThreadFull)
		spoil(&n)
		if n.check() == nil {
			t.Errorf("%s: taken", name)
		}
	}
	// With a report: kept whole; one badly said is left out, and said.
	f := newFixture(t)
	_, token, version := f.adopted()
	var good, bad map[string]any
	if err := json.Unmarshal([]byte(iotThreadFull), &good); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(strings.Replace(iotThreadFull, `"state": "leader"`, `"state": "sleeping"`, 1)), &bad); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		net  map[string]any
		kept bool
	}{{good, true}, {bad, false}} {
		code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60 + i, "iot_thread": c.net}, nil)
		if code != 200 {
			t.Fatalf("state %d: %d %v", i, code, body)
		}
		lo, _ := body["left_out"].([]any)
		if c.kept != (len(lo) == 0) {
			t.Errorf("state %d: left out %v, kept %v", i, lo, c.kept)
		}
	}
}
