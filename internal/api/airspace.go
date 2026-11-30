package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/oui"
)

// What the APs hear (0106, 0160), and what each network is (0362). One
// list answers both GET /v1/airspace, which gives all of it, and GET
// /v1/threats, which gives its rogues, suspects and known ones; and one
// rule, alerts.Fleet.Kind, says what a network is, for them and for the
// alerts.

// hearer is one AP that hears a network: how strongly, and when it last
// did.
type hearer struct {
	AP     hierarchy.NodeID `json:"ap"`
	Name   string           `json:"name"`
	Signal float64          `json:"signal"`
	Seen   time.Time        `json:"seen"`
}

// heardWire is what the scan radios found of a network's wire: on (frames
// sent on our wire came out of it), off (they looked and never saw them) or
// unchecked (no scan radio hears it, or none has finished looking); on
// which VLANs; the most times one looked; and the APs whose scan radios
// looked.
type heardWire struct {
	State string   `json:"state"`
	VLANs []int    `json:"vlans,omitempty"`
	Looks int64    `json:"looks,omitempty"`
	By    []apName `json:"by,omitempty"`
}

// apName is an AP, by its node and its name.
type apName struct {
	AP   hierarchy.NodeID `json:"ap"`
	Name string           `json:"name"`
}

// heardNetwork is a network the APs hear, by BSSID: its maker by that,
// where the registry knows it, and whether by the BSSID with its locally
// administered bit cleared; what it broadcasts, and where; what it is
// (alerts.Kinds); whose it is, for one of the APs' own the caller may
// view; what the wire check found; the APs that hear it, the strongest
// first; and how many clients were heard on it over the time asked.
type heardNetwork struct {
	BSSID        string `json:"bssid"`
	Maker        string `json:"maker,omitempty"`
	MakerDerived bool   `json:"maker_derived,omitempty"`
	SSID         string `json:"ssid"`
	Band         string `json:"band"`
	Channel      int    `json:"channel"`
	Kind         string `json:"kind"`
	// The one of Aeolus's SSIDs its own reads as, where it is a suspect
	// for that alone (0377).
	Like string `json:"like,omitempty"`
	// What a known one is, by rogues.named (0417), and until when it is
	// known; none for one known for good, or by rogues.known alone.
	KnownAs    string           `json:"known_as,omitempty"`
	KnownUntil *time.Time       `json:"known_until,omitempty"`
	AP         hierarchy.NodeID `json:"ap,omitempty"`
	Wire       heardWire        `json:"wire"`
	HeardBy    []hearer         `json:"heard_by"`
	Clients    int              `json:"clients"`
}

// heardThere is a network an AP's latest report says it hears, by RRM's
// scans (0105) or its scan radio's (0160), with what the wire check says,
// and whether the scan radio alone heard it.
type heardThere struct {
	BSSID, SSID, Band string
	Channel           int
	Signal            float64
	Ago               int64
	Wired             *bool
	VLANs             []int
	Looks             int64
	ScanOnly          bool
}

// kind says what the network is to the AP that hears it (0362), whose
// folders know the BSSIDs of known.
func (h heardThere) kind(fleet *alerts.Fleet, known alerts.KnownSet) string {
	return fleet.Kind(h.BSSID, h.SSID, h.Wired != nil && *h.Wired, known.Has(h.BSSID))
}

