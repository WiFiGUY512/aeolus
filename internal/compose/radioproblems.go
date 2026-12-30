package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// What a composed config is refused for, of its radios: a width, channel
// or generation a radio cannot do, DFS, the channels an automatic one may
// take, and power control.

// radioProblems refuses a width a radio cannot do, by the modes the AP
// says it has (0008, 0122). A band the AP did not report, or reported
// without modes, is not checked; nor is a radio another service owns
// (0081), which no band's settings reach.
func radioProblems(doc map[string]any, facts json.RawMessage) []string {
	var f struct {
		Board  string `json:"board"`
		Radios []struct {
			Band     string   `json:"band"`
			HTModes  []string `json:"htmodes"`
			Reserved bool     `json:"reserved"`
		} `json:"radios"`
	}
	if len(facts) == 0 || json.Unmarshal(facts, &f) != nil {
		return nil
	}
	widths := map[string]map[int]bool{} // band -> widths some radio of it can do
	for _, r := range f.Radios {
		if r.Reserved {
			continue
		}
		if widths[r.Band] == nil {
			widths[r.Band] = map[int]bool{}
		}
		can := radio.CanOn(f.Board, r.Band, r.HTModes)
		if uncertified(doc, r.Band) {
			can = radio.Can(r.HTModes)
		}
		for w := range can {
			widths[r.Band][w] = true
		}
	}
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		set, _ := radios[band].(map[string]any)
		w, ok := set["width"].(float64)
		can := widths[band]
		if !ok || len(can) == 0 || can[int(w)] {
			continue
		}
		var list []string
		for _, x := range []int{20, 40, 80, 160, 320} {
			if can[x] {
				list = append(list, fmt.Sprint(x))
			}
		}
		// A width the radio does, past what its model is granted (0302).
		if most, held := radio.GrantedMost(f.Board, band); held && int(w) > most && !uncertified(doc, band) {
			out = append(out, fmt.Sprintf("radio.%s.width: this AP's model is certified for at most %d MHz on this band; it can use %s MHz", band, most, strings.Join(list, ", ")))
			continue
		}
		out = append(out, fmt.Sprintf("radio.%s.width: this AP's radio cannot use %d MHz; it can use %s MHz", band, int(w), strings.Join(list, ", ")))
	}
	return out
}

// uncertified says whether an AP's band may go past what its model is
// certified for, as a person chose on that AP (0478).
func uncertified(doc map[string]any, band string) bool {
	radios, _ := doc["radio"].(map[string]any)
	set, _ := radios[band].(map[string]any)
	return set["certified"] == false
}

// letGoCertified takes that choice out of the config an AP is sent, once
// its channels and widths are checked by it: it is the manager's to use.
func letGoCertified(doc map[string]any) {
	radios, _ := doc["radio"].(map[string]any)
	for _, band := range sortedKeys(radios) {
		if set, ok := radios[band].(map[string]any); ok {
			delete(set, "certified")
		}
	}
}

// heldToGrant holds an AP's channels to what its model is certified for
// (0302). An automatic channel is never one the grant leaves out: those are
// taken out of the channels it may be, all of the band's where none are
// set, unless DFS avoided keeps the radio off them already (0477). What is
// left to refuse is a channel set by hand whose block at the width takes
// one in, and a set with nothing usable left.
func heldToGrant(doc map[string]any, facts json.RawMessage) []string {
	var f struct {
		Board string `json:"board"`
	}
	if len(facts) == 0 || json.Unmarshal(facts, &f) != nil || f.Board == "" {
		return nil
	}
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		off := radio.GrantedOff(f.Board, band)
		set, _ := radios[band].(map[string]any)
		if len(off) == 0 || set == nil || uncertified(doc, band) {
			continue
		}
		w, _ := set["width"].(float64)
		width := max(20, int(w))
		if ch, ok := set["channel"].(float64); ok {
			switch c := radio.OffIn(f.Board, band, int(ch), width); {
			case c == 0:
			case c == int(ch):
				out = append(out, fmt.Sprintf("radio.%s.channel: this AP's model is not certified for channel %d; pick another, or automatic", band, c))
			default:
				out = append(out, fmt.Sprintf("radio.%s.channel: %d at %d MHz also uses channel %d, which this AP's model is not certified for; pick another channel, a narrower width, or automatic", band, int(ch), width, c))
			}
			continue
		}
		list, picked := set["channels"].([]any)
		if !picked {
			avoided := band == "5g" && set["dfs"] == "avoid"
			for _, c := range off {
				avoided = avoided && radio.Radar(band, c, 20)
			}
			if avoided {
				continue
			}
			for _, c := range radio.ChannelsOf(band) {
				list = append(list, float64(c))
			}
		}
		var kept []any
		var before, after []int
		for _, c := range list {
			v, ok := c.(float64)
			if !ok {
				continue
			}
			before = append(before, int(v))
			if !slices.Contains(off, int(v)) {
				kept = append(kept, c)
				after = append(after, int(v))
			}
		}
		if len(after) == len(before) {
			continue
		}
		usable := func(chans []int) bool {
			return len(radio.Usable(band, chans, width, false, false, false)) > 0
		}
		if usable(before) && !usable(after) {
			out = append(out, fmt.Sprintf("radio.%s.channels: this AP's model is not certified for channel %s, and without it none of the channels picked fits %d MHz; pick more channels", band, joined(off), width))
			continue
		}
		set["channels"] = kept
	}
	return out
}

