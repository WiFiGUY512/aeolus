package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/journey"
)

// The lines a site judges its clients' Wi-Fi by, and how many clients each
// fault touches (0368).

// healthSettings are the lines a site may set, each a Locations field
// under health., and where it goes in the journey's bars. A line more is a
// row here, a field of journey.Bars and a property of the schema.
var healthSettings = []struct {
	path hierarchy.Path
	set  func(*journey.Bars, float64)
}{
	{"health.weak_signal", func(b *journey.Bars, v float64) { b.Weak = int(v) }},
	{"health.slow_rate", func(b *journey.Bars, v float64) { b.Slow = v }},
	{"health.resent", func(b *journey.Bars, v float64) { b.Resent = v / 100 }},
	{"health.rejoins", func(b *journey.Bars, v float64) { b.Rejoins = int(v) }},
}

// barsAt is the lines the clients of a Locations node are judged by: what
// its folders set, nearest first, and for the rest what no site set.
func barsAt(st *change.State, node hierarchy.NodeID) journey.Bars {
	b := journey.DefaultBars
	if st == nil {
		return b
	}
	t := st.Org.Locations
	for _, h := range healthSettings {
		if r, ok := t.Resolve(node, h.path); ok {
			if n := number(r.Value); n != nil {
				h.set(&b, *n)
			}
		}
	}
	return b
}

// barsBy gives each AP's lines, worked out once an AP.
func barsBy(st *change.State) func(hierarchy.NodeID) journey.Bars {
	known := map[hierarchy.NodeID]journey.Bars{}
	return func(ap hierarchy.NodeID) journey.Bars {
		b, ok := known[ap]
		if !ok {
			b = barsAt(st, ap)
			known[ap] = b
		}
		return b
	}
}

// The faults a client is counted under (0368), in the order they are said.
const (
	causeNoJoin  = "no-join" // its latest attempt to get on a network failed
	causeRejoins = "rejoins" // it comes online at one AP again and again
	causeWeak    = "weak"    // heard weakly where it is
	causeResent  = "resent"  // what is sent to it is sent again too much
	causeSlow    = "slow"    // slow, on 5 or 6 GHz
)

var healthCauses = []string{causeNoJoin, causeRejoins, causeWeak, causeResent, causeSlow}

const (
	// healthHours is the time the clients are counted over unless asked:
	// the two hours a client's struggling is told over (0233).
	healthHours = 2
	// healthHeard is how many minutes a client must have been heard where
	// it is for its signal there to be judged.
	healthHeard = 5
	// healthListed is the most affected clients listed.
	healthListed = 500
)

// healthClient is one client a fault touches: where it is, or was last, and
// what of it was judged.
type healthClient struct {
	MAC     string           `json:"mac"`
	Name    string           `json:"name,omitempty"`
	AP      hierarchy.NodeID `json:"ap"`
	APName  string           `json:"ap_name"`
	Band    string           `json:"band,omitempty"`
	SSID    string           `json:"ssid,omitempty"`
	Signal  *int             `json:"signal,omitempty"`  // the middle of what the AP heard it at, dBm
	Rate    *float64         `json:"rate,omitempty"`    // the middle rate to it over its busy minutes, Mbit/s
	Resent  *float64         `json:"resent,omitempty"`  // the share sent again over its busy minutes
	Minutes int              `json:"minutes,omitempty"` // minutes heard there
	Busy    int              `json:"busy,omitempty"`    // of them busy
	Times   int              `json:"times,omitempty"`   // times it came online at the AP in the hour
	Stage   string           `json:"stage,omitempty"`   // where its latest attempt stopped
	Causes  []string         `json:"causes"`
	Last    time.Time        `json:"last"`
}

// healthTally is the clients of one band, network or AP: how many, and how
// many of them a fault touches.
type healthTally struct {
	Key      string `json:"key"`
	Name     string `json:"name,omitempty"`
	Clients  int    `json:"clients"`
	Affected int    `json:"affected"`
}

// place is where a client was heard: an AP and a band.
type healthPlace struct {
	ap   hierarchy.NodeID
	band string
}

// placeTally is what a client's minutes at one place came to.
type placeTally struct {
	ssid          string
	signals       []int
	rates         []float64
	sent, again   int64
	minutes, busy int
	last          time.Time
}

// middleInt is the middle of some whole numbers, by size.
func middleInt(v []int) int {
	v = slices.Clone(v)
	slices.Sort(v)
	return v[len(v)/2]
}

// middleFloat is the middle of some numbers, by size.
func middleFloat(v []float64) float64 {
	v = slices.Clone(v)
	slices.Sort(v)
	return v[len(v)/2]
}

