package api

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// What a Locations node can offer for its radios (0044). A folder offers
// only what every AP it reaches can do, so its setting is the same for all
// of them; an AP offers what its own radios can do, as its own setting. A
// width some AP's channel cannot carry comes with setting the channel to
// automatic in the same change, so each AP picks one that fits (0045).

type apRef struct {
	ID   hierarchy.NodeID `json:"id"`
	Name string           `json:"name"`
}

type widthView struct {
	Width int        `json:"width"`
	OK    bool       `json:"ok"`
	Why   string     `json:"why,omitempty"`
	Auto  bool       `json:"auto,omitempty"`  // the channel is set to automatic with this width, as some AP's cannot carry it
	Moves []moveView `json:"moves,omitempty"` // the APs that leave a fixed channel for an automatic one
	Radar bool       `json:"radar,omitempty"` // some AP would then certainly be on radar (DFS) channels
}

// moveView is an AP that leaves a fixed channel, and that channel.
type moveView struct {
	apRef
	From int `json:"from"`
}

type bandView struct {
	Band   string      `json:"band"`
	APs    int         `json:"aps"`
	Ahead  bool        `json:"ahead,omitempty"` // no AP here has a radio for it yet: it is set ahead of them
	Widths []widthView `json:"widths"`
	Modes  []modeView  `json:"modes"`
	// Map is the band's channels, blocks and marks, which the channel map
	// draws (0416), from the manager's own tables.
	Map radio.Map `json:"map"`
	// Skipped are the channels the model of some AP here is not certified
	// for, which an automatic channel leaves out on that AP (0477).
	Skipped []skippedView `json:"skipped,omitempty"`
	// Limits, on an AP's own page, are what its model's certification
	// keeps from its radio, which the person may lift there (0478).
	Limits *limitsView `json:"limits,omitempty"`
}

// limitsView is what a model's certification leaves out of what an AP's
// radio can do, whether or not it is lifted: channels, and widths.
type limitsView struct {
	Channels []int `json:"channels"`
	Widths   []int `json:"widths"`
}

// limitsOf is what certification keeps from an AP's radio on a band, or nil.
func limitsOf(band string, r apRadios) *limitsView {
	l := limitsView{Channels: []int{}, Widths: []int{}}
	l.Channels = append(l.Channels, radio.GrantedOff(r.board, band)...)
	if most, held := radio.GrantedMost(r.board, band); held {
		for _, w := range radio.Widths[band] {
			if w > most && r.radio[band][w] {
				l.Widths = append(l.Widths, w)
			}
		}
	}
	if len(l.Channels)+len(l.Widths) == 0 {
		return nil
	}
	return &l
}

// skippedView is a channel some APs leave out, and which.
type skippedView struct {
	Channel int      `json:"channel"`
	APs     []string `json:"aps"`
}

// skipped lists a band's channels that the grant of some of the APs leaves
// out, each with those APs' names.
func skipped(band string, aps []apRadios) []skippedView {
	by := map[int][]string{}
	for _, r := range aps {
		if r.lifted[band] {
			continue
		}
		for _, c := range radio.GrantedOff(r.board, band) {
			by[c] = append(by[c], r.ref.Name)
		}
	}
	var out []skippedView
	for _, c := range slices.Sorted(maps.Keys(by)) {
		out = append(out, skippedView{Channel: c, APs: by[c]})
	}
	return out
}

// modeView is an 802.11 generation of a band (0089): whether every AP
// serves it, which it must to be the least the band allows, and whether
// any does.
type modeView struct {
	Mode string `json:"mode"`
	OK   bool   `json:"ok"`
	Any  bool   `json:"any"`
	Why  string `json:"why,omitempty"`
}

type hardwareView struct {
	APs     []apRef    `json:"aps"`
	Unknown []apRef    `json:"unknown"` // never said what radios they have
	Bands   []bandView `json:"bands"`
	// On a folder that reaches no AP yet: the kinds of AP it can be set up
	// for ahead of them (0092).
	Kinds []kindView `json:"kinds,omitempty"`
}

// kindView is a kind of AP a folder with none yet can be set up for (0092),
// as a site is before it is built: its board, its model's name, and its
// ports as an AP of that board last reported them, wherever in the Org it
// is. The uplink is marked: it carries the AP's management, and Aeolus
// leaves it alone.
type kindView struct {
	Board string     `json:"board"`
	Name  string     `json:"name"`
	Ports []kindPort `json:"ports"`
}

