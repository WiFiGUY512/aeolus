package main

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The demo's Org is made up (0438): two hotel buildings across
// the yard. Nothing in it is anyone's: names are generic, MACs are of the
// kept patterns publishing leaves alone (02:00:00:00:, 00:11:22:33:44:,
// aa:bb:cc:), and addresses are the documentation ranges (192.0.2.0/24 for
// the APs, 198.51.100.0/24 for the clients, 203.0.113.0/24 outside). Every
// table below grows by a row: the seeding reads them and nothing else.

const (
	orgNode = "demo"
	orgName = "Tideway Hotel"
	account = "admin"
)

// folders are the Org's folders in both trees: where APs are, and what they
// offer. Each location folder takes the services folders it names.
var folders = []struct {
	tree, node, name, parent string
	services                 []string
}{
	{"services", "standard", "Hotel standard", orgNode, nil},
	{"services", "events", "Conference rooms", orgNode, nil},
	{"locations", "main", "Main building", orgNode, []string{"standard"}},
	{"locations", "pavilion", "Pavilion", orgNode, []string{"standard", "events"}},
}

// networks are what the services folders offer.
var networks = []struct {
	folder, key, ssid, security string
	vlan                        int
	more                        map[string]any
}{
	{"standard", "staff", "Tideway Staff", "wpa2-wpa3", 10, map[string]any{"passphrase": "demo-staff-passphrase"}},
	{"standard", "iot", "Facilities", "wpa2-psk", 20, map[string]any{"passphrase": "demo-iot-passphrase", "bands": []string{"2g"}}},
	{"standard", "guest", "Tideway Guest", "owe", 30, map[string]any{"reach": "internet", "portal": "click", "portal_title": "Welcome",
		"portal_text": "Welcome to Tideway Hotel.", "portal_session": 720}},
	{"events", "event", "Stage Crew", "wpa3-sae", 40, map[string]any{"passphrase": "demo-event-passphrase"}},
}

// settings are the folders' own settings, made in order, each a change of
// its own with its reason, at the time before now it gives.
var settings = []struct {
	ago             time.Duration
	tree, node, why string
	values          map[string]any
}{
	{19 * 24 * time.Hour, "locations", orgNode, "Country, and channels chosen by the APs", map[string]any{
		"system.country": "US", "radio.2g.channel": "auto", "radio.5g.channel": "auto", "radio.6g.channel": "auto", "radio.2g.width": 20, "system.radar_survey": true}},
	{19 * 24 * time.Hour, "locations", orgNode, "Let the APs move channels and set their power", map[string]any{
		"rrm.enabled": true, "apc.enabled": true}},
	{9 * 24 * time.Hour, "services", "standard", "Ask phones onto 5 GHz where they hear it well", map[string]any{
		"network.staff.steering.suggest": true, "network.staff.steering.sticky": true}},
	{4 * 24 * time.Hour, "locations", "pavilion", "Use 160 MHz on 6 GHz in the Pavilion", map[string]any{"radio.6g.width": 160}},
	{26 * time.Hour, "locations", "main", "Set the main building to 80 MHz on 5 GHz", map[string]any{"radio.5g.width": 80}},
}

// A radio of an AP: its band, the channel and width it is on, its power,
// and the modes it can do. A scan radio serves no network: it listens.
type radio struct {
	name, band            string
	channel, width, power int
	modes                 []string
	scan                  bool
}

// An AP of the demo, where it stands (x, y in metres), and what it runs.
// Its name is its hostname (0076).
type demoAP struct {
	host, mac, model, board, folder, address string
	x, y                                     float64
	radios                                   []radio
	firmware                                 map[string]any
	id, token                                string // given at enrolment
}

var (
	heModes  = []string{"HE20", "HE40", "HE80", "HE160"}
	he2g     = []string{"HE20", "HE40"}
	vhtModes = []string{"VHT20", "VHT40", "VHT80", "VHT160"}
	htModes  = []string{"HT20", "HT40"}
)

func stock(target, board string) map[string]any {
	return map[string]any{"dist": "OpenWrt", "version": "25.12.5", "revision": "r33051-f5dae5ece4", "target": target, "board": board, "kernel": "6.12.94"}
}

