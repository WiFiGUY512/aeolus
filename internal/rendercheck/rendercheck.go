// Package rendercheck decides whether the UCI an AP rendered carries its
// intent (0008, 0039): the manager's half of the render check. What it
// checks is the rendering contract the agent is written against.
//
// Aeolus names what it renders, so the check knows what to look at: each
// network's wifi-iface is aeolus_<network>_<radio>. Sections without that
// prefix are not judged, except radios, which carry the Location settings.
package rendercheck

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/radio"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// folded says why a kind of AP's own settings (0092) are not checked as
// they are: the manager folds them into the AP's plain ones, which are.
const folded = "not sent to APs as it is: the manager folds a kind of AP's settings into its APs' plain ones (0092)"

// Coverage says how the render check covers every field of the v1 schema:
// "" means it is checked; anything else says why not yet. "*" stands for any
// one name. A test holds it to the schema, so no field is left out unnoticed.
var Coverage = map[string]string{
	"radio.*.enabled":    "",
	"radio.*.channel":    "",
	"radio.*.width":      "",
	"radio.*.power":      "",
	"radio.*.dfs":        "",
	"radio.*.compatible": "",
	"radio.*.certified":  "not sent to APs: the manager holds the channels and widths to it (0478)",
	"radio.*.channels":   "",
	"radio.*.psc":        "",

	"radio.*.non_overlapping": "",
	"radio.*.modes":           "",
	"radio.*.short_gi":        "",
	"radio.*.he_gi":           "",
	"radio.*.min_signal":      "",
	"radio.*.min_rate":        "",
	"radio.*.beacon_interval": "",
	"radio.*.twt":             "",
	"radio.*.bss_color":       "",
	"radio.*.beamformer":      "",
	"radio.*.beamformee":      "",
	"radio.*.mu_mimo":         "",

	"system.country":                 "",
	"system.captures":                "",
	"system.mdns":                    "",
	"system.radar_survey":            "",
	"system.ble_proxy":               "",
	"system.leds":                    "",
	"system.iot_radio.thread":        "",
	"system.iot_radio.thread_rest":   "",
	"system.iot_radio.zigbee":        "",
	"system.iot_radio.zigbee_tcp":    "",
	"system.iot_radio.allowed":       "",
	"system.iot_radio.backbone_vlan": "",
	"system.internet":                "",
	"system.tz":                      "",
	"system.ntp":                     "",
	"system.syslog":                  "",
	"system.poll":                    "",
	"system.speed_server":            "not in UCI: the manager gives it to an AP with a client test (0121)",
	"system.speed_server_remote":     "not in UCI: the manager gives it to an AP with a client test (0134)",
	"system.hostname":                "sent as ap.hostname, which is held to (0476)",
	"system.agent":                   "not in UCI: each poll's Aeolus-Agent header names the bundle the AP runs (0079)",
	"system.ssh_keys":                "kept in dropbear's authorized_keys by the agent (0197), not UCI",
	"system.dns_log.url":             "not in UCI, and not sent to an AP: the manager asks the DNS server's log itself (0154)",
	"system.dns_log.token":           "not in UCI, and not sent to an AP: the manager asks the DNS server's log itself (0154)",
	"system.switches.addresses":      "not in UCI, and not sent to an AP: the manager reads the switches itself (0168)",
	"system.switches.user":           "not in UCI, and not sent to an AP: the manager reads the switches itself (0168)",
	"system.switches.password":       "not in UCI, and not sent to an AP: the manager reads the switches itself (0168)",
	"system.switches.login":          "not in UCI, and not sent to an AP: the manager reads the switches itself, with the Library's logins (0440)",
	"system.switches.by.*":           "not in UCI, and not sent to an AP: the manager reads the switches itself, with the Library's logins (0440)",
	"system.place.address":           "not in UCI, and not sent to an AP: only the manager's map draws it (0169)",
	"system.place.latitude":          "not in UCI, and not sent to an AP: only the manager's map draws it (0169)",
	"system.place.longitude":         "not in UCI, and not sent to an AP: only the manager's map draws it (0169)",
	"system.management.vlan":         layout,
	"system.management.addressing":   layout,
	"system.management.address":      layout,
	"system.management.gateway":      layout,
	"system.management.dns":          layout,

	"ports.*.enabled":    "",
	"ports.*.speed":      "",
	"uplink.stp":         "",
	"uplink.bond":        "",
	"gateway.enabled":    "",
	"gateways.*.name":    "not sent to APs: the manager works gateway out of it (0481)",
	"gateways.*.how":     "not sent to APs: the manager works gateway out of it (0481)",
	"gateways.*.apn":     "not sent to APs: the manager works gateway out of it (0481)",
	"gateways.*.go_back": "not sent to APs: the manager works gateway out of it (0481)",
	"gateways.*.check":   "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.use":        "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.profile":    "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.id":         "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.name":       "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.order":      "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.how":        "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.apn":        "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.pin":        "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.user":       "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.password":   "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.address":    "not sent to APs: the manager works gateway out of it (0481)",
	"exits.*.router":     "not sent to APs: the manager works gateway out of it (0481)",
	"gateway.go_back":    "",
	"gateway.check":      "",

	"gateway.connections.*.name":     "not in UCI: on the AP a connection goes by its ID (0470)",
	"gateway.connections.*.order":    "",
	"gateway.connections.*.port":     "",
	"gateway.connections.*.how":      "",
	"gateway.connections.*.user":     "",
	"gateway.connections.*.password": "",
	"gateway.connections.*.address":  "",
	"gateway.connections.*.router":   "",
	"gateway.connections.*.apn":      "",
	"gateway.connections.*.pin":      "",

	"ports.*.uplink":   "the agent's own setting (0040), not the intent's",
	"ports.*.mode":     "",
	"ports.*.untagged": "",
	"ports.*.tagged":   "",
	"ports.*.bond":     "LACP is not applied yet; the config check holds it (0053)",
	"ports.*.sign_in":  "",
	// The server a port with sign-in asks (0383).
	"wired.radius.auth_server": "",
	"wired.radius.auth_port":   "",
	"wired.radius.auth_secret": "",
	"wired.radius.nas_id":      "",

	"ports.*.vxlan.*.tunnel": "",
	"ports.*.vxlan.*.vni":    "",
	"ports.*.vxlan.*.probe":  "",

	"concentrators.*.bridged.*.vni": "",

	"network.*.enabled":                    "",
	"network.*.test":                       "",
	"network.*.ssid":                       "",
	"network.*.hidden":                     "",
	"network.*.bands":                      "",
	"network.*.security":                   "",
	"network.*.passphrase":                 "",
	"network.*.isolation":                  "",
	"network.*.reach":                      "",
	"network.*.reach_also":                 "",
	"network.*.portal":                     "",
	"network.*.portal_title":               "",
	"network.*.portal_text":                "",
	"network.*.portal_session":             "",
	"network.*.portal_garden":              "",
	"network.*.max_clients":                "",
	"network.*.blocked":                    "",
	"network.*.replace_own":                "what it takes out is the AP's own, of which the check has no say; the agent's render tests have it (0137)",
	"network.*.dtim":                       "",
	"network.*.radius.auth_server":         "",
	"network.*.radius.auth_port":           "",
	"network.*.radius.auth_secret":         "",
	"network.*.radius.acct_server":         "",
	"network.*.radius.acct_port":           "",
	"network.*.radius.acct_secret":         "",
	"network.*.radius.nas_id":              "",
	"network.*.radius.mac_auth":            "",
	"network.*.radius.passphrases":         "",
	"network.*.radius.vlans":               "",
	"network.*.radius.vlan_required":       "",
	"network.*.radius.backup.auth_server":  "",
	"network.*.radius.backup.auth_port":    "",
	"network.*.radius.backup.auth_secret":  "",
	"network.*.radius.backup.acct_server":  "",
	"network.*.radius.backup.acct_port":    "",
	"network.*.radius.backup.acct_secret":  "",
	"network.*.radius.retry_primary":       "",
	"network.*.radius.das.client":          "",
	"network.*.radius.das.secret":          "",
	"network.*.radius.das.port":            "",
	"network.*.alert_after":                "not sent to APs: the manager's, for its alerts (0182)",
	"network.*.dhcp_servers":               "not sent to APs: the manager's, for its alerts (0160)",
	"network.*.radius.test.user":           "not in UCI: the manager hands it to an AP with a client test (0124)",
	"network.*.radius.test.password":       "not in UCI: the manager hands it to an AP with a client test (0124)",
	"network.*.radius.test.method":         "not in UCI: the manager hands it to an AP with a client test (0124)",
	"network.*.keys.vlans":                 "",
	"network.*.roaming.ft":                 "",
	"network.*.roaming.ft_required":        "",
	"network.*.roaming.rrm":                "",
	"network.*.roaming.btm":                "",
	"network.*.multicast_to_unicast":       "",
	"network.*.disassoc_low_ack":           "",
	"network.*.transition_disable":         "",
	"network.*.pmf":                        "",
	"network.*.band_steering":              "",
	"network.*.steering.suggest":           "",
	"network.*.steering.community":         "",
	"network.*.steering.keep_6g":           "",
	"network.*.steering.keep_6g_from":      "",
	"network.*.steering.keep_6g_under":     "",
	"network.*.steering.hold_back":         "",
	"network.*.steering.sticky":            "",
	"network.*.steering.sticky_signal":     "",
	"network.*.steering.sticky_margin":     "",
	"network.*.steering.sticky_floor":      "",
	"network.*.steering.sticky_hold_down":  "",
	"network.*.steering.sticky_scan":       "",
	"network.*.steering.balance":           "",
	"network.*.steering.balance_clients":   "",
	"network.*.steering.balance_by":        "",
	"system.snmp.enabled":                  "",
	"system.snmp.community":                "",
	"system.snmp.v3.user":                  "",
	"system.snmp.v3.auth":                  "",
	"system.snmp.v3.privacy":               "",
	"system.snmp.location":                 "",
	"system.snmp.contact":                  "",
	"network.*.rate_limit.down_kbps":       "",
	"network.*.rate_limit.up_kbps":         "",
	"network.*.rate_limit.total_down_kbps": "",
	"network.*.rate_limit.total_up_kbps":   "",
	"network.*.traffic_class":              "",
	"network.*.transport.*.type":           "",
	"network.*.transport.*.vlan":           "",
	"network.*.transport.*.concentrator":   "",
	"network.*.transport.*.vni":            "",
	"network.*.transport.*.probe":          "", // a VLAN transport's is not used until switching (0059)
	"network.*.transport.switching":        "", // the prober's plan (0061)
	"network.*.transport.ha":               "",
	"network.*.transport.failback":         "",
	"network.*.transport.holddown":         "",
	"network.*.transport.down_when_lost":   "", // the prober's plan (0201)

	"concentrators.*.address":           "",
	"concentrators.*.port":              "",
	"templates.*":                       "not sent to APs: the manager applies the AP's template (0085)",
	"notify.ntfy":                       "not sent to APs: the manager sends alerts (0101)",
	"maintenance.on":                    "not sent to APs: the manager holds alerts (0218)",
	"maintenance.until":                 "not sent to APs: the manager holds alerts (0218)",
	"maintenance.why":                   "not sent to APs: the manager holds alerts (0218)",
	"maintenance.hold":                  "", // a test window (0344): k.hold, as the manager sends it in hold, with until and why
	"homes.*.aps":                       "", // where a client belongs (0319): k.steer, as homeEntries has it
	"homes.*.bands":                     "",
	"homes.*.hold":                      "",
	"homes.*.nearest":                   "",
	"homes.*.alone":                     "",
	"homes.*.keep.2g":                   "", // a channel kept for a client (0411): k.rrm, as keptHere and keptFor have it
	"homes.*.keep.aps":                  "",
	"notify.webhook":                    "not sent to APs: the manager sends alerts (0101)",
	"system.mail.host":                  "not sent to APs: the manager sends alerts by mail (0369)",
	"system.mail.port":                  "not sent to APs: the manager sends alerts by mail (0369)",
	"system.mail.security":              "not sent to APs: the manager sends alerts by mail (0369)",
	"system.mail.user":                  "not sent to APs: the manager sends alerts by mail (0369)",
	"system.mail.password":              "not sent to APs: the manager sends alerts by mail (0369)",
	"system.mail.from":                  "not sent to APs: the manager sends alerts by mail (0369)",
	"notify.email":                      "not sent to APs: the manager sends alerts (0369)",
	"notify.mute":                       "not sent to APs: the manager sends alerts (0369)",
	"notify.ap.off":                     "not sent to APs: the manager sends alerts (0369)",
	"notify.ap.email":                   "not sent to APs: the manager sends alerts (0369)",
	"notify.ap.ntfy":                    "not sent to APs: the manager sends alerts (0369)",
	"notify.ap.webhook":                 "not sent to APs: the manager sends alerts (0369)",
	"notify.radio.off":                  "not sent to APs: the manager sends alerts (0369)",
	"notify.radio.email":                "not sent to APs: the manager sends alerts (0369)",
	"notify.radio.ntfy":                 "not sent to APs: the manager sends alerts (0369)",
	"notify.radio.webhook":              "not sent to APs: the manager sends alerts (0369)",
	"notify.clients.off":                "not sent to APs: the manager sends alerts (0369)",
	"notify.clients.email":              "not sent to APs: the manager sends alerts (0369)",
	"notify.clients.ntfy":               "not sent to APs: the manager sends alerts (0369)",
	"notify.clients.webhook":            "not sent to APs: the manager sends alerts (0369)",
	"notify.network.off":                "not sent to APs: the manager sends alerts (0369)",
	"notify.network.email":              "not sent to APs: the manager sends alerts (0369)",
	"notify.network.ntfy":               "not sent to APs: the manager sends alerts (0369)",
	"notify.network.webhook":            "not sent to APs: the manager sends alerts (0369)",
	"notify.security.off":               "not sent to APs: the manager sends alerts (0369)",
	"notify.security.email":             "not sent to APs: the manager sends alerts (0369)",
	"notify.security.ntfy":              "not sent to APs: the manager sends alerts (0369)",
	"notify.security.webhook":           "not sent to APs: the manager sends alerts (0369)",
	"notify.severity":                   "not sent to APs: the manager sends alerts (0101)",
	"notify.resolved":                   "not sent to APs: the manager sends alerts (0101)",
	"rogues.known":                      "not sent to APs: the manager tells rogues (0106)",
	"rogues.named.*.name":               "not sent to APs: the manager tells rogues (0417)",
	"rogues.named.*.until":              "not sent to APs: the manager tells rogues (0417)",
	"health.weak_signal":                "not sent to APs: the manager judges the clients' Wi-Fi (0368)",
	"health.slow_rate":                  "not sent to APs: the manager judges the clients' Wi-Fi (0368)",
	"health.resent":                     "not sent to APs: the manager judges the clients' Wi-Fi (0368)",
	"health.rejoins":                    "not sent to APs: the manager judges the clients' Wi-Fi (0368)",
	"system.firmware.releases":          "not sent to APs: the manager flashes them (0367)",
	"system.firmware.windows":           "not sent to APs: the manager flashes them (0367)",
	"boards.*.system.firmware.releases": "not sent to APs: the manager flashes them (0367, 0425)",
	"system.backup.every":               "not sent to APs: the manager's backups of itself (0374)",
	"system.backup.keep":                "not sent to APs: the manager's backups of itself (0374)",
	"system.backup.records":             "not sent to APs: the manager's backups of itself (0374)",
	"system.backup.passphrase":          "not sent to APs: the manager's backups of itself (0374)",
	"notify.manager.off":                "not sent to APs: the manager sends alerts (0374)",
	"notify.manager.email":              "not sent to APs: the manager sends alerts (0374)",
	"notify.manager.ntfy":               "not sent to APs: the manager sends alerts (0374)",
	"notify.manager.webhook":            "not sent to APs: the manager sends alerts (0374)",
	"system.updates.automatic":          "not sent to APs: the manager's own releases (0183)",
	"system.updates.window":             "not sent to APs: the manager's own releases (0183)",
	"system.updates.channel":            "not sent to APs: the manager's own releases (0282)",
	"system.advisor.enabled":            "not sent to APs: the manager's advisor (0205)",
	"system.advisor.key":                "not sent to APs: the manager's advisor (0205)",
	"system.advisor.model":              "not sent to APs: the manager's advisor (0205)",
	"system.advisor.every":              "not sent to APs: the manager's advisor (0205)",
	"system.advisor.web":                "not sent to APs: the manager's advisor (0205)",
	"system.advisor.budget":             "not sent to APs: the manager's advisor (0205)",
	"assurance.tests.every":             "not sent to APs: the manager asks the tests (0123)",
	"test_network.network":              "",
	"test_network.until":                "",
	"assurance.tests.speed":             "not sent to APs: the manager asks the tests (0123)",
	"assurance.tests.speed_every":       "not sent to APs: the manager asks the tests (0406)",
	"assurance.tests.speed_remote":      "not sent to APs: the manager asks the tests (0134)",
	"assurance.tests.wire":              "not sent to APs: the manager asks the tests (0128)",
	"assurance.tests.over":              "not sent to APs: the manager asks the tests (0131)",
	"assurance.tests.roam":              "not sent to APs: the manager asks the tests (0225)",
	"assurance.tests.bands":             "not sent to APs: the manager asks the tests (0181)",
	"assurance.tests.window":            "not sent to APs: the manager asks the tests (0181)",
	"assurance.tests.windows":           "not sent to APs: the manager asks the tests (0188)",
	"assurance.tests.until":             "not sent to APs: the manager asks the tests (0188)",
	"assurance.tests.per_hour":          "not sent to APs: the manager asks the tests (0182)",
	"assurance.tests.alert_after":       "not sent to APs: the manager asks the tests (0182)",
	"assurance.tests.paused":            "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.networks":          "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.leave_out":         "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.on":                "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.listed":            "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.floor":             "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.max_clients":       "not sent to APs: the manager asks the tests (0180)",
	"assurance.tests.max_busy":          "not sent to APs: the manager asks the tests (0180)",
	"boards.*.ports.*.enabled":          folded,
	"boards.*.ports.*.speed":            folded,
	"boards.*.uplink.stp":               folded,
	"boards.*.uplink.bond":              folded,
	"boards.*.ports.*.uplink":           folded,
	"boards.*.ports.*.mode":             folded,
	"boards.*.ports.*.untagged":         folded,
	"boards.*.ports.*.tagged":           folded,
	"boards.*.ports.*.sign_in":          folded,
	"boards.*.ports.*.bond":             folded,
	"boards.*.ports.*.vxlan.*.tunnel":   folded,
	"boards.*.ports.*.vxlan.*.vni":      folded,
	"boards.*.ports.*.vxlan.*.probe":    folded,

	"concentrators.*.mtu":            "",
	"concentrators.*.probe_interval": "",
	"concentrators.*.underlay_vlan":  "",

	"rrm.enabled": "",
	"rrm.moves":   "",
	"rrm.window":  "",
	"rrm.margin":  "",
	"rrm.apart":   "",

	"apc.enabled":      "",
	"apc.neighbours":   "",
	"apc.target":       "",
	"apc.clients":      "",
	"apc.hold":         "",
	"apc.client_floor": "",
}

