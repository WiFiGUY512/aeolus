package rendercheck

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The networks' transports: each one's path in the config, a network that
// switches between two, the VXLAN tunnels and what they carry into the AP's
// own bridge.

// transports checks that every transport a network keeps has its path in
// the network config, and the network's interface is on the primary's path.
// A network with a fallback is switching's to check (0061).
func (k *checker) transports(id string, n map[string]any, concentrators map[string]any) {
	net := k.c.Package("network")
	if net == nil {
		if len(obj(n, "transport")) > 0 && !k.noNet {
			k.add("package network is missing")
			k.noNet = true
		}
		return
	}
	if obj(obj(n, "transport"), "fallback")["type"] != nil {
		k.switching(id, n, concentrators)
		return
	}
	for _, slot := range []string{"primary", "fallback"} {
		t := obj(obj(n, "transport"), slot)
		where := "network." + id + ".transport." + slot
		path := "" // the device the network's interface is on, for this transport
		switch t["type"] {
		case "vlan":
			vlan := text(t["vlan"])
			found := false
			for _, d := range net.OfType("device") {
				if value(d, "type") == "8021q" && value(d, "vid") == vlan {
					found = true
				}
			}
			for _, bv := range net.OfType("bridge-vlan") {
				if value(bv, "vlan") == vlan {
					found = true
				}
			}
			if !found {
				k.add("%s: VLAN %s is not in the network config", where, vlan)
			}
			path = "." + vlan
		case "vxlan":
			path = k.tunnel(where, slot != "primary", t, obj(concentrators, text(t["concentrator"])), true)
		}
		if slot != "primary" || path == "" {
			continue
		}
		iface := net.Named(InterfaceName(id))
		if iface == nil || iface.Type != "interface" {
			k.add("network.%s: no interface %s", id, InterfaceName(id))
		} else if dev := value(iface, "device"); path[0] == '.' && !strings.HasSuffix(dev, path) {
			k.add("network.%s: interface %s is on %q, want the primary's VLAN %s", id, iface.Name, dev, path[1:])
		} else if path[0] != '.' && dev != path {
			k.add("network.%s: interface %s is on %q, want the primary's tunnel bridge %s", id, iface.Name, dev, path)
		}
	}
}

