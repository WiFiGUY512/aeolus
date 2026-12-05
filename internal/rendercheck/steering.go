package rendercheck

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Steering (0138): how each network's clients are steered, and the steering
// daemon's section.

// steered is how a network's clients are steered (0138), each way a switch
// of its own: suggest, of which band_steering is the older name (0050),
// hold back, and sticky, with the signal under which a client is weak; and
// sticky's settings for a client another AP hears better (0289), each as
// unset where it is not set.
type steered struct {
	suggest, hold, sticky, community, keep, scan bool
	weak                                         int
	with                                         map[string]int
	// Balance (0381): a full radio asks clients to a less full AP; and its
	// settings, each as unset where it is not set.
	balance     bool
	balanceWith map[string]int
	// Keep on 6 GHz's own lines (0421), each nil where it is not set.
	keepFrom, keepUnder *int
}

// stickySettings is sticky's settings beside weak (0289), by their names
// in the daemon's section and in the intent, and each one's value unset.
var stickySettings = []struct {
	name, field string
	unset       int
}{

	{"margin", "sticky_margin", 5},
	{"floor", "sticky_floor", -65},
	{"hold_down", "sticky_hold_down", 10},
}

// balanceSettings is balance's settings (0381), by their names in the
// daemon's section and in the intent, and each one's value unset.
var balanceSettings = []struct {
	name, field string
	unset       int
}{
	{"clients", "balance_clients", 30},
	{"by", "balance_by", 5},
}

// steeredOf is how a network is steered, as its steering settings say, each
// as unset where it has none; where suggest is not said, it is band_steering,
// the setting before it.
func steeredOf(n map[string]any) steered {
	s := obj(n, "steering")
	out := steered{weak: -80, with: map[string]int{}, balanceWith: map[string]int{}}
	if v, set := s["suggest"].(bool); set {
		out.suggest = v
	} else {
		out.suggest, _ = n["band_steering"].(bool)
	}
	out.hold, _ = s["hold_back"].(bool)
	out.community, _ = s["community"].(bool)
	out.keep, _ = s["keep_6g"].(bool)
	if v, set := s["keep_6g_from"].(float64); set {
		n := int(v)
		out.keepFrom = &n
	}
	if v, set := s["keep_6g_under"].(float64); set {
		n := int(v)
		out.keepUnder = &n
	}
	out.sticky, _ = s["sticky"].(bool)
	out.scan, _ = s["sticky_scan"].(bool)
	if v, set := s["sticky_signal"].(float64); set {
		out.weak = int(v)
	}
	for _, f := range stickySettings {
		out.with[f.name] = f.unset
		if v, set := s[f.field].(float64); set {
			out.with[f.name] = int(v)
		}
	}
	out.balance, _ = s["balance"].(bool)
	for _, f := range balanceSettings {
		out.balanceWith[f.name] = f.unset
		if v, set := s[f.field].(float64); set {
			out.balanceWith[f.name] = int(v)
		}
	}
	// 802.11k or 802.11v set off by hand holds off the ways that ask
	// clients to move through them (0429); unset, they follow.
	if r := obj(n, "roaming"); r["rrm"] == false || r["btm"] == false {
		out.suggest, out.sticky, out.balance = false, false, false
	}
	return out
}

// balanceEntry is the daemon's entry of balance's settings for a network
// (0381): its ID, then name=value for each.
func (s steered) balanceEntry(id string) string {
	parts := []string{id}
	for _, f := range balanceSettings {
		parts = append(parts, fmt.Sprintf("%s=%d", f.name, s.balanceWith[f.name]))
	}
	return strings.Join(parts, " ")
}

// keepUnder is the signal under which Keep on 6 GHz lets a client go where
// its network says none (0300).
const keepUnder = -72

// keepWith is the daemon's entry of Keep on 6 GHz's lines for a network
// (0421), and whether it has one: its ID, then from, as under where it is
// not set, and under, keepUnder where it is not; none where neither is set.
func (s steered) keepWith(id string) (string, bool) {
	if s.keepFrom == nil && s.keepUnder == nil {
		return "", false
	}
	under := keepUnder
	if s.keepUnder != nil {
		under = *s.keepUnder
	}
	from := under
	if s.keepFrom != nil {
		from = *s.keepFrom
	}
	return fmt.Sprintf("%s from=%d under=%d", id, from, under), true
}

// stickyWith is the daemon's entry of sticky's settings for a network
// (0289): its ID, then name=value for each.
func (s steered) stickyWith(id string) string {
	parts := []string{id}
	for _, f := range stickySettings {
		parts = append(parts, fmt.Sprintf("%s=%d", f.name, s.with[f.name]))
	}
	return strings.Join(parts, " ")
}

// asks says the network's clients are asked to move: by 802.11v, to a
// place its neighbour report names, which is 802.11k's.
func (s steered) asks() bool { return s.suggest || s.sticky || s.balance }