var aps = []*demoAP{
	{host: "Lobby", mac: "00:11:22:33:44:01", model: "OpenWrt One", board: "openwrt,one", folder: "main", address: "192.0.2.11", x: 2, y: 2,
		radios:   []radio{{"radio0", "2g", 6, 20, 13, he2g, false}, {"radio1", "5g", 36, 80, 16, heModes, false}},
		firmware: stock("mediatek/filogic", "openwrt,one")},
	{host: "Reception", mac: "00:11:22:33:44:02", model: "GL.iNet GL-MT6000", board: "glinet,gl-mt6000", folder: "main", address: "192.0.2.12", x: 13, y: 2,
		radios:   []radio{{"radio0", "2g", 1, 20, 11, he2g, false}, {"radio1", "5g", 149, 80, 18, heModes, false}},
		firmware: stock("mediatek/filogic", "glinet,gl-mt6000")},
	{host: "Ballroom", mac: "00:11:22:33:44:03", model: "Linksys E8450", board: "linksys,e8450-ubi", folder: "main", address: "192.0.2.13", x: 7, y: 10,
		radios:   []radio{{"radio0", "2g", 11, 20, 14, he2g, false}, {"radio1", "5g", 100, 80, 20, heModes, false}},
		firmware: stock("mediatek/mt7622", "linksys,e8450-ubi")},
	{host: "Terrace", mac: "00:11:22:33:44:04", model: "Netgear R7800", board: "netgear,r7800", folder: "pavilion", address: "192.0.2.14", x: 58, y: 3,
		radios:   []radio{{"radio1", "2g", 11, 20, 12, htModes, false}, {"radio0", "5g", 52, 80, 17, vhtModes, false}},
		firmware: stock("ipq806x/generic", "netgear,r7800")},
	{host: "Stage", mac: "00:11:22:33:44:05", model: "Arista C-360", board: "arista,c-360", folder: "pavilion", address: "192.0.2.15", x: 70, y: 5,
		radios: []radio{{"radio1", "2g", 6, 20, 15, he2g, false}, {"radio0", "5g", 116, 80, 23, heModes, false},
			{"radio3", "6g", 37, 160, 23, heModes, false}, {"radio2", "5g", 0, 20, 0, []string{"HE20"}, true}},
		firmware: map[string]any{"dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r38195-7edc67adad", "target": "qualcommax/ipq807x", "board": "arista,c-360", "kernel": "6.18.60"}},
	// The internet gateway (0470).
	{host: "Back office", mac: "00:11:22:33:44:06", model: "GL.iNet GL-MT6000", board: "glinet,gl-mt6000", folder: "main", address: "192.0.2.10", x: 10, y: -4,
		radios:   []radio{{"radio0", "2g", 6, 20, 11, he2g, false}, {"radio1", "5g", 44, 80, 17, heModes, false}},
		firmware: stock("mediatek/filogic", "glinet,gl-mt6000")},
}

// The internet connections of the Back office, in their order (0470).
var connections = []struct{ id, name, port, address, router, how string }{
	{"fiber", "Fiber", "wan", "203.0.113.20/24", "203.0.113.1", ""},
	{"starlink", "Starlink", "lan2", "100.64.18.7/10", "100.64.0.1", ""},
	{"cellular", "Cellular", "wwan0", "100.71.20.9/30", "", "cellular"},
}

// gateway says whether the AP is the internet gateway.
func (a *demoAP) gateway() bool { return a.host == "Back office" }

// Which networks each location folder's APs offer, by the network's key.
var offered = map[string][]string{"main": {"staff", "iot", "guest"}, "pavilion": {"staff", "iot", "guest", "event"}}

// A client of the demo: what it calls itself, where it is, what it is on,
// and what it can do. Its AP is the one nearest that offers its network on
// its band.
type demoClient struct {
	host, mac, network, band, kind string
	x, y                           float64
	gen                            string // ax, ac or n
	named                          string // a name given it in the manager, if any
}

var clients = []*demoClient{
	{"Pixel-8", "02:00:00:00:01:01", "staff", "5g", "phone", 3, 4, "ax", ""},
	{"iPhone-15", "02:00:00:00:01:02", "staff", "5g", "phone", 8, 8, "ax", ""},
	{"MacBook-Air", "02:00:00:00:01:03", "staff", "5g", "laptop", 11, 3, "ax", ""},
	{"Banquet-iPad", "02:00:00:00:01:04", "staff", "5g", "tablet", 6, 9, "ac", ""},
	{"DESKTOP-4KQ2", "02:00:00:00:01:05", "staff", "5g", "laptop", 14, 1, "ax", ""},
	{"Chromebook", "02:00:00:00:01:06", "staff", "5g", "laptop", 5, 7, "ac", ""},
	{"Apple-Watch", "02:00:00:00:01:07", "staff", "2g", "watch", 4, 3, "n", ""},
	{"Galaxy-Tab", "02:00:00:00:01:08", "staff", "5g", "tablet", 16, 10, "ac", ""},
	{"Roku-Ultra", "00:11:22:33:44:21", "staff", "5g", "tv", 1, 1, "ac", "Lobby display"},
	{"Echo-Dot", "00:11:22:33:44:22", "iot", "2g", "iot", 2, 5, "n", ""},
	{"ESP_1A2B3C", "00:11:22:33:44:23", "iot", "2g", "iot", 17, 11, "n", "Kitchen fan"},
	{"shelly-plug-1", "00:11:22:33:44:24", "iot", "2g", "iot", 9, 1, "n", ""},
	{"wyze-cam-3", "00:11:22:33:44:25", "iot", "2g", "cam", 18, -4, "n", "Loading bay camera"},
	{"kasa-plug", "00:11:22:33:44:26", "iot", "2g", "iot", 3, 8, "n", ""},
	{"nest-thermostat", "00:11:22:33:44:27", "iot", "2g", "iot", 7, 5, "n", ""},
	{"lobby-audio", "00:11:22:33:44:28", "staff", "5g", "tv", 10, 7, "ac", ""},
	{"HP3A1B2C", "00:11:22:33:44:29", "iot", "2g", "printer", 12, 6, "n", "Front desk printer"},
	{"moto-g", "02:00:00:00:03:01", "guest", "5g", "phone", 2, 1, "ac", ""},
	{"Pixel-7a", "02:00:00:00:03:02", "guest", "2g", "phone", 8, 0, "ax", ""},
	{"stage-laptop", "02:00:00:00:04:01", "event", "6g", "laptop", 69, 5, "ax", ""},
	{"label-printer", "00:11:22:33:44:41", "event", "2g", "printer", 60, 2, "n", ""},
	{"raspberrypi", "00:11:22:33:44:42", "event", "5g", "laptop", 72, 3, "ac", "Lighting desk"},
	{"iPhone-SE", "02:00:00:00:04:02", "staff", "5g", "phone", 57, 6, "ax", ""},
	{"tasmota-7", "00:11:22:33:44:43", "iot", "2g", "iot", 74, 0, "n", ""},
}