// switching checks a network with a fallback (0061): a bridge of its own,
// br-n and its hash, which its interface is on and in which neither
// transport is configured, as the prober attaches the one that carries the
// network; for a VLAN transport, a veth pair whose VLAN end is in the
// uplink's bridge, untagged in the VLAN; for a VXLAN transport, its tunnel,
// with no bridge of its own, and a fallback's started only in HA mode; and
// the prober's plan, which names them all and says how the network
// switches: report, or automatic with HA mode, failback and hold-down.
func (k *checker) switching(id string, n map[string]any, concentrators map[string]any) {
	net := k.c.Package("network")
	h := NetHash(id)
	sect, br := "aeolus_n"+h, "br-n"+h
	k.plans = append(k.plans, sect)
	b := net.Named(sect)
	if b == nil || b.Type != "device" || value(b, "type") != "bridge" || value(b, "name") != br {
		k.add("network.%s: want a bridge %s of the network's own, as it has a fallback (0061)", sect, br)
		b = nil
	} else if p := b.List("ports"); len(p) > 0 {
		k.add("network.%s: the bridge has %v configured, but the prober attaches the transport that carries the network, so neither may be (0061)", sect, p)
	}
	if iface := net.Named(InterfaceName(id)); iface == nil || iface.Type != "interface" {
		k.add("network.%s: no interface %s", id, InterfaceName(id))
	} else if dev := value(iface, "device"); dev != br {
		k.add("network.%s: interface %s is on %q, want the network's own bridge %s (0061)", id, iface.Name, dev, br)
	}
	uplink := ""
	if a := k.c.Package("aeolus").Named("agent"); a != nil {
		uplink = value(a, "uplink")
	}
	var up *uci.Section
	for _, d := range net.OfType("device") {
		if value(d, "type") == "bridge" && slices.Contains(d.List("ports"), uplink) {
			up = d
		}
	}
	at := "aeolus." + sect
	tr := obj(n, "transport")
	auto := tr["switching"] == "automatic"
	ha, _ := tr["ha"].(bool)
	plan := k.c.Package("aeolus").Named(sect)
	if plan == nil || plan.Type != "switch" {
		k.add("%s: no plan for the prober, which attaches the transport that carries network %s (0061)", at, id)
		plan = nil
	} else {
		k.option(at, plan, "network", id)
		k.option(at, plan, "bridge", br)
		if auto {
			k.option(at, plan, "mode", "automatic")
			k.option(at, plan, "ha", map[bool]string{false: "0", true: "1"}[ha])
			k.option(at, plan, "failback", cmp.Or(text(tr["failback"]), "revertive"))
			k.option(at, plan, "holddown", cmp.Or(text(tr["holddown"]), "300"))
		} else {
			k.option(at, plan, "mode", "report")
			for _, o := range []string{"ha", "failback", "holddown"} {
				if v := value(plan, o); v != "" {
					k.add("%s: %s is %q, but the network does not switch (report mode)", at, o, v)
				}
			}
		}
	}
	mac := ""
	for _, slot := range []string{"primary", "fallback"} {
		t := obj(obj(n, "transport"), slot)
		where := "network." + id + ".transport." + slot
		s := slot[:1]
		switch t["type"] {
		case "vlan":
			vlan := text(t["vlan"])
			end, peer := "av"+s+h, "an"+s+h
			if v := net.Named(sect + "_" + s); v == nil || v.Type != "device" || value(v, "type") != "veth" || value(v, "name") != end || value(v, "peer_name") != peer {
				k.add("network.%s_%s: want a veth pair, %s and %s, for VLAN %s (0061)", sect, s, end, peer, vlan)
			}
			if up == nil || !slices.Contains(up.List("ports"), end) {
				k.add("%s: the veth's VLAN end %s is not in the uplink's bridge", where, end)
			}
			untagged := false
			for _, bv := range net.OfType("bridge-vlan") {
				if value(bv, "vlan") == vlan && slices.Contains(bv.List("ports"), end+":u*") {
					untagged = true
				}
			}
			if !untagged {
				k.add("%s: the veth's VLAN end %s is not untagged in VLAN %s", where, end, vlan)
			}
			if plan != nil {
				k.option(at, plan, slot, peer)
				k.option(at, plan, slot+"_vlan", vlan)
			}
			if mac == "" {
				v, _ := strconv.Atoi(vlan)
				mac = SegmentMAC(k.ap, "vlan", v)
			}
		case "vxlan":
			vni := text(t["vni"])
			k.tunnel(where, slot == "fallback" && !(auto && ha), t, obj(concentrators, text(t["concentrator"])), false)
			if plan != nil {
				k.option(at, plan, slot, TunnelName(vni))
				k.option(at, plan, slot+"_vni", vni)
			}
			if mac == "" {
				v, _ := strconv.Atoi(vni)
				mac = SegmentMAC(k.ap, "vni", v)
			}
		}
	}
	if b != nil && mac != "" {
		k.option("network."+sect, b, "macaddr", mac)
	}
}

