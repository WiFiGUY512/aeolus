package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// What a composed config is refused for, of its networks: 6 GHz and
// protected management frames, per-user keys' VLANs, WPA Enterprise, MAC
// sign-in, and passphrases; and SNMP with no way to ask it.

// sixGHzProblems refuses a network offered on 6 GHz by name whose security
// is not allowed there: WPA2 alone, or open (0086). A network whose bands
// are left unset is simply not offered on 6 GHz.
func sixGHzProblems(doc map[string]any) []string {
	var out []string
	nets, _ := doc["network"].(map[string]any)
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		bands, _ := n["bands"].([]any)
		security, _ := n["security"].(string)
		if !slices.Contains(bands, any("6g")) {
			continue
		}
		if _, ok := radio.SixGHzEncryption(security); !ok {
			out = append(out, fmt.Sprintf("network.%s: 6 GHz takes WPA3 or OWE only, not %s; take 6g out of its bands, or make it wpa3-sae, wpa2-wpa3 or owe", id, security))
		}
	}
	return out
}

// pmfProblems refuses protected management frames set on a network that
// does not take WPA2 (0227): WPA3 alone and OWE always require them, and an
// open network has no keys to protect them with.
func pmfProblems(doc map[string]any) []string {
	var out []string
	nets, _ := doc["network"].(map[string]any)
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		security, _ := n["security"].(string)
		if _, set := n["pmf"]; !set || radio.PMFChoice(security) {
			continue
		}
		why := "them required always"
		if security == "open" {
			why = "no keys to protect them with"
		}
		out = append(out, fmt.Sprintf("network.%s: pmf is for a network that takes WPA2; %s has %s", id, security, why))
	}
	return out
}

// radiusProblems refuses a network's second RADIUS server (0376) that is
// its first, which would be no second at all, and one with no first to be
// second to.
func radiusProblems(doc map[string]any) []string {
	var out []string
	nets, _ := doc["network"].(map[string]any)
	ids := make([]string, 0, len(nets))
	for id := range nets {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		n, _ := nets[id].(map[string]any)
		r, _ := n["radius"].(map[string]any)
		b, _ := r["backup"].(map[string]any)
		for _, kind := range []struct {
			key  string
			port float64
			what string
		}{{"auth", 1812, "sign-in"}, {"acct", 1813, "accounting"}} {
			second, _ := b[kind.key+"_server"].(string)
			if second == "" {
				continue
			}
			first, _ := r[kind.key+"_server"].(string)
			if first == "" {
				out = append(out, fmt.Sprintf("network.%s.radius.backup.%s_server: the network has no first %s server for %s to be the second to; set radius.%s_server, or take this out", id, kind.key, kind.what, second, kind.key))
				continue
			}
			p1, p2 := kind.port, kind.port
			if v, ok := r[kind.key+"_port"].(float64); ok {
				p1, p2 = v, v
			}
			if v, ok := b[kind.key+"_port"].(float64); ok {
				p2 = v
			}
			if first == second && p1 == p2 {
				out = append(out, fmt.Sprintf("network.%s.radius.backup.%s_server: %s is the network's first %s server too, at the same port; name another, or take this out", id, kind.key, second, kind.what))
			}
		}
	}
	return out
}

// rateProblems refuses a slowest rate above OpenWrt's own on a 2.4 GHz
// radio that still allows 802.11b (0373): 802.11b's rates are all under 12
// Mbit/s, and a radio told both would offer its clients none of them.
func rateProblems(doc map[string]any) []string {
	radios, _ := doc["radio"].(map[string]any)
	set, _ := radios["2g"].(map[string]any)
	min, _ := set["min_rate"].(float64)
	modes, _ := set["modes"].([]any)
	if min <= 6 || !slices.Contains(modes, any("b")) {
		return nil
	}
	return []string{fmt.Sprintf("radio.2g.min_rate: %v Mbit/s is above every rate of 802.11b, which radio.2g.modes still allows; take b out of its modes, or leave the slowest rate at 6", min)}
}

// portalProblems refuses a portal (0371) on a network that puts some of
// its clients in VLANs of their own, by its keys or its RADIUS server: the
// portal's way to the AP is on the network's own segment alone, and a
// client on another would be sent to a portal it cannot reach.
func portalProblems(doc map[string]any) []string {
	var out []string
	nets, _ := doc["network"].(map[string]any)
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		if kind, _ := n["portal"].(string); kind != "click" && kind != "voucher" {
			continue
		}
		keys, _ := n["keys"].(map[string]any)
		rad, _ := n["radius"].(map[string]any)
		kv, _ := keys["vlans"].([]any)
		rv, _ := rad["vlans"].([]any)
		if len(kv) > 0 || len(rv) > 0 {
			out = append(out, fmt.Sprintf("network.%s: a portal is for a network whose clients are all on its own segment; this one puts some in VLANs of their own", id))
		}
	}
	return out
}

