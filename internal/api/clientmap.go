package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The map of clients and the radios that hear them (0436): one band at a
// time, each client on it where its AP's latest report has it, with what
// is known of its radio, how its AP hears it and it the AP, and which other
// APs hear it on that band.
const (
	// clientMapStale is how old an AP's latest report may be for its
	// clients to be drawn: one older is not reporting, and its clients are
	// not where it last said.
	clientMapStale = 5 * time.Minute
	// clientMapSeenFor is how far back the bands a client joined on are
	// read, for the bands it was seen on.
	clientMapSeenFor = 7 * 24 * time.Hour
	// clientMapMost is how many clients are drawn at most.
	clientMapMost = 400
)

// clientMapView is a band's map: the APs with a radio on it, and the
// clients on it.
type clientMapView struct {
	Band    string          `json:"band"`
	At      time.Time       `json:"at"`
	APs     []clientMapAP   `json:"aps"`
	Clients []clientMapItem `json:"clients"`
}

// clientMapAP is an AP with a radio on the band, as its latest report says:
// the radio's channel and width, the power it sends at, whether it is up,
// and how many of the clients drawn are on it.
type clientMapAP struct {
	ID      hierarchy.NodeID `json:"id"`
	Name    string           `json:"name"`
	Channel int              `json:"channel,omitempty"`
	Width   int              `json:"width,omitempty"`
	TxPower *int             `json:"txpower,omitempty"`
	Up      *bool            `json:"up,omitempty"`
	Clients int              `json:"clients"`
}

// clientMapItem is one client on the band: who it is, where it is on, how
// its AP hears it and it the AP, what it can do, and who else hears it.
//   - Said is the bands it said, as it joined, it can use; none where it
//     said none, or its AP's agent does not say.
//   - Seen is the bands it joined on over the last week, or was heard
//     asking on just now: it uses those, whatever it said.
//   - HeardBy is each other AP that heard it on this band, by its probe or
//     the scan radio, the strongest first.
//   - HearsOthers is what it said it hears of other APs' radios (802.11k),
//     by the AP whose BSSID it named.
type clientMapItem struct {
	MAC         string             `json:"mac"`
	Name        string             `json:"name,omitempty"`
	Host        string             `json:"host,omitempty"`
	Kind        string             `json:"kind,omitempty"`
	OS          string             `json:"os,omitempty"`
	Maker       string             `json:"maker,omitempty"`
	Gen         string             `json:"gen,omitempty"`
	AP          hierarchy.NodeID   `json:"ap"`
	SSID        string             `json:"ssid"`
	Signal      *int               `json:"signal"`
	SignalAvg   *int               `json:"signal_avg,omitempty"`
	TxRate      *float64           `json:"tx_rate,omitempty"`
	RxRate      *float64           `json:"rx_rate,omitempty"`
	NSS         *int               `json:"nss,omitempty"`
	Hears       *int               `json:"hears,omitempty"`
	HearsAgo    *int               `json:"hears_ago,omitempty"`
	Said        []string           `json:"said,omitempty"`
	Seen        []string           `json:"seen"`
	HeardBy     []clientMapHearing `json:"heard_by"`
	HearsOthers []clientMapHearing `json:"hears_others,omitempty"`
	K           *bool              `json:"k,omitempty"`
	V           *bool              `json:"v,omitempty"`
	R           *bool              `json:"r,omitempty"`
}

// clientMapHearing is one hearing between a client and another AP: how
// strongly, how many seconds ago, and how (probe, scan or 11k).
type clientMapHearing struct {
	AP     hierarchy.NodeID `json:"ap"`
	Signal int              `json:"signal"`
	Ago    int              `json:"ago"`
	By     string           `json:"by"`
}

// clientMapReport is what the map reads of a report.
type clientMapReport struct {
	Radios  []radioState `json:"radios"`
	BSSIDs  []string     `json:"bssids"`
	Clients []wifiClient `json:"clients"`
	Steer   *steerState  `json:"steer"`
}

