package rendercheck

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The wired side: spanning tree and the bond on the uplink, the Ethernet
// ports, and the interfaces tunnels start from.

// stp checks spanning tree on the uplink's bridge (0095): on, RSTP; off,
// none. An uplink in no bridge cannot loop, and has none to check.
func (k *checker) stp(up map[string]any) {
	on, ok := up["stp"].(bool)
	if !ok {
		return
	}
	_, bridge := k.uplinkBridge()
	if bridge == nil {
		return
	}
	where := "network bridge " + value(bridge, "name")
	if bridge.Flag("stp") != on {
		k.add("%s: stp is %q, want it %s for uplink.stp", where, value(bridge, "stp"), onOff(on))
	}
	if on {
		k.option(where, bridge, "stp_proto", "rstp")
	}
}

// Unbond is the agent's section that keeps a bond Aeolus took apart, as it
// was (0096).
const Unbond = "aeolus_unbond"

// bond checks the uplink's LACP bond (0096). With uplink.bond false, a bond
// that was the uplink is taken apart: its section kept in aeolus_unbond and
// gone from the network; each member in the uplink's bridge where it was, the
// first the AP's uplink; every VLAN the bridge carries on one carried on all
// alike; and spanning tree on, or two ports to one network loop. An uplink
// that was never a bond has nothing to take apart. Otherwise none is kept: a
// bond taken apart is put back.
func (k *checker) bond(up map[string]any) {
	var kept *uci.Section
	if a := k.c.Package("aeolus"); a != nil {
		kept = a.Named(Unbond)
	}
	if up["bond"] != false {
		if kept != nil {
			k.add("aeolus.%s: %s is still taken apart; uplink.bond wants it put back", Unbond, value(kept, "name"))
		}
		return
	}
	link, bridge := k.uplinkBridge()
	n := k.c.Package("network")
	if kept == nil {
		for _, d := range n.OfType("device") {
			if value(d, "type") == "bonding" && value(d, "name") == link {
				k.add("uplink.bond: the uplink %s is still a bond", link)
			}
		}
		return
	}
	name, members := value(kept, "name"), kept.List("ports")
	if len(members) < 2 {
		k.add("aeolus.%s: %s had %d ports; a bond taken apart has two or more", Unbond, name, len(members))
		return
	}
	if link != members[0] {
		k.add("aeolus.agent: the uplink is %q, want %s, the first of %s's ports, for uplink.bond", link, members[0], name)
	}
	for _, d := range n.OfType("device") {
		if value(d, "name") == name {
			k.add("network.%s: %s is still there, though uplink.bond takes it apart", d.Name, name)
		}
	}
	if bridge == nil {
		k.add("uplink.bond: %s's ports are in no bridge", name)
		return
	}
	where := "network bridge " + value(bridge, "name")
	for _, m := range members {
		if !slices.Contains(bridge.List("ports"), m) {
			k.add("%s: %s is not among its ports, for uplink.bond", where, m)
		}
	}
	if slices.Contains(bridge.List("ports"), name) {
		k.add("%s: %s is still among its ports, for uplink.bond", where, name)
	}
	if !bridge.Flag("stp") {
		k.add("%s: spanning tree is off; %s's ports apart in it loop without it", where, name)
	}
	for _, v := range n.OfType("bridge-vlan") {
		if value(v, "device") != value(bridge, "name") {
			continue
		}
		flags := map[string]string{}
		for _, e := range v.List("ports") {
			p, f, _ := strings.Cut(e, ":")
			if p == name {
				k.add("network.%s: VLAN %s is still on %s", v.Name, value(v, "vlan"), name)
			}
			if slices.Contains(members, p) {
				flags[p] = f
			}
		}
		if len(flags) == 0 {
			continue
		}
		for _, m := range members {
			if f, ok := flags[m]; !ok || f != flags[members[0]] {
				k.add("network.%s: VLAN %s is not on %s as on %s, so it would be lost when %s is the path out", v.Name, value(v, "vlan"), m, members[0], m)
			}
		}
	}
}