const layout = "not applied yet (0360): it depends on the device's port layout"

// IfaceName is the wifi-iface Aeolus renders for a network on a radio.
func IfaceName(network, dev string) string {
	return "aeolus_" + strings.ReplaceAll(network, "-", "_") + "_" + dev
}

// InterfaceName is a network's interface, which its wifi-ifaces join.
func InterfaceName(network string) string {
	return "aeolus_" + strings.ReplaceAll(network, "-", "_")
}

// TunnelName is the interface of the VXLAN tunnel for a VNI, and so its
// Linux device: at most 15 characters for every VNI (0054).
func TunnelName(vni string) string {
	return "aeolus_" + vni
}

// The clamp's firewall include, and the file the agent makes for it (0054).
const (
	clampInclude = "aeolus_clamp"
	clampPath    = "/etc/aeolus/clamp.nft"
)

// The firewall include of what each network's clients may reach, and the
// file the agent makes for it (0370).
const (
	reachInclude = "aeolus_reach"
	reachPath    = "/etc/aeolus/reach.nft"
)

// The firewall include of how fast each network's clients go and what class
// they ride, and the file the agent makes for it (0373).
const (
	trafficInclude = "aeolus_traffic"
	trafficPath    = "/etc/aeolus/traffic.nft"
)

// Shaped is what a network's traffic is held to (0373), as the agent says
// it on the network's Wi-Fi interfaces: the options and their values. None
// where it is held to nothing.
func Shaped(n map[string]any) map[string]string {
	out := map[string]string{}
	limits := obj(n, "rate_limit")
	for field, opt := range map[string]string{"down_kbps": "aeolus_rate_down", "up_kbps": "aeolus_rate_up",
		"total_down_kbps": "aeolus_rate_total_down", "total_up_kbps": "aeolus_rate_total_up"} {
		if v, ok := limits[field].(float64); ok && v > 0 {
			out[opt] = strconv.Itoa(int(v))
		}
	}
	if class, _ := n["traffic_class"].(string); class == "background" || class == "best-effort" || class == "voice" {
		out["aeolus_class"] = class
	}
	return out
}

