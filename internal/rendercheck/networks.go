package rendercheck

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/radio"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The networks on the air: each one's Wi-Fi interface on each radio, the
// VLANs it offers, its 802.11r and its RADIUS servers.

// encryption is the UCI encryption for each security mode. A cipher suffix
// ("psk2+ccmp") is accepted.
// ftOnly is the fast-roaming key management alone of each encryption
// (0429), for a network whose 802.11r is required.
var ftOnly = map[string]string{"psk2": "FT-PSK", "sae": "FT-SAE", "sae-mixed": "FT-SAE FT-PSK", "wpa2": "FT-EAP", "wpa3": "FT-EAP", "wpa3-mixed": "FT-EAP"}

var encryption = map[string]string{
	"open":      "none",
	"owe":       "owe",
	"wpa2-psk":  "psk2",
	"wpa3-sae":  "sae",
	"wpa2-wpa3": "sae-mixed",
	// WPA Enterprise, 802.1X against a RADIUS server (0098).
	"wpa2-enterprise":      "wpa2",
	"wpa3-enterprise":      "wpa3",
	"wpa2-wpa3-enterprise": "wpa3-mixed",
}

var needsKey = map[string]bool{"wpa2-psk": true, "wpa3-sae": true, "wpa2-wpa3": true}

// networks checks the Wi-Fi interfaces against the intent's networks: one
// for each network on each radio of a band it is on. A network that is off
// is passed over.
func (k *checker) networks(doc map[string]any, radios []device) {
	w := k.c.Package("wireless")
	nets := obj(doc, "network")
	expected := map[string]bool{}
	vlanSections := map[string]bool{}
	reaches, portals, shapes := false, false, false
	for _, id := range keys(nets) {
		n := obj(nets, id)
		if on, ok := n["enabled"].(bool); ok && !on {
			continue
		}
		bands := map[string]bool{}
		for _, b := range list(n["bands"]) {
			bands[b] = true
		}
		security, _ := n["security"].(string)
		var ifaces, named []string
		for _, r := range radios {
			if len(bands) > 0 && !bands[r.band] {
				continue
			}
			// WPA2 and open networks are not on 6 GHz (0086).
			if _, ok := radio.SixGHzEncryption(security); r.band == "6g" && !ok {
				continue
			}
			name := IfaceName(id, r.s.Name)
			expected[name] = true
			s := w.Named(name)
			if s == nil || s.Type != "wifi-iface" {
				k.add("network.%s: no wifi-iface %s on %s", id, name, r.s.Name)
				continue
			}
			k.iface(id, n, r, s)
			// A test network's SSIDs carry when they go off, for the agent
			// to turn them off then, the manager reached or not (0179).
			if test, _ := n["test"].(bool); test {
				until, _ := obj(doc, "test_network")["until"].(float64)
				k.option("wireless."+name, s, "aeolus_until", strconv.FormatInt(int64(until), 10))
			}
			ifaces = append(ifaces, name)
			named = append(named, ReachIfname(id, r.s.Name))
		}
		k.transports(id, n, obj(doc, "concentrators"))
		for _, name := range k.offeredVLANs(id, n, ifaces) {
			vlanSections[name] = true
		}
		if reach, _ := n["reach"].(string); reach == "internet" && len(ifaces) > 0 {
			reaches = true
		}
		if len(Shaped(n)) > 0 && len(ifaces) > 0 {
			shapes = true
		}
		if kind := PortalKind(n); kind != "" && len(ifaces) > 0 {
			portals = true
			k.portal(id, n, kind, named)
		}
	}
	// So are the limits and classes (0373).
	if shapes {
		where := "firewall." + trafficInclude
		if inc := k.c.Package("firewall").Named(trafficInclude); inc == nil || inc.Type != "include" {
			k.add("%s is missing: it loads the limits and classes of the networks that have them", where)
		} else {
			k.option(where, inc, "type", "nftables")
			k.option(where, inc, "path", trafficPath)
		}
	}
	// A portal's rules are loaded by the firewall, from the agent's file,
	// and its clients let in to it by a line in the firewall's own input
	// chain (0371).
	if portals {
		fw := k.c.Package("firewall")
		for _, x := range []struct{ name, path, position, chain string }{
			{portalInclude, portalPath, "ruleset-append", ""},
			{portalInInclude, portalInPath, "chain-prepend", "input"},
		} {
			where := "firewall." + x.name
			inc := fw.Named(x.name)
			if inc == nil || inc.Type != "include" {
				k.add("%s is missing: a network's portal needs it", where)
				continue
			}
			k.option(where, inc, "type", "nftables")
			k.option(where, inc, "path", x.path)
			k.option(where, inc, "position", x.position)
			if x.chain != "" {
				k.option(where, inc, "chain", x.chain)
			}
		}
	}
	// The agent's portal has no section for a network that has none.
	for _, s := range k.c.Package("aeolus").OfType("portal") {
		id := value(s, "network")
		if n := obj(nets, id); PortalKind(n) == "" || n["enabled"] == false {
			k.add("aeolus.%s: a portal for network %q, which has none", s.Name, id)
		}
	}
	// What the clients of such networks may reach is loaded by the
	// firewall, from the agent's file (0370).
	if reaches {
		where := "firewall." + reachInclude
		if inc := k.c.Package("firewall").Named(reachInclude); inc == nil || inc.Type != "include" {
			k.add("%s is missing: it loads what the clients of a network that reaches the internet alone may reach", where)
		} else {
			k.option(where, inc, "type", "nftables")
			k.option(where, inc, "path", reachPath)
		}
	}
	for _, s := range w.OfType("wifi-iface") {
		if strings.HasPrefix(s.Name, "aeolus_") && !expected[s.Name] {
			k.add("wireless.%s: no network calls for it", s.Name)
		}
	}
	for _, s := range w.OfType("wifi-vlan") {
		if strings.HasPrefix(s.Name, "aeolus_") && !vlanSections[s.Name] {
			k.add("wireless.%s: no network offers its VLAN", s.Name)
		}
	}
}