// neighbourReports is the most BSSes a network's 802.11k neighbour list
// names (0228), as usteer is told: every one of a site of eight APs on
// three bands, where usteer's own is 8.
const neighbourReports = "24"

// steering checks that usteer steers nothing (0138): Aeolus's own daemon
// steers, a network at a time, and two that ask a client at once would ask
// it for different things. Its neighbour lists name every BSS of a network
// it knows, not 8 (0228). An AP without usteer is none the worse.
func (k *checker) steering() {
	p := k.c.Package("usteer")
	if p == nil {
		return
	}
	all := p.OfType("usteer")
	if len(all) == 0 {
		return
	}
	k.option("usteer", all[0], "band_steering_interval", "0")
	k.option("usteer", all[0], "max_neighbor_reports", neighbourReports)
	if got := all[0].List("ssid_list"); len(got) > 0 {
		k.add("usteer: ssid_list is %q, and usteer is to steer nothing: Aeolus's own daemon does", got)
	}
}

// steer checks the steering daemon's section (0138): each way lists
// exactly the networks it is on for, sticky with the signal under which a
// client is weak, sticky_with with the rest of sticky's settings (0289),
// community with the networks whose APs share what their clients can use
// (0299), balance with the networks a full radio shares the clients of and
// its settings (0381), and with none on there is no section. Where there is
// one, home says where each client belongs (0319), as homeEntries has it;
// and keep_6g_with the lines of each network kept on 6 GHz that has its own
// (0421).
func (k *checker) steer(nets, homes map[string]any) {
	const where = "aeolus.aeolus_steer"
	want := map[string][]string{}
	ids := keys(nets)
	sort.Strings(ids)
	for _, id := range ids {
		n := obj(nets, id)
		if n["enabled"] == false {
			continue
		}
		st := steeredOf(n)
		if st.suggest {
			want["suggest"] = append(want["suggest"], id)
		}
		if st.hold {
			want["hold_back"] = append(want["hold_back"], id)
		}
		if st.community {
			want["community"] = append(want["community"], id)
		}
		if st.keep {
			want["keep_6g"] = append(want["keep_6g"], id)
			if e, ok := st.keepWith(id); ok {
				want["keep_6g_with"] = append(want["keep_6g_with"], e)
			}
		}
		if st.balance {
			want["balance"] = append(want["balance"], st.balanceEntry(id))
		}
		if st.sticky {
			want["sticky"] = append(want["sticky"], fmt.Sprintf("%s=%d", id, st.weak))
			want["sticky_with"] = append(want["sticky_with"], st.stickyWith(id))
			// On the scan radios' readings too (0324).
			if st.scan {
				want["sticky_scan"] = append(want["sticky_scan"], id)
			}
		}
	}
	s := k.c.Package("aeolus").Named("aeolus_steer")
	if len(want) == 0 {
		if s != nil {
			k.add("%s: no network has its clients steered, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "steer" {
		k.add("%s: a network has its clients steered, but the section is missing", where)
		return
	}
	want["home"] = homeEntries(homes)
	for _, o := range s.Names() {
		if !slices.Contains(steerOptions, o) {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	for _, o := range steerOptions {
		if got := s.List(o); !slices.Equal(got, want[o]) {
			k.add("%s: %s is %q, want %q", where, o, got, want[o])
		}
	}
}

// steerOptions is every option the steering daemon's section may have.
var steerOptions = []string{"suggest", "hold_back", "sticky", "sticky_with", "sticky_scan", "community", "keep_6g", "keep_6g_with", "balance", "home"}

// homeMAC is a client's MAC as a rule names it (0319).
var homeMAC = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

// homeHold is how long a client is kept off an AP it does not belong on
// once put off, where its rule does not say (0319).
const homeHold = 30

// homeEntries is the steering daemon's entry for each client with a home
// (0319), by MAC: here where the manager marked this AP one it belongs on,
// the APs, the bands where some are named, and the hold.
func homeEntries(homes map[string]any) []string {
	var out []string
	for _, mac := range keys(homes) {
		h := obj(homes, mac)
		aps := list(h["aps"])
		// Left alone (0353): that alone, whatever else its rule says.
		if homeMAC.MatchString(mac) && h["alone"] == true {
			out = append(out, mac+" alone")
			continue
		}
		if !homeMAC.MatchString(mac) || (len(aps) == 0 && h["nearest"] != true) {
			continue
		}
		e := []string{mac}
		if h["here"] == true {
			e = append(e, "here")
		}
		// Wherever it is heard best (0321).
		if h["nearest"] == true {
			e = append(e, "nearest")
		}
		if len(aps) > 0 {
			e = append(e, "aps="+strings.Join(aps, ","))
		}
		if bands := list(h["bands"]); len(bands) > 0 {
			e = append(e, "bands="+strings.Join(bands, ","))
		}
		hold := homeHold
		if v, ok := h["hold"].(float64); ok {
			hold = int(v)
		}
		e = append(e, fmt.Sprintf("hold=%d", hold))
		out = append(out, strings.Join(e, " "))
	}
	sort.Strings(out)
	return out
}