type kindPort struct {
	Name   string `json:"name"`
	Uplink bool   `json:"uplink,omitempty"`
}

// kinds are the kinds of AP the Org has, by the boards its APs said they
// are when they enrolled, each with the ports one of them last reported:
// the first of its APs, by ID, that has reported any. Where none has, the
// kind has no ports to show yet.
func (s *Server) kinds(state *change.State) ([]kindView, error) {
	by := map[string][]hierarchy.NodeID{}
	for id := range state.Facts {
		if b := state.Board(id); library.BoardOK(b) {
			by[b] = append(by[b], id)
		}
	}
	out := []kindView{}
	for _, board := range slices.Sorted(maps.Keys(by)) {
		aps := by[board]
		slices.Sort(aps)
		k := kindView{Board: board, Name: board, Ports: []kindPort{}}
		for _, id := range aps {
			if m := state.Model(id); m != "" {
				k.Name = m
				break
			}
		}
		for _, id := range aps {
			l, err := s.conds.Latest(id)
			if err != nil {
				return nil, err
			}
			if l.State == nil {
				continue
			}
			var rep struct {
				Ports []kindPort `json:"ports"`
			}
			if json.Unmarshal(l.State.Report, &rep) != nil || len(rep.Ports) == 0 {
				continue
			}
			k.Ports = rep.Ports
			break
		}
		out = append(out, k)
	}
	return out, nil
}

// apRadios is what one AP said about its radios when it enrolled (0033),
// with the channel each band is on: the one Aeolus sets, or else the one it
// last reported.
type apRadios struct {
	ref      apRef
	board    string
	radio    map[string]map[int]bool // band -> widths its radio itself can use, certified or not
	lifted   map[string]bool         // band -> the AP is let past its model's certification (0478)
	can      map[string]map[int]bool // band -> widths every radio of that band can use
	serves   map[string][]string     // band -> the 802.11 generations every radio of that band serves (0089)
	channels map[string]int          // band -> channel; 0 for automatic or unknown
	setBelow map[string]apRef        // band -> the node below that sets its channel, out of the node's reach
}

// reach lists the APs a setting on node would apply to: node itself if it is
// an AP, or every AP below it, except below a break or in an isolated folder,
// where inheritance from above stops (0005, 0032).
func reach(t *hierarchy.Tree, node hierarchy.NodeID) []hierarchy.NodeID {
	n, ok := t.Node(node)
	if !ok {
		return nil
	}
	if n.Kind == hierarchy.KindAP {
		return []hierarchy.NodeID{node}
	}
	var out []hierarchy.NodeID
	var walk func(hierarchy.NodeID)
	walk = func(id hierarchy.NodeID) {
		for _, c := range t.Children(id) {
			cn, _ := t.Node(c)
			switch {
			case cn.Kind == hierarchy.KindAP:
				out = append(out, c)
			case !cn.Broken && !cn.Isolated:
				walk(c)
			}
		}
	}
	walk(node)
	return out
}