// portal checks a portal network's way to the AP (0371): a veth pair, the
// AP's own end with an address of its own, and the agent's portal told the
// network's settings and the interfaces its clients come in by.
func (k *checker) portal(id string, n map[string]any, kind string, named []string) {
	tag := NetHash(id)[:5]
	end, own := PortalEnds(id)
	sect := "aeolus_pt" + tag
	net := k.c.Package("network")
	if v := net.Named(sect + "_v"); v == nil || v.Type != "device" || value(v, "type") != "veth" || value(v, "name") != end || value(v, "peer_name") != own {
		k.add("network.%s_v: want a veth pair, %s and %s, for the portal of network %s (0371)", sect, end, own, id)
	}
	if i := net.Named(sect); i == nil || i.Type != "interface" || value(i, "proto") != "static" || value(i, "device") != own || value(i, "ipaddr") == "" {
		k.add("network.%s: want the AP's own end of the portal's pair, %s, with an address of its own", sect, own)
	}
	p := k.c.Package("aeolus").Named(sect)
	if p == nil || p.Type != "portal" {
		k.add("aeolus.%s is missing: the agent's portal has nothing of network %s", sect, id)
		return
	}
	where := "aeolus." + sect
	session := portalSession
	if v, ok := n["portal_session"].(float64); ok {
		session = int(v)
	}
	title, _ := n["portal_title"].(string)
	said, _ := n["portal_text"].(string)
	// Its text is kept on one line, each line end a backslash and an n.
	said = strings.ReplaceAll(strings.ReplaceAll(said, "\r\n", "\n"), "\n", `\n`)
	for _, x := range [][2]string{
		{"network", id}, {"tag", tag}, {"kind", kind}, {"end", end}, {"own", own}, {"session", strconv.Itoa(session)},
	} {
		k.option(where, p, x[0], x[1])
	}
	// What the site says, where it says anything.
	for _, x := range [][2]string{{"title", title}, {"text", said}} {
		if got := value(p, x[0]); got != x[1] {
			k.add("%s: %s is %q, want %q", where, x[0], got, x[1])
		}
	}
	if got := p.List("ifname"); !slices.Equal(got, named) {
		k.add("%s: ifname is %q, want %q", where, got, named)
	}
	if got, want := p.List("garden"), list(n["portal_garden"]); !slices.Equal(got, want) && (len(got) > 0 || len(want) > 0) {
		k.add("%s: garden is %q, want %q", where, got, want)
	}
}