// A portal's firewall includes, and the files the agent makes for them
// (0371): the rules that send a network's clients to its portal, and the
// line the firewall lets them in to it by, in its own input chain.
const (
	portalInclude   = "aeolus_portal"
	portalPath      = "/etc/aeolus/portal.nft"
	portalInInclude = "aeolus_portal_in"
	portalInPath    = "/etc/aeolus/portal-in.nft"
	// portalSession is the minutes a client is let on for, unless set.
	portalSession = 1440
)

// PortalEnd is the end of a portal's veth pair that is in the network's
// bridge (0371): there, and not a port.
var PortalEnd = regexp.MustCompile(`^ape[0-9a-f]{5}$`)

// PortalKind is the portal a network has (0371): click, voucher (0372), or
// "" for none.
func PortalKind(n map[string]any) string {
	if kind, _ := n["portal"].(string); kind == "click" || kind == "voucher" {
		return kind
	}
	return ""
}

// PortalEnds are the ends of a portal network's veth pair (0371), as the
// agent names them: the one in the network's bridge, and the AP's own.
func PortalEnds(id string) (end, own string) {
	return "ape" + NetHash(id)[:5], "apo" + NetHash(id)[:5]
}

// ReachIfname is the name of a network's Wi-Fi interface on a radio, where
// what its clients may reach is held (0370), as the agent makes it: five
// digits of the network's hash, by which the AP's firewall knows it, and
// the radio's number.
func ReachIfname(id, radio string) string {
	return "aw" + NetHash(id)[:5] + "r" + strings.TrimLeftFunc(radio, func(r rune) bool { return r < '0' || r > '9' })
}

