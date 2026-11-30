package api

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/identify"
	"github.com/WiFiGUY512/aeolus/internal/oui"
)

// The Heard page (0413): the devices the APs heard asking that are on none
// of their networks, that could get online if they did it right. One that
// asks for one of the APs' networks and never joins; one set up with a name
// no AP here has, as an old or misspelled SSID; one that only looks around.

const (
	heardNow      = 15 * time.Minute // heard this recently, it is asking now
	heardOnline   = 10 * time.Minute // a client seen on an AP this recently is online, and not listed
	heardRowsMost = 20000            // askings read at most, the latest first
	heardShown    = 500              // devices said at most
)

// heardAsks is what a device asked for: the APs' networks it named, by ID
// and SSID; the other names it asked for; and whether it asked for any
// network.
type heardAsks struct {
	Ours   []askedNetwork `json:"ours"`
	Others []string       `json:"others"`
	Any    bool           `json:"any"`
}

type askedNetwork struct {
	Network string `json:"network"`
	SSID    string `json:"ssid,omitempty"`
}

// heardAP is how one AP heard a device: on which band and channel last,
// how strongly then and at best, how many probe requests, and when last.
type heardAP struct {
	AP      hierarchy.NodeID `json:"ap"`
	Name    string           `json:"name"`
	Band    string           `json:"band"`
	Channel *int             `json:"channel,omitempty"`
	Signal  *int             `json:"signal,omitempty"`
	Best    *int             `json:"best,omitempty"`
	Count   int              `json:"count"`
	Last    time.Time        `json:"last"`
}

// heardDevice is one device heard asking, with what the manager knows of
// it: its maker, whether its address is a private one, the kind of device
// it seems to be; where it was ever on an Aeolus network, its name, the
// name it gave, when and where it was last on, and how its attempts went.
type heardDevice struct {
	MAC         string     `json:"mac"`
	Maker       string     `json:"maker,omitempty"`
	Private     bool       `json:"private,omitempty"`
	Kind        string     `json:"kind,omitempty"`
	Name        string     `json:"name,omitempty"`
	Host        string     `json:"host,omitempty"`
	Known       bool       `json:"known"`
	LastOn      *time.Time `json:"last_on,omitempty"`
	LastAP      string     `json:"last_ap,omitempty"`
	Attempts    int        `json:"attempts,omitempty"`
	Failed      int        `json:"failed,omitempty"`
	LastOutcome string     `json:"last_outcome,omitempty"`
	Asks        heardAsks  `json:"asks"`
	First       time.Time  `json:"first"`
	Last        time.Time  `json:"last"`
	Now         bool       `json:"now"`
	Count       int        `json:"count"`
	Best        *int       `json:"best,omitempty"`
	APs         []heardAP  `json:"aps"`
}

// named says whether it asked for a network by name: ours or another.
func (d heardDevice) named() bool { return len(d.Asks.Ours) > 0 || len(d.Asks.Others) > 0 }

// heardList is GET /v1/heard (0413): the devices the APs the caller may
// view, under a node where ?under= names one, heard asking over ?hours=
// (24 unless set, at most 168) that are not online: those heard in the
// last quarter hour first, then those that asked for a network by name,
// then the latest heard. A device with a private (random) address is left
// out unless ?private=1, and counted.
func (s *Server) heardList(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, 24, 168)
	if err != nil {
		return err
	}
	withPrivate := r.URL.Query().Get("private") == "1"
	aps := mayView(c, hierarchy.NodeID(r.URL.Query().Get("under")))
	now := s.conds.Now()
	rows, err := s.conds.HeardClients(aps, now.Add(-time.Duration(hours)*time.Hour), heardRowsMost)
	if err != nil {
		return err
	}
	by := map[string][]conditions.HeardRow{}
	var macs []string
	for _, h := range rows {
		mac := strings.ToLower(h.MAC)
		if by[mac] == nil {
			macs = append(macs, mac)
		}
		by[mac] = append(by[mac], h)
	}
	known, err := s.conds.ClientsOf(macs)
	if err != nil {
		return err
	}
	name := namer(c.state.Org.Locations)
	ssids := networkSSIDs(c.state)
	testers := testClients(c.state)
	out := []heardDevice{}
	hidden, online := 0, 0
	for _, mac := range macs {
		if _, test := testers[mac]; test {
			continue
		}
		k, isKnown := known[mac]
		if isKnown && now.Sub(k.LastSeen) < heardOnline {
			online++
			continue
		}
		d := heardDevice{MAC: mac, Known: isKnown, Asks: heardAsks{Ours: []askedNetwork{}, Others: []string{}}, APs: []heardAP{}}
		d.Maker, d.Private = oui.Lookup(mac)
		if d.Private && !withPrivate {
			hidden++
			continue
		}
		if isKnown {
			last := k.LastSeen
			d.Name, d.Host, d.LastOn, d.LastAP = k.Name, k.Host, &last, name(k.AP)
			d.Attempts, d.Failed, d.LastOutcome = k.Attempts, k.Failed, k.LastOutcome
		}
		d.Kind = identify.Of(identify.Evidence{Host: d.Host, Maker: d.Maker, Private: d.Private}).Kind
		ours, others, perAP := map[string]bool{}, map[string]bool{}, map[hierarchy.NodeID]*heardAP{}
		for _, h := range by[mac] {
			if d.First.IsZero() || h.First.Before(d.First) {
				d.First = h.First
			}
			if h.Last.After(d.Last) {
				d.Last = h.Last
			}
			d.Count += h.Count
			if h.Network != "" {
				ours[h.Network] = true
			}
			for _, n := range h.SSIDs {
				others[n] = true
			}
			d.Asks.Any = d.Asks.Any || h.Any
			d.Best = better(d.Best, h.Best)
			a := perAP[h.AP]
			if a == nil {
				a = &heardAP{AP: h.AP, Name: name(h.AP)}
				perAP[h.AP] = a
			}
			a.Count += h.Count
			a.Best = better(a.Best, h.Best)
			if h.Last.After(a.Last) {
				a.Last, a.Band, a.Channel, a.Signal = h.Last, h.Band, h.Channel, h.Signal
			}
		}
		for _, n := range sortedSet(ours) {
			d.Asks.Ours = append(d.Asks.Ours, askedNetwork{Network: n, SSID: ssids[n]})
		}
		d.Asks.Others = sortedSet(others)
		for _, a := range perAP {
			d.APs = append(d.APs, *a)
		}
		// The best heard first, then the latest.
		sort.Slice(d.APs, func(i, j int) bool {
			if bi, bj := signalOr(d.APs[i].Best), signalOr(d.APs[j].Best); bi != bj {
				return bi > bj
			}
			return d.APs[i].Last.After(d.APs[j].Last)
		})
		d.Now = now.Sub(d.Last) < heardNow
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Now != out[j].Now {
			return out[i].Now
		}
		if out[i].named() != out[j].named() {
			return out[i].named()
		}
		return out[i].Last.After(out[j].Last)
	})
	total := len(out)
	if len(out) > heardShown {
		out = out[:heardShown]
	}
	writeJSON(w, http.StatusOK, map[string]any{"hours": hours, "devices": out, "total": total, "private_hidden": hidden, "online_left_out": online})
	return nil
}

// better is the stronger of two signals that may not be known.
func better(a, b *int) *int {
	if a == nil || (b != nil && *b > *a) {
		return b
	}
	return a
}

// sortedSet is a set's members, in order.
func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