// Networks the APs hear that are not the Org's: the neighbours', a printer's
// own, and one that takes the staff network's name, which the manager calls
// a suspect.
var outside = []struct {
	ssid, bssid, band string
	channel           int
	x, y              float64
}{
	{"Neighbor-Net", "aa:bb:cc:90:00:01", "2g", 6, -22, 6},
	{"Neighbor-Net", "aa:bb:cc:90:00:02", "5g", 40, -22, 6},
	{"Neighbor-6E", "aa:bb:cc:90:00:03", "6g", 69, -22, 6},
	{"HOME-2F4A", "aa:bb:cc:91:00:01", "2g", 1, 24, 22},
	{"HOME-2F4A", "aa:bb:cc:91:00:02", "5g", 157, 24, 22},
	{"DIRECT-7F-Printer", "aa:bb:cc:92:00:01", "2g", 6, 12, 6},
	{"Coffee Shop Guest", "aa:bb:cc:93:00:01", "2g", 11, 40, -30},
	{"Coffee Shop Guest", "aa:bb:cc:93:00:02", "5g", 149, 40, -30},
	{"Tideway Staff", "aa:bb:cc:94:00:01", "5g", 149, 86, 15},
	{"Garden-Lights", "aa:bb:cc:95:00:01", "5g", 52, 30, -10},
}

// Channels the APs rate, by band; a scan radio rates every 5 GHz one.
var rated = map[string][]int{
	"2g": {1, 6, 11},
	"5g": {36, 40, 44, 48, 52, 56, 60, 64, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 144, 149, 153, 157, 161, 165},
	"6g": {5, 21, 37, 53, 69, 85, 101, 117},
}

// yard is where the main building ends and the yard begins, x in metres: the
// pavilion is across it.
const yard = 35

// signal is what one end hears of another d metres off: free space, a wall
// or two, and the outside walls of both buildings where it crosses the
// yard, rounded to a dBm.
func signal(x1, y1, x2, y2 float64, band string) int {
	d := math.Max(1, math.Hypot(x1-x2, y1-y2))
	loss := map[string]float64{"2g": 0, "5g": 5, "6g": 7}[band]
	if (x1 < yard) != (x2 < yard) {
		loss += 12
	}
	return int(math.Round(-31 - 24*math.Log10(d) - loss))
}

// jitter is a small steady unevenness, -3 to 3, the same for the same i
// and n each time the demo is made.
func jitter(i, n int) int { return (i*7919+n*104729)%7 - 3 }

func bandIndex(band string) int { return map[string]int{"2g": 2, "5g": 5, "6g": 6}[band] }

// bssid is an AP's network on a band.
func (a *demoAP) bssid(i int, band string) string {
	return fmt.Sprintf("aa:bb:cc:00:%02x:%02x", i+1, bandIndex(band))
}

func (a *demoAP) radio(band string) *radio {
	for i := range a.radios {
		if r := &a.radios[i]; r.band == band && !r.scan {
			return r
		}
	}
	return nil
}

func (a *demoAP) offers(network, band string) bool {
	if a.radio(band) == nil {
		return false
	}
	for _, n := range offered[a.folder] {
		if n == network {
			return true
		}
	}
	return false
}

// home is the AP a client is on: the one it hears best of those that offer
// its network on its band.
func (c *demoClient) home() (int, int) {
	best, sig := -1, -200
	for i, a := range aps {
		if !a.offers(c.network, c.band) {
			continue
		}
		if s := signal(c.x, c.y, a.x, a.y, c.band); s > sig {
			best, sig = i, s
		}
	}
	return best, sig
}

func (c *demoClient) ssid() string {
	for _, n := range networks {
		if n.key == c.network {
			return n.ssid
		}
	}
	return ""
}

// address is the client's address, by its place in the table.
func (c *demoClient) address() string {
	for i, x := range clients {
		if x == c {
			return fmt.Sprintf("198.51.100.%d", 20+i)
		}
	}
	return ""
}

