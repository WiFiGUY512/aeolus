package compose

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// What a composed config is refused for, of its wired side: the uplink's
// bond, the ports' VLANs, and the tunnels: those an AP cannot run, what
// they carry into its bridge, their far ends and their ports.

// uplinkProblems refuses a bond taken apart without spanning tree (0096):
// its ports, apart in one bridge to one network, would loop.
func uplinkProblems(doc map[string]any) []string {
	up, _ := doc["uplink"].(map[string]any)
	if up["bond"] == false && up["stp"] != true {
		return []string{"uplink.bond: taking the bond apart needs spanning tree on (uplink.stp), or its two ports to one network loop"}
	}
	return nil
}

// portProblems refuses port VLANs the AP could not render as asked
// (0053): an access port without its one untagged VLAN, or with tagged
// ones; a VLAN both untagged and tagged; VLANs with no mode to carry them;
// and LACP, which is not applied yet.
func portProblems(doc map[string]any) []string {
	ports, _ := doc["ports"].(map[string]any)
	var out []string
	for _, name := range sortedKeys(ports) {
		set, _ := ports[name].(map[string]any)
		where := "ports." + name
		untagged, _ := set["untagged"].(float64)
		tagged, _ := set["tagged"].([]any)
		switch set["mode"] {
		case "access":
			if untagged == 0 {
				out = append(out, where+": an access port needs its untagged VLAN")
			}
			if len(tagged) > 0 {
				out = append(out, where+": an access port carries no tagged VLANs")
			}
		case "trunk":
			for _, v := range tagged {
				if v, _ := v.(float64); untagged != 0 && v == untagged {
					out = append(out, fmt.Sprintf("%s: VLAN %d is both untagged and tagged", where, int(v)))
				}
			}
		case "tunnel":
			out = append(out, tunnelPortProblems(doc, where, set)...)
		case "lacp":
			out = append(out, where+": LACP is not applied yet")
		case nil:
			if set["untagged"] != nil || set["tagged"] != nil {
				out = append(out, where+": VLANs are set, but not the mode that carries them (access or trunk)")
			}
		}
		// Sign-in (0383): only a port in the AP's network can be held for
		// it, and there must be a server to ask.
		if set["sign_in"] != nil {
			switch set["mode"] {
			case "native", "access", "trunk":
			default:
				out = append(out, where+".sign_in: sign-in needs the port in the AP's network: its mode native, access or trunk")
			}
			radius, _ := obj(doc, "wired")["radius"].(map[string]any)
			if radius["auth_server"] == nil || radius["auth_secret"] == nil {
				out = append(out, where+".sign_in: no RADIUS server is set for the ports (wired.radius.auth_server and auth_secret)")
			}
		}
	}
	return out
}

// obj is a map's member that is a map, or an empty one.
func obj(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

// tunnelUse is one VNI an AP's config carries over a tunnel: a network's
// transport, or one a tunnel port maps (0058).
type tunnelUse struct {
	where     string // the field it is set at, for messages
	network   string // the network that uses it, or "" for a port
	port      string // the port that uses it, or "" for a network
	fallback  bool   // a network's fallback, which waits until switching starts it
	switching bool   // a transport of a network with a fallback (0061)
	vni       int
	tunnel    string
}

// tunnelUses lists every VNI an AP's config carries over a tunnel.
func tunnelUses(doc map[string]any) []tunnelUse {
	var out []tunnelUse
	nets, _ := doc["network"].(map[string]any)
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		if n["enabled"] == false {
			continue // not rendered
		}
		transport, _ := n["transport"].(map[string]any)
		for _, slot := range slots {
			t, _ := transport[slot].(map[string]any)
			vni, ok := t["vni"].(float64)
			if t["type"] != "vxlan" || !ok {
				continue
			}
			cid, _ := t["concentrator"].(string)
			_, switching := transport["fallback"].(map[string]any)
			out = append(out, tunnelUse{where: "network." + id + ".transport." + slot, network: id, fallback: slot == "fallback", switching: switching, vni: int(vni), tunnel: cid})
		}
	}
	ports, _ := doc["ports"].(map[string]any)
	for _, name := range sortedKeys(ports) {
		p, _ := ports[name].(map[string]any)
		if p["mode"] != "tunnel" {
			continue
		}
		maps, _ := p["vxlan"].(map[string]any)
		for _, vlan := range sortedKeys(maps) {
			m, _ := maps[vlan].(map[string]any)
			vni, ok := m["vni"].(float64)
			cid, _ := m["tunnel"].(string)
			if !ok || cid == "" {
				continue
			}
			out = append(out, tunnelUse{where: "ports." + name + ".vxlan." + vlan, port: name, vni: int(vni), tunnel: cid})
		}
	}
	return out
}

