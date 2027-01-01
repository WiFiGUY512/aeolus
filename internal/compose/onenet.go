package compose

import "slices"

// OneNetwork is the SSIDs of an AP's networks where they are all one private
// network, as a home's one flat LAN is (0487), and the VLAN they are on: nil
// where they are not. A network on another VLAN or on a tunnel, or one that
// puts some of its clients in VLANs of their own, makes them more than one.
// One that takes in strangers makes them no private network: open or OWE, a
// guest portal, or clients kept from one another or from all but the
// internet.
func OneNetwork(doc map[string]any) (ssids []string, vlan int) {
	nets := obj(doc, "network")
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		if n["enabled"] == false {
			continue
		}
		security, _ := n["security"].(string)
		portal, _ := n["portal"].(string)
		reach, _ := n["reach"].(string)
		if security == "" || security == "open" || security == "owe" || (portal != "" && portal != "none") ||
			(reach != "" && reach != "all") || n["isolation"] == true {
			return nil, 0
		}
		for _, by := range []string{"keys", "radius"} {
			if own, _ := obj(n, by)["vlans"].([]any); len(own) > 0 {
				return nil, 0
			}
		}
		way := obj(n, "transport")
		on, ok := obj(way, "primary")["vlan"].(float64)
		if !ok || obj(way, "primary")["type"] != "vlan" || len(obj(way, "fallback")) > 0 || (vlan != 0 && int(on) != vlan) {
			return nil, 0
		}
		vlan = int(on)
		if ssid, _ := n["ssid"].(string); !slices.Contains(ssids, ssid) {
			ssids = append(ssids, ssid)
		}
	}
	return ssids, vlan
}