// joined is a list of channels as a person reads it.
func joined(list []int) string {
	var s []string
	for _, c := range list {
		s = append(s, fmt.Sprint(c))
	}
	return strings.Join(s, ", ")
}

// modesProblems checks the 802.11 generations a band allows (0089): one
// unbroken run, not 802.11be alone, which OpenWrt cannot require, and a
// width the newest carries. By what the AP reported when it enrolled, the
// oldest must be one its radio serves, else no client could join; and
// OpenWrt before 25.12 can require 802.11n or 802.11ac, not 802.11ax.
func modesProblems(doc map[string]any, facts json.RawMessage) []string {
	var f struct {
		OpenWrt string `json:"openwrt"`
		Radios  []struct {
			Band     string   `json:"band"`
			HTModes  []string `json:"htmodes"`
			Reserved bool     `json:"reserved"`
		} `json:"radios"`
	}
	if len(facts) > 0 && json.Unmarshal(facts, &f) != nil {
		f.Radios = nil // facts we cannot read are facts we do not have
	}
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		set, _ := radios[band].(map[string]any)
		list, ok := set["modes"].([]any)
		if !ok {
			continue
		}
		var modes []string
		for _, m := range list {
			if s, ok := m.(string); ok {
				modes = append(modes, s)
			}
		}
		where := "radio." + band + ".modes"
		oldest, newest, err := radio.Span(band, modes)
		if err != nil {
			out = append(out, where+": "+err.Error())
			continue
		}
		if oldest == "be" {
			out = append(out, where+": OpenWrt cannot require 802.11be; allow 802.11ax too")
		}
		fam := radio.Family[newest]
		if w, ok := set["width"].(float64); ok && int(w) > radio.FamilyWidth[fam] {
			out = append(out, fmt.Sprintf("radio.%s.width: %d MHz is wider than 802.11%s goes (%d MHz), the newest radio.%s.modes allows", band, int(w), newest, radio.FamilyWidth[fam], band))
		}
		for _, r := range f.Radios {
			if r.Band != band || r.Reserved {
				continue
			}
			if serves := radio.Serves(band, r.HTModes); serves != nil && !slices.Contains(serves, oldest) {
				out = append(out, fmt.Sprintf("%s: this AP's %s radio serves up to 802.11%s, so no client could join with 802.11%s the least it allows", where, radio.BandName(band), serves[len(serves)-1], oldest))
				break
			}
		}
		if radio.Required(band, oldest) == "ax" && before2512(f.OpenWrt) {
			out = append(out, fmt.Sprintf("%s: OpenWrt %s cannot require 802.11ax (25.12 can); allow an older generation too", where, f.OpenWrt))
		}
	}
	return out
}

// before2512 says an OpenWrt release is older than 25.12. A snapshot, or a
// version it cannot read, is taken for a new one.
func before2512(version string) bool {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	return major < 25 || major == 25 && minor < 12
}

// bondingProblems refuses a channel and width, both set by Aeolus, that do
// not fit together (0045). A channel the AP picks itself is left to the
// render check (0044).
func bondingProblems(doc map[string]any) []string {
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		set, _ := radios[band].(map[string]any)
		ch, ok1 := set["channel"].(float64)
		w, ok2 := set["width"].(float64)
		if !ok1 || !ok2 {
			continue
		}
		if ok, why := radio.Fits(band, int(ch), int(w)); !ok {
			out = append(out, fmt.Sprintf("radio.%s.channel: %s", band, why))
		}
	}
	return out
}