// ports checks the Ethernet ports the config sets (0053). Only ports in the
// VLAN-filtering bridge the uplink is in count; one the AP does not have is
// not judged. For each: whether it is on, its entries in the bridge's
// bridge-vlan sections, exactly, and that the uplink carries each of its
// VLANs tagged. The uplink itself is the AP's management, and is refused.
func (k *checker) ports(want, concentrators map[string]any) {
	if len(want) == 0 {
		return
	}
	net := k.c.Package("network")
	if net == nil {
		if !k.noNet {
			k.add("package network is missing")
			k.noNet = true
		}
		return
	}
	uplink, bridge := k.uplinkBridge()
	if bridge == nil {
		k.add("ports: the uplink %q is in no bridge", uplink)
		return
	}
	var vlans []*uci.Section
	for _, bv := range net.OfType("bridge-vlan") {
		if value(bv, "device") == value(bridge, "name") {
			vlans = append(vlans, bv)
		}
	}
	// A port is on the AP if it is in a bridge, the uplink's or a tunnel's,
	// or carries an 802.1Q device (0058).
	onAP := func(p string) bool {
		for _, d := range net.OfType("device") {
			if value(d, "type") == "bridge" && slices.Contains(d.List("ports"), p) ||
				value(d, "type") == "8021q" && value(d, "ifname") == p {
				return true
			}
		}
		return false
	}
	for _, p := range keys(want) {
		set := obj(want, p)
		where := "ports." + p
		if !onAP(p) {
			continue
		}
		if p == uplink {
			k.add("%s: the uplink carries the AP's management; Aeolus leaves it alone", where)
			continue
		}
		if on, ok := set["enabled"].(bool); ok {
			got := true
			for _, d := range net.OfType("device") {
				if value(d, "name") == p && value(d, "type") == "" {
					if v, set := d.Option("enabled"); set {
						got = !slices.Contains([]string{"0", "no", "off", "false", "disabled"}, v)
					}
				}
			}
			if got != on {
				k.add("%s: the port is %s, want %s", where, onOff(got), onOff(on))
			}
		}
		// Its speed (0094) is on its device section: that speed, full
		// duplex; auto, none.
		if v, ok := set["speed"]; ok {
			want := text(v)
			var got []string
			for _, d := range net.OfType("device") {
				if value(d, "name") == p && value(d, "type") == "" {
					if sp, has := d.Option("speed"); has {
						got = append(got, sp)
						if want != "auto" && !d.Flag("duplex") {
							k.add("%s: speed %s is set without full duplex", where, sp)
						}
					}
				}
			}
			switch {
			case want == "auto" && len(got) > 0:
				k.add("%s: the speed is %v, want auto", where, got)
			case want != "auto" && (len(got) != 1 || got[0] != want):
				k.add("%s: the speed is %v, want %s", where, got, want)
			}
		}
		mode, _ := set["mode"].(string)
		if mode == "tunnel" {
			k.tunnelPort(where, p, obj(set, "vxlan"), bridge, vlans, concentrators)
			continue
		}
		if mode == "native" {
			// On the uplink's untagged network (0335): in its bridge, and
			// untagged in the VLAN the uplink carries untagged, in no other.
			if !slices.Contains(bridge.List("ports"), p) {
				k.add("%s: the port is not in the uplink's bridge %s", where, value(bridge, "name"))
			}
			want := untaggedVLAN(uplink, vlans)
			for _, bv := range vlans {
				for _, e := range bv.List("ports") {
					if port, flags, _ := strings.Cut(e, ":"); port == p && (value(bv, "vlan") != want || flags != "u*") {
						k.add("%s: VLAN %s is %s, want the port only on the uplink's untagged VLAN %s, untagged", where, value(bv, "vlan"), portEntry(flags), want)
					}
				}
			}
			if want != "" {
				in := false
				for _, bv := range vlans {
					if value(bv, "vlan") == want && slices.Contains(bv.List("ports"), p+":u*") {
						in = true
					}
				}
				if !in {
					k.add("%s: the port is not untagged in VLAN %s, which the uplink carries untagged", where, want)
				}
			}
			continue
		}
		if mode != "access" && mode != "trunk" {
			continue
		}
		if !slices.Contains(bridge.List("ports"), p) {
			k.add("%s: the port is not in the uplink's bridge %s", where, value(bridge, "name"))
		}
		entries := map[string]string{} // VLAN -> u* or t
		if u := text(set["untagged"]); u != "" && u != "0" {
			entries[u] = "u*"
		}
		if mode == "trunk" {
			for _, v := range list(set["tagged"]) {
				entries[v] = "t"
			}
		}
		got := map[string]string{}
		for _, bv := range vlans {
			for _, e := range bv.List("ports") {
				if port, flags, _ := strings.Cut(e, ":"); port == p {
					got[value(bv, "vlan")] = flags
				}
			}
		}
		for _, vlan := range slices.Sorted(maps.Keys(entries)) {
			if got[vlan] != entries[vlan] {
				k.add("%s: VLAN %s is %s, want %s", where, vlan, portEntry(got[vlan]), portEntry(entries[vlan]))
			}
			carried := false
			for _, bv := range vlans {
				if value(bv, "vlan") == vlan && slices.Contains(bv.List("ports"), uplink+":t") {
					carried = true
				}
			}
			if !carried {
				k.add("%s: the uplink %s does not carry VLAN %s tagged", where, uplink, vlan)
			}
		}
		for _, vlan := range slices.Sorted(maps.Keys(got)) {
			if _, ok := entries[vlan]; !ok {
				k.add("%s: VLAN %s is %s, want not on the port", where, vlan, portEntry(got[vlan]))
			}
		}
	}
}