// keyVLANProblems refuses the VLANs a network offers its per-user keys
// (0070), or its RADIUS server (0111, 0112), on a radio whose driver makes
// no AP/VLAN interfaces, by what the AP reported when it enrolled (0082):
// hostapd would fail every network on that radio. A radio reported without
// it, or one another service owns (0081), is not checked.
func keyVLANProblems(doc map[string]any, facts json.RawMessage) []string {
	var f struct {
		Radios []struct {
			Radio    string `json:"radio"`
			Band     string `json:"band"`
			APVLAN   *bool  `json:"ap_vlan"`
			Reserved bool   `json:"reserved"`
		} `json:"radios"`
	}
	if len(facts) == 0 || json.Unmarshal(facts, &f) != nil {
		return nil
	}
	nets, _ := doc["network"].(map[string]any)
	var out []string
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		if n["enabled"] == false {
			continue
		}
		// Which of its VLANs would be rendered: the keys' off WPA Enterprise,
		// the server's on it or with MAC authentication, as the AP's
		// renderer has it.
		security, _ := n["security"].(string)
		enterprise := strings.HasSuffix(security, "-enterprise")
		keys, _ := n["keys"].(map[string]any)
		rad, _ := n["radius"].(map[string]any)
		keyVLANs, _ := keys["vlans"].([]any)
		radiusVLANs, _ := rad["vlans"].([]any)
		if enterprise {
			keyVLANs = nil
		} else if rad["mac_auth"] != true {
			radiusVLANs = nil
		}
		if len(keyVLANs) == 0 && len(radiusVLANs) == 0 {
			continue
		}
		bands := map[string]bool{}
		if list, ok := n["bands"].([]any); ok {
			for _, b := range list {
				if s, ok := b.(string); ok {
					bands[s] = true
				}
			}
		}
		_, onSix := radio.SixGHzEncryption(security)
		var cannot []string
		for _, r := range f.Radios {
			if r.Reserved || r.APVLAN == nil || *r.APVLAN || (len(bands) > 0 && !bands[r.Band]) || (r.Band == "6g" && !onSix) {
				continue
			}
			cannot = append(cannot, r.Radio)
		}
		if len(cannot) > 0 && len(keyVLANs) > 0 {
			out = append(out, fmt.Sprintf("network.%s.keys.vlans: %s cannot put clients in VLANs of their own (the driver has no AP/VLAN interfaces); offer the network on other bands, or give its keys no VLANs", id, strings.Join(cannot, ", ")))
		}
		if len(cannot) > 0 && len(radiusVLANs) > 0 {
			out = append(out, fmt.Sprintf("network.%s.radius.vlans: %s cannot put clients in VLANs of their own (the driver has no AP/VLAN interfaces); offer the network on other bands, or take them out of radius.vlans", id, strings.Join(cannot, ", ")))
		}
	}
	return out
}

// snmpProblems refuses SNMP turned on with no way to query it: no community
// and no v3 user, or a v3 user without both passphrases (0052).
func snmpProblems(doc map[string]any) []string {
	system, _ := doc["system"].(map[string]any)
	snmp, _ := system["snmp"].(map[string]any)
	if snmp["enabled"] != true {
		return nil
	}
	v3, _ := snmp["v3"].(map[string]any)
	var out []string
	if snmp["community"] == nil && v3["user"] == nil {
		out = append(out, "system.snmp: SNMP is on, but neither a community nor a v3 user is set")
	}
	if v3["user"] != nil && (v3["auth"] == nil || v3["privacy"] == nil) {
		out = append(out, "system.snmp.v3: a v3 user needs both an auth and a privacy passphrase")
	}
	return out
}

// enterpriseProblems refuses a WPA Enterprise network the AP could not
// render (0098): one with no RADIUS server or secret to sign in against;
// with per-user keys, which are passphrases; or with 802.11r, whose keys
// for 802.1X are not rendered yet. A server's disconnects (0111) are for WPA
// Enterprise alone, and its VLANs for WPA Enterprise or a network with MAC
// authentication (0112), which has rules of its own: macAuthProblems.
func enterpriseProblems(doc map[string]any) []string {
	nets, _ := doc["network"].(map[string]any)
	var out []string
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		security, _ := n["security"].(string)
		where := "network." + id
		r, _ := n["radius"].(map[string]any)
		if n["enabled"] == false {
			continue
		}
		if !strings.HasSuffix(security, "-enterprise") {
			out = append(out, macAuthProblems(where, security, n, r)...)
			continue
		}
		if r["mac_auth"] == true {
			out = append(out, where+": MAC authentication is for a network that is not WPA Enterprise, which signs each client in as itself already")
		}
		if das, _ := r["das"].(map[string]any); das != nil && das["client"] == nil {
			out = append(out, where+": radius.das needs the address its Disconnect-Requests come from: radius.das.client")
		}
		// Required, with no VLAN offered, nothing would be rendered, and a
		// client the server gives no VLAN would be let in after all.
		if vlans, _ := r["vlans"].([]any); r["vlan_required"] == true && len(vlans) == 0 {
			out = append(out, where+": radius.vlan_required needs the VLANs the server may put clients in: radius.vlans")
		}
		if r["auth_server"] == nil || r["auth_secret"] == nil {
			out = append(out, where+": WPA Enterprise needs a RADIUS server to sign clients in against: radius.auth_server and radius.auth_secret")
		}
		// Its keys' VLANs: the keys themselves can't be on a network that
		// is not WPA2 (change.ErrNotPSK), and an empty list left behind is
		// nothing.
		keys, _ := n["keys"].(map[string]any)
		if vlans, _ := keys["vlans"].([]any); len(vlans) > 0 {
			out = append(out, where+": per-user keys are passphrases, for a WPA2 network; WPA Enterprise signs each client in as itself already")
		}
	}
	return out
}