// offeredVLANs checks the VLANs a network offers its clients: its per-user
// keys' where it is not WPA Enterprise (0070), named k, and the RADIUS
// server's on WPA Enterprise (0111) or with MAC authentication (0112),
// named r. It returns the wifi-vlan sections it expects.
func (k *checker) offeredVLANs(id string, n map[string]any, ifaces []string) []string {
	security, _ := n["security"].(string)
	enterprise := strings.HasSuffix(security, "-enterprise")
	var out []string
	if !enterprise {
		out = append(out, k.vlansOf(id, "keys.vlans", "k", list(obj(n, "keys")["vlans"]), ifaces)...)
	}
	if r := obj(n, "radius"); enterprise || r["mac_auth"] == true {
		out = append(out, k.vlansOf(id, "radius.vlans", "r", list(r["vlans"]), ifaces)...)
	}
	return out
}

// vlansOf checks one set of offered VLANs: for each, a bridge-vlan carrying
// it on the uplink, an interface on it, and a wifi-vlan on the network's
// wifi-ifaces that puts a client there.
func (k *checker) vlansOf(id, field, letter string, vlans, ifaces []string) []string {
	if len(vlans) == 0 {
		return nil
	}
	w, net := k.c.Package("wireless"), k.c.Package("network")
	if net == nil {
		if !k.noNet {
			k.add("package network is missing")
			k.noNet = true
		}
		return nil
	}
	var out []string
	for _, v := range vlans {
		where := fmt.Sprintf("network.%s.%s: VLAN %s", id, field, v)
		iface, section := InterfaceName(id)+"_"+letter+v, InterfaceName(id)+"_"+letter+"v"+v
		out = append(out, section)
		carried := false
		for _, bv := range net.OfType("bridge-vlan") {
			if value(bv, "vlan") == v {
				carried = true
			}
		}
		if !carried {
			k.add("%s: no bridge-vlan carries it", where)
		}
		if i := net.Named(iface); i == nil || i.Type != "interface" || !strings.HasSuffix(value(i, "device"), "."+v) {
			k.add("%s: no interface %s on it", where, iface)
		}
		x := w.Named(section)
		if x == nil || x.Type != "wifi-vlan" {
			k.add("%s: no wifi-vlan %s", where, section)
			continue
		}
		k.option("wireless."+section, x, "vid", v)
		k.option("wireless."+section, x, "name", letter+v)
		if got := x.List("network"); !sameSet(got, []string{iface}) {
			k.add("wireless.%s: network is %v, want %s", section, got, iface)
		}
		if got := x.List("iface"); !sameSet(got, ifaces) {
			k.add("wireless.%s: iface is %v, want %v", section, got, ifaces)
		}
	}
	return out
}