// dfsProblems refuses, with DFS avoided (0071), what could only be on a DFS
// channel: a width no block outside DFS can carry, or a channel set to one.
// An explicit setting is never quietly ignored. Allowed, a radio that has
// nowhere outside DFS to start picks one for itself (0328).
func dfsProblems(doc map[string]any) []string {
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		set, _ := radios[band].(map[string]any)
		w, _ := set["width"].(float64)
		if set["dfs"] != "avoid" {
			continue
		}
		if radio.Radar(band, 0, int(w)) {
			out = append(out, fmt.Sprintf("radio.%s.width: every %d MHz channel uses DFS channels, but radio.%s.dfs is avoid", band, int(w), band))
			continue
		}
		if ch, ok := set["channel"].(float64); ok && radio.Radar(band, int(ch), int(w)) {
			out = append(out, fmt.Sprintf("radio.%s.channel: channel %d uses DFS channels, but radio.%s.dfs is avoid", band, int(ch), band))
		}
	}
	return out
}

// channelsProblems refuses a set of channels an automatic channel may be
// (0075) that leaves the radio nowhere to go: on 5 and 6 GHz, no block of
// the width wholly in the set, or on 5 GHz none outside DFS while it is
// avoided, or on 6 GHz no preferred scanning channel in one while only
// those may be used (0087). A channel set by hand that is not a preferred
// scanning channel is refused then too.
func channelsProblems(doc map[string]any) []string {
	radios, _ := doc["radio"].(map[string]any)
	var out []string
	for _, band := range sortedKeys(radios) {
		set, _ := radios[band].(map[string]any)
		// Channel compatibility keeps every radio off the upper channels
		// (0232): one set by hand is refused, and a set is used without them.
		compatible := band == "5g" && set["compatible"] != false
		if ch, ok := set["channel"].(float64); compatible && ok && radio.Upper5(int(ch)) {
			out = append(out, fmt.Sprintf("radio.5g.channel: %d is an upper channel (165–177), and radio.5g.compatible keeps every radio off them: turn it off to use one", int(ch)))
		}
		psc := band == "6g" && set["psc"] == true
		spread := band == "6g" && set["non_overlapping"] == true
		if ch, ok := set["channel"].(float64); psc && ok && !radio.PSC(int(ch)) {
			out = append(out, fmt.Sprintf("radio.6g.channel: %d is not a preferred scanning channel (5, 21, 37 and every 16th to 229), and radio.6g.psc is on", int(ch)))
		}
		list, ok := set["channels"].([]any)
		var chans []int
		switch {
		case ok && (band == "5g" || band == "6g"):
			for _, c := range list {
				if f, ok := c.(float64); ok {
					chans = append(chans, int(f))
				}
			}
		case psc || spread:
			chans = radio.Channels6
		default:
			continue
		}
		if compatible {
			if chans = radio.Compatible5(chans); len(chans) == 0 {
				out = append(out, "radio.5g.channels: every channel of the set is an upper one (165–177), and radio.5g.compatible keeps every radio off them")
				continue
			}
		}
		w, _ := set["width"].(float64)
		width := max(20, int(w))
		// Allowed, a set with no block outside DFS is started on one of its
		// own, picked by hostapd (0328).
		avoid := band == "5g" && set["dfs"] == "avoid"
		if len(radio.Usable(band, chans, width, avoid, psc, spread)) > 0 {
			continue
		}
		switch {
		case psc:
			out = append(out, fmt.Sprintf("radio.6g.channels: no preferred scanning channel is in a whole %d MHz block of the set, and radio.6g.psc is on", width))
		case avoid:
			out = append(out, fmt.Sprintf("radio.%s.channels: no %d MHz block outside DFS is wholly in the set, and radio.%s.dfs is avoid", band, width, band))
		default:
			out = append(out, fmt.Sprintf("radio.%s.channels: no %d MHz block is wholly in the set", band, width))
		}
	}
	return out
}

// apcProblems refuses power control without RRM (0077): it works from RRM's
// neighbours, and would have none.
func apcProblems(doc map[string]any) []string {
	apc, _ := doc["apc"].(map[string]any)
	rrm, _ := doc["rrm"].(map[string]any)
	if apc["enabled"] == true && rrm["enabled"] != true {
		return []string{"apc.enabled: power control needs rrm.enabled: it works from RRM's neighbours"}
	}
	return nil
}