// hardware is what the APs at and below node can do: the APs, those that
// never said what radios they have, and for each band the widths, each
// judged by which of the APs can use it. A folder with no AP in it yet gets
// the kinds of AP the Org has instead, to be set up ahead of them (0092).
func (s *Server) hardware(state *change.State, node hierarchy.NodeID) (*hardwareView, error) {
	t := state.Org.Locations
	self, _ := t.Node(node)
	above := map[hierarchy.NodeID]bool{}
	for _, a := range t.Ancestry(node) {
		above[a] = true
	}
	hw := &hardwareView{APs: []apRef{}, Unknown: []apRef{}, Bands: []bandView{}}
	var known []apRadios
	for _, id := range reach(t, node) {
		n, _ := t.Node(id)
		ref := apRef{ID: id, Name: n.Name}
		hw.APs = append(hw.APs, ref)
		r, err := s.apRadios(state, t, ref, above)
		if err != nil {
			return nil, err
		}
		if len(r.can) == 0 {
			hw.Unknown = append(hw.Unknown, ref)
			continue
		}
		known = append(known, r)
	}
	alone := self.Kind == hierarchy.KindAP
	// A folder with no AP in it yet is set up for the kinds of AP the Org
	// has (Griff, 2026-10-11: "we need to be able to prestage sites").
	if !alone && len(hw.APs) == 0 {
		k, err := s.kinds(state)
		if err != nil {
			return nil, err
		}
		hw.Kinds = k
	}
	for _, band := range radio.Bands {
		var have []apRadios
		for _, r := range known {
			if r.can[band] != nil {
				have = append(have, r)
			}
		}
		// A folder is set up before its APs are there, as a site is before
		// it is built (Griff, 2026-10-11): a band no AP below has a radio
		// for is offered all the same, with all the band can do, and what
		// is set waits for the APs. An AP's own page has what the AP has.
		if len(have) == 0 && alone {
			continue
		}
		bv := bandView{Band: band, APs: len(have), Ahead: len(have) == 0, Widths: []widthView{}, Map: radio.MapOf(band), Skipped: skipped(band, have)}
		if alone && band == "5g" && len(have) == 1 {
			bv.Limits = limitsOf(band, have[0])
		}
		lockedBy := channelLock(t, node, band)
		avoid := dfsSet(t, node, band)
		for _, w := range radio.Widths[band] {
			bv.Widths = append(bv.Widths, judge(band, w, have, alone, lockedBy, avoid))
		}
		for _, m := range radio.Generations[band] {
			var cannot []string
			for _, r := range have {
				if !slices.Contains(r.serves[band], m) {
					cannot = append(cannot, r.ref.Name)
				}
			}
			v := modeView{Mode: m, OK: len(cannot) == 0, Any: len(cannot) < len(have) || bv.Ahead}
			switch {
			case len(cannot) > 0 && alone:
				v.Why = "its radio cannot do it"
			case len(cannot) > 0:
				v.Why = names(cannot) + " cannot do it"
			}
			bv.Modes = append(bv.Modes, v)
		}
		hw.Bands = append(hw.Bands, bv)
	}
	return hw, nil
}

// dfsSet is avoid where node has a band's automatic channels keep off DFS
// (0071), or empty: allowed, a radio with nowhere outside DFS to start
// picks one for itself (0328).
func dfsSet(t *hierarchy.Tree, node hierarchy.NodeID, band string) string {
	r, ok := t.Resolve(node, hierarchy.Path("radio."+band+".dfs"))
	if v, _ := r.Value.(string); ok && v == "avoid" {
		return v
	}
	return ""
}

// channelLock names the node whose lock on a band's channel stops node
// setting it, or is empty.
func channelLock(t *hierarchy.Tree, node hierarchy.NodeID, band string) string {
	r, ok := t.Resolve(node, hierarchy.Path("radio."+band+".channel"))
	if !ok || r.Origin != hierarchy.OriginLocked || r.From == node {
		return ""
	}
	n, _ := t.Node(r.From)
	return n.Name
}

// judge says whether every AP can use a width on a band, and if not, the
// first reason and how many more APs share the trouble. Where an AP's
// channel cannot carry the width, the width comes with setting the channel
// to automatic, unless a channel set below or a lock above is in the way
// (0045). With DFS avoided, a width only DFS channels can carry is not
// offered (0071).
func judge(band string, w int, aps []apRadios, alone bool, lockedBy string, avoid string) widthView {
	var cannot []string
	var stuck []apRadios
	move := false
	for _, r := range aps {
		switch {
		case !r.can[band][w]:
			cannot = append(cannot, r.ref.Name)
		case fits(band, r.channels[band], w):
		case r.setBelow[band].ID != "":
			stuck = append(stuck, r)
		default:
			move = true
		}
	}
	switch {
	case len(cannot) > 0 && alone:
		return widthView{Width: w, Why: "its radio cannot do it"}
	case len(cannot) > 0:
		return widthView{Width: w, Why: names(cannot) + " cannot do it"}
	case avoid == "avoid" && radio.Radar(band, 0, w):
		return widthView{Width: w, Why: "it needs DFS channels, which are avoided here"}
	case len(stuck) > 0:
		first, by := stuck[0], stuck[0].setBelow[band]
		why := fmt.Sprintf("%s sets its own channel %d", first.ref.Name, first.channels[band])
		if by.ID != first.ref.ID {
			why = fmt.Sprintf("%s sets channel %d for %s", by.Name, first.channels[band], first.ref.Name)
		}
		return widthView{Width: w, Why: why + more(len(stuck)-1)}
	case move && lockedBy != "":
		return widthView{Width: w, Why: "the channel is locked at " + lockedBy}
	}
	v := widthView{Width: w, OK: true, Auto: move}
	for _, r := range aps {
		ch := r.channels[band]
		if move && r.setBelow[band].ID == "" {
			if ch != 0 {
				v.Moves = append(v.Moves, moveView{r.ref, ch})
			}
			ch = 0
		}
		v.Radar = v.Radar || radio.Radar(band, ch, w)
	}
	return v
}