// iface checks one network's interface on one radio, option by option,
// against what the network says.
func (k *checker) iface(id string, n map[string]any, r device, s *uci.Section) {
	where := "wireless." + s.Name
	k.option(where, s, "device", r.s.Name)
	k.option(where, s, "mode", "ap")
	k.option(where, s, "rnr", "1") // a Reduced Neighbor Report everywhere (0087)
	if ssid, _ := n["ssid"].(string); ssid != "" {
		k.option(where, s, "ssid", ssid)
	}
	security, _ := n["security"].(string)
	want, ok := encryption[security]
	if six, allowed := radio.SixGHzEncryption(security); r.band == "6g" && allowed {
		want, ok = six, true // WPA3 alone on 6 GHz (0086)
	}
	if ok {
		got, _ := s.Option("encryption")
		if base, _, _ := strings.Cut(got, "+"); base != want {
			k.add("%s: encryption is %q, want %q for %s", where, got, want, security)
		}
	}
	enc := want
	// Passphrases from the RADIUS server (0115): OpenWrt's ppsk, and no key
	// of the network's own, which hostapd would not use. Anywhere else, no
	// ppsk: it would refuse every device the server gives no passphrase.
	rad := obj(n, "radius")
	ppsk := security == "wpa2-psk" && rad["mac_auth"] == true && rad["passphrases"] == true
	got, _ := s.Option("ppsk")
	switch {
	case ppsk && got != "1":
		k.add("%s: ppsk is %q, want 1: each device's passphrase is the RADIUS server's", where, got)
	case !ppsk && got != "" && got != "0":
		k.add("%s: ppsk is %q, but the network takes no passphrases from a RADIUS server", where, got)
	}
	if ppsk {
		if _, ok := s.Option("key"); ok {
			k.add("%s: a key is set, but each device's passphrase is the RADIUS server's", where)
		}
	} else if needsKey[security] {
		pass, _ := n["passphrase"].(string)
		if key, _ := s.Option("key"); key != pass {
			k.add("%s: key does not match the passphrase", where)
		}
	}
	roaming := obj(n, "roaming")
	// 802.11r roams the keys a client's sign-in made (0423): an open or
	// OWE network signs none in, and has none, whatever roaming.ft says.
	ft, _ := roaming["ft"].(bool)
	ft = ft && !SignsNoneIn(security)
	k.radius(where, security, obj(n, "radius"), s, ft)
	k.ft(where, id, security, n, r.s.Name, s, ft)
	rrm, _ := roaming["rrm"].(bool)
	btm, _ := roaming["btm"].(bool)
	asks := steeredOf(n).asks()
	// Two clients on one radio talk inside the Wi-Fi driver, past the
	// bridge's firewall: a network whose clients reach the internet alone
	// has hostapd keep them apart (0370).
	isolation, _ := n["isolation"].(bool)
	internet, _ := n["reach"].(string)
	for opt, v := range map[string]any{
		"hidden":         n["hidden"],
		"isolate":        isolation || internet == "internet",
		"ieee80211r":     ft,
		"ieee80211k":     rrm || asks, // steering asks through 11k and 11v (0050, 0138)
		"bss_transition": btm || asks,
	} {
		want, _ := v.(bool)
		if s.Flag(opt) != want {
			k.add("%s: %s is %q, want %s", where, opt, value(s, opt), onOff(want))
		}
	}
	// What its clients may reach (0370): held by the AP's firewall, which
	// knows the network's interfaces by a name of their own, and reads
	// from them what they reach besides.
	also := list(n["reach_also"])
	portal := PortalKind(n)
	// What its traffic is held to (0373), which its interfaces say.
	shaped := Shaped(n)
	for _, opt := range []string{"aeolus_rate_down", "aeolus_rate_up", "aeolus_rate_total_down", "aeolus_rate_total_up", "aeolus_class"} {
		if got := value(s, opt); got != shaped[opt] {
			k.add("%s: %s is %q, want %q (are its rate limits and traffic class held? they take kmod-nft-bridge)", where, opt, got, shaped[opt])
		}
	}
	// The name the firewall knows the interface by: of a network whose
	// clients reach the internet alone, of one with a portal (0371), and
	// of one whose traffic is held (0373).
	if internet == "internet" || portal != "" || len(shaped) > 0 {
		if got, _ := s.Option("ifname"); got != ReachIfname(id, r.s.Name) {
			k.add("%s: ifname is %q, want %q for the firewall to know the network's clients by (are kmod-nft-bridge, and for a portal kmod-veth and ucode-mod-socket, installed?)", where, got, ReachIfname(id, r.s.Name))
		}
	} else if got, ok := s.Option("ifname"); ok {
		k.add("%s: ifname is %q, but the firewall holds nothing of this network", where, got)
	}
	if internet == "internet" {
		k.option(where, s, "aeolus_reach", "internet")
		if got := s.List("aeolus_reach_also"); !slices.Equal(got, also) && (len(got) > 0 || len(also) > 0) {
			k.add("%s: aeolus_reach_also is %q, want %q", where, got, also)
		}
	} else {
		if got, ok := s.Option("aeolus_reach"); ok {
			k.add("%s: aeolus_reach is %q, but its clients reach whatever their network does", where, got)
		}
		if got := s.List("aeolus_reach_also"); len(got) > 0 {
			k.add("%s: aeolus_reach_also is %q, but its clients reach whatever their network does", where, got)
		}
	}
	if portal != "" {
		k.option(where, s, "aeolus_portal", portal)
	} else if got, ok := s.Option("aeolus_portal"); ok {
		k.add("%s: aeolus_portal is %q, but the network has no portal", where, got)
	}
	// The clients it refuses, by MAC (0100): none, no MAC filter.
	var blocked []string
	for _, m := range list(n["blocked"]) {
		blocked = append(blocked, strings.ToLower(m))
	}
	sort.Strings(blocked)
	if len(blocked) > 0 {
		k.option(where, s, "macfilter", "deny")
	} else if got, ok := s.Option("macfilter"); ok {
		k.add("%s: macfilter is %q, but no client is blocked", where, got)
	}
	if got := s.List("maclist"); !slices.Equal(got, blocked) && (len(got) > 0 || len(blocked) > 0) {
		k.add("%s: maclist is %q, want %q", where, got, blocked)
	}
	// The most clients, and the DTIM period (0097): unset, left out, so
	// OpenWrt's own hold.
	for opt, field := range map[string]string{"maxassoc": "max_clients", "dtim_period": "dtim"} {
		if v, ok := n[field].(float64); ok {
			k.option(where, s, opt, text(v))
		} else if got, ok := s.Option(opt); ok {
			k.add("%s: %s is %q, want none for network.%s.%s unset", where, opt, got, id, field)
		}
	}
	// Unset, it is left out, so OpenWrt's default holds (0049).
	if v, ok := n["multicast_to_unicast"].(bool); ok {
		k.option(where, s, "multicast_to_unicast", map[bool]string{true: "1", false: "0"}[v])
	} else if got, ok := s.Option("multicast_to_unicast"); ok {
		k.add("%s: multicast_to_unicast is %q, want none, for OpenWrt's default", where, got)
	}
	// So too whether a client the radio says stopped acknowledging is sent
	// off at once (0257).
	if v, ok := n["disassoc_low_ack"].(bool); ok {
		k.option(where, s, "disassoc_low_ack", map[bool]string{true: "1", false: "0"}[v])
	} else if got, ok := s.Option("disassoc_low_ack"); ok {
		k.add("%s: disassoc_low_ack is %q, want none, for OpenWrt's default", where, got)
	}
	// hostapd's own options, which OpenWrt 25.12 has no option for: with
	// 802.11r, the BSS pushes its keys to the network's other key holders,
	// whom it reads from the agent's file (0224); with transition_disable,
	// Transition Disable for the newer way the network has (0297).
	var bss []string
	// 802.11r required (0429): its fast-roaming key management alone, after
	// the line OpenWrt writes, and neither 25.12's RSN overriding nor the
	// port's SAE-EXT-KEY to offer the usual beside it.
	only := ""
	if req, _ := roaming["ft_required"].(bool); ft && req {
		only = ftOnly[enc]
	}
	if ft {
		bss = append(bss, "pmk_r1_push=1", "rxkh_file="+FTDir+"/"+s.Name)
		if only != "" {
			bss = append(bss, "wpa_key_mgmt="+only)
		}
	}
	for _, opt := range []string{"rsn_override", "sae_ext_key"} {
		if only != "" {
			k.option(where, s, opt, "0")
		} else if got, ok := s.Option(opt); ok {
			k.add("%s: %s is %q, but the network's 802.11r is not required", where, opt, got)
		}
	}
	if td := radio.TransitionDisable(security); td != "" && n["transition_disable"] == true {
		bss = append(bss, "transition_disable="+td)
	}
	bss = append(bss, secondRADIUS(security, obj(n, "radius"))...)
	if got := s.List("hostapd_bss_options"); !slices.Equal(got, bss) {
		// Said without the secrets some of its lines hold (0376).
		k.add("%s: hostapd_bss_options is %q, want %q", where, withoutSecrets(got), withoutSecrets(bss))
	}
	// Protected management frames where the network says, but on 6 GHz,
	// where OpenWrt requires them; unset, OpenWrt's default (0227).
	choice, _ := n["pmf"].(string)
	pmf := map[string]string{"optional": "1", "required": "2"}[choice]
	if r.band == "6g" || !radio.PMFChoice(security) {
		pmf = ""
	}
	if pmf != "" {
		k.option(where, s, "ieee80211w", pmf)
	} else if got, ok := s.Option("ieee80211w"); ok {
		k.add("%s: ieee80211w is %q, want none, for OpenWrt's default", where, got)
	}
	if s.Flag("disabled") {
		k.add("%s: disabled", where)
	}
	var ifaces []string
	for _, v := range s.List("network") {
		ifaces = append(ifaces, strings.Fields(v)...)
	}
	if len(ifaces) == 0 {
		k.add("%s: no network interface", where)
	}
	for _, name := range ifaces {
		if i := k.c.Package("network").Named(name); i == nil || i.Type != "interface" {
			k.add("%s: network interface %s does not exist", where, name)
		}
	}
}