// weigh judges a client by its minutes where it was heard last, by that
// AP's lines: weak where the middle of its signal is at or under the line
// over healthHeard minutes; and, over journey.ResendsFew busy minutes at
// least, slow on 5 or 6 GHz where its middle rate is under the line, and
// sent again too much where the share is past it.
func (c *healthClient) weigh(t *placeTally, b journey.Bars) {
	c.Minutes, c.Busy, c.SSID, c.Last = t.minutes, t.busy, t.ssid, t.last
	if len(t.signals) > 0 {
		m := middleInt(t.signals)
		c.Signal = &m
		if len(t.signals) >= healthHeard && m <= b.Weak {
			c.Causes = append(c.Causes, causeWeak)
		}
	}
	if t.busy >= journey.ResendsFew && t.sent > 0 {
		r := float64(t.again) / float64(t.sent)
		c.Resent = &r
		if r > b.Resent {
			c.Causes = append(c.Causes, causeResent)
		}
	}
	if len(t.rates) > 0 {
		m := middleFloat(t.rates)
		c.Rate = &m
		if (c.Band == "5g" || c.Band == "6g") && len(t.rates) >= journey.ResendsFew && m < b.Slow {
			c.Causes = append(c.Causes, causeSlow)
		}
	}
}

// clientsHealth counts the clients of the APs the caller may view by what
// is wrong with their Wi-Fi (0368): GET /v1/clients/health, with ?under= a
// Locations node for those below it, over ?hours=, two unless set, at most
// 24. Each client is judged where it was heard last, by the lines its AP's
// folders set (health.*). It answers how many clients there were, how many
// a fault touches, how many each fault does, the same by band, network and
// AP, and the clients themselves, those with the most faults first.
func (s *Server) clientsHealth(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, healthHours, 24)
	if err != nil {
		return err
	}
	under := hierarchy.NodeID(r.URL.Query().Get("under"))
	now := time.Now()
	aps := mayView(c, under)
	view, err := s.clientHealth(c.state, aps, now.Add(-time.Duration(hours)*time.Hour), now)
	if err != nil {
		return err
	}
	view["hours"] = hours
	writeJSON(w, http.StatusOK, view)
	return nil
}