// fits says whether a channel of a band can carry a width.
func fits(band string, channel, w int) bool {
	ok, _ := radio.Fits(band, channel, w)
	return ok
}

// names says a list in a sentence: one, two joined by "and", or the first
// and how many more.
func names(list []string) string {
	if len(list) <= 2 {
		return strings.Join(list, " and ")
	}
	return list[0] + more(len(list)-1)
}

// more says how many more there are, or nothing for none.
func more(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" (and %d more)", n)
}

// apRadios reads one AP's radios. above holds the node the setting would be
// made on and its ancestors: a channel set anywhere else is set below it.
func (s *Server) apRadios(state *change.State, t *hierarchy.Tree, ref apRef, above map[hierarchy.NodeID]bool) (apRadios, error) {
	r := apRadios{ref: ref, radio: map[string]map[int]bool{}, lifted: map[string]bool{}, can: map[string]map[int]bool{}, serves: map[string][]string{}, channels: map[string]int{}, setBelow: map[string]apRef{}}
	var facts struct {
		Board  string `json:"board"`
		Radios []struct {
			Band     string   `json:"band"`
			HTModes  []string `json:"htmodes"`
			Reserved bool     `json:"reserved"`
		} `json:"radios"`
	}
	if raw := state.Facts[ref.ID]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &facts); err != nil {
			return r, nil // facts we cannot read are facts we do not have
		}
	}
	r.board = facts.Board
	// Its settings with its template's, which may let it past its model's
	// certification (0479). An AP that cannot be resolved is held to it.
	cfg, err := state.ResolveAP(ref.ID)
	if err != nil {
		cfg = hierarchy.APConfig{}
	}
	for _, fr := range facts.Radios {
		// No wider than the model's grant (0302), unless the AP is let past
		// it (0478).
		can := radio.CanOn(facts.Board, fr.Band, fr.HTModes)
		if v, ok := cfg.Location[hierarchy.Path("radio."+fr.Band+".certified")]; ok && v.Value == false {
			r.lifted[fr.Band] = true
			can = radio.Can(fr.HTModes)
		}
		// A radio another service owns serves no one (0081): no band's
		// settings are its.
		if len(can) == 0 || fr.Reserved {
			continue
		}
		if r.radio[fr.Band] == nil {
			r.radio[fr.Band] = radio.Can(fr.HTModes)
		} else {
			all := radio.Can(fr.HTModes)
			maps.DeleteFunc(r.radio[fr.Band], func(w int, _ bool) bool { return !all[w] })
		}
		serves := radio.Serves(fr.Band, fr.HTModes)
		if prev, ok := r.can[fr.Band]; ok {
			for w := range prev { // a band setting applies to every radio of that band
				if !can[w] {
					delete(prev, w)
				}
			}
			if len(serves) < len(r.serves[fr.Band]) {
				r.serves[fr.Band] = serves
			}
		} else {
			r.can[fr.Band] = can
			r.serves[fr.Band] = serves
		}
	}
	reported, err := s.reportedChannels(ref.ID)
	if err != nil {
		return r, err
	}
	for band := range r.can {
		if v, ok := t.Resolve(ref.ID, hierarchy.Path("radio."+band+".channel")); ok {
			if !above[v.From] {
				n, _ := t.Node(v.From)
				r.setBelow[band] = apRef{ID: v.From, Name: n.Name}
			}
			if ch, ok := v.Value.(float64); ok {
				r.channels[band] = int(ch)
				continue
			}
			if v.Value == "auto" {
				continue
			}
		}
		r.channels[band] = reported[band]
	}
	return r, nil
}

// reportedChannels reads the channel each band was on in an AP's latest
// state report (0039).
func (s *Server) reportedChannels(ap hierarchy.NodeID) (map[string]int, error) {
	out := map[string]int{}
	l, err := s.conds.Latest(ap)
	if err != nil || l.State == nil {
		return out, err
	}
	var rep struct {
		Radios []struct {
			Band    string `json:"band"`
			Channel int    `json:"channel"`
		} `json:"radios"`
	}
	if json.Unmarshal(l.State.Report, &rep) != nil {
		return out, nil
	}
	for _, r := range rep.Radios {
		if _, seen := out[r.Band]; !seen {
			out[r.Band] = r.Channel
		}
	}
	return out, nil
}