// heardIn is the networks a report says its AP hears, once each by BSSID:
// RRM's first, then those only the scan radio heard, what the scan radio
// says of the wire kept for each.
func heardIn(raw json.RawMessage) []heardThere {
	var r struct {
		RRM *struct {
			Others []rrmOther `json:"others"`
		} `json:"rrm"`
		Airscan *airscanState `json:"airscan"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return nil
	}
	var out []heardThere
	at := map[string]int{}
	if r.RRM != nil {
		for _, o := range r.RRM.Others {
			at[o.BSSID] = len(out)
			out = append(out, heardThere{BSSID: o.BSSID, SSID: o.SSID, Band: o.Band, Channel: o.Channel, Signal: o.Signal, Ago: o.Ago})
		}
	}
	if r.Airscan != nil {
		for _, b := range r.Airscan.BSS {
			if i, ok := at[b.BSSID]; ok {
				out[i].Wired, out[i].VLANs, out[i].Looks = b.Wired, b.VLANs, b.Looks
				continue
			}
			at[b.BSSID] = len(out)
			out = append(out, heardThere{BSSID: b.BSSID, SSID: b.SSID, Band: b.Band, Channel: b.Channel, Signal: b.Signal, Ago: b.Ago,
				Wired: b.Wired, VLANs: b.VLANs, Looks: b.Looks, ScanOnly: true})
		}
	}
	return out
}

// reporting is an AP whose latest state report is fresh, with its name.
type reporting struct {
	ID    hierarchy.NodeID
	Name  string
	State *conditions.State
}

// hearing is what the APs a caller may view hear now: the networks, most
// pressing first, and each by its BSSID; the APs asked, and those of them
// whose report is fresh; and the clients heard on rogues and suspects
// since the time asked, as the store keeps them.
type hearing struct {
	Networks []*heardNetwork
	By       map[string]*heardNetwork
	APs      []hierarchy.NodeID
	Fresh    []reporting
	Clients  []conditions.RogueClient
}

// hearingOf is what the APs the caller may view hear now, below one
// Locations node where under names it, with the clients heard on its
// rogues and suspects since a time (0362). Each network is listed once, by
// BSSID, with every AP that hears it.
//
// What it is, each AP that hears it says for itself (heardThere.kind), and
// the most pressing word wins: one that is a rogue or a suspect to any AP
// is one, though another AP's folders know it (0106), and it is a rogue
// where any scan radio found it on our wire. One of the APs' own that only
// a scan radio hears is left out: the scan radio hears every radio
// neighbour, and those are the Neighbours view's.
//
// An AP that has not reported for three reports' time hears nothing now:
// what it last heard is not listed, as its alerts are not
// (alerts.StateEvery; Griff, 2026-10-23, of an AP off three days whose
// suspects stayed).
func (s *Server) hearingOf(c call, under hierarchy.NodeID, since time.Time) (*hearing, error) {
	t := c.state.Org.Locations
	fleet := s.fleetOwn(c.state)
	owners := s.fleetBSSIDs(c.state)
	out := &hearing{By: map[string]*heardNetwork{}}
	threat := map[string]bool{} // by BSSID: whether it is a rogue or a suspect to an AP that hears it
	for _, id := range mayView(c, under) {
		out.APs = append(out.APs, id)
		st, err := s.conds.LatestState(id)
		if err != nil {
			return nil, err
		}
		if st == nil || time.Since(st.At) > 3*alerts.StateEvery {
			continue
		}
		n, _ := t.Node(id)
		out.Fresh = append(out.Fresh, reporting{ID: id, Name: n.Name, State: st})
		known := knownRogues(c.state, id, time.Now())
		named := knownNamed(c.state, id)
		for _, h := range heardIn(st.Report) {
			kind := h.kind(fleet, known)
			if kind == alerts.Aeolus && h.ScanOnly {
				continue
			}
			x := out.By[h.BSSID]
			if x == nil {
				x = &heardNetwork{BSSID: h.BSSID, SSID: h.SSID, Band: h.Band, Channel: h.Channel, Kind: kind, Wire: heardWire{State: "unchecked"}, Like: fleet.Lookalike(h.SSID)}
				if owner := owners[h.BSSID]; owner != "" && may(c, change.Locations, t, owner, access.View) {
					x.AP = owner
				}
				out.By[h.BSSID] = x
				out.Networks = append(out.Networks, x)
			}
			switch kind {
			case alerts.Rogue, alerts.Suspect:
				threat[h.BSSID] = true
			case alerts.Known:
				x.Kind = kind
				if nr, ok := namedOf(named, h.BSSID); ok && x.KnownAs == "" {
					x.KnownAs = nr.Name
					if !nr.Until.IsZero() {
						u := nr.Until
						x.KnownUntil = &u
					}
				}
			}
			if h.Wired != nil {
				x.Wire.By = append(x.Wire.By, apName{AP: id, Name: n.Name})
				x.Wire.Looks = max(x.Wire.Looks, h.Looks)
				if *h.Wired {
					x.Wire.State = "on"
					for _, v := range h.VLANs {
						if !slices.Contains(x.Wire.VLANs, v) {
							x.Wire.VLANs = append(x.Wire.VLANs, v)
						}
					}
				} else if x.Wire.State == "unchecked" {
					x.Wire.State = "off"
				}
			}
			x.HeardBy = append(x.HeardBy, hearer{AP: id, Name: n.Name, Signal: h.Signal, Seen: st.At.Add(-time.Duration(h.Ago) * time.Second)})
		}
	}

	// The BSSIDs listed, in order, for a sibling's maker.
	bssids := make([]string, 0, len(out.By))
	for b := range out.By {
		bssids = append(bssids, b)
	}
	sort.Strings(bssids)
	for b, x := range out.By {
		if threat[b] {
			x.Kind = alerts.Suspect
			if x.Wire.State == "on" {
				x.Kind = alerts.Rogue
			}
		}
		sort.SliceStable(x.HeardBy, func(i, j int) bool { return x.HeardBy[i].Signal > x.HeardBy[j].Signal })
		x.Maker, x.MakerDerived = oui.BSSIDMaker(x.BSSID, bssids)
	}

	// The clients heard on them, each client and network once.
	rows, err := s.conds.RogueClients(since, out.APs, 2000)
	if err != nil {
		return nil, err
	}
	out.Clients = rows
	pair := map[string]bool{}
	for _, row := range rows {
		if k := row.MAC + "|" + row.BSSID; !pair[k] {
			pair[k] = true
			if x := out.By[row.BSSID]; x != nil {
				x.Clients++
			}
		}
	}

	sort.Slice(out.Networks, func(i, j int) bool {
		a, b := out.Networks[i], out.Networks[j]
		if x, y := slices.Index(alerts.Kinds, a.Kind), slices.Index(alerts.Kinds, b.Kind); x != y {
			return x < y
		}
		if a.HeardBy[0].Signal != b.HeardBy[0].Signal {
			return a.HeardBy[0].Signal > b.HeardBy[0].Signal
		}
		return a.BSSID < b.BSSID
	})
	return out, nil
}

// airspaceList is the networks the APs the caller may view hear (0106,
// 0362), below one Locations node where ?under= names it: GET
// /v1/airspace. Each is listed once, by BSSID, with what it is and the APs
// that hear it; rogues come first, then suspects, known ones, the APs' own
// and the others, each the strongest heard first. clients on each is over
// the last ?hours= (24 unless set, at most 2160).
func (s *Server) airspaceList(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, 24, 2160)
	if err != nil {
		return err
	}
	h, err := s.hearingOf(c, hierarchy.NodeID(r.URL.Query().Get("under")), time.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, k := range alerts.Kinds {
		counts[k] = 0
	}
	networks := []*heardNetwork{}
	for _, x := range h.Networks {
		counts[x.Kind]++
		networks = append(networks, x)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hours": hours, "networks": networks, "counts": counts})
	return nil
}