// StartInterface is the interface tunnels start from on a VLAN of the
// uplink (0063). Its routes are in table StartTable plus the VLAN, and it is
// in the firewall zone StartZone.
func StartInterface(vlan int) string {
	return fmt.Sprintf("aeolus_vlan%d_tunnels", vlan)
}

const (
	StartTable = 1000
	StartZone  = "aeolus_ul"
)

// startSection names the interfaces StartInterface makes.
var startSection = regexp.MustCompile(`^aeolus_vlan[0-9]+_tunnels$`)

// NetHash names a network's own bridge and veth pairs (0061): FNV-1a of its
// name, as 8 hex digits, as the agent makes it.
func NetHash(id string) string {
	h := fnv.New32a()
	h.Write([]byte(id))
	return fmt.Sprintf("%08x", h.Sum32())
}

// VLANEnd is the VLAN end of a network's veth pair, which Aeolus puts in the
// uplink's bridge (0061): av, p or f for the slot, and the network's hash.
var VLANEnd = regexp.MustCompile(`^av[pf][0-9a-f]{8}$`)

type checker struct {
	c         *uci.Config
	ap        string // the AP's ID, or "" to leave its segment MACs unchecked
	problems  []string
	noNet     bool         // "package network is missing" was said
	starts    map[int]bool // the VLANs whose start interface was checked (0063)
	plans     []string     // the prober's plans for networks with a fallback (0061)
	downPlans []string     // and for networks that go off the air when lost (0201)
}

