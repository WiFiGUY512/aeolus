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

// The prober's plan: what it asks of the internet, the segments it probes,
// the VLANs it watches on the uplink, and the networks it takes off the air.

// internet checks what the prober is told to ask of the internet (0142):
// the agent's path section names the target where system.internet is set,
// and is there only then.
func (k *checker) internet(system map[string]any) {
	const where = "aeolus.aeolus_path"
	s := k.c.Package("aeolus").Named("aeolus_path")
	target, _ := system["internet"].(string)
	if target == "" {
		if s != nil {
			k.add("%s: no internet target is set, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "path" {
		k.add("%s: an internet target is set, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if o != "internet" {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	k.option(where, s, "internet", target)
}

var apHex = regexp.MustCompile(`^ap-([0-9a-f]{12})$`)

// SegmentMAC is the MAC an AP uses on one segment it probes (0060), made
// from its ID ("ap-a0046082275e"): 02 for a VNI, its number in decimal
// digits; 06 for a VLAN, the same; 0a for a VNI above 9999, its last 16
// bits in hex. Between them, the last three bytes of the AP's own MAC. ""
// for an ID that is not an AP's.
func SegmentMAC(ap, kind string, n int) string {
	m := apHex.FindStringSubmatch(ap)
	if m == nil || n < 0 {
		return ""
	}
	first, tail := "02", fmt.Sprintf("%04d", n)
	switch {
	case kind == "vlan":
		first = "06"
	case n > 9999:
		first, tail = "0a", fmt.Sprintf("%04x", n&0xffff)
	}
	h := m[1]
	return fmt.Sprintf("%s:%s:%s:%s:%s:%s", first, h[6:8], h[8:10], h[10:12], tail[:2], tail[2:])
}

// probes checks the prober's plan (0059), in the agent's own package: for
// each tunnel Aeolus made, a probe section named for it, with its tunnel's
// probe interval and every probe address set for its VNI, by a network or a
// tunnel port; and for each port on a tunnel, a guard section naming the
// port, and the devices the loop guard sends on: the port itself, and its
// 802.1Q devices on tunnels. Like the renderer, it takes the tunnels and the
// ports on them from the network config as rendered, which the other checks
// hold to the intent.
func (k *checker) probes(doc map[string]any) {
	net := k.c.Package("network")
	if net == nil {
		return
	}
	type use struct {
		interval string
		address  []string
	}
	uses := map[string]*use{}
	concs := obj(doc, "concentrators")
	add := func(vni, tunnel string, probe any) {
		u := uses[vni]
		if u == nil {
			u = &use{}
			uses[vni] = u
		}
		if iv, ok := obj(concs, tunnel)["probe_interval"]; ok && u.interval == "" {
			u.interval = text(iv)
		}
		if a, ok := probe.(string); ok && !slices.Contains(u.address, a) {
			u.address = append(u.address, a)
		}
	}
	for _, id := range keys(obj(doc, "network")) {
		n := obj(obj(doc, "network"), id)
		if n["enabled"] == false {
			continue
		}
		for _, slot := range []string{"primary", "fallback"} {
			if t := obj(obj(n, "transport"), slot); t["type"] == "vxlan" {
				add(text(t["vni"]), text(t["concentrator"]), t["probe"])
			}
		}
	}
	for _, p := range keys(obj(doc, "ports")) {
		set := obj(obj(doc, "ports"), p)
		if set["mode"] != "tunnel" {
			continue
		}
		for _, vlan := range keys(obj(set, "vxlan")) {
			m := obj(obj(set, "vxlan"), vlan)
			add(text(m["vni"]), text(m["tunnel"]), m["probe"])
		}
	}

	a := k.c.Package("aeolus")
	expected := map[string]bool{}
	for _, s := range net.OfType("interface") {
		m := tunnelSection.FindStringSubmatch(s.Name)
		if p := value(s, "proto"); m == nil || p != "vxlan" && p != "vxlan6" {
			continue
		}
		expected[s.Name] = true
		interval, address := "30", []string(nil)
		if u := uses[m[1]]; u != nil {
			if u.interval != "" {
				interval = u.interval
			}
			address = u.address
		}
		where := "aeolus." + s.Name
		p := a.Named(s.Name)
		if p == nil || p.Type != "probe" {
			k.add("%s: no probe section for the tunnel, which the prober needs (0059)", where)
			continue
		}
		k.option(where, p, "vni", m[1])
		k.option(where, p, "interval", interval)
		if got := p.List("address"); !sameSet(got, address) {
			k.add("%s: probe addresses are %v, want %v", where, got, address)
		}
		// The AP's MAC on the segment: the probe's, for its lease, and the
		// bridge's, so what answers it stays at the AP (0060).
		if k.ap != "" {
			n, _ := strconv.Atoi(m[1])
			want := SegmentMAC(k.ap, "vni", n)
			k.option(where, p, "mac", want)
			if b := net.Named(s.Name + "_br"); b != nil {
				k.option("network."+b.Name, b, "macaddr", want)
			}
		}
	}

	ports := map[string]string{} // an 802.1Q device Aeolus made -> the port under it
	for _, d := range net.OfType("device") {
		if strings.HasPrefix(d.Name, "aeolus_") && value(d, "type") == "8021q" && value(d, "name") != "" {
			ports[value(d, "name")] = value(d, "ifname")
		}
	}
	guards := map[string][]string{}
	for _, b := range net.OfType("device") {
		if !bridgeSection.MatchString(b.Name) {
			continue
		}
		for _, e := range b.List("ports") {
			if strings.HasPrefix(e, "aeolus_") || PortalEnd.MatchString(e) {
				continue // the tunnel itself, or a portal's end (0371)
			}
			p := e
			if q, ok := ports[e]; ok {
				p = q
			}
			if !slices.Contains(guards[p], e) {
				guards[p] = append(guards[p], e)
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(guards)) {
		name := "aeolus_guard_" + sectionSafe.ReplaceAllString(p, "_")
		expected[name] = true
		where := "aeolus." + name
		g := a.Named(name)
		if g == nil || g.Type != "guard" {
			k.add("%s: no loop guard for %s, which is on a tunnel (0059)", where, p)
			continue
		}
		k.option(where, g, "port", p)
		if got := g.List("device"); !sameSet(got, guards[p]) {
			k.add("%s: guards %v, want %v", where, got, guards[p])
		}
	}
	// The VLAN transports of networks with a fallback (0061), and of those
	// that go off the air when lost (0201), each probed on the uplink from
	// the VLAN's own MAC, tagged as the uplink carries it.
	onVLAN := map[string][]string{}
	for _, id := range keys(obj(doc, "network")) {
		n := obj(obj(doc, "network"), id)
		down, _ := obj(n, "transport")["down_when_lost"].(bool)
		if n["enabled"] == false || (obj(obj(n, "transport"), "fallback")["type"] == nil && !down) {
			continue
		}
		for _, slot := range []string{"primary", "fallback"} {
			t := obj(obj(n, "transport"), slot)
			if t["type"] != "vlan" {
				continue
			}
			vlan := text(t["vlan"])
			if _, ok := onVLAN[vlan]; !ok {
				onVLAN[vlan] = []string{}
			}
			if a, ok := t["probe"].(string); ok && !slices.Contains(onVLAN[vlan], a) {
				onVLAN[vlan] = append(onVLAN[vlan], a)
			}
		}
	}
	uplink := ""
	if s := a.Named("agent"); a != nil && s != nil {
		uplink = value(s, "uplink")
	}
	for _, vlan := range slices.Sorted(maps.Keys(onVLAN)) {
		name := "aeolus_vlan" + vlan
		expected[name] = true
		where := "aeolus." + name
		pr := a.Named(name)
		if pr == nil || pr.Type != "probe" {
			k.add("%s: no probe for VLAN %s, which a network with a fallback, or one that goes off the air when lost, uses (0061, 0201)", where, vlan)
			continue
		}
		k.option(where, pr, "vlan", vlan)
		k.option(where, pr, "device", uplink)
		tagged := "0"
		for _, bv := range net.OfType("bridge-vlan") {
			if value(bv, "vlan") == vlan && slices.Contains(bv.List("ports"), uplink+":t") {
				tagged = "1"
			}
		}
		k.option(where, pr, "tagged", tagged)
		k.option(where, pr, "interval", "30")
		if got := pr.List("address"); !sameSet(got, onVLAN[vlan]) {
			k.add("%s: probe addresses are %v, want %v", where, got, onVLAN[vlan])
		}
		if k.ap != "" {
			v, _ := strconv.Atoi(vlan)
			k.option(where, pr, "mac", SegmentMAC(k.ap, "vlan", v))
		}
	}
	for _, name := range k.downPlans {
		expected[name] = true
	}
	for _, name := range k.plans {
		expected[name] = true
	}
	for _, name := range k.watches(doc, uplink) {
		expected[name] = true
	}
	expected["aeolus_rrm"] = true        // radio resource management's, which k.rrm judges (0073)
	expected["aeolus_gi"] = true         // the 802.11ax guard interval's, which k.guardInterval judges (0089)
	expected["aeolus_power"] = true      // the transmit power held with iw, which k.radioPower judges (0349)
	expected["aeolus_radios_off"] = true // the radios Aeolus turned off, which k.radiosOff judges (0238)
	expected["aeolus_journey"] = true    // captures of failed attempts set off, which k.captures judges (0135)
	expected["aeolus_mdns"] = true       // the AP's own name under .local not answered for, which k.ownName judges (0488)
	expected["aeolus_radar"] = true      // the radar survey, which k.radarSurvey judges (0490)
	expected["aeolus_leds"] = true       // what the LEDs are to do, which k.leds judges (0491)
	expected["aeolus_path"] = true       // the internet target, which k.internet judges (0142)
	expected["aeolus_ble"] = true        // the Bluetooth radio lent to Home Assistant, which k.ble judges (0156)
	expected["aeolus_steer"] = true      // the networks whose clients are steered, which k.steer judges (0138)
	expected["aeolus_hold"] = true       // a test window, which k.hold judges (0344)
	expected["aeolus_wired"] = true      // the ports with sign-in, which k.portSignIn judges (0383)
	expected[GatewaySection] = true      // the internet gateway's connections, which k.gateway judges (0470)
	expected[Unbond] = true              // a bond taken apart, which k.bond judges (0096)
	if a != nil {
		for _, s := range a.Sections {
			// A portal's section is judged with its network (0371).
			if s.Type == "portal" {
				continue
			}
			if strings.HasPrefix(s.Name, "aeolus_") && !expected[s.Name] {
				k.add("aeolus.%s: no tunnel, tunnel port, network with a fallback or VLAN on the uplink calls for it", s.Name)
			}
		}
	}
}

// watches checks the VLANs the prober watches on the uplink (0064): a watch
// section for each VLAN the intent needs there, for a network's VLAN
// transport, a port's VLANs on this AP, or a tunnel's start (0063), as the
// uplink carries it, tagged or not, with the AP's MAC on the VLAN. A VLAN the
// uplink doesn't carry is the other checks' to report. It returns the
// sections it expects.
func (k *checker) watches(doc map[string]any, uplink string) []string {
	net := k.c.Package("network")
	var up *uci.Section
	for _, d := range net.OfType("device") {
		if uplink != "" && value(d, "type") == "bridge" && slices.Contains(d.List("ports"), uplink) {
			up = d
		}
	}
	if up == nil {
		return nil
	}
	need := map[int]bool{}
	for _, id := range keys(obj(doc, "network")) {
		n := obj(obj(doc, "network"), id)
		if n["enabled"] == false {
			continue
		}
		for _, slot := range []string{"primary", "fallback"} {
			if t := obj(obj(n, "transport"), slot); t["type"] == "vlan" {
				if v, ok := t["vlan"].(float64); ok {
					need[int(v)] = true
				}
			}
		}
	}
	for _, p := range keys(obj(doc, "ports")) {
		set := obj(obj(doc, "ports"), p)
		if mode := set["mode"]; mode != "access" && mode != "trunk" || p == uplink || !slices.Contains(up.List("ports"), p) {
			continue
		}
		if v, ok := set["untagged"].(float64); ok && v > 0 {
			need[int(v)] = true
		}
		if set["mode"] == "trunk" {
			for _, v := range asSlice(set["tagged"]) {
				if v, ok := v.(float64); ok {
					need[int(v)] = true
				}
			}
		}
	}
	for _, s := range net.OfType("interface") {
		if startSection.MatchString(s.Name) {
			v, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(s.Name, "aeolus_vlan"), "_tunnels"))
			need[v] = true
		}
	}
	// And the one a border router's backbone is on (0387).
	if s := net.Named(iotBackbone); s != nil {
		dev := value(s, "device")
		if i := strings.LastIndex(dev, "."); i >= 0 {
			if v, err := strconv.Atoi(dev[i+1:]); err == nil {
				need[v] = true
			}
		}
	}
	a := k.c.Package("aeolus")
	var names []string
	for _, v := range slices.Sorted(maps.Keys(need)) {
		vlan := strconv.Itoa(v)
		entry, carried := "", false
		for _, bv := range net.OfType("bridge-vlan") {
			if value(bv, "device") != value(up, "name") || value(bv, "vlan") != vlan {
				continue
			}
			for _, e := range bv.List("ports") {
				if port, flags, _ := strings.Cut(e, ":"); port == uplink {
					entry, carried = flags, true
				}
			}
		}
		if !carried {
			continue
		}
		name := "aeolus_watch" + vlan
		names = append(names, name)
		where := "aeolus." + name
		w := a.Named(name)
		if w == nil || w.Type != "watch" {
			k.add("%s: no watch for VLAN %d, which the AP carries on its uplink for the intent; the prober tells from it whether the VLAN reaches the AP (0064)", where, v)
			continue
		}
		k.option(where, w, "vlan", vlan)
		k.option(where, w, "device", uplink)
		k.option(where, w, "tagged", map[bool]string{false: "0", true: "1"}[strings.Contains(entry, "t")])
		if k.ap != "" {
			k.option(where, w, "mac", SegmentMAC(k.ap, "vlan", v))
		}
	}
	return names
}

// downs checks the prober's plan for each network that goes off the air on
// this AP while it cannot reach its way on (0201): what it is judged by,
// the switch of a network with a fallback, else its tunnel's probe by VNI
// or its VLAN's; and the network's Wi-Fi sections here.
func (k *checker) downs(doc map[string]any) {
	wl, a := k.c.Package("wireless"), k.c.Package("aeolus")
	for _, id := range keys(obj(doc, "network")) {
		n := obj(obj(doc, "network"), id)
		tr := obj(n, "transport")
		if on, _ := tr["down_when_lost"].(bool); !on || n["enabled"] == false || wl == nil {
			continue
		}
		var ifaces []string
		for _, r := range wl.OfType("wifi-device") {
			if s := wl.Named(IfaceName(id, r.Name)); s != nil && s.Type == "wifi-iface" {
				ifaces = append(ifaces, s.Name)
			}
		}
		if len(ifaces) == 0 {
			continue
		}
		slices.Sort(ifaces)
		p := obj(tr, "primary")
		via := ""
		switch {
		case obj(tr, "fallback")["type"] != nil:
			via = "switch"
		case p["type"] == "vxlan":
			via = text(p["vni"])
		case p["type"] == "vlan":
			via = "vlan" + text(p["vlan"])
		}
		sect := "aeolus_down_" + NetHash(id)
		k.downPlans = append(k.downPlans, sect)
		at := "aeolus." + sect
		var plan *uci.Section
		if a != nil {
			plan = a.Named(sect)
		}
		if plan == nil || plan.Type != "down" {
			k.add("%s: no plan for the prober, which takes network %s off the air while it cannot reach its way on (0201)", at, id)
			continue
		}
		k.option(at, plan, "network", id)
		k.option(at, plan, "via", via)
		if got := plan.List("iface"); !slices.Equal(got, ifaces) {
			k.add("%s: its Wi-Fi sections are %v, want %v", at, got, ifaces)
		}
	}
}