// clientMap serves GET /v1/clientmap?under=&band=: the map of a band's
// clients (0436), for the APs under a node the caller may view.
func (s *Server) clientMap(w http.ResponseWriter, r *http.Request, c call) error {
	q := r.URL.Query()
	band := q.Get("band")
	if band == "" {
		band = "5g"
	}
	if !bands[band] {
		return badRequest("band: 2g, 5g or 6g")
	}
	now := time.Now()
	t := c.state.Org.Locations
	name := namer(t)
	tests := testClients(c.state)
	view := clientMapView{Band: band, At: now, APs: []clientMapAP{}, Clients: []clientMapItem{}}

	// Each AP's latest report, where it is fresh.
	type placed struct {
		item clientMapItem
		last time.Time // when the client was last active, by its AP's report
	}
	on := map[string]*placed{}
	ownBSSID := map[string]hierarchy.NodeID{}
	heard := map[string][]clientMapHearing{}
	type radioSaid struct {
		said     []string
		hears    *int
		hearsAgo *int
		others   []steerHears
	}
	said := map[string]radioSaid{}
	heardBands := map[string]map[string]bool{}
	aps := mayView(c, hierarchy.NodeID(q.Get("under")))
	for _, id := range aps {
		st, err := s.conds.LatestState(id)
		if err != nil {
			return err
		}
		if st == nil || now.Sub(st.At) > clientMapStale {
			continue
		}
		var rep clientMapReport
		if json.Unmarshal(st.Report, &rep) != nil {
			continue
		}
		for _, b := range rep.BSSIDs {
			ownBSSID[strings.ToLower(b)] = id
		}
		var radio *radioState
		for i := range rep.Radios {
			if rep.Radios[i].Band == band {
				radio = &rep.Radios[i]
				break
			}
		}
		if radio != nil {
			view.APs = append(view.APs, clientMapAP{ID: id, Name: name(id), Channel: radio.Channel, Width: radio.Width, TxPower: radio.TxPower, Up: radio.Up})
		}
		if rep.Steer != nil {
			for _, h := range rep.Steer.Heard {
				mac := strings.ToLower(h.MAC)
				if heardBands[mac] == nil {
					heardBands[mac] = map[string]bool{}
				}
				heardBands[mac][h.Band] = true
				if h.Band == band {
					by := "probe"
					if h.Scan {
						by = "scan"
					}
					heard[mac] = append(heard[mac], clientMapHearing{AP: id, Signal: h.Signal, Ago: h.Ago, By: by})
				}
			}
			for _, x := range rep.Steer.Radios {
				said[strings.ToLower(x.MAC)] = radioSaid{x.Said, x.Hears, x.HearsAgo, x.Others}
			}
		}
		for _, cl := range rep.Clients {
			mac := strings.ToLower(cl.MAC)
			if cl.Band != band || cl.TestClient {
				continue
			}
			if _, test := tests[mac]; test {
				continue
			}
			last := st.At.Add(-time.Duration(cl.InactiveMS) * time.Millisecond)
			if p := on[mac]; p != nil && !last.After(p.last) {
				continue
			}
			nss := cl.RxNSS
			if cl.TxNSS != nil && (nss == nil || *cl.TxNSS > *nss) {
				nss = cl.TxNSS
			}
			on[mac] = &placed{last: last, item: clientMapItem{
				MAC: mac, Host: cl.Host, Kind: cl.Kind, OS: cl.OS, Maker: cl.Maker, Gen: cl.Gen,
				AP: id, SSID: cl.SSID, Signal: cl.Signal, SignalAvg: cl.SignalAvg, TxRate: cl.TxRate, RxRate: cl.RxRate, NSS: nss,
				K: cl.K, V: cl.V, R: cl.R,
			}}
		}
	}
	// What each AP said of its own clients belongs to the client where it
	// is now; what it heard of others, to each client it heard.
	macs := make([]string, 0, len(on))
	for mac := range on {
		macs = append(macs, mac)
	}
	seen, err := s.conds.BandsJoined(macs, now.Add(-clientMapSeenFor))
	if err != nil {
		return err
	}
	names, _ := s.conds.ClientNames(aps)
	for _, mac := range macs {
		it := on[mac].item
		it.Name = names[mac]
		if x, ok := said[mac]; ok {
			it.Said, it.Hears, it.HearsAgo = x.said, x.hears, x.hearsAgo
			for _, o := range x.others {
				if ap, ok := ownBSSID[strings.ToLower(o.BSSID)]; ok && ap != it.AP {
					it.HearsOthers = append(it.HearsOthers, clientMapHearing{AP: ap, Signal: o.DBM, Ago: o.Ago, By: "11k"})
				}
			}
		}
		used := map[string]bool{band: true}
		for _, b := range seen[mac] {
			used[b] = true
		}
		for b := range heardBands[mac] {
			used[b] = true
		}
		it.Seen = []string{}
		for _, b := range []string{"2g", "5g", "6g"} {
			if used[b] {
				it.Seen = append(it.Seen, b)
			}
		}
		it.HeardBy = []clientMapHearing{}
		for _, h := range heard[mac] {
			if h.AP != it.AP {
				it.HeardBy = append(it.HeardBy, h)
			}
		}
		sort.SliceStable(it.HeardBy, func(i, j int) bool { return it.HeardBy[i].Signal > it.HeardBy[j].Signal })
		view.Clients = append(view.Clients, it)
	}
	sort.Slice(view.Clients, func(i, j int) bool {
		a, b := view.Clients[i], view.Clients[j]
		if a.AP != b.AP {
			return a.AP < b.AP
		}
		sa, sb := -200, -200
		if a.Signal != nil {
			sa = *a.Signal
		}
		if b.Signal != nil {
			sb = *b.Signal
		}
		if sa != sb {
			return sa > sb
		}
		return a.MAC < b.MAC
	})
	if len(view.Clients) > clientMapMost {
		view.Clients = view.Clients[:clientMapMost]
	}
	for i := range view.APs {
		for _, cl := range view.Clients {
			if cl.AP == view.APs[i].ID {
				view.APs[i].Clients++
			}
		}
	}
	sort.Slice(view.APs, func(i, j int) bool { return view.APs[i].Name < view.APs[j].Name })
	writeJSON(w, http.StatusOK, view)
	return nil
}