// add notes a problem, written as fmt.Sprintf does.
func (k *checker) add(format string, args ...any) {
	k.problems = append(k.problems, fmt.Sprintf(format, args...))
}

// Check returns every way the rendered UCI fails to carry the composed
// config doc (compose.AP, secrets opened). It never quotes a secret.
func Check(doc map[string]any, c *uci.Config) []string {
	return CheckAP(doc, c, "")
}

// CheckAP is Check for one AP, by its ID, from which it renders the MACs it
// uses on the segments it probes (0060): those are checked too.
func CheckAP(doc map[string]any, c *uci.Config, ap string) []string {
	k := &checker{c: c, ap: ap}
	radios := k.radios(doc)
	k.radioSettings(doc, radios)
	k.networks(doc, radios)
	k.system(obj(doc, "system"))
	k.hostname(obj(doc, "ap"))
	k.agent(obj(doc, "system"))
	k.steering()
	k.steer(obj(doc, "network"), obj(doc, "homes"))
	k.snmp(obj(obj(doc, "system"), "snmp"))
	k.ports(obj(doc, "ports"), obj(doc, "concentrators"))
	k.portSignIn(obj(doc, "ports"), obj(doc, "wired"))
	k.bridged(obj(doc, "concentrators"))
	k.downs(doc)
	k.probes(doc)
	look, wide := false, ""
	for _, r := range radios {
		look = look || r.band == "5g" && dfsWay(doc, r) == radio.DFSLook
		set5 := obj(obj(doc, "radio"), "5g")
		if w, ok := set5["width"].(float64); ok && r.band == "5g" && int(w) == 160 && htWidth(r.s) < 160 && startWidth(doc, r, set5, 160) < 160 {
			wide = "160"
		}
	}
	k.rrm(obj(doc, "rrm"), obj(doc, "apc"), look, wide, obj(doc, "homes"))
	k.hold(obj(doc, "hold"))
	k.stp(obj(doc, "uplink"))
	k.bond(obj(doc, "uplink"))
	k.gateway(obj(doc, "gateway"))
	k.modemsOff(doc[compose.ExitsOff])
	k.guardInterval(obj(doc, "radio"), radios)
	k.radioPower(obj(doc, "radio"), radios)
	k.radiosOff(obj(doc, "radio"), radios)
	k.captures(obj(doc, "system"))
	k.ownName(obj(doc, "system"))
	k.radarSurvey(obj(doc, "system"))
	k.ble(obj(doc, "system"))
	k.leds(obj(doc, "system"))
	k.iotRadio(obj(obj(doc, "system"), "iot_radio"))
	k.internet(obj(doc, "system"))
	sort.Strings(k.problems)
	if k.problems == nil {
		return []string{}
	}
	return k.problems
}