// FTDir is where the agent keeps each BSS's 802.11r key holders, a file
// named for its section, which hostapd reads (0224).
const FTDir = "/etc/aeolus-ft"

// FTNASID is the NAS-Identifier of a BSS of a network with 802.11r, as the
// agent makes it (0224): its AP, its radio and its network's hash. Each BSS
// is a key holder of its own by it.
func FTNASID(ap, radio, network string) string {
	return ap + "/" + radio + "/" + NetHash(network)
}

// SignsNoneIn says whether a network's security signs no client in (0423):
// open, and OWE, which encrypts without asking who joins. 802.11r, which
// roams the keys a sign-in made, has nothing to roam there.
func SignsNoneIn(security string) bool {
	return security == "open" || security == "owe"
}

// ft checks 802.11r's key holders and key caching on a network's Wi-Fi
// interface (0224). WPA Enterprise keeps its clients' keys, and takes
// sign-ins ahead of a roam. With 802.11r, keys made of a passphrase are made
// on each AP; the rest are pushed and asked for over the wire, by the BSS's
// own NAS-Identifier, with hostapd reading the others' from the file the
// agent keeps; and the RADIUS server is told the NAS-Identifier set on the
// network.
func (k *checker) ft(where, id, security string, n map[string]any, radio string, s *uci.Section, on bool) {
	enterprise := strings.HasSuffix(security, "-enterprise")
	for _, opt := range []string{"okc", "rsn_preauth"} {
		if s.Flag(opt) != enterprise {
			k.add("%s: %s is %q, want %s for %s", where, opt, value(s, opt), onOff(enterprise), security)
		}
	}
	// WPA Enterprise with 802.11r says it has no SAE password element (0279):
	// OpenWrt 25.12 sets sae_pwe=2 on it, and hostapd's 802.11r answer then
	// claims an RSNXE it never sends (B128).
	if on && enterprise {
		k.option(where, s, "sae_pwe", "0")
	} else if _, ok := s.Option("sae_pwe"); ok {
		k.add("%s: sae_pwe is %q, but only WPA Enterprise with 802.11r sets it", where, value(s, "sae_pwe"))
	}
	extra := []string{"aeolus_ft", "radius_auth_req_attr", "radius_acct_req_attr"}
	if !on {
		for _, opt := range extra {
			if _, ok := s.Option(opt); ok || len(s.List(opt)) > 0 {
				k.add("%s: %s is set, but the network has no 802.11r", where, opt)
			}
		}
		return
	}
	k.option(where, s, "ft_over_ds", "0")
	k.option(where, s, "ft_psk_generate_local", "1")
	k.option(where, s, "aeolus_ft", id)
	if k.ap != "" {
		k.option(where, s, "nasid", FTNASID(k.ap, radio, id))
	} else if got := value(s, "nasid"); got == "" || len(got) > 48 {
		k.add("%s: nasid is %q, want a NAS-Identifier of the BSS's own, of 1 to 48 characters", where, got)
	}
	r := obj(n, "radius")
	var attr []string
	if nas, _ := r["nas_id"].(string); nas != "" && (enterprise || r["mac_auth"] == true) {
		attr = []string{"32:s:" + nas}
	}
	for _, opt := range []string{"radius_auth_req_attr", "radius_acct_req_attr"} {
		if got := s.List(opt); !slices.Equal(got, attr) {
			k.add("%s: %s is %q, want %q", where, opt, got, attr)
		}
	}
}