// tunnelProblems refuses tunnels an AP cannot run (0054, 0058). An AP runs
// one tunnel per VNI, so two networks on one VNI would become one, a
// network's primary and fallback cannot share one yet, one VNI cannot reach
// two tunnels, and a port cannot use a VNI that waits as a network's
// fallback. A tunnel needs its far end's IP address, as names do not resolve
// reliably on an AP.
func tunnelProblems(doc map[string]any) []string {
	concs, _ := doc["concentrators"].(map[string]any)
	var out []string
	slotOf := map[string]map[int]string{} // network -> VNI -> the slot that has it
	nets := map[int][]string{}            // VNI -> the networks that use it
	tunnels := map[int][]string{}         // VNI -> the tunnels it reaches
	fallbackOf := map[int]string{}        // VNI -> the network whose fallback it is
	switchingOf := map[int]string{}       // VNI -> the network with a fallback whose tunnel it is (0061)
	portsOn := map[int][]string{}         // VNI -> the ports that carry it
	for _, u := range tunnelUses(doc) {
		if !slices.Contains(tunnels[u.vni], u.tunnel) {
			tunnels[u.vni] = append(tunnels[u.vni], u.tunnel)
		}
		c, _ := concs[u.tunnel].(map[string]any)
		if addr, _ := c["address"].(string); addr != "" && net.ParseIP(strings.Trim(addr, "[]")) == nil {
			out = append(out, fmt.Sprintf("%s: tunnel %s's address %q is not an IP address", u.where, u.tunnel, addr))
		}
		if u.port != "" {
			if !slices.Contains(portsOn[u.vni], u.port) {
				portsOn[u.vni] = append(portsOn[u.vni], u.port)
			}
			continue
		}
		slot := "primary"
		if u.fallback {
			slot = "fallback"
			fallbackOf[u.vni] = u.network
		} else if u.switching {
			switchingOf[u.vni] = u.network
		}
		if slotOf[u.network] == nil {
			slotOf[u.network] = map[int]string{}
		}
		if other, ok := slotOf[u.network][u.vni]; ok {
			out = append(out, fmt.Sprintf("network.%s.transport: the %s and the %s both use VNI %d; an AP runs one tunnel per VNI", u.network, other, slot, u.vni))
			continue
		}
		slotOf[u.network][u.vni] = slot
		nets[u.vni] = append(nets[u.vni], u.network)
	}
	vnis := make([]int, 0, len(tunnels))
	for v := range tunnels {
		vnis = append(vnis, v)
	}
	sort.Ints(vnis)
	for _, v := range vnis {
		if len(nets[v]) > 1 {
			out = append(out, fmt.Sprintf("VNI %d: networks %s would share one tunnel at this AP, and so become one network", v, strings.Join(nets[v], " and ")))
		}
		if len(tunnels[v]) > 1 {
			out = append(out, fmt.Sprintf("VNI %d: it reaches tunnels %s at this AP, and an AP runs one tunnel per VNI", v, strings.Join(tunnels[v], " and ")))
		}
		if fallbackOf[v] != "" && len(portsOn[v]) > 0 {
			out = append(out, fmt.Sprintf("VNI %d: it is network %s's fallback here, which waits until switching starts it, so port %s cannot carry it", v, fallbackOf[v], strings.Join(portsOn[v], " and ")))
		} else if switchingOf[v] != "" && len(portsOn[v]) > 0 {
			out = append(out, fmt.Sprintf("VNI %d: network %s has a fallback, so the AP moves its tunnel into and out of the network's own bridge (0061), and port %s cannot carry it", v, switchingOf[v], strings.Join(portsOn[v], " and ")))
		}
	}
	out = append(out, bridgedProblems(concs, nets, portsOn)...)
	// The AP's MAC on a segment ends in the VNI's last 16 bits above 9999,
	// so two such VNIs that agree there would share one (0060).
	byMAC := map[int]int{}
	for _, v := range vnis {
		if v <= 9999 {
			continue
		}
		if other, ok := byMAC[v&0xffff]; ok {
			out = append(out, fmt.Sprintf("VNI %d and VNI %d would give this AP one MAC on both segments: VNIs above 9999 must differ in their last 16 bits at an AP (0060)", other, v))
			continue
		}
		byMAC[v&0xffff] = v
	}
	return out
}

