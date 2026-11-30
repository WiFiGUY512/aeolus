package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/identify"
	"github.com/WiFiGUY512/aeolus/internal/oui"
)

// The hosts on the APs' own Ethernet ports (0378). A device plugged into an
// AP's spare port is the AP's client as one on its radio is. Each AP says
// what the bridges its ports are in have learned there; the manager keeps
// each host, and says who it is from what else it knows of its MAC.

// wiredFresh is how old an AP's latest report may be for the hosts it
// listed to count as there now: three of its reports.
const wiredFresh = 15 * time.Minute

// wiredOnWiFi is how lately a host's MAC must have been a Wi-Fi client for
// it to be said to be one: it is then behind another AP on that port, or
// a device with both.
const wiredOnWiFi = 10 * time.Minute

// wiredEntry is a host on an AP's port as a read shows it.
type wiredEntry struct {
	conditions.WiredHost
	APName string `json:"ap_name"`
	// There now: its AP's latest report lists it, and the AP reports.
	On      bool   `json:"on"`
	Maker   string `json:"maker,omitempty"`
	Private bool   `json:"private,omitempty"`
	// The manager's guess at what it is (0067), where the DHCP it relays
	// (0068) heard it ask.
	Kind string `json:"kind,omitempty"`
	OS   string `json:"os,omitempty"`
	// One of Aeolus's own APs, by name: an AP plugged into this one.
	IsAP string `json:"is_ap,omitempty"`
	// The AP it was a Wi-Fi client of in the last ten minutes, by name.
	WiFiOn string `json:"wifi_on,omitempty"`
}

// apsByMiddle names each AP by the middle four bytes of each address it
// said it has, which every address made from one of them shares (0160).
func apsByMiddle(state *change.State) map[string]hierarchy.NodeID {
	out := map[string]hierarchy.NodeID{}
	for id, raw := range state.Facts {
		var facts struct {
			MAC  string   `json:"mac"`
			MACs []string `json:"macs"`
		}
		if json.Unmarshal(raw, &facts) != nil {
			continue
		}
		for _, m := range append(facts.MACs, facts.MAC) {
			if m := alerts.Middle(m); m != "" {
				out[m] = id
			}
		}
	}
	return out
}

// wiredList lists the hosts on the ports of the APs the caller may view
// (0378), those there now first and then the latest heard: GET /v1/wired.
// ?under= a Locations node keeps those of the APs below it; ?q= those that
// match part of a MAC, a name or an address, or a port's whole name;
// ?limit= is 100 unless set, at most 500, and ?offset= pages on.
func (s *Server) wiredList(w http.ResponseWriter, r *http.Request, c call) error {
	q := r.URL.Query()
	limit, offset, find, err := pageOf(r)
	if err != nil {
		return err
	}
	t := c.state.Org.Locations
	aps := mayView(c, hierarchy.NodeID(q.Get("under")))
	list, total, here, err := s.conds.WiredHosts(aps, find, limit, offset)
	if err != nil {
		return err
	}
	now := s.conds.Now()
	// Whether each AP reports: what it listed is there only while it does.
	reports := map[hierarchy.NodeID]bool{}
	for _, h := range list {
		if _, ok := reports[h.AP]; ok {
			continue
		}
		st, err := s.conds.LatestState(h.AP)
		if err != nil {
			return err
		}
		reports[h.AP] = st != nil && now.Sub(st.At) < wiredFresh
	}
	// What the DHCP the manager is relayed heard of each (0068), the latest
	// of a MAC: the Org's, as that is.
	relayed := map[string]conditions.RelayClient{}
	if len(list) > 0 && orgViewer(c) {
		for _, sn := range s.view().Subnets {
			for _, rc := range sn.Clients {
				mac := strings.ToLower(rc.MAC)
				if had, ok := relayed[mac]; !ok || rc.Last.After(had.Last) {
					relayed[mac] = rc
				}
			}
		}
	}
	own := apsByMiddle(c.state)
	name := namer(t)
	out := []wiredEntry{}
	for _, h := range list {
		e := wiredEntry{WiredHost: h, APName: name(h.AP), On: h.Here && reports[h.AP]}
		e.Maker, e.Private = oui.Lookup(h.MAC)
		ev := identify.Evidence{Host: h.Host, Maker: e.Maker, Private: e.Private}
		if rc, ok := relayed[h.MAC]; ok {
			// Where it asked over the wire is what it is there: its name
			// and address as a Wi-Fi client are of another time.
			if rc.Host != "" {
				e.Host = rc.Host
			}
			if rc.Address != "" {
				e.Address = rc.Address
			}
			ev.Host, ev.VendorClass, ev.Params = e.Host, rc.VendorClass, rc.Params
		}
		g := identify.Of(ev)
		e.Kind, e.OS = g.Kind, g.OS
		if id, ok := own[alerts.Middle(h.MAC)]; ok && id != h.AP {
			e.IsAP = name(id)
		}
		if h.WiFiAP != "" && now.Sub(h.WiFiSeen) < wiredOnWiFi {
			e.WiFiOn = name(h.WiFiAP)
		}
		// Where it was last a Wi-Fi client is said by name above, or not at all.
		e.WiFiAP, e.WiFiSeen = "", time.Time{}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hosts": out, "total": total, "here": here})
	return nil
}
