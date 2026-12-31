package rendercheck

import (
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The AP as the internet gateway (0470).

// GatewaySection is the agent's section that says the AP is a gateway: the
// interface its network is on, its connections in order, and what of the
// AP's own config it changed, to put back.
const GatewaySection = "aeolus_gateway"

// The names the agent gives what it makes for a gateway.
const (
	WANZone   = "aeolus_wan"           // the firewall's zone of every internet connection
	wanPrefix = "aeolus_wan_"          // a connection's interface: this and its ID, "-" as "_"
	wanRule   = "aeolus_rule_wan_dhcp" // the one thing let in: the provider's DHCP answers
	wanFwd    = "aeolus_fwd_wan"

	insidePrefix = "aeolus_inside_" // a way to private addresses, by the network's own router
)

// insideTargets are the private addresses a gateway still sends to the
// network's own router, by the end of the route's name.
var insideTargets = map[string]string{"10": "10.0.0.0/8", "172": "172.16.0.0/12", "192": "192.168.0.0/16"}

// WANInterface is the name of a connection's interface on the AP.
func WANInterface(id string) string { return wanPrefix + strings.ReplaceAll(id, "-", "_") }

// WANDevice is the device a connection's traffic goes by: its port, or for
// PPPoE the session's own, named so that it fits in a device's name.
func WANDevice(id, how, port string) string {
	if how == "pppoe" {
		return "awan" + NetHash(id)
	}
	return port
}

// modemProtos are OpenWrt's protocols the agent uses a modem by, each with
// the option that is the APN and the one that is the SIM's PIN.
var modemProtos = map[string]struct{ apn, pin string }{"qmi": {"apn", "pincode"}, "qrtr": {"apn", "pincode"}}

// WANMetric is what a connection's routes cost, by its place: the better,
// the cheaper, so that with the agent stopped the best with a link is used.
func WANMetric(place int) string { return strconv.Itoa(10 * (place + 1)) }

// gateway checks a gateway's connections, each on its port and nowhere else
// in the network; the firewall that lets nothing in from them; and that
// nothing of a gateway is left on an AP that is none.
func (k *checker) gateway(want map[string]any) {
	net, fw, agent := k.c.Package("network"), k.c.Package("firewall"), k.c.Package("aeolus")
	conns := compose.Connections(map[string]any{"gateway": want})
	var made *uci.Section
	if agent != nil {
		made = agent.Named(GatewaySection)
	}
	names := map[string]bool{}
	for _, c := range conns {
		names[WANInterface(c.ID)] = true
	}
	if net != nil {
		for _, s := range net.OfType("interface") {
			if strings.HasPrefix(s.Name, wanPrefix) && !names[s.Name] {
				k.add("network.%s: an internet connection the config does not have", s.Name)
			}
		}
	}
	if net != nil && len(conns) == 0 {
		for _, r := range net.OfType("route") {
			if strings.HasPrefix(r.Name, insidePrefix) {
				k.add("network.%s: the AP is no internet gateway", r.Name)
			}
		}
	}
	if len(conns) == 0 {
		if made != nil {
			k.add("aeolus.%s: the AP is no internet gateway", GatewaySection)
		}
		if fw != nil && fw.Named("aeolus_zone_wan") != nil {
			k.add("firewall.aeolus_zone_wan: the AP is no internet gateway")
		}
		return
	}
	if net == nil || fw == nil || made == nil {
		k.add("gateway: this AP's agent made no internet gateway: it may be older than the setting (0470)")
		return
	}
	at := "aeolus." + GatewaySection
	inside := net.Named(value(made, "inside"))
	if inside == nil || inside.Type != "interface" || strings.HasPrefix(inside.Name, "aeolus_") {
		k.add("%s: inside is %q, want the AP's own interface on the network", at, value(made, "inside"))
		return
	}
	// The network's own router is no way to the internet from a gateway: it
	// would send it back.
	k.option("network."+inside.Name, inside, "defaultroute", "0")
	back := text(want["go_back"])
	if back == "" {
		back = "5"
	}
	k.option(at, made, "go_back", back)
	if checks := list(want["check"]); len(checks) > 0 && !slices.Equal(checks, made.List("check")) {
		k.add("%s: check is %v, want %v", at, made.List("check"), checks)
	}
	var entries, devices []string
	for i, c := range conns {
		how, port := text(c.Set["how"]), text(c.Set["port"])
		name := WANInterface(c.ID)
		dev := WANDevice(c.ID, how, port)
		entry := []string{c.ID, name, port, dev}
		if how == "cellular" {
			entry = append(entry, "modem")
		}
		entries = append(entries, strings.Join(entry, " "))
		devices = append(devices, dev)
		where := "network." + name
		s := net.Named(name)
		if s == nil || s.Type != "interface" {
			k.add("%s: no interface for the connection %s", where, c.ID)
			continue
		}
		k.option(where, s, "metric", WANMetric(i))
		k.option(where, s, "peerdns", "0")
		k.absent(where, s, "defaultroute")
		if how == "cellular" {
			k.modem(where, s, c.Set, net)
			continue
		}
		k.option(where, s, "device", port)
		switch how {
		case "pppoe":
			k.option(where, s, "proto", "pppoe")
			k.option(where, s, "pppname", dev)
			k.option(where, s, "username", text(c.Set["user"]))
			if value(s, "password") != text(c.Set["password"]) {
				k.add("%s: the password is not the one set", where)
			}
		case "fixed":
			k.option(where, s, "proto", "static")
			k.option(where, s, "ipaddr", text(c.Set["address"]))
			k.option(where, s, "gateway", text(c.Set["router"]))
		default:
			k.option(where, s, "proto", "dhcp")
		}
		k.wanPortAlone(where, port, net)
	}
	if got := made.List("connection"); !slices.Equal(got, entries) {
		k.add("%s: connection is %v, want %v", at, got, entries)
	}
	k.insideRoutes(net, inside.Name)
	k.wanFirewall(fw, inside.Name, slices.Sorted(maps.Keys(names)), devices)
}

// modem holds a connection over a modem: by a protocol of OpenWrt's for one,
// with the APN and PIN set and no others, and the modem no other interface's.
func (k *checker) modem(where string, s *uci.Section, set map[string]any, net *uci.Package) {
	p, known := modemProtos[value(s, "proto")]
	if !known {
		k.add("%s: proto is %q, want a modem's", where, value(s, "proto"))
		return
	}
	if value(s, "device") == "" {
		k.add("%s: it names no modem", where)
	}
	if got, want := value(s, p.apn), text(set["apn"]); got != want {
		k.add("%s: %s is %q, want %q", where, p.apn, got, want)
	}
	if value(s, p.pin) != text(set["pin"]) {
		k.add("%s: the PIN is not the one set", where)
	}
	for _, i := range net.OfType("interface") {
		if i.Name != s.Name && value(i, "device") == value(s, "device") && !i.Flag("disabled") {
			k.add("%s: %s uses its modem, %s, too", where, i.Name, value(s, "device"))
		}
	}
}

// insideRoutes holds that the ways to private addresses lead into the
// network, all three by one router. There are none where the AP knows of no
// router there, which it alone can tell.
func (k *checker) insideRoutes(net *uci.Package, inside string) {
	routers := map[string]bool{}
	n := 0
	for _, r := range net.OfType("route") {
		end, ours := strings.CutPrefix(r.Name, insidePrefix)
		if !ours {
			continue
		}
		at := "network." + r.Name
		target, known := insideTargets[end]
		if !known {
			k.add("%s: a route the agent does not make", at)
			continue
		}
		n++
		k.option(at, r, "interface", inside)
		k.option(at, r, "target", target)
		if a, err := netip.ParseAddr(value(r, "gateway")); err != nil || !a.Is4() {
			k.add("%s: gateway is %q, want the network's router", at, value(r, "gateway"))
		}
		routers[value(r, "gateway")] = true
	}
	if n != 0 && n != len(insideTargets) || len(routers) > 1 {
		k.add("network: private addresses go %d ways by %d routers, want %d by one, or none", n, len(routers), len(insideTargets))
	}
}

// wanPortAlone holds that nothing but the connection is on its port: no
// bridge, no VLAN of one, and no interface of the AP's own that is on.
func (k *checker) wanPortAlone(where, port string, net *uci.Package) {
	on := func(dev string) bool { return dev == port || strings.HasPrefix(dev, port+".") }
	for _, d := range net.OfType("device") {
		for _, p := range d.List("ports") {
			if on(p) {
				k.add("%s: its port, %s, is still in the bridge %s", where, port, value(d, "name"))
			}
		}
	}
	for _, v := range net.OfType("bridge-vlan") {
		for _, e := range v.List("ports") {
			if p, _, _ := strings.Cut(e, ":"); on(p) {
				k.add("%s: its port, %s, still carries VLAN %s", where, port, value(v, "vlan"))
			}
		}
	}
	for _, i := range net.OfType("interface") {
		if !strings.HasPrefix(i.Name, "aeolus_") && on(value(i, "device")) && !i.Flag("disabled") {
			k.add("%s: the AP's own interface %s is on its port, %s", where, i.Name, port)
		}
	}
}

// wanFirewall holds the zone of the internet connections: every one of them
// in it and nothing else; nothing let in, but the provider's DHCP answers;
// and the network let out through it.
func (k *checker) wanFirewall(fw *uci.Package, inside string, names, devices []string) {
	zone := fw.Named("aeolus_zone_wan")
	if zone == nil || zone.Type != "zone" {
		k.add("firewall: no zone for the internet connections: nothing would keep the internet out")
		return
	}
	at := "firewall.aeolus_zone_wan"
	for _, o := range [][2]string{{"name", WANZone}, {"input", "REJECT"}, {"forward", "REJECT"}, {"output", "ACCEPT"}, {"masq", "1"}, {"mtu_fix", "1"}} {
		k.option(at, zone, o[0], o[1])
	}
	if !sameSet(zone.List("network"), names) {
		k.add("%s: network is %v, want %v", at, zone.List("network"), names)
	}
	if !sameSet(zone.List("device"), devices) {
		k.add("%s: device is %v, want %v", at, zone.List("device"), devices)
	}
	from := ""
	for _, z := range fw.OfType("zone") {
		if slices.Contains(z.List("network"), inside) {
			from = value(z, "name")
		}
		for _, n := range names {
			if z.Name != zone.Name && slices.Contains(z.List("network"), n) {
				k.add("%s: %s is in the zone %s too", at, n, value(z, "name"))
			}
		}
	}
	out := false
	for _, f := range fw.OfType("forwarding") {
		if value(f, "src") == WANZone || value(f, "src") == "*" {
			k.add("firewall.%s: it lets the internet into %s", f.Name, value(f, "dest"))
		}
		if value(f, "dest") == WANZone && from != "" && value(f, "src") == from {
			out = true
		}
	}
	if !out {
		k.add("firewall.%s: the network, in the zone %q, is not let out to the internet", wanFwd, from)
	}
	for _, typ := range []string{"rule", "redirect"} {
		for _, r := range fw.OfType(typ) {
			if value(r, "src") == WANZone && r.Name != wanRule {
				k.add("firewall.%s: it lets something in from the internet", r.Name)
			}
		}
	}
	if r := fw.Named(wanRule); r != nil {
		for _, o := range [][2]string{{"src", WANZone}, {"proto", "udp"}, {"dest_port", "68"}, {"family", "ipv4"}, {"target", "ACCEPT"}} {
			k.option("firewall."+wanRule, r, o[0], o[1])
		}
		k.absent("firewall."+wanRule, r, "dest")
	} else {
		k.add("firewall.%s: the provider's DHCP answers are not let in", wanRule)
	}
}

// modemsOff checks what OpenWrt is told of modems (0481): that one is off,
// only where the intent has it off, and nothing else. That one the intent
// has off is missing is no fault: its name may be a port's, or the AP's
// OpenWrt cannot turn a modem off, which the AP says of itself.
func (k *checker) modemsOff(want any) {
	off, _ := want.([]any)
	p := k.c.Package("modem")
	if p == nil {
		return
	}
	for _, s := range p.Sections {
		if !strings.HasPrefix(s.Name, "aeolus_") {
			continue // the AP's own
		}
		at := "modem." + s.Name
		if s.Type != "modem" {
			k.add("%s: is a %s, want a modem", at, s.Type)
		}
		if name := value(s, "ifname"); !slices.Contains(off, any(name)) {
			k.add("%s: modem %q is turned off, which is not set", at, name)
		}
		k.option(at, s, "disabled", "1")
	}
}