// bridgedProblems refuses VNIs a tunnel carries into the AP's own bridge
// (0335) that the AP cannot run: from a tunnel with no IP address, or on a
// VNI a network or a port uses there, or another such: two tunnels on one
// VNI and port cannot both start.
func bridgedProblems(concs map[string]any, nets, portsOn map[int][]string) []string {
	ids := make([]string, 0, len(concs))
	for id := range concs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []string
	on := map[int]string{}
	for _, id := range ids {
		c, _ := concs[id].(map[string]any)
		bridged, _ := c["bridged"].(map[string]any)
		if len(bridged) == 0 {
			continue
		}
		if addr, _ := c["address"].(string); net.ParseIP(strings.Trim(addr, "[]")) == nil {
			out = append(out, fmt.Sprintf("concentrators.%s: its address %q is not an IP address", id, addr))
			continue
		}
		wheres := make([]string, 0, len(bridged))
		for w := range bridged {
			wheres = append(wheres, w)
		}
		sort.Strings(wheres)
		for _, w := range wheres {
			m, _ := bridged[w].(map[string]any)
			f, _ := m["vni"].(float64)
			vni := int(f)
			at := fmt.Sprintf("concentrators.%s.bridged.%s", id, w)
			switch {
			case len(nets[vni]) > 0:
				out = append(out, fmt.Sprintf("%s: VNI %d is network %s's here; a VNI carried into the AP's bridge needs one of its own", at, vni, strings.Join(nets[vni], " and ")))
			case len(portsOn[vni]) > 0:
				out = append(out, fmt.Sprintf("%s: VNI %d is port %s's here; a VNI carried into the AP's bridge needs one of its own", at, vni, strings.Join(portsOn[vni], " and ")))
			case on[vni] != "":
				out = append(out, fmt.Sprintf("%s: VNI %d is carried into the AP's bridge by %s too", at, vni, on[vni]))
			default:
				on[vni] = at
			}
		}
	}
	return out
}

// farEndProblems refuses a network whose VXLAN fallback goes to the same far
// end as its VXLAN primary: by the same tunnel, or another to the same
// address. It would fail with the primary, so it could never stand in for
// it (Griff, 2026-10-06).
func farEndProblems(doc map[string]any) []string {
	concs, _ := doc["concentrators"].(map[string]any)
	nets, _ := doc["network"].(map[string]any)
	var out []string
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		transport, _ := n["transport"].(map[string]any)
		p, _ := transport["primary"].(map[string]any)
		f, _ := transport["fallback"].(map[string]any)
		if p["type"] != "vxlan" || f["type"] != "vxlan" {
			continue
		}
		pc, _ := p["concentrator"].(string)
		fc, _ := f["concentrator"].(string)
		if pc == "" || fc == "" {
			continue
		}
		pa, fa := farEnd(concs, pc), farEnd(concs, fc)
		switch {
		case pc == fc:
			out = append(out, fmt.Sprintf("network.%s.transport.fallback: it uses tunnel %s, as the primary does, so it would fail with it: pick a tunnel to another far end, or a VLAN", id, pc))
		case pa != nil && fa != nil && pa.Equal(fa):
			out = append(out, fmt.Sprintf("network.%s.transport.fallback: tunnel %s goes to %s, as the primary's tunnel %s does, so it would fail with it: pick a tunnel to another far end, or a VLAN", id, fc, pa, pc))
		}
	}
	return out
}

// farEnd is a tunnel's far end, as an IP address, or nil.
func farEnd(concs map[string]any, id string) net.IP {
	c, _ := concs[id].(map[string]any)
	addr, _ := c["address"].(string)
	return net.ParseIP(strings.Trim(addr, "[]"))
}

// tunnelPortProblems refuses a tunnel port's VNIs the AP could not carry as
// asked (0058): none at all, a VLAN off the wire's range, a mapping without
// its tunnel or VNI, a tunnel not set where the AP is, and one VNI on two of
// the port's VLANs.
func tunnelPortProblems(doc map[string]any, where string, set map[string]any) []string {
	concs, _ := doc["concentrators"].(map[string]any)
	maps, _ := set["vxlan"].(map[string]any)
	if len(maps) == 0 {
		return []string{where + ": a tunnel port carries no VNIs yet"}
	}
	var out []string
	seen := map[int]string{}
	for _, vlan := range sortedKeys(maps) {
		at := where + ".vxlan." + vlan
		if n, err := strconv.Atoi(vlan); vlan != "untagged" && (err != nil || n < 1 || n > 4094) {
			out = append(out, fmt.Sprintf("%s: VLAN %s is not one from 1 to 4094", at, vlan))
		}
		m, _ := maps[vlan].(map[string]any)
		cid, _ := m["tunnel"].(string)
		vni, ok := m["vni"].(float64)
		if cid == "" || !ok {
			out = append(out, at+": needs both its tunnel and its VNI")
			continue
		}
		if concs[cid] == nil {
			out = append(out, fmt.Sprintf("%s: tunnel %s is not set where this AP is", at, cid))
		}
		if other, ok := seen[int(vni)]; ok {
			out = append(out, fmt.Sprintf("%s: VNI %d is on VLAN %s of this port already", at, int(vni), other))
		}
		seen[int(vni)] = vlan
	}
	return out
}
