package api

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// Which of the Org's own APs share a channel, and why nothing moves them
// apart (0483).

// sharedHeardFor is how recently, in seconds, an AP must have heard another
// for the two to be in reach of each other: as long as AP coordination
// keeps one it heard (0073).
const sharedHeardFor = 20 * 60

// sharer is what is read of one AP's latest report for that.
type sharer struct {
	id     hierarchy.NodeID
	name   string
	radios map[string]radioState         // by band, those on the air
	hears  map[string]map[string]float64 // by band, then the other AP: its signal
	hellos map[hierarchy.NodeID]bool     // the APs whose messages it takes
	skew   *time.Duration                // its clock less the manager's
	doc    map[string]any                // its config, read where it is asked for
}

// reaches is the frequencies a radio takes up, in MHz.
func reaches(r radioState) (lo, hi int) {
	if r.Band != "2g" {
		return radio.Edges(r.Band, r.Channel, r.Width)
	}
	at := 2407 + 5*r.Channel
	if r.Channel == 14 {
		at = 2484
	}
	return at - 10, at + 10
}

// share says whether two radios of one band are on one channel, or on
// blocks that overlap.
func share(a, b radioState) bool {
	alo, ahi := reaches(a)
	blo, bhi := reaches(b)
	return alo < bhi && blo < ahi
}

// sharers is each AP whose report is fresh, by its ID, with the APs it
// hears: by its scan radio, which knows them by BSSID, and by AP
// coordination, which knows them by name.
func (s *Server) sharers(state *change.State, now time.Time) map[hierarchy.NodeID]*sharer {
	owners := s.fleetBSSIDs(state)
	out := map[hierarchy.NodeID]*sharer{}
	for _, id := range state.Org.Locations.APs() {
		st, err := s.conds.LatestState(id)
		if err != nil || st == nil || now.Sub(st.At) > 3*alerts.StateEvery {
			continue
		}
		var r struct {
			Radios  []radioState  `json:"radios"`
			RRM     *rrmState     `json:"rrm"`
			Airscan *airscanState `json:"airscan"`
			Time    *timeState    `json:"time"`
		}
		if json.Unmarshal(st.Report, &r) != nil {
			continue
		}
		n, _ := state.Org.Locations.Node(id)
		x := &sharer{id: id, name: n.Name, radios: map[string]radioState{}, hears: map[string]map[string]float64{}, hellos: map[hierarchy.NodeID]bool{}}
		for _, rd := range r.Radios {
			if rd.Channel > 0 && (rd.Up == nil || *rd.Up) && (rd.BSS == nil || *rd.BSS > 0) {
				x.radios[rd.Band] = rd
			}
		}
		heard := func(band string, ap hierarchy.NodeID, signal float64) {
			if ap == "" || ap == id {
				return
			}
			if x.hears[band] == nil {
				x.hears[band] = map[string]float64{}
			}
			if was, ok := x.hears[band][string(ap)]; !ok || signal > was {
				x.hears[band][string(ap)] = signal
			}
		}
		if r.Airscan != nil {
			for _, b := range r.Airscan.BSS {
				if b.Ago <= sharedHeardFor {
					heard(b.Band, owners[b.BSSID], b.Signal)
				}
			}
		}
		if r.RRM != nil {
			for _, nb := range r.RRM.Neighbours {
				ap := hierarchy.NodeID(nb.AP)
				x.hellos[ap] = nb.State == "up" || nb.State == "one-way"
				for _, b := range nb.Bands {
					if b.Signal != nil {
						heard(b.Band, ap, float64(*b.Signal))
					}
				}
			}
		}
		if r.Time != nil && r.Time.Now != nil {
			d := time.Unix(*r.Time.Now, 0).Sub(st.At).Round(time.Second)
			x.skew = &d
		}
		out[id] = x
	}
	return out
}