// rate is the client's link rate in Mb/s at a signal.
func (c *demoClient) rate(sig int) float64 {
	top := map[string]float64{"ax": 1201, "ac": 866.7, "n": 72.2}[c.gen]
	if c.band == "2g" {
		top = map[string]float64{"ax": 286.8, "ac": 144.4, "n": 72.2}[c.gen]
	}
	if c.band == "6g" {
		top = 2401
	}
	f := math.Min(0.92, math.Max(0.08, float64(sig+95)/48))
	return math.Round(top*f*10) / 10
}

// said is the bands a client says it can use.
func (c *demoClient) said() []string {
	switch c.kind {
	case "iot", "cam", "printer", "watch":
		return []string{"2g"}
	}
	if c.gen == "ax" && c.kind == "laptop" {
		return []string{"2g", "5g", "6g"}
	}
	return []string{"2g", "5g"}
}

func (c *demoClient) smart() bool { return len(c.said()) > 1 }

// use is what a client moves in five minutes at a busy hour, down and up,
// in bytes.
func (c *demoClient) use() (int64, int64) {
	switch c.kind {
	case "tv":
		return 90e6, 2e6
	case "laptop":
		return 50e6, 12e6
	case "phone", "tablet":
		return 20e6, 4e6
	case "cam":
		return 2e6, 30e6
	case "printer":
		return 1e5, 2e5
	}
	return 3e5, 2e5
}

// busy is how busy the hotel is at an hour of the day, 0.1 to 1.
func busy(hour int) float64 {
	if hour < 7 {
		return 0.1
	}
	return 0.1 + 0.9*math.Max(0, math.Sin(math.Pi*float64(hour-7)/17))
}

// seed makes the Org: its folders, networks and settings as changes over
// the last weeks, its APs enrolled and reporting, and a day of history.
func seed(m *manager) error {
	s := &seeder{m: m}
	defer m.clock.at(0)
	m.clock.at(21 * 24 * time.Hour)
	for i, f := range folders {
		m.clock.at(21*24*time.Hour - time.Duration(i)*193*time.Second)
		s.change("", map[string]any{"kind": "add-folder", "tree": f.tree, "node": f.node, "name": f.name, "parent": f.parent})
	}
	for i, n := range networks {
		m.clock.at(21*24*time.Hour - time.Duration(1433+i*497)*time.Second)
		v := map[string]any{"ssid": n.ssid, "security": n.security, "transport.primary.type": "vlan", "transport.primary.vlan": n.vlan}
		for k, x := range n.more {
			v[k] = x
		}
		values := map[string]any{}
		for k, x := range v {
			values["network."+n.key+"."+k] = x
		}
		s.change("The "+n.ssid+" network", map[string]any{"kind": "set", "tree": "services", "node": n.folder, "values": values})
	}
	for i, f := range folders {
		m.clock.at(21*24*time.Hour - time.Duration(3941+i*263)*time.Second)
		if f.services != nil {
			s.change("", map[string]any{"kind": "assign-services", "node": f.node, "services": f.services})
		}
	}
	// The APs, as each came: enrolled and put in its folder.
	for i, a := range aps {
		m.clock.at(time.Duration(20*24-i*6)*time.Hour + time.Duration(917-i*141)*time.Second)
		var rs []any
		for _, r := range a.radios {
			e := map[string]any{"radio": r.name, "band": r.band, "htmodes": r.modes}
			if r.scan {
				e["reserved"] = true
			}
			rs = append(rs, e)
		}
		got := s.call("POST", "/v1/enroll", "", map[string]any{"mac": a.mac, "hostname": a.host, "model": a.model, "board": a.board, "openwrt": "25.12", "radios": rs})
		a.id, _ = got["ap"].(string)
		a.token, _ = got["token"].(string)
		s.change("", map[string]any{"kind": "move", "tree": "locations", "node": a.id, "parent": a.folder})
	}
	for i, x := range settings {
		m.clock.at(x.ago - time.Duration(224+i*469)*time.Second)
		s.change(x.why, map[string]any{"kind": "set", "tree": x.tree, "node": x.node, "values": x.values})
	}
	m.clock.at(6*24*time.Hour + 731*time.Second)
	for _, a := range aps {
		if !a.gateway() {
			continue
		}
		// The first is the gateway, by a profile (0481); the rest back it up.
		v := map[string]any{}
		for i, c := range connections {
			at := "exits." + c.port + "."
			v[at+"id"] = c.id
			if i == 0 {
				v[at+"use"], v[at+"profile"] = "gateway", c.id
				s.change("A gateway profile", map[string]any{"kind": "set", "tree": "locations", "node": orgNode, "values": map[string]any{
					"gateways." + c.id + ".name": c.name, "gateways.modem.name": "Cellular modem", "gateways.modem.how": "cellular"}})
				continue
			}
			v[at+"use"], v[at+"order"], v[at+"name"] = "backup", i, c.name
			if c.how != "" {
				v[at+"how"] = c.how
			}
		}
		s.change("The internet, with a backup", map[string]any{"kind": "set", "tree": "locations", "node": a.id, "values": v})
	}
	m.clock.at(0)
	if s.err != nil {
		return s.err
	}
	for _, c := range clients {
		if c.named != "" {
			s.must(m.conds.NameClient(c.mac, c.named, account))
		}
	}
	history(s)
	for i := range aps {
		report(s, i)
	}
	journeys(s)
	return s.err
}