// radius checks a WPA Enterprise network's RADIUS servers on its Wi-Fi
// interface (0098): the one clients sign in against, at its port, 1812
// unless set, with its secret; accounting, where set, at 1813 unless set,
// with its own secret or the sign-in one; and the NAS-Identifier. Where the
// network offers VLANs, the server's VLAN for a client is taken, and
// required with vlan_required; where a server may disconnect clients, it,
// its secret or the sign-in one, and its port, 3799 unless set (0111). A
// network with MAC authentication has the servers too, and the VLANs, but
// no disconnects (0112). Another network has none of them.
//
// withoutSecrets is hostapd's own lines as they may be said: a shared
// secret's value left out.
func withoutSecrets(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if k, _, ok := strings.Cut(l, "="); ok && strings.HasSuffix(k, "_shared_secret") {
			l = k + "=<secret>"
		}
		out[i] = l
	}
	return out
}

// secondRADIUS is hostapd's own lines for a network's second RADIUS server
// (0376), which OpenWrt's options cannot say: the server, with its port and
// its secret, the first's unless set; accounting's second server likewise,
// where the network has accounting and a second for it; and after how long
// the first is tried again, where that is set. None for a network that
// asks no server, or has no second.
func secondRADIUS(security string, r map[string]any) []string {
	b := obj(r, "backup")
	str := func(m map[string]any, key string) string { v, _ := m[key].(string); return v }
	if (!strings.HasSuffix(security, "-enterprise") && r["mac_auth"] != true) || str(b, "auth_server") == "" || str(r, "auth_server") == "" {
		return nil
	}
	port := func(def int, vs ...any) string {
		for _, v := range vs {
			if f, ok := v.(float64); ok {
				return text(f)
			}
		}
		return strconv.Itoa(def)
	}
	out := []string{"auth_server_addr=" + str(b, "auth_server"), "auth_server_port=" + port(1812, b["auth_port"], r["auth_port"]),
		"auth_server_shared_secret=" + cmp.Or(str(b, "auth_secret"), str(r, "auth_secret"))}
	if str(r, "acct_server") != "" && str(b, "acct_server") != "" {
		out = append(out, "acct_server_addr="+str(b, "acct_server"), "acct_server_port="+port(1813, b["acct_port"], r["acct_port"]),
			"acct_server_shared_secret="+cmp.Or(str(b, "acct_secret"), str(b, "auth_secret"), str(r, "acct_secret"), str(r, "auth_secret")))
	}
	if v, ok := r["retry_primary"].(float64); ok && v > 0 {
		out = append(out, "radius_retry_primary_interval="+text(v))
	}
	return out
}