// start checks, once for each VLAN, the interface tunnels start from there
// (0063): on the uplink's bridge at that VLAN, its address by DHCP, its
// routes in a table of their own and its DNS servers unused, in a zone that
// rejects what comes in and what it would forward.
// uplinkBridge is the uplink the agent's package names, and the bridge it is
// in, if any.
func (k *checker) uplinkBridge() (string, *uci.Section) {
	uplink := ""
	if s := k.c.Package("aeolus").Named("agent"); s != nil {
		uplink = value(s, "uplink")
	}
	for _, d := range k.c.Package("network").OfType("device") {
		if value(d, "type") == "bridge" && slices.Contains(d.List("ports"), uplink) {
			return uplink, d
		}
	}
	return uplink, nil
}

// managedOn says whether link is the AP's own interface on VLAN vlan of the
// uplink's bridge, where it is managed, and not one Aeolus made to start
// tunnels from (0084).
func (k *checker) managedOn(link string, vlan int) bool {
	l := k.c.Package("network").Named(link)
	if l == nil || l.Type != "interface" || startSection.MatchString(link) {
		return false
	}
	_, bridge := k.uplinkBridge()
	return bridge != nil && value(l, "device") == value(bridge, "name")+"."+strconv.Itoa(vlan)
}

// start checks the interface tunnels start from on a VLAN (0063), once a
// VLAN: it takes its address by DHCP on that VLAN of the uplink's bridge,
// which the network config must carry, routes by its own table, and sits in
// the firewall zone that keeps what comes in there out of the AP.
func (k *checker) start(vlan int) {
	if k.starts[vlan] {
		return
	}
	if k.starts == nil {
		k.starts = map[int]bool{}
	}
	k.starts[vlan] = true
	name := StartInterface(vlan)
	at := "network." + name
	s := k.c.Package("network").Named(name)
	if s == nil || s.Type != "interface" {
		k.add("%s: no interface for the tunnels that start from VLAN %d (0063)", at, vlan)
		return
	}
	k.option(at, s, "proto", "dhcp")
	if dev := value(s, "device"); !strings.HasSuffix(dev, "."+strconv.Itoa(vlan)) || strings.HasPrefix(dev, "aeolus_") {
		k.add("%s: device is %q, want VLAN %d on the uplink's bridge", at, dev, vlan)
	}
	carried := false
	for _, bv := range k.c.Package("network").OfType("bridge-vlan") {
		if value(bv, "vlan") == strconv.Itoa(vlan) {
			carried = true
		}
	}
	if !carried {
		k.add("%s: VLAN %d is not in the network config, so the uplink does not carry it", at, vlan)
	}
	k.option(at, s, "ip4table", strconv.Itoa(StartTable+vlan))
	k.option(at, s, "peerdns", "0")
	fw := k.c.Package("firewall")
	var zone *uci.Section
	if fw != nil {
		for _, z := range fw.OfType("zone") {
			if value(z, "name") == StartZone {
				zone = z
			}
		}
	}
	if zone == nil || !slices.Contains(zone.List("network"), name) {
		k.add("firewall: want %s in the zone %s, which keeps what comes in on VLAN %d out of the AP (0063)", name, StartZone, vlan)
		return
	}
	for _, opt := range []string{"input", "forward"} {
		k.option("firewall."+zone.Name, zone, opt, "REJECT")
	}
}