// report is one AP's state report as it sends it now: its radios, clients,
// health, what it hears of the air and of the others, and its steering's
// view of the clients.
func report(s *seeder, i int) {
	a := aps[i]
	cfg := s.call("GET", "/v1/ap/config", a.token, nil)
	var radios, cls, steerRadios, heard, others, ratings, neighbours []any
	var bssids []string
	count := map[string]int{}
	for _, c := range clients {
		if j, sig := c.home(); j == i {
			count[c.band]++
			rate := c.rate(sig)
			down, up := c.use()
			cl := map[string]any{"mac": c.mac, "network": c.network, "ssid": c.ssid(), "band": c.band, "signal": sig, "signal_avg": sig - 1,
				"rx_rate": math.Round(rate*0.8*10) / 10, "tx_rate": rate, "rx_mcs": nil, "tx_mcs": nil, "rx_nss": nil, "tx_nss": 2,
				"rx_bytes": up * 40, "tx_bytes": down * 40, "rx_packets": up / 900, "tx_packets": down / 1200, "tx_retries": down / 1200 / 20, "tx_failed": 0,
				"connected": 3*3600 + len(c.host)*517, "inactive_ms": 40, "address": c.address(), "host": c.host, "dhcp": "ok", "vendor_class": nil, "params": nil,
				"gen": c.gen, "k": c.smart(), "v": c.smart(), "w": c.smart(), "mbo": false, "wmm": true}
			cls = append(cls, cl)
			r := map[string]any{"mac": c.mac, "said": c.said()}
			if c.smart() {
				r["hears"], r["hears_ago"] = sig-3, 20
				var seen []any
				for k, o := range aps {
					if k != i && o.radio(c.band) != nil {
						if d := signal(c.x, c.y, o.x, o.y, c.band); d > -88 {
							seen = append(seen, map[string]any{"bssid": o.bssid(k, c.band), "dbm": d, "ago": 20})
						}
					}
				}
				r["others"] = seen
			}
			steerRadios = append(steerRadios, r)
		} else if j >= 0 {
			if d := signal(c.x, c.y, a.x, a.y, c.band); d > -86 && a.radio(c.band) != nil {
				heard = append(heard, map[string]any{"mac": c.mac, "band": c.band, "signal": d, "ago": 5 + len(c.host)%20, "scan": a.scanRadio()})
			}
		}
	}
	for _, r := range a.radios {
		if r.scan {
			// As netifd has it: no channel, for airscan owns the radio.
			radios = append(radios, map[string]any{"radio": r.name, "band": r.band, "channel": 0, "width": 0, "clients": 0, "up": false})
			continue
		}
		radios = append(radios, map[string]any{"radio": r.name, "band": r.band, "channel": r.channel, "width": r.width, "clients": count[r.band], "up": true, "txpower": r.power})
		bssids = append(bssids, a.bssid(i, r.band))
	}
	// What it hears: the Org's other APs, and the networks around.
	for k, o := range aps {
		if k == i {
			continue
		}
		var bands []any
		for _, r := range o.radios {
			if r.scan || a.radio(r.band) == nil {
				continue
			}
			sig := signal(a.x, a.y, o.x, o.y, r.band)
			if sig < -88 {
				continue
			}
			others = append(others, map[string]any{"bssid": o.bssid(k, r.band), "ssid": "Tideway Staff", "band": r.band, "channel": r.channel, "signal": sig, "ago": 10 + k})
			bands = append(bands, map[string]any{"band": r.band, "signal": sig, "their_signal": sig - 1, "channel": r.channel, "width": r.width})
		}
		if bands != nil {
			neighbours = append(neighbours, map[string]any{"ap": o.id, "address": o.address, "state": "up", "chosen": true, "hello_ago": 3 + k, "bands": bands})
		}
	}
	for _, n := range outside {
		if a.radio(n.band) == nil && !(n.band == "5g" && a.scanRadio()) {
			continue
		}
		if sig := signal(a.x, a.y, n.x, n.y, n.band); sig > -90 {
			others = append(others, map[string]any{"bssid": n.bssid, "ssid": n.ssid, "band": n.band, "channel": n.channel, "signal": sig, "ago": 30})
		}
	}
	// How busy it finds each channel: its own, the Org's and the outside
	// networks on it, by how loud each is here.
	for _, band := range []string{"2g", "5g", "6g"} {
		own := a.radio(band)
		if own == nil {
			continue
		}
		for _, ch := range rated[band] {
			if band == "5g" && !a.scanRadio() && ch != own.channel && ch != 36 && ch != 44 && ch != 149 && ch != 157 {
				continue
			}
			load, nets := 2.0, 0
			for _, x := range others {
				o := x.(map[string]any)
				if o["band"] == band && o["channel"] == ch {
					nets++
					load += math.Max(0, float64(o["signal"].(int)+92)) / 2.5
				}
			}
			b := int(math.Min(90, load)) + (i*3+ch)%4
			ratings = append(ratings, map[string]any{"band": band, "channel": ch, "busy": b, "cost": b + 2*nets, "now": b, "noise": -94, "networks": nets,
				"visits": 40, "ago": 30 + ch%60, "own": ch == own.channel, "blotted_by": []string{}, "best": false})
		}
	}
	sort.SliceStable(others, func(x, y int) bool {
		return others[x].(map[string]any)["signal"].(int) > others[y].(map[string]any)["signal"].(int)
	})
	uplink := "eth0"
	var extra []string
	switch a.board {
	case "openwrt,one":
		extra = []string{"eth1"}
	case "netgear,r7800":
		uplink = "wan"
		extra = []string{"lan1", "lan2", "lan3", "lan4"}
	}
	// What each has for an internet gateway, and the gateway's connections:
	// their ports are on no bridge, so they are not among its ports.
	free := []any{}
	for n, name := range extra {
		p := map[string]any{"name": name, "on": true, "link": n == 0}
		if n == 0 {
			p["speed"] = 1000
		}
		free = append(free, p)
	}
	modems := []any{}
	var internet map[string]any
	if a.gateway() {
		uplink = "lan1"
		var conns []any
		for _, c := range connections {
			if c.how == "" {
				free = append(free, map[string]any{"name": c.port, "on": true, "link": true, "speed": 1000})
			} else {
				modems = append(modems, map[string]any{"name": c.port, "roaming": false})
			}
			conns = append(conns, map[string]any{"id": c.id, "port": c.port, "state": "up", "ago": 2*86400 + 5400, "good": 2*86400 + 5400, "link": true, "address": c.address, "router": c.router})
		}
		for _, name := range []string{"lan3", "lan4", "lan5"} {
			free = append(free, map[string]any{"name": name, "on": false, "link": false})
		}
		first, second := connections[0].id, connections[1].id
		internet = map[string]any{"running": true, "online": true, "active": first, "since": 2*86400 + 5100, "address": a.address + "/24", "router": "192.0.2.1", "connections": conns,
			"moves": []any{map[string]any{"ago": 2*86400 + 5100, "from": second, "to": first, "why": "better"}, map[string]any{"ago": 2*86400 + 9000, "from": first, "to": second, "why": "down"}}}
	}
	ports := []any{map[string]any{"name": uplink, "up": true, "carrier": true, "speed": "1000F", "max": 1000, "partner_max": 1000, "uplink": true, "stp": "forwarding",
		"neighbor": map[string]any{"system": "switch.example.com", "port": fmt.Sprintf("Port%d", i+1)}}}
	for n, name := range extra {
		port := map[string]any{"name": name, "up": true, "uplink": false, "carrier": n == 0, "max": 1000}
		if n == 0 {
			port["speed"] = "1000F"
			port["stp"] = "forwarding"
		}
		ports = append(ports, port)
	}
	st := map[string]any{"version": cfg["version"], "uptime": 6*86400 + i*7200, "firmware": a.firmware, "bssids": bssids, "radios": radios, "clients": cls, "ports": ports,
		"health": map[string]any{"cpu": 4 + i*3, "cores": 2, "load": []float64{0.12 + 0.05*float64(i), 0.1, 0.08}, "mem_total": 1015808, "mem_available": 640000 - 30000*i,
			"storage_total": 79360, "storage_free": 61000, "temp": 48.0 + float64(i*2), "procs": 112, "conntrack": 180 + 40*i, "conntrack_max": 59392},
		"rrm":   map[string]any{"address": a.address, "advertised": []string{"2g", "5g"}, "others": others, "neighbours": neighbours, "ratings": ratings, "moves": []any{}},
		"steer": map[string]any{"running": true, "radios": steerRadios, "heard": heard}}
	st["could_gateway"] = map[string]any{"firewall": true, "pppoe": true, "modems": modems, "ports": free}
	if internet != nil {
		st["gateway"] = internet
	}
	if a.scanRadio() {
		st["rrm"].(map[string]any)["listens"] = "scan-radio"
		st["scan_radio"] = map[string]any{"state": "clients", "looked_ago": 37, "networks": len(others), "heals": 0, "heal_failed": 0}
		st["radar"] = map[string]any{"state": "waiting"}
	}
	if cls == nil {
		st["clients"] = []any{}
	}
	s.call("POST", "/v1/ap/state", a.token, st)
}