// macAuthProblems refuses what a network that is not WPA Enterprise could
// not do with a RADIUS server (0112). Without MAC authentication nothing
// asks the server, so VLANs offered to it would put no one anywhere. With
// it: the server must be named; clients are not blocked on the AP too, as
// OpenWrt's deny list turns the server's word off; an open network cannot
// put a device in a VLAN; and a VLAN is offered to keys or to the server,
// not both. A server's disconnects (radius.das) are not rendered here, as
// OpenWrt gives hostapd their secret only for WPA Enterprise: left set, as
// when a network stops being WPA Enterprise, they are unused, as its
// servers are.
func macAuthProblems(where, security string, n, r map[string]any) []string {
	var out []string
	vlans, _ := r["vlans"].([]any)
	if r["mac_auth"] != true {
		if len(vlans) > 0 || r["vlan_required"] == true {
			out = append(out, where+": the RADIUS server's VLANs are for WPA Enterprise, or a network with MAC authentication (radius.mac_auth); "+security+" asks the server nothing")
		}
		if r["passphrases"] == true {
			out = append(out, where+": passphrases from the RADIUS server need MAC authentication (radius.mac_auth): the server is asked for each device's by its MAC")
		}
		return out
	}
	out = append(out, passphraseProblems(where, security, n, r)...)
	if r["auth_server"] == nil || r["auth_secret"] == nil {
		out = append(out, where+": MAC authentication needs a RADIUS server to ask: radius.auth_server and radius.auth_secret")
	}
	if blocked, _ := n["blocked"].([]any); len(blocked) > 0 {
		out = append(out, where+": with MAC authentication, refuse a device at the RADIUS server, not in blocked: the AP's deny list turns the server's word off")
	}
	if len(vlans) > 0 && (security == "open" || security == "owe") {
		out = append(out, where+": on an open network the RADIUS server cannot put a device in a VLAN; give the network a passphrase, or take radius.vlans out")
	}
	if r["vlan_required"] == true && len(vlans) == 0 {
		out = append(out, where+": radius.vlan_required needs the VLANs the server may put clients in: radius.vlans")
	}
	keys, _ := n["keys"].(map[string]any)
	keyVLANs, _ := keys["vlans"].([]any)
	for _, v := range vlans {
		if slices.Contains(keyVLANs, v) {
			out = append(out, fmt.Sprintf("%s: VLAN %v is offered to per-user keys and to the RADIUS server; offer it to one", where, v))
		}
	}
	return out
}

// passphraseProblems refuses what a network that takes each device's
// passphrase from the RADIUS server could not do (0115). Only WPA2 is
// rendered: WPA3 works its key out before the server's passphrase is in
// hand in the way OpenWrt sets it up, and an open network has none. Per-user
// keys are the other way to the same end, and such a network can have none
// (change.ErrRADIUSKeys), so VLANs offered to them would be for no one.
// 802.11r's keys are made from the network's own passphrase, which is not
// used here.
func passphraseProblems(where, security string, n, r map[string]any) []string {
	if r["passphrases"] != true {
		return nil
	}
	var out []string
	if security != "wpa2-psk" {
		out = append(out, where+": passphrases from the RADIUS server are for a WPA2 network (wpa2-psk); "+security+" is not rendered with them")
	}
	keys, _ := n["keys"].(map[string]any)
	if vlans, _ := keys["vlans"].([]any); len(vlans) > 0 {
		out = append(out, where+": keys.vlans offers VLANs to per-user keys, and a network that takes each device's passphrase from the RADIUS server has none; take them out")
	}
	if roaming, _ := n["roaming"].(map[string]any); roaming["ft"] == true {
		out = append(out, where+": 802.11r with passphrases from the RADIUS server is not rendered yet; turn roaming.ft off for it")
	}
	return out
}