// sharedChannels is, by AP, its radios on a channel another of the Org's
// APs is on, one of the two hearing the other at alerts.SharedLeast or
// better, where nothing moves them apart: AP coordination is off for this
// AP; or it is on for both, and this one's clock is so far off that they
// refuse each other's messages. Two whose channels are both set by hand are
// where a person put them, and coordination would leave them there.
func (s *Server) sharedChannels(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.SharedChannel {
	all := s.sharers(state, now)
	ids := make([]hierarchy.NodeID, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	read := func(x *sharer) bool {
		if x.doc != nil {
			return true
		}
		res, err := s.compose(state, x.id, nil)
		if err != nil {
			slog.Warn("alerts: an AP's config not read for the channels shared", "ap", x.id, "err", err)
			return false
		}
		if res.Unassigned || res.Doc == nil {
			return false
		}
		x.doc = res.Doc
		return true
	}
	found := map[hierarchy.NodeID]map[string]*alerts.SharedChannel{}
	add := func(x, with *sharer, band, why string, signal float64, skew time.Duration) {
		if found[x.id] == nil {
			found[x.id] = map[string]*alerts.SharedChannel{}
		}
		sc := found[x.id][band]
		if sc == nil {
			sc = &alerts.SharedChannel{Band: band, Channel: x.radios[band].Channel, Why: why}
			found[x.id][band] = sc
		}
		if skew.Abs() > sc.Skew.Abs() {
			sc.Skew = skew
		}
		sc.With = append(sc.With, alerts.SharedWith{Name: with.name, Channel: with.radios[band].Channel, Signal: signal, Off: !rrmOn(with.doc)})
	}
	for i, ida := range ids {
		for _, idb := range ids[i+1:] {
			a, b := all[ida], all[idb]
			for band, ra := range a.radios {
				rb, ok := b.radios[band]
				if !ok || !share(ra, rb) {
					continue
				}
				signal, heard := a.hears[band][string(idb)]
				if v, ok := b.hears[band][string(ida)]; ok && (!heard || v > signal) {
					signal, heard = v, true
				}
				if !heard || signal < alerts.SharedLeast || !read(a) || !read(b) || (channelSet(a.doc, band) && channelSet(b.doc, band)) {
					continue
				}
				aOff, bOff := !rrmOn(a.doc), !rrmOn(b.doc)
				if aOff {
					add(a, b, band, alerts.SharedOff, signal, 0)
				}
				if bOff {
					add(b, a, band, alerts.SharedOff, signal, 0)
				}
				if aOff || bOff || a.skew == nil || b.skew == nil || a.hellos[idb] || b.hellos[ida] {
					continue
				}
				// Told apart by the manager's clock, whose own error is in
				// both; the one further from it is taken to be the wrong one.
				apart := *a.skew - *b.skew
				if apart.Abs() <= alerts.HelloSkew {
					continue
				}
				if a.skew.Abs() >= b.skew.Abs() {
					add(a, b, band, alerts.SharedClock, signal, apart)
				} else {
					add(b, a, band, alerts.SharedClock, signal, -apart)
				}
			}
		}
	}
	out := map[hierarchy.NodeID][]alerts.SharedChannel{}
	for id, by := range found {
		for _, sc := range by {
			slices.SortStableFunc(sc.With, func(p, q alerts.SharedWith) int {
				if p.Signal != q.Signal {
					if p.Signal > q.Signal {
						return -1
					}
					return 1
				}
				return strings.Compare(p.Name, q.Name)
			})
			out[id] = append(out[id], *sc)
		}
		slices.SortFunc(out[id], func(p, q alerts.SharedChannel) int { return strings.Compare(p.Band, q.Band) })
	}
	return out
}

// channelSet says whether a config has a band's channel set by hand, which
// AP coordination leaves alone (0073).
func channelSet(doc map[string]any, band string) bool {
	radios, _ := doc["radio"].(map[string]any)
	set, _ := radios[band].(map[string]any)
	_, ok := set["channel"].(float64)
	return ok
}