// underlayMTU is the MTU of the interface a tunnel runs over, as the AP's
// config sets it (0056): the interface's own mtu, or else its device's, or
// else, for a VLAN on a device (br-lan.1), that device's. Where nothing
// sets one, it is Linux's 1500. It returns the device too, to name it.
func underlayMTU(net *uci.Package, iface *uci.Section) (int, string) {
	dev := value(iface, "device")
	set := func(v string) (int, bool) {
		n, err := strconv.Atoi(v)
		return n, err == nil && n > 0
	}
	if n, ok := set(value(iface, "mtu")); ok {
		return n, dev
	}
	of := func(name string) string {
		for _, d := range net.OfType("device") {
			if value(d, "name") == name {
				return value(d, "mtu")
			}
		}
		return ""
	}
	if n, ok := set(of(dev)); ok {
		return n, dev
	}
	if i := strings.LastIndex(dev, "."); i > 0 {
		if n, ok := set(of(dev[:i])); ok {
			return n, dev
		}
	}
	return 1500, dev
}

// sectionSafe is a port's name as it can stand in a section's name.
var sectionSafe = regexp.MustCompile(`[^a-z0-9_]`)

// tunnelPort checks a port in tunnel mode (0058): it is out of the uplink's
// bridge and its VLANs, and each VNI it carries is on its tunnel's bridge,
// the port itself for the untagged one, and an 802.1Q device of the port,
// <port>.<vlan>, for each tagged one. Each tunnel is checked as a network's
// is, and must be started.
func (k *checker) tunnelPort(where, p string, maps map[string]any, bridge *uci.Section, vlans []*uci.Section, concentrators map[string]any) {
	net := k.c.Package("network")
	if slices.Contains(bridge.List("ports"), p) {
		k.add("%s: the port is still in the uplink's bridge %s", where, value(bridge, "name"))
	}
	for _, bv := range vlans {
		for _, e := range bv.List("ports") {
			if port, _, _ := strings.Cut(e, ":"); port == p {
				k.add("%s: VLAN %s of the uplink's bridge still has the port", where, value(bv, "vlan"))
			}
		}
	}
	for _, vlan := range keys(maps) {
		m := obj(maps, vlan)
		at := where + ".vxlan." + vlan
		vni := text(m["vni"])
		cid, _ := m["tunnel"].(string)
		if k.tunnel(at, false, m, obj(concentrators, cid), true) == "" {
			continue
		}
		member := p
		if vlan != "untagged" {
			member = p + "." + vlan
			name := "aeolus_port_" + sectionSafe.ReplaceAllString(p, "_") + "_" + vlan
			if d := net.Named(name); d == nil || d.Type != "device" || value(d, "type") != "8021q" ||
				value(d, "ifname") != p || value(d, "vid") != vlan || value(d, "name") != member {
				k.add("network.%s: want an 802.1Q device %s, VLAN %s on %s", name, member, vlan, p)
			}
		}
		if b := net.Named(TunnelName(vni) + "_br"); b == nil || !slices.Contains(b.List("ports"), member) {
			k.add("%s: %s is not in the tunnel's bridge br-vx%s", at, member, vni)
		}
		if !k.held("br-vx" + vni) {
			k.add("%s: no interface is on the tunnel's bridge br-vx%s, so netifd never makes it and %s is on nothing; want network.%s_ports, proto none, on it", at, vni, member, TunnelName(vni))
		}
	}
}

