package api

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/journey"
)

// A client a person named that struggles (0233) raises an alert. How a
// client struggles, and the bars, are internal/journey's (0364), which a
// client's own page asks too; a named client is one someone cares about: a
// phone, a laptop, a TV.
const (
	struggleWindow = journey.StruggleWindow
	// struggleNow is how long ago the client must have been heard at an AP
	// for the alert to stand: one that has gone is said again when it is
	// back. The alert is on the AP it struggles on (0306), wherever it is
	// now, so that it does not move from AP to AP with the client.
	struggleNow = 10 * time.Minute
	// A busy minute, and how many of them a place is weighed over, as the
	// journey has them.
	struggleBusy    = journey.BusyBytes
	struggleMinutes = journey.StruggleMinutes
	// struggleRead is the most attempts read for the clients' band flips.
	struggleRead = 2000
	// A struggling client did better elsewhere lately (0309) where, over
	// the last struggleLookBack, another AP and band heard it, over
	// struggleMinutes busy minutes at least, struggleBetterDB stronger in
	// the middle than where it struggles, and sent at most half as much of
	// what it sent it again.
	struggleLookBack = 48 * time.Hour
	struggleBetterDB = 6
)

// struggling are the named clients that struggle, by the AP each is on.
func (s *Server) struggling(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.Struggling {
	out := map[hierarchy.NodeID][]alerts.Struggling{}
	aps := state.Org.Locations.APs()
	names, err := s.conds.ClientNames(aps)
	if err != nil || len(names) == 0 {
		return out
	}
	since := now.Add(-struggleWindow)
	var macs []string
	for mac := range names {
		macs = append(macs, mac)
	}
	sort.Strings(macs)
	attempts, _ := s.conds.ConnectionsOfClients(macs, since, struggleRead)
	tried := map[string][]conditions.Connection{}
	for _, a := range attempts {
		mac := strings.ToLower(a.MAC)
		tried[mac] = append(tried[mac], a)
	}
	name := namer(state.Org.Locations)
	// Each by the lines of the AP it is on (0368).
	bars := barsBy(state)
	for _, mac := range macs {
		minutes, err := s.conds.ClientMinutes(mac, since, aps)
		if err != nil || len(minutes) == 0 {
			continue
		}
		last := minutes[len(minutes)-1]
		if now.Sub(last.At) > struggleNow {
			continue
		}
		signs, first, where := journey.StrugglesWith(minutes, tried[strings.ToLower(mac)], name, bars(last.AP))
		if len(signs) == 0 {
			continue
		}
		why, latest := wordsOf(signs)
		if where == "" {
			where = last.AP
		}
		st := alerts.Struggling{MAC: mac, Who: names[mac] + " (" + mac + ")", Why: why, Since: &first}
		if !latest.IsZero() {
			st.Last = &latest
		}
		if lately, err := s.conds.ClientMinutes(mac, now.Add(-struggleLookBack), aps); err == nil {
			st.Better = betterPlace(minutes, lately, where, name)
		}
		out[where] = append(out[where], st)
	}
	return out
}

// struggles says how a client struggles, in words, a reason each, as
// journey.Struggles finds: since when, and the AP it struggles on.
func struggles(minutes []conditions.ClientMinute, attempts []conditions.Connection, name func(hierarchy.NodeID) string, b journey.Bars) ([]string, time.Time, hierarchy.NodeID) {
	signs, first, where := journey.StrugglesWith(minutes, attempts, name, b)
	why, _ := wordsOf(signs)
	return why, first, where
}

// wordsOf is what a client's signs say, a reason each, and when the last
// of what they stand on happened (0401).
func wordsOf(signs []journey.Struggle) (why []string, last time.Time) {
	for _, x := range signs {
		why = append(why, x.Why)
		if x.Last.After(last) {
			last = x.Last
		}
	}
	return why, last
}

// betterPlace is where a client that struggles on an AP did better lately
// (0309), of its minutes in the window (now) and over struggleLookBack
// (lately): the AP other than that one, on the band it was busy on most
// there, whose busy minutes heard it struggleBetterDB stronger in the middle
// than its busy minutes there now,
// with at most half the share sent again, over struggleMinutes of them at
// least; the strongest heard. None where it was not busy there now.
func betterPlace(now, lately []conditions.ClientMinute, on hierarchy.NodeID, name func(hierarchy.NodeID) string) *alerts.BetterPlace {
	type place struct {
		ap   hierarchy.NodeID
		band string
	}
	type tally struct {
		sig             []int
		packets, resent int64
	}
	add := func(t *tally, m conditions.ClientMinute) {
		if m.Signal != nil {
			t.sig = append(t.sig, *m.Signal)
		}
		t.packets += m.TxPackets
		t.resent += m.TxRetries
	}
	middle := func(v []int) int {
		v = slices.Clone(v)
		slices.Sort(v)
		return v[len(v)/2]
	}
	// The band it was busy on most here: signals are only alike on one
	// band, and sticky moves a client on its band.
	bands := map[string]int{}
	for _, m := range now {
		if m.AP == on && m.TxBytes+m.RxBytes >= struggleBusy {
			bands[m.Band]++
		}
	}
	band := ""
	for b, n := range bands {
		if n > bands[band] || (n == bands[band] && b < band) {
			band = b
		}
	}
	var here tally
	for _, m := range now {
		if m.AP == on && m.Band == band && m.TxBytes+m.RxBytes >= struggleBusy {
			add(&here, m)
		}
	}
	if len(here.sig) == 0 || here.packets == 0 {
		return nil
	}
	sig, share := middle(here.sig), float64(here.resent)/float64(here.packets)
	there := map[place]*tally{}
	for _, m := range lately {
		if m.AP == on || m.Band != band || m.TxBytes+m.RxBytes < struggleBusy {
			continue
		}
		k := place{m.AP, m.Band}
		if there[k] == nil {
			there[k] = &tally{}
		}
		add(there[k], m)
	}
	var best *alerts.BetterPlace
	for k, t := range there {
		if len(t.sig) < struggleMinutes || t.packets == 0 {
			continue
		}
		s, r := middle(t.sig), float64(t.resent)/float64(t.packets)
		if s < sig+struggleBetterDB || r > share/2 {
			continue
		}
		if best == nil || s > best.Signal || (s == best.Signal && name(k.ap) < best.AP) {
			best = &alerts.BetterPlace{AP: name(k.ap), Band: k.band, Signal: s, Resent: r, Minutes: len(t.sig)}
		}
	}
	return best
}