func (a *demoAP) scanRadio() bool {
	for _, r := range a.radios {
		if r.scan {
			return true
		}
	}
	return false
}

// history is a day of what the manager keeps: each AP's usage every five
// minutes, each client's minutes, the radios' minutes, alerts that came and
// went, and devices heard asking that never joined.
func history(s *seeder) {
	m := s.m
	now := time.Now().Truncate(time.Minute)
	for step := 288; step > 0; step-- {
		m.clock.at(time.Duration(step) * 5 * time.Minute)
		at := now.Add(-time.Duration(step) * 5 * time.Minute)
		f := busy(at.Hour())
		for i, a := range aps {
			var moved []conditions.ClientUse
			bands := map[string]int{}
			for _, c := range clients {
				if j, _ := c.home(); j != i {
					continue
				}
				bands[c.band]++
				down, up := c.use()
				wobble := 0.75 + 0.5*math.Abs(math.Sin(float64(step*7+len(c.host))))
				moved = append(moved, conditions.ClientUse{MAC: c.mac, Host: c.host, Down: int64(float64(down) * f * wobble), Up: int64(float64(up) * f * wobble)})
			}
			s.must(m.conds.RecordUse(hierarchy.NodeID(a.id), len(moved), bands, moved))
		}
	}
	m.clock.at(0)
	// A day of minutes for the clients people carry about, the last three
	// hours for the rest; the radios' every five minutes.
	var cms []conditions.ClientMinute
	var rms []conditions.RadioMinute
	for i := 24 * 60; i > 0; i-- {
		at := now.Add(-time.Duration(i) * time.Minute)
		f := busy(at.Hour())
		for n, c := range clients {
			if i > 3*60 && c.kind != "phone" && c.kind != "laptop" {
				continue
			}
			j, sig := c.home()
			sig += int(math.Round(3*math.Sin(float64(i+n*17)/37))) + jitter(i, n)
			lo := sig - 4
			tx := c.rate(sig)
			rx := math.Round(tx*0.8*10) / 10
			down, up := c.use()
			cms = append(cms, conditions.ClientMinute{MAC: c.mac, At: at, AP: hierarchy.NodeID(aps[j].id), Band: c.band, SSID: c.ssid(), Signal: &sig, SignalMin: &lo,
				TxRate: &tx, RxRate: &rx, Secs: 60, Counts: conditions.Counts{TxPackets: 400 + int64(f*2000), TxRetries: 20 + int64(f*90), RxPackets: 300 + int64(f*900),
					TxBytes: int64(float64(down) * f / 5), RxBytes: int64(float64(up) * f / 5)}})
		}
		for k, a := range aps {
			for _, r := range a.radios {
				if r.scan || i%5 != 1 {
					continue
				}
				ch, w, p := r.channel, r.width, r.power
				b := 6 + 30*f*float64(k%3+1)/3 + 3*math.Sin(float64(i+k*31)/23)
				rms = append(rms, conditions.RadioMinute{AP: hierarchy.NodeID(a.id), At: at, Radio: r.name, Band: r.band, Channel: &ch, Width: &w, Power: &p, Busy: &b})
			}
		}
	}
	s.must(m.conds.RecordMinutes(rms, cms))
	// Two weeks of the radar survey (0490): radar on the blocks weather radar
	// uses, now and then.
	for k, a := range aps {
		if !a.scanRadio() {
			continue
		}
		var looks []conditions.RadarLook
		for i, low := 14*24*6-1, 0; i > 0; i, low = i-1, (low+1)%4 {
			l := conditions.RadarLook{At: now.Add(-time.Duration(i) * 10 * time.Minute).Unix(), Low: []int{52, 100, 116, 132}[low], Seconds: 50}
			l.High = l.Low + 12
			if l.Low == 116 && (i+k*131)%397 < 4 {
				l.Hit, l.Seconds = true, 21
			}
			looks = append(looks, l)
		}
		s.must(m.conds.RecordRadar(hierarchy.NodeID(a.id), looks))
	}
	// Alerts that came and went.
	for _, x := range []struct {
		ap                    int
		kind, severity, short string
		began, ended          time.Duration
	}{
		{3, "offline", "critical", "not heard from", 30 * time.Hour, 29*time.Hour + 20*time.Minute},
		{4, "fw-crash", "warning", "6 GHz firmware crashed, back", 14 * time.Hour, 14*time.Hour - 2*time.Minute},
		{2, "offline", "critical", "not heard from", 6 * time.Hour, 6*time.Hour - 4*time.Minute},
	} {
		id, err := m.conds.BeginAlert(conditions.LoggedAlert{AP: hierarchy.NodeID(aps[x.ap].id), Key: x.kind, Kind: x.kind, Severity: x.severity, Short: x.short,
			Message: x.short, Began: now.Add(-x.began)})
		s.must(err)
		if err == nil {
			s.must(m.conds.EndAlert(id, now.Add(-x.ended)))
		}
	}
	// Phones that walked past, asking for any network.
	ch := func(n int) *int { return &n }
	for k, mac := range []string{"02:00:00:00:09:01", "02:00:00:00:09:02", "02:00:00:00:09:03"} {
		sig := -71 - 4*k
		s.must(m.conds.SeeHeard(hierarchy.NodeID(aps[k%2].id), []conditions.HeardSeen{{MAC: mac, SSIDs: []string{}, Any: true, Band: "2g", Channel: ch(6),
			Signal: &sig, Best: &sig, Count: 4 + k, First: now.Add(-time.Duration(40+k*90) * time.Minute), Last: now.Add(-time.Duration(38+k*90) * time.Minute)}}))
	}
	// Guests let on by the portal.
	for k, c := range clients {
		if c.network != "guest" {
			continue
		}
		j, _ := c.home()
		_, err := m.conds.LetOn(conditions.PortalSession{Folder: "standard", Network: "guest", MAC: c.mac, AP: hierarchy.NodeID(aps[j].id),
			At: now.Add(-time.Duration(k*7) * time.Minute), Until: now.Add(12*time.Hour - time.Duration(k*7)*time.Minute)})
		s.must(err)
	}
}