// option checks one option's value. Only non-secret options go through here.
func (k *checker) option(where string, s *uci.Section, name, want string) {
	if got, ok := s.Option(name); !ok {
		k.add("%s: %s is missing, want %q", where, name, want)
	} else if got != want {
		k.add("%s: %s is %q, want %q", where, name, got, want)
	}
}

// switchOption checks a radio's on-or-off option (0196): "1" or "0" where
// the switch is set, none where it is unset, OpenWrt's default.
func (k *checker) switchOption(where string, s *uci.Section, name string, v any) {
	if b, ok := v.(bool); ok {
		k.option(where, s, name, bit(b))
	} else {
		k.absent(where, s, name)
	}
}

// absent checks an option is not there.
func (k *checker) absent(where string, s *uci.Section, name string) {
	if got, ok := s.Option(name); ok {
		k.add("%s: %s is %q, want none (unset)", where, name, got)
	}
}

// splitHostPort reads "host", "host:port", "[v6]" or "[v6]:port".
func splitHostPort(s string) (host, port string) {
	if strings.HasPrefix(s, "[") {
		end := strings.Index(s, "]")
		if end < 0 {
			return s, ""
		}
		host, rest := s[1:end], s[end+1:]
		return host, strings.TrimPrefix(rest, ":")
	}
	if strings.Count(s, ":") == 1 {
		host, port, _ := strings.Cut(s, ":")
		return host, port
	}
	return s, ""
}

// obj is the object at a key of m, or nil where it holds none.
func obj(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

// keys is m's keys, in order.
func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// list is a JSON list as UCI holds one: each value as text writes it.
func list(v any) []string {
	var out []string
	for _, e := range asSlice(v) {
		out = append(out, text(e))
	}
	return out
}

// asSlice is v as a list, or nil where it is not one.
func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// text writes a JSON value as UCI holds it: numbers without a decimal point.
func text(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// value is an option of a section, or "" where it has none.
func value(s *uci.Section, name string) string {
	v, _ := s.Option(name)
	return v
}

// onOff says a switch in words.
func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// bit writes a boolean as OpenWrt's options hold one.
func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// sameSet says whether two lists hold the same values, each the same number
// of times, in any order.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, x := range a {
		seen[x]++
	}
	for _, x := range b {
		seen[x]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}