// tunnel checks a VXLAN transport's tunnel (0054): the interface named for
// its VNI, to the concentrator, started unless it stands by; its bridge; the
// firewall rule that lets it in; and the MSS clamp below 1500. A fallback
// stands by, but in HA mode (0061). It returns the bridge the network's
// interface goes on.
func (k *checker) tunnel(where string, standby bool, t, conc map[string]any, bridged bool) string {
	net := k.c.Package("network")
	vni := text(t["vni"])
	address := strings.Trim(text(conc["address"]), "[]")
	port := text(conc["port"])
	name := TunnelName(vni)
	at := "network." + name
	s := net.Named(name)
	if s == nil || s.Type != "interface" {
		k.add("%s: no tunnel %s to %s with VNI %s (is the vxlan package installed?)", where, name, address, vni)
		return ""
	}
	proto, peer := "vxlan", "peeraddr"
	if strings.Contains(address, ":") {
		proto, peer = "vxlan6", "peer6addr"
	}
	k.option(at, s, "proto", proto)
	k.option(at, s, peer, address)
	k.option(at, s, "vid", vni)
	got := value(s, "port")
	if got == "" {
		got = "4789" // the vxlan protocol's default
	}
	if got != port {
		k.add("%s: port is %q, want %q", at, got, port)
	}
	k.option(at, s, "mtu", text(conc["mtu"]))
	if link := value(s, "tunlink"); link == "" {
		k.add("%s: tunlink is missing, want the management interface", at)
	} else if l := net.Named(link); l == nil || l.Type != "interface" {
		k.add("%s: tunlink %q names no interface", at, link)
	} else {
		// The tunnel's packets are its MTU plus VXLAN's headers, and the
		// AP's uplink must carry them whole: VXLAN endpoints seldom put
		// fragments back together (0056).
		overhead := 50
		if strings.Contains(address, ":") {
			overhead = 70
		}
		mtu, _ := conc["mtu"].(float64)
		if under, dev := underlayMTU(net, l); int(mtu)+overhead > under {
			if dev != "" {
				link += " (" + dev + ")"
			}
			k.add("%s: an MTU of %d needs %d on the AP's uplink, %s, which carries %d; raise the uplink's MTU, or leave the tunnel's MTU at its default (0056)",
				where, int(mtu), int(mtu)+overhead, link, under)
		}
	}
	// Where it starts (0063): the management interface, or the interface of
	// Aeolus's own on the VLAN the tunnel names. On the VLAN the AP is
	// managed on, that is the management interface (0084).
	start := 0
	if v, ok := conc["underlay_vlan"].(float64); ok {
		start = int(v)
	}
	if start > 0 && k.managedOn(value(s, "tunlink"), start) {
		start = 0
	}
	if link := value(s, "tunlink"); start > 0 && link != StartInterface(start) {
		k.add("%s: tunlink is %q, want %s, as the tunnel starts from VLAN %d (0063)", at, link, StartInterface(start), start)
	} else if start > 0 {
		k.start(start)
	} else if startSection.MatchString(link) {
		k.add("%s: the tunnel starts from %s, want the management interface (0063)", at, link)
	}
	auto := value(s, "auto") != "0"
	if !standby && !auto {
		k.add("%s: the tunnel is not started", at)
	}
	if standby && auto {
		k.add("%s: the fallback's tunnel is started; without HA mode, it waits until the AP needs it (0054, 0061)", at)
	}

	// A tunnel of a network with a fallback has no bridge of its own: the
	// prober attaches it to the network's (0061).
	bridge := name
	if bridged {
		bridge = "br-vx" + vni
		if b := net.Named(name + "_br"); b == nil || b.Type != "device" || value(b, "type") != "bridge" || value(b, "name") != bridge {
			k.add("network.%s_br: want a bridge %s for the tunnel", name, bridge)
		} else if !slices.Contains(b.List("ports"), name) {
			k.add("network.%s_br: the bridge does not carry the tunnel %s", name, name)
		}
	}

	fw := k.c.Package("firewall")
	if fw == nil {
		k.add("%s: package firewall is missing, for the tunnel's rule", where)
		return bridge
	}
	rule := "aeolus_vxlan_" + vni
	if r := fw.Named(rule); r == nil || r.Type != "rule" {
		k.add("firewall.%s: no rule letting the tunnel in from %s", rule, address)
	} else {
		for opt, want := range map[string]string{"proto": "udp", "src_ip": address, "dest_port": port, "target": "ACCEPT"} {
			k.option("firewall."+rule, r, opt, want)
		}
		if start > 0 {
			k.option("firewall."+rule, r, "src", StartZone)
		} else if value(r, "src") == "" {
			k.add("firewall.%s: src is missing, want the management interface's zone", rule)
		}
	}
	if mtu, _ := conc["mtu"].(float64); mtu < 1500 {
		if inc := fw.Named(clampInclude); inc == nil || inc.Type != "include" {
			k.add("%s: MTU %s needs the MSS clamp, firewall.%s (is kmod-nft-bridge installed?)", where, text(conc["mtu"]), clampInclude)
		} else {
			k.option("firewall."+clampInclude, inc, "type", "nftables")
			k.option("firewall."+clampInclude, inc, "path", clampPath)
		}
	}
	return bridge
}

// BridgedName is the interface and device of a VNI a tunnel carries into
// the AP's own bridge (0335), and BridgedPort matches one as a bridge's
// port.
func BridgedName(vni string) string { return "aeolus_b" + vni }

var BridgedPort = regexp.MustCompile(`^aeolus_b[0-9]+$`)