// journeys are the clients' ways on: each one's last join, a phone's and a
// laptop's roams between the hotel's APs, and a tablet that once had the
// passphrase wrong.
func journeys(s *seeder) {
	t0 := time.Now().UnixMilli()
	type rec = map[string]any
	steps := func(addr string) []any {
		return []any{
			rec{"t": 0, "stage": "auth", "what": "authenticated", "ok": true},
			rec{"t": 4, "stage": "assoc", "what": "associated", "ok": true},
			rec{"t": 31, "stage": "key", "what": "let on to the network", "ok": true},
			rec{"t": 32, "stage": "key", "what": "key handshake completed", "ok": true},
			rec{"t": 32, "stage": "dhcp", "what": "asks for an address (discover)"},
			rec{"t": 163, "stage": "dhcp", "what": "offered " + addr, "server": "198.51.100.1"},
			rec{"t": 228, "stage": "dhcp", "what": "asks to use the address (request)"},
			rec{"t": 230, "stage": "dhcp", "what": "given " + addr, "ok": true, "server": "198.51.100.1", "router": "198.51.100.1", "dns": "198.51.100.1"},
			rec{"t": 230, "stage": "gateway", "what": "asks who has 198.51.100.1, its gateway"},
			rec{"t": 250, "stage": "gateway", "what": "198.51.100.1, its gateway, answers", "ok": true},
			rec{"t": 250, "stage": "dns", "what": "asks 198.51.100.1 for www.example.com (A)"},
			rec{"t": 330, "stage": "dns", "what": "198.51.100.1 answers www.example.com: 1 record", "ok": true, "ms": 80},
			rec{"t": 330, "stage": "internet", "what": "opens a connection to 203.0.113.10 port 443"},
			rec{"t": 423, "stage": "internet", "what": "203.0.113.10 answers", "ok": true, "ms": 93},
		}
	}
	bss := func(band string) string {
		return map[string]string{"2g": "phy0-ap0", "5g": "phy1-ap0", "6g": "phy2-ap0"}[band]
	}
	post := func(ap int, r rec) {
		signal, ok := r["signal"].(int)
		if !ok {
			signal = -49
		}
		r["probes"] = []rec{{"band": r["band"], "signal": signal - 2}}
		s.call("POST", "/v1/ap/connections", aps[ap].token, map[string]any{"connections": []any{r}})
	}
	for _, c := range clients {
		j, sig := c.home()
		connected := int64(3*3600 + len(c.host)*517)
		post(j, rec{"mac": c.mac, "bss": bss(c.band), "network": c.network, "ssid": c.ssid(), "band": c.band, "started": t0 - connected*1000, "took_ms": 423,
			"outcome": "online", "stage": "internet", "reason": "", "address": c.address(), "host": c.host, "signal": sig, "events": steps(c.address())})
	}
	roam := func(ap int, c *demoClient, ago time.Duration, alg string, on int) {
		post(ap, rec{"mac": c.mac, "bss": bss(c.band), "network": c.network, "ssid": c.ssid(), "band": c.band, "started": t0 - ago.Milliseconds(), "took_ms": on,
			"outcome": "connected", "stage": "key", "reason": "", "host": c.host, "events": []any{}, "how": rec{"re": true, "alg": alg, "on_ms": on}})
	}
	phone, laptop, tablet := clients[0], clients[2], clients[3]
	for k, x := range []struct {
		ap  int
		ago time.Duration
	}{{1, 9 * time.Hour}, {0, 8 * time.Hour}, {2, 6 * time.Hour}, {0, 5 * time.Hour}, {1, 4*time.Hour + 10*time.Minute}} {
		roam(x.ap, phone, x.ago, "ft", 18+k*3)
	}
	roam(0, laptop, 7*time.Hour, "sae", 140)
	roam(1, laptop, 5*time.Hour, "ft", 24)
	post(2, rec{"mac": tablet.mac, "bss": "phy1-ap0", "network": "staff", "ssid": "Tideway Staff", "band": "5g", "started": t0 - 11*3600*1000, "took_ms": 4200,
		"outcome": "failed", "stage": "key", "reason": "wrong passphrase", "events": []any{
			rec{"t": 0, "stage": "auth", "what": "authenticated", "ok": true},
			rec{"t": 5, "stage": "assoc", "what": "associated", "ok": true},
			rec{"t": 1100, "stage": "key", "what": "wrong passphrase", "ok": false},
			rec{"t": 4200, "stage": "end", "what": "deauthenticated due to local deauth request"}}})
}