// held says whether an interface that takes no address is on a bridge.
// netifd makes a bridge only for an interface on it: a network's, or for a
// VNI that only ports carry, one of its own (0058).
func (k *checker) held(bridge string) bool {
	for _, s := range k.c.Package("network").OfType("interface") {
		if value(s, "device") == bridge && value(s, "proto") == "none" {
			return true
		}
	}
	return false
}

// portEntry says what a bridge-vlan entry's flags make of the VLAN.
func portEntry(flags string) string {
	switch {
	case flags == "u*":
		return "untagged"
	case flags == "t":
		return "tagged"
	case flags == "":
		return "not on the port"
	}
	return fmt.Sprintf("%q", flags)
}

// portSignIn checks sign-in on the ports (0383). A port of the uplink's
// bridge with sign-in set, in a mode that has it in the AP's network, with
// a server for the ports to ask, has netifd's auth on its device, which
// holds it shut until a device has signed in; any other has none, so that
// no port is left shut by a setting that is gone. The daemon's section
// lists exactly the ports held, each with its way, and the server; with
// none held there is no section.
func (k *checker) portSignIn(want, wired map[string]any) {
	net := k.c.Package("network")
	if net == nil {
		return
	}
	uplink, bridge := k.uplinkBridge()
	radius := obj(wired, "radius")
	var held []string
	for _, p := range keys(want) {
		if bridge == nil || p == uplink || !slices.Contains(bridge.List("ports"), p) {
			continue
		}
		set := obj(want, p)
		auth := false
		for _, d := range net.OfType("device") {
			if value(d, "name") == p && value(d, "type") == "" && d.Flag("auth") {
				auth = true
			}
		}
		mode, _ := set["mode"].(string)
		on := set["sign_in"] == "802.1x" && (mode == "native" || mode == "access" || mode == "trunk") &&
			radius["auth_server"] != nil && radius["auth_secret"] != nil
		switch {
		case on && !auth:
			k.add("ports.%s: sign-in is set, and the port's device has no auth: it is open to whoever plugs in", p)
		case !on && auth:
			k.add("ports.%s: the port's device has auth, and no sign-in can be had on it: it is shut", p)
		}
		if on {
			held = append(held, p+" 8021x")
		}
	}
	const where = "aeolus.aeolus_wired"
	s := k.c.Package("aeolus").Named("aeolus_wired")
	if len(held) == 0 {
		if s != nil {
			k.add("%s: no port has sign-in, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "wired" {
		k.add("%s: a port has sign-in, but the section is missing", where)
		return
	}
	if got := s.List("port"); !slices.Equal(got, held) {
		k.add("%s: port is %q, want %q", where, got, held)
	}
	k.option(where, s, "auth_server", text(radius["auth_server"]))
	port := "1812"
	if radius["auth_port"] != nil {
		port = text(radius["auth_port"])
	}
	k.option(where, s, "auth_port", port)
	k.option(where, s, "auth_secret", text(radius["auth_secret"]))
	if radius["nas_id"] != nil {
		k.option(where, s, "nas_id", text(radius["nas_id"]))
	} else if got, has := s.Option("nas_id"); has {
		k.add("%s: nas_id is %q, and none is set", where, got)
	}
}