// clientHealth is the count clientsHealth answers with, of the clients on
// aps since since.
func (s *Server) clientHealth(st *change.State, aps []hierarchy.NodeID, since, now time.Time) (map[string]any, error) {
	name := namer(st.Org.Locations)
	bars := barsBy(st)
	own := testClients(st)
	viewable := map[hierarchy.NodeID]bool{}
	for _, id := range aps {
		viewable[id] = true
	}
	clients := map[string]*healthClient{}
	of := func(mac string, ap hierarchy.NodeID) *healthClient {
		h := clients[mac]
		if h == nil {
			h = &healthClient{MAC: mac, AP: ap, APName: name(ap)}
			clients[mac] = h
		}
		return h
	}

	// Each client's minutes, a place at a time; it is judged where it was
	// heard last.
	var mac string
	places := map[healthPlace]*placeTally{}
	flush := func() {
		if mac == "" || len(places) == 0 {
			return
		}
		var at healthPlace
		var best *placeTally
		for p, t := range places {
			if best == nil || t.last.After(best.last) {
				at, best = p, t
			}
		}
		h := of(mac, at.ap)
		h.AP, h.APName, h.Band = at.ap, name(at.ap), at.band
		h.weigh(best, bars(at.ap))
	}
	err := s.conds.EachClientMinuteWhole(since, aps, func(m conditions.ClientMinute) error {
		k := strings.ToLower(m.MAC)
		if _, mine := own[k]; mine {
			return nil
		}
		if k != mac {
			flush()
			mac, places = k, map[healthPlace]*placeTally{}
		}
		p := healthPlace{m.AP, m.Band}
		t := places[p]
		if t == nil {
			t = &placeTally{}
			places[p] = t
		}
		t.minutes++
		t.ssid, t.last = m.SSID, m.At
		if m.Signal != nil {
			t.signals = append(t.signals, *m.Signal)
		}
		if m.TxBytes+m.RxBytes >= journey.BusyBytes {
			t.busy++
			t.sent += m.TxPackets + m.TxFailed
			t.again += m.TxRetries
			if m.TxRate != nil && *m.TxRate > 0 {
				t.rates = append(t.rates, *m.TxRate)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	flush()

	// Their attempts to come online: those that come back to one AP again
	// and again in the last hour (0190), by that AP's line; and those whose
	// latest attempt at a network failed (0127), wherever they tried last.
	joins, stops, err := s.joined(st, since)
	if err != nil {
		return nil, err
	}
	type tried struct {
		on, failed time.Time
		ap         hierarchy.NodeID
		ssid       string
	}
	latest := map[[2]string]*tried{}
	lately := now.Add(-joinsWindow)
	type cameTo struct {
		ap  hierarchy.NodeID
		mac string
	}
	came := map[cameTo]int{}
	for _, j := range joins {
		if !viewable[j.AP] {
			continue
		}
		k := strings.ToLower(j.MAC)
		t := latest[[2]string{joinsOf(j.Network, j.SSID), k}]
		if t == nil {
			t = &tried{}
			latest[[2]string{joinsOf(j.Network, j.SSID), k}] = t
		}
		if j.LastOn.After(t.on) {
			t.on = j.LastOn
		}
		if j.LastFailed.After(t.failed) {
			t.failed, t.ap, t.ssid = j.LastFailed, j.AP, j.SSID
		}
		if j.Online > 0 && j.LastOn.After(lately) {
			came[cameTo{j.AP, k}] += j.Online
		}
	}
	// Where its failed attempts at an AP stopped: the latest of them.
	type stopped struct {
		stage string
		last  time.Time
	}
	stage := map[[2]string]stopped{}
	for _, x := range stops {
		k := [2]string{string(x.AP), strings.ToLower(x.MAC)}
		if x.Last.After(stage[k].last) {
			stage[k] = stopped{x.Stage, x.Last}
		}
	}
	for k, t := range latest {
		if !t.failed.After(t.on) {
			continue
		}
		h := of(k[1], t.ap)
		// Where it has no minute, as one that never got on, it is where
		// it last tried.
		if h.Minutes == 0 {
			h.AP, h.APName, h.SSID, h.Last = t.ap, name(t.ap), t.ssid, t.failed
		}
		if !slices.Contains(h.Causes, causeNoJoin) {
			h.Causes = append(h.Causes, causeNoJoin)
			h.Stage = stage[[2]string{string(t.ap), k[1]}].stage
		}
	}
	for k, n := range came {
		if n < bars(k.ap).Rejoins {
			continue
		}
		h := of(k.mac, k.ap)
		if n > h.Times {
			h.Times = n
		}
		if !slices.Contains(h.Causes, causeRejoins) {
			h.Causes = append(h.Causes, causeRejoins)
		}
	}

	// The counts: all, each fault, and by band, network and AP.
	names, _ := s.conds.ClientNames(aps)
	causes := map[string]int{}
	tallies := map[string]map[string]*healthTally{"band": {}, "ssid": {}, "ap": {}}
	count := func(kind, key, said string, affected bool) {
		if key == "" {
			return
		}
		t := tallies[kind][key]
		if t == nil {
			t = &healthTally{Key: key, Name: said}
			tallies[kind][key] = t
		}
		t.Clients++
		if affected {
			t.Affected++
		}
	}
	var list []healthClient
	for _, h := range clients {
		affected := len(h.Causes) > 0
		count("band", h.Band, "", affected)
		count("ssid", h.SSID, "", affected)
		count("ap", string(h.AP), h.APName, affected)
		if !affected {
			continue
		}
		slices.SortFunc(h.Causes, func(a, b string) int {
			return cmp.Compare(slices.Index(healthCauses, a), slices.Index(healthCauses, b))
		})
		for _, k := range h.Causes {
			causes[k]++
		}
		h.Name = names[h.MAC]
		list = append(list, *h)
	}
	slices.SortFunc(list, func(a, b healthClient) int {
		if n := cmp.Compare(len(b.Causes), len(a.Causes)); n != 0 {
			return n
		}
		if n := cmp.Compare(slices.Index(healthCauses, a.Causes[0]), slices.Index(healthCauses, b.Causes[0])); n != 0 {
			return n
		}
		return cmp.Compare(a.MAC, b.MAC)
	})
	affected := len(list)
	if len(list) > healthListed {
		list = list[:healthListed]
	}
	// A client that has no name of a person's is said by the name it gave
	// itself, where it gave one.
	for i := range list {
		if list[i].Name != "" {
			continue
		}
		if n, ok, err := s.conds.ClientNamed(list[i].MAC); err == nil && ok && n.Name != "" {
			list[i].Name = n.Name
		} else if cl, ok, err := s.conds.ClientOf(list[i].MAC); err == nil && ok {
			list[i].Name = cl.Host
		}
	}
	said := make([]map[string]any, 0, len(healthCauses))
	for _, k := range healthCauses {
		said = append(said, map[string]any{"cause": k, "clients": causes[k]})
	}
	by := map[string][]healthTally{}
	for kind, m := range tallies {
		out := make([]healthTally, 0, len(m))
		for _, t := range m {
			out = append(out, *t)
		}
		slices.SortFunc(out, func(a, b healthTally) int {
			if n := cmp.Compare(b.Affected, a.Affected); n != 0 {
				return n
			}
			return cmp.Compare(a.Key, b.Key)
		})
		by[kind] = out
	}
	if list == nil {
		list = []healthClient{}
	}
	return map[string]any{"clients": len(clients), "affected": affected, "causes": said, "by": by, "list": list}, nil
}
