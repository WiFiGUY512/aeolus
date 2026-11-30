package api

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// stuckAfter is how long a client asks for its network without trying to
// join before it is stuck (0410).
const stuckAfter = 15 * time.Minute

// stuckFresh is how recently an AP must have reported, and heard the client
// asking, for its word to count: two of its reports.
const stuckFresh = 11 * time.Minute

// stuckHeardWell is how strongly, in dBm, one AP at least must have heard
// it at best: a client heard only weakly is far off, not stuck.
const stuckHeardWell = -75

// stuckClients are the clients that ask for their network by name and never
// try to join (0410), by the AP each alert is on: the AP it was last on,
// where that is one, or else the AP that heard it best. A client is stuck
// where APs heard it asking within stuckFresh; its asking began stuckAfter
// ago or more; an AP heard it at stuckHeardWell or better; it has been on an
// Aeolus network before (a stranger asking for a name is no one's to say
// of); it has been on none since its asking began; and it has made no
// attempt to come online since then. The APs' own test clients are left
// out.
func (s *Server) stuckClients(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.Stuck {
	out := map[hierarchy.NodeID][]alerts.Stuck{}
	type heard struct {
		ap hierarchy.NodeID
		c  unservedClient
	}
	by := map[string][]heard{}
	var macs []string
	fresh := now.Add(-stuckFresh)
	for _, id := range state.Org.Locations.APs() {
		l, err := s.conds.Latest(id)
		if err != nil || l.State == nil || l.State.At.Before(fresh) || !bytes.Contains(l.State.Report, []byte(`"unserved"`)) {
			continue
		}
		var rep struct {
			Unserved []unservedClient `json:"unserved"`
		}
		if json.Unmarshal(l.State.Report, &rep) != nil {
			continue
		}
		for _, c := range rep.Unserved {
			if c.check() != nil || c.Last < fresh.UnixMilli() {
				continue
			}
			mac := strings.ToLower(c.MAC)
			if by[mac] == nil {
				macs = append(macs, mac)
			}
			by[mac] = append(by[mac], heard{id, c})
		}
	}
	if len(macs) == 0 {
		return out
	}
	name := namer(state.Org.Locations)
	ssids := networkSSIDs(state)
	testers := testClients(state)
	for _, mac := range macs {
		if _, test := testers[mac]; test {
			continue
		}
		hs := by[mac]
		first, last, best := int64(math.MaxInt64), int64(0), -128
		perChannel := map[int]int{}
		for _, h := range hs {
			first, last = min(first, h.c.First), max(last, h.c.Last)
			if h.c.Best != nil {
				best = max(best, *h.c.Best)
			}
			if h.c.Channel != nil {
				perChannel[*h.c.Channel] += h.c.Count
			}
		}
		since := time.UnixMilli(first)
		if now.Sub(since) < stuckAfter || best < stuckHeardWell {
			continue
		}
		c, known, err := s.conds.ClientOf(mac)
		if err != nil || !known || !c.LastSeen.Before(since) {
			continue
		}
		if tried, err := s.conds.ConnectionsOfClients([]string{mac}, since, 1); err != nil || len(tried) > 0 {
			continue
		}
		// The most heard first, and of those alike the most strongly.
		sort.SliceStable(hs, func(i, j int) bool {
			if hs[i].c.Count != hs[j].c.Count {
				return hs[i].c.Count > hs[j].c.Count
			}
			return signalOr(hs[i].c.Best) > signalOr(hs[j].c.Best)
		})
		channel := 0
		for ch, n := range perChannel {
			if channel == 0 || n > perChannel[channel] || (n == perChannel[channel] && ch < channel) {
				channel = ch
			}
		}
		st := alerts.Stuck{MAC: mac, Who: mac, SSID: ssids[hs[0].c.Network], Since: &since, Band: hs[0].c.Band, Channel: channel}
		if st.SSID == "" {
			st.SSID = c.SSID
		}
		if c.Name != "" {
			st.Who = c.Name + " (" + mac + ")"
		} else if c.Host != "" {
			st.Who = c.Host + " (" + mac + ")"
		}
		at, bestAt := hierarchy.NodeID(""), -128
		for _, h := range hs {
			if h.c.Channel == nil {
				continue
			}
			st.Heard = append(st.Heard, alerts.StuckHeard{AP: name(h.ap), Channel: *h.c.Channel, Best: h.c.Best, Count: h.c.Count})
			if b := signalOr(h.c.Best); at == "" || b > bestAt {
				at, bestAt = h.ap, b
			}
		}
		if _, ok := state.Org.Locations.Node(c.AP); ok && c.AP != "" {
			at = c.AP
			st.LastOn, st.LastSeen = name(c.AP), &c.LastSeen
			if chans, err := s.reportedChannels(c.AP); err == nil {
				st.LastOnChannel = chans[st.Band]
			}
		}
		if at == "" {
			at = hs[0].ap
		}
		heardLast := time.UnixMilli(last)
		st.Last = &heardLast
		out[at] = append(out[at], st)
	}
	return out
}

// signalOr is a signal that may not be known, as one weaker than any.
func signalOr(s *int) int {
	if s == nil {
		return -128
	}
	return *s
}