// untaggedVLAN is the VLAN of the uplink's bridge the uplink carries
// untagged, or "" where it carries none, or the bridge filters no VLANs.
func untaggedVLAN(uplink string, vlans []*uci.Section) string {
	for _, bv := range vlans {
		for _, e := range bv.List("ports") {
			if port, flags, _ := strings.Cut(e, ":"); port == uplink && strings.HasPrefix(flags, "u") {
				return value(bv, "vlan")
			}
		}
	}
	return ""
}

// bridged checks each VNI a tunnel carries into the AP's own bridge (0335):
// a VXLAN interface aeolus_b<vni> to the tunnel's far end with its VNI and
// port, bound to no interface and with no MTU of its own, so it takes the
// bridge's (netifd drops a port that cannot); a port of the
// uplink's bridge, untagged in the VLAN its place names, the untagged
// network being the one the uplink carries untagged; and a firewall rule
// letting it in.
func (k *checker) bridged(concs map[string]any) {
	net := k.c.Package("network")
	if net == nil {
		return
	}
	uplink, bridge := k.uplinkBridge()
	var vlans []*uci.Section
	if bridge != nil {
		for _, bv := range net.OfType("bridge-vlan") {
			if value(bv, "device") == value(bridge, "name") {
				vlans = append(vlans, bv)
			}
		}
	}
	for _, id := range keys(concs) {
		conc := obj(concs, id)
		for _, w := range keys(obj(conc, "bridged")) {
			where := "concentrators." + id + ".bridged." + w
			vni := text(obj(obj(conc, "bridged"), w)["vni"])
			address := strings.Trim(text(conc["address"]), "[]")
			port := text(conc["port"])
			name := BridgedName(vni)
			at := "network." + name
			s := net.Named(name)
			if s == nil || s.Type != "interface" {
				k.add("%s: no tunnel %s to %s with VNI %s carried into the AP's bridge (is the vxlan package installed?)", where, name, address, vni)
				continue
			}
			proto, peer := "vxlan", "peeraddr"
			if strings.Contains(address, ":") {
				proto, peer = "vxlan6", "peer6addr"
			}
			k.option(at, s, "proto", proto)
			k.option(at, s, peer, address)
			k.option(at, s, "vid", vni)
			if got := value(s, "port"); (got == "" && port != "4789") || (got != "" && got != port) {
				k.add("%s: port is %q, want %q", at, got, port)
			}
			for _, opt := range []string{"tunlink", "mtu"} {
				if v := value(s, opt); v != "" {
					k.add("%s: %s is %q, want none: a port of the bridge takes the bridge's MTU, which a VXLAN bound to an interface may not reach (0335)", at, opt, v)
				}
			}
			if bridge == nil {
				k.add("%s: the uplink %s is in no bridge to carry it", where, uplink)
				continue
			}
			if !slices.Contains(bridge.List("ports"), name) {
				k.add("%s: %s is not a port of the uplink's bridge %s", where, name, value(bridge, "name"))
			}
			if len(vlans) > 0 {
				vlan := w
				if w == "untagged" {
					vlan = untaggedVLAN(uplink, vlans)
				}
				in := false
				for _, bv := range vlans {
					if value(bv, "vlan") == vlan && slices.Contains(bv.List("ports"), name+":u*") {
						in = true
					}
				}
				if !in {
					k.add("%s: VLAN %q of %s does not carry %s untagged (%s:u*)", where, vlan, value(bridge, "name"), name, name)
				}
			} else if w != "untagged" {
				k.add("%s: the bridge %s has no VLANs, so VLAN %s cannot carry it", where, value(bridge, "name"), w)
			}
			fw := k.c.Package("firewall")
			rule := "aeolus_bridged_" + vni
			if fw == nil {
				k.add("%s: package firewall is missing, for the tunnel's rule", where)
			} else if r := fw.Named(rule); r == nil || r.Type != "rule" {
				k.add("firewall.%s: no rule letting the tunnel in from %s", rule, address)
			} else {
				for opt, want := range map[string]string{"proto": "udp", "src_ip": address, "dest_port": port, "target": "ACCEPT"} {
					k.option("firewall."+rule, r, opt, want)
				}
				if value(r, "src") == "" {
					k.add("firewall.%s: src is missing, want the management interface's zone", rule)
				}
			}
		}
	}
}

// The tunnels Aeolus makes and their bridges, by name (0054).
var (
	tunnelSection = regexp.MustCompile(`^aeolus_([0-9]+)$`)
	bridgeSection = regexp.MustCompile(`^aeolus_[0-9]+_br$`)
)