// With 802.11r, the NAS-Identifier is the BSS's own, which ft checks.
func (k *checker) radius(where, security string, r map[string]any, s *uci.Section, ft bool) {
	opts := []string{"auth_server", "auth_port", "auth_secret", "acct_server", "acct_port", "acct_secret", "nasid",
		"dynamic_vlan", "radius_das_client", "radius_das_secret", "radius_das_port"}
	if ft {
		opts = slices.DeleteFunc(opts, func(o string) bool { return o == "nasid" })
	}
	enterprise := strings.HasSuffix(security, "-enterprise")
	if !enterprise && r["mac_auth"] != true {
		for _, o := range opts {
			if got, ok := s.Option(o); ok {
				k.add("%s: %s is %q, but %s is no WPA Enterprise, and has no MAC authentication", where, o, got, security)
			}
		}
		return
	}
	str := func(key string) string { v, _ := r[key].(string); return v }
	port := func(key string, def int) string {
		if v, ok := r[key].(float64); ok {
			return text(v)
		}
		return strconv.Itoa(def)
	}
	want := map[string]string{"auth_server": str("auth_server"), "auth_port": port("auth_port", 1812), "auth_secret": str("auth_secret"), "nasid": str("nas_id")}
	if str("acct_server") != "" {
		want["acct_server"], want["acct_port"] = str("acct_server"), port("acct_port", 1813)
		want["acct_secret"] = cmp.Or(str("acct_secret"), str("auth_secret"))
	}
	if len(list(r["vlans"])) > 0 {
		want["dynamic_vlan"] = "1"
		if r["vlan_required"] == true {
			want["dynamic_vlan"] = "2"
		}
	}
	if das := obj(r, "das"); enterprise && das["client"] != nil {
		dstr := func(key string) string { v, _ := das[key].(string); return v }
		want["radius_das_client"] = dstr("client")
		want["radius_das_secret"] = cmp.Or(dstr("secret"), str("auth_secret"))
		want["radius_das_port"] = "3799"
		if v, ok := das["port"].(float64); ok {
			want["radius_das_port"] = text(v)
		}
	}
	for _, o := range opts {
		got, _ := s.Option(o)
		if got != want[o] {
			if strings.HasSuffix(o, "_secret") {
				k.add("%s: %s does not match the RADIUS secret", where, o)
			} else {
				k.add("%s: %s is %q, want %q", where, o, got, want[o])
			}
		}
	}
}
