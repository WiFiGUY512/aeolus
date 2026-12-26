package compose

import (
	"fmt"
	"strings"
)

// What a config asks for that the AP itself said it cannot run.

// Reported is what an AP last said it can run; a zero or nil field was not
// reported.
type Reported struct {
	UplinkMTU     int   // what its uplink carries now (0056)
	VXLANLoaded   *bool // whether netifd has loaded vxlan (0057)
	BSSTransition *bool // whether hostapd has 802.11v (0057)
	PortAuth      *bool // whether it can hold a port for sign-in (0383)
	// Gateway is what it has for an internet gateway (0470).
	Gateway *GatewayMeans
}

// GatewayMeans is what an AP said it has for being an internet gateway:
// whether its firewall is on, whether it can use PPPoE, and the ports and
// modems a connection could be on.
type GatewayMeans struct {
	Firewall, PPPoE bool
	Ports, Modems   []string
}

// ReportedProblems holds what an AP's config asks for that the AP said it
// cannot run:
//   - a tunnel its uplink cannot carry now (0056): a tunnel's packets are its
//     MTU plus VXLAN's headers, 50 bytes over IPv4 and 70 over IPv6, and the
//     uplink must carry them whole, as VXLAN endpoints seldom put fragments
//     back together;
//   - a tunnel while netifd has not loaded vxlan, which it does only when
//     it starts (0057);
//   - band steering or BSS transition while hostapd lacks 802.11v, as the
//     line they need would make hostapd refuse its whole config (0057);
//   - an internet gateway's connections on an AP whose firewall is off, or
//     that lacks PPPoE, the port or the modem (0470).
func ReportedProblems(doc map[string]any, r Reported) []string {
	nets, _ := doc["network"].(map[string]any)
	concs, _ := doc["concentrators"].(map[string]any)
	var out []string
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		if n["enabled"] == false {
			continue
		}
		roaming, _ := n["roaming"].(map[string]any)
		// Steering that asks a client to move asks by 802.11v (0138);
		// band_steering is the older name of steering.suggest (0050).
		steering, _ := n["steering"].(map[string]any)
		asks := steering["suggest"] == true || steering["sticky"] == true || steering["balance"] == true || (steering["suggest"] == nil && n["band_steering"] == true)
		if (asks || roaming["btm"] == true) && r.BSSTransition != nil && !*r.BSSTransition {
			out = append(out, fmt.Sprintf("network.%s: band steering and BSS transition need 802.11v, which this AP's hostapd lacks; install a full wpad, such as wpad-mbedtls (0057)", id))
		}
	}
	// Sign-in on a port (0383), where the AP said its hostapd or netifd
	// cannot hold one.
	if r.PortAuth != nil && !*r.PortAuth {
		ports, _ := doc["ports"].(map[string]any)
		for _, name := range sortedKeys(ports) {
			if set, _ := ports[name].(map[string]any); set["sign_in"] != nil {
				out = append(out, fmt.Sprintf("ports.%s.sign_in: this AP cannot hold a port for sign-in: its hostapd or netifd is too old (OpenWrt 25.12 or later, 0383)", name))
			}
		}
	}
	out = append(out, gatewayMeans(doc, r.Gateway)...)
	for _, u := range tunnelUses(doc) {
		if r.VXLANLoaded != nil && !*r.VXLANLoaded {
			out = append(out, fmt.Sprintf("%s: this AP's netifd has not loaded vxlan; restart its network (/etc/init.d/network restart), and install vxlan first if it is missing (0057)", u.where))
		}
		if r.UplinkMTU == 0 {
			continue
		}
		c, _ := concs[u.tunnel].(map[string]any)
		mtu, _ := c["mtu"].(float64)
		addr, _ := c["address"].(string)
		need := int(mtu) + 50
		if strings.Contains(addr, ":") {
			need = int(mtu) + 70
		}
		if need > r.UplinkMTU {
			out = append(out, fmt.Sprintf("%s: tunnel %s's MTU of %d needs %d on the AP's uplink, which carries %d now; raise the uplink's MTU, or leave the tunnel's MTU at its default (0056)",
				u.where, u.tunnel, int(mtu), need, r.UplinkMTU))
		}
	}
	return out
}
