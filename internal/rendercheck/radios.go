package rendercheck

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"

	"github.com/WiFiGUY512/aeolus/internal/radio"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The radios: which an AP has, the channels and widths each may take, and
// what the intent says of each one's section.

type device struct {
	band string
	s    *uci.Section
}

// Reserved says another service on the AP owns a radio, which Aeolus leaves
// alone (0081), as the agent does: airscan marks the dedicated scan radio it
// takes out of netifd's hands with option airscan '1'.
func Reserved(d *uci.Section) bool {
	v, _ := d.Option("airscan")
	return v == "1"
}

// scanRadio says the AP has a radio another service owns, a scan radio that
// serves no clients (0081).
func (k *checker) scanRadio() bool {
	if w := k.c.Package("wireless"); w != nil {
		for _, d := range w.OfType("wifi-device") {
			if Reserved(d) {
				return true
			}
		}
	}
	return false
}

// radios lists the AP's radios in name order, but those another service
// owns (0081), and checks that the wireless package is there if anything
// needs it.
func (k *checker) radios(doc map[string]any) []device {
	w := k.c.Package("wireless")
	if w == nil {
		if doc["radio"] != nil || doc["network"] != nil {
			k.add("package wireless is missing")
		}
		return nil
	}
	var out []device
	for _, d := range w.OfType("wifi-device") {
		band, _ := d.Option("band")
		if d.Name == "" {
			k.add("wireless: the wifi-device at line %d has no name", d.Line)
			continue
		}
		if Reserved(d) {
			continue
		}
		out = append(out, device{band: band, s: d})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].s.Name < out[j].s.Name })
	return out
}

// auto2g are the channels an automatic 2.4 GHz radio picks from where no
// set is given: the three that do not overlap at 20 MHz (0045).
var auto2g = []int{1, 6, 11}

var htmodeRE = regexp.MustCompile(`^(NOHT|HT|VHT|HE|EHT)([0-9]*)$`)

// autoChannels are the channels an automatic channel may be, as UCI lists
// them (0075): the set's, at the radio's width, in whole blocks; unset, on
// 2.4 GHz, 1, 6 and 11, and on 5 GHz every channel, 36–177. On 5 GHz,
// channel compatibility, on unless turned off, leaves out the upper ones,
// 165–177 (0232). On 6 GHz, and on 2.4 GHz, they may be kept to those that
// do not overlap (0087, 0117).
func autoChannels(r device, set map[string]any) []string {
	psc := r.band == "6g" && set["psc"] == true // preferred scanning channels only (0087)
	spread := (r.band == "6g" || r.band == "2g") && set["non_overlapping"] == true
	chans := baseChannels(r, set)
	if chans == nil {
		return nil
	}
	var out []string
	for _, c := range radio.Usable(r.band, chans, htWidth(r.s), false, psc, spread) {
		out = append(out, strconv.Itoa(c))
	}
	return out
}

// baseChannels are the channels an automatic channel on r's band may be
// before its width is applied: the set, or the band's own; on 5 GHz,
// without the upper channels while compatibility is on (0232).
func baseChannels(r device, set map[string]any) []int {
	list, ok := set["channels"].([]any)
	psc := r.band == "6g" && set["psc"] == true
	spread := (r.band == "6g" || r.band == "2g") && set["non_overlapping"] == true
	var chans []int
	switch {
	case ok:
		for _, c := range list {
			if f, ok := c.(float64); ok {
				chans = append(chans, int(f))
			}
		}
	case r.band == "2g":
		chans = auto2g
	case psc || spread:
		chans = radio.Channels6
	case r.band == "5g":
		chans = radio.Channels5
	default:
		return nil
	}
	if r.band == "5g" && set["compatible"] != false {
		chans = radio.Compatible5(chans)
	}
	return chans
}

// startWidth is the width the radio r, set to width, starts at (0329), as
// the agent works it out: on 5 GHz, radio.StartWidth, from radio.5g.dfs,
// whether its channel is automatic (as set, or as rendered where it is
// not), whether radio resource management moves radios, and its set.
func startWidth(doc map[string]any, r device, set map[string]any, width int) int {
	if r.band != "5g" {
		return width
	}
	v, _ := set["dfs"].(string)
	auto := set["channel"] == "auto"
	if _, ok := set["channel"]; !ok {
		c := value(r.s, "channel")
		auto = c == "" || c == "auto"
	}
	rrm := obj(doc, "rrm")
	return radio.StartWidth(v, width, auto, rrm["enabled"] == true && rrm["moves"] != false, baseChannels(r, set))
}

// apart6 keeps, of an automatic 6 GHz radio's channels, those whose
// block's lower edge is rrm.apart MHz (250 unless set) or more over the
// highest its own 5 GHz radio may use, as the renderer does (0327): that
// radio's channel's block, or its list's highest. All of them where that
// would leave none, or where there is no 5 GHz radio or list.
func apart6(want []string, r device, radios []device, doc map[string]any) []string {
	apart := 250
	if v, ok := obj(doc, "rrm")["apart"].(float64); ok {
		apart = int(v)
	}
	i := slices.IndexFunc(radios, func(d device) bool { return d.band == "5g" })
	if apart == 0 || len(want) == 0 || i < 0 {
		return want
	}
	five := []string{value(radios[i].s, "channel")}
	if five[0] == "" || five[0] == "auto" {
		five = radios[i].s.List("channels")
	}
	top := 0
	for _, c := range five {
		if n, err := strconv.Atoi(c); err == nil {
			if _, hi := radio.Edges("5g", n, htWidth(radios[i].s)); hi > top {
				top = hi
			}
		}
	}
	if top == 0 {
		return want
	}
	var kept []string
	for _, c := range want {
		if n, err := strconv.Atoi(c); err == nil {
			if lo, _ := radio.Edges("6g", n, htWidth(r.s)); lo >= top+apart {
				kept = append(kept, c)
			}
		}
	}
	if len(kept) == 0 {
		return want
	}
	return kept
}

// htWidth is the width a radio's htmode says, 20 where it says none.
func htWidth(s *uci.Section) int {
	w := 20
	if m := htmodeRE.FindStringSubmatch(value(s, "htmode")); m != nil && m[2] != "" {
		w, _ = strconv.Atoi(m[2])
	}
	return w
}

// radioSettings checks each radio's section against what the intent says of
// its band: the country, and the band's own settings.
func (k *checker) radioSettings(doc map[string]any, radios []device) {
	country, hasCountry := obj(doc, "system")["country"].(string)
	for _, r := range radios {
		where := "wireless." + r.s.Name
		if hasCountry {
			k.option(where, r.s, "country", country)
		}
		set := obj(obj(doc, "radio"), r.band)
		// On 5 GHz hostapd keeps the primary it is given: its overlap scan,
		// which swaps the primary and the secondary, is off (0243). Every
		// AP's doc sets its 5 GHz radio, where it has one.
		if r.band == "5g" && len(set) > 0 {
			k.option(where, r.s, "noscan", "1")
		}
		if v, ok := set["enabled"].(bool); ok && r.s.Flag("disabled") == v {
			k.add("%s: radio.%s.enabled is %v, but disabled is %q", where, r.band, v, value(r.s, "disabled"))
		}
		if v, ok := set["channel"]; ok {
			// A channel set is its block's primary at the width (0243).
			ch := text(v)
			if f, ok := v.(float64); ok {
				ch = strconv.Itoa(radio.Primary(r.band, int(f), htWidth(r.s)))
			}
			k.option(where, r.s, "channel", ch)
			var want []string
			if v == "auto" {
				want = autoChannels(r, set)
				if r.band == "6g" {
					want = apart6(want, r, radios, doc)
				}
			}
			if got := r.s.List("channels"); !slices.Equal(got, want) {
				k.add("%s: channels is %q, want %q", where, got, want)
			}
		}
		if v, ok := set["width"].(float64); ok {
			m := htmodeRE.FindStringSubmatch(value(r.s, "htmode"))
			width := ""
			if m != nil {
				width = m[2]
				if m[1] == "NOHT" {
					width = "20"
				}
			}
			// At 160 MHz with DFS allowed it may start narrower (0329),
			// where the AP's hostapd can switch it to 160, which this
			// check cannot see: either is right. It never asks for its
			// 160 MHz capability (vht160): a radio at 80 MHz that says it
			// drops some clients' uplink (openwrt#22435).
			want := startWidth(doc, r, set, int(v))
			if x := value(r.s, "vht160"); x != "" {
				k.add("%s: vht160 is %q, want none: hostapd adds the capability as it switches to 160 MHz (0329)", where, x)
			}
			switch {
			case width == text(v):
			case width == strconv.Itoa(want):
			case want != int(v):
				k.add("%s: htmode is %q, want a %v MHz mode, or %d MHz where it starts narrower", where, value(r.s, "htmode"), v, want)
			default:
				k.add("%s: htmode is %q, want a %v MHz mode", where, value(r.s, "htmode"), v)
			}
		}
		// A power set, or auto, is none of netifd's: the agent holds a set
		// one with iw (0349), which k.radioPower judges.
		switch set["power"].(type) {
		case string: // auto
			if p, ok := r.s.Option("txpower"); ok {
				k.add("%s: txpower is %q, want none for auto", where, p)
			}
		case float64:
			if p, ok := r.s.Option("txpower"); ok {
				k.add("%s: txpower is %q, want none: the agent holds a set power with iw (0349)", where, p)
			}
		}
		// Admission and beacons (0097).
		switch v := set["min_signal"].(type) {
		case string: // off
			if got, ok := r.s.Option("rssi_reject_assoc_rssi"); ok && got != "0" {
				k.add("%s: rssi_reject_assoc_rssi is %q, want none for radio.%s.min_signal off", where, got, r.band)
			}
		case float64:
			k.option(where, r.s, "rssi_reject_assoc_rssi", text(v))
		}
		if v, ok := set["beacon_interval"].(float64); ok {
			k.option(where, r.s, "beacon_int", text(v))
		}
		// Target wake time (0191), the radio's for all its networks.
		// Unset, these switches are OpenWrt's default: no option (0196).
		k.switchOption(where, r.s, "he_twt_responder", set["twt"])
		// BSS color (0192): off, none; auto, OpenWrt's 128, a random one
		// at each start; else that one.
		switch v := set["bss_color"].(type) {
		case string:
			if v == "off" {
				k.option(where, r.s, "he_bss_color_enabled", "0")
			} else {
				k.option(where, r.s, "he_bss_color_enabled", "1")
				k.option(where, r.s, "he_bss_color", "128")
			}
		case float64:
			k.option(where, r.s, "he_bss_color_enabled", "1")
			k.option(where, r.s, "he_bss_color", text(v))
		case nil:
			k.absent(where, r.s, "he_bss_color_enabled")
			k.absent(where, r.s, "he_bss_color")
		}
		// Beamforming (0195): each switch in every generation hostapd
		// has it for, 802.11ac at 5 GHz only; MU-MIMO off with the
		// beamformer.
		gens := []string{"he_", "eht_"}
		if r.band == "5g" {
			gens = append([]string{""}, gens...)
		}
		mu := set["mu_mimo"]
		if set["beamformer"] == false {
			mu = false
		}
		for _, g := range gens {
			k.switchOption(where, r.s, g+"su_beamformer", set["beamformer"])
			k.switchOption(where, r.s, g+"su_beamformee", set["beamformee"])
			k.switchOption(where, r.s, g+"mu_beamformer", mu)
		}
		if r.band == "5g" {
			if msg := bonding(value(r.s, "channel"), value(r.s, "htmode")); msg != "" {
				k.add("%s: %s", where, msg)
			}
		}
		if r.band == "5g" {
			k.dfs(where, r, set, dfsWay(doc, r))
		}
		if list, ok := set["modes"].([]any); ok {
			k.modes(where, r, list)
		}
		// The slowest rate it speaks, as OpenWrt's cell density (0373).
		if v, ok := set["min_rate"].(float64); ok {
			want := map[float64]string{6: "0", 12: "2", 24: "3"}[v]
			if got := value(r.s, "cell_density"); want != "" && got != want {
				k.add("%s: cell_density is %q, want %q for radio.%s.min_rate %v", where, got, want, r.band, v)
			}
		}
		if v, ok := set["short_gi"].(bool); ok {
			for _, w := range []string{"20", "40", "80", "160"} {
				o := "short_gi_" + w
				got, has := r.s.Option(o)
				if v && has && !r.s.Flag(o) || !v && (!has || r.s.Flag(o)) {
					k.add("%s: %s is %q, want it %s for radio.%s.short_gi %v", where, o, got, onOff(v), r.band, v)
				}
			}
		}
	}
}

// modes checks a radio against the 802.11 generations its band allows
// (0089): 802.11b as legacy_rates, the oldest as require_mode, and a mode
// whose family serves the oldest and goes no further than the newest. A
// list compose refuses is not checked.
func (k *checker) modes(where string, r device, list []any) {
	var modes []string
	for _, m := range list {
		if s, ok := m.(string); ok {
			modes = append(modes, s)
		}
	}
	oldest, newest, err := radio.Span(r.band, modes)
	if err != nil {
		return
	}
	if r.band == "2g" {
		if want := oldest == "b"; r.s.Flag("legacy_rates") != want {
			k.add("%s: legacy_rates is %q, want it %s for 802.11%s the oldest radio.2g.modes allows", where, value(r.s, "legacy_rates"), onOff(want), oldest)
		}
	}
	if got, want := value(r.s, "require_mode"), radio.Required(r.band, oldest); got != want {
		k.add("%s: require_mode is %q, want %q for 802.11%s the oldest radio.%s.modes allows", where, got, want, oldest, r.band)
	}
	m := htmodeRE.FindStringSubmatch(value(r.s, "htmode"))
	fam := "HT" // OpenWrt's default with no htmode
	if m != nil {
		fam = m[1]
	}
	if radio.Rank(fam) > radio.Rank(radio.Family[newest]) || radio.Rank(fam) < radio.Rank(radio.Family[oldest]) {
		k.add("%s: htmode is %q, want one of 802.11%s to 802.11%s, as radio.%s.modes allows", where, value(r.s, "htmode"), oldest, newest, r.band)
	}
}

// guardInterval checks the 802.11ax guard interval the agent holds each
// band's networks to (0089): the agent's gi section has it for each band
// the AP serves where one is set, and nothing else; with none, there is no
// section.
func (k *checker) guardInterval(set map[string]any, radios []device) {
	const where = "aeolus.aeolus_gi"
	want := map[string]string{}
	for _, r := range radios {
		if ns, ok := obj(set, r.band)["he_gi"].(float64); ok && radio.GI[int(ns)] != "" {
			want["he_gi_"+r.band] = radio.GI[int(ns)]
		}
	}
	s := k.c.Package("aeolus").Named("aeolus_gi")
	if len(want) == 0 {
		if s != nil {
			k.add("%s: no 802.11ax guard interval is set, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "gi" {
		k.add("%s: an 802.11ax guard interval is set, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if _, ok := want[o]; !ok {
			k.add("%s: %s is %q, but no such guard interval is set", where, o, value(s, o))
		}
	}
	for _, o := range slices.Sorted(maps.Keys(want)) {
		k.option(where, s, o, want[o])
	}
}

// radioPower checks the transmit power the agent holds each radio to with
// iw (0349): the agent's power section has it for each radio the AP serves
// with, by the radio's section's name, where its band's power is set, and
// nothing else; with none, there is no section. auto is none.
func (k *checker) radioPower(set map[string]any, radios []device) {
	const where = "aeolus.aeolus_power"
	want := map[string]string{}
	for _, r := range radios {
		if p, ok := obj(set, r.band)["power"].(float64); ok {
			want[r.s.Name] = text(p)
		}
	}
	s := k.c.Package("aeolus").Named("aeolus_power")
	if len(want) == 0 {
		if s != nil {
			k.add("%s: no power is set, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "power" {
		k.add("%s: a power is set, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if _, ok := want[o]; !ok {
			k.add("%s: %s is %q, but no power is set for it", where, o, value(s, o))
		}
	}
	for _, o := range slices.Sorted(maps.Keys(want)) {
		k.option(where, s, o, want[o])
	}
}

// radiosOff checks the record of the radios Aeolus turned off (0238): each
// radio whose band's enabled is false, and no other; none, no section.
func (k *checker) radiosOff(set map[string]any, radios []device) {
	const where = "aeolus.aeolus_radios_off"
	var want []string
	for _, r := range radios {
		if on, ok := obj(set, r.band)["enabled"].(bool); ok && !on {
			want = append(want, r.s.Name)
		}
	}
	s := k.c.Package("aeolus").Named("aeolus_radios_off")
	if len(want) == 0 {
		if s != nil {
			k.add("%s: no radio is turned off, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "radios" {
		k.add("%s: radios are turned off, but the section is missing", where)
		return
	}
	if got := s.List("radio"); !sameSet(got, want) {
		k.add("%s: radios turned off are %v, want %v", where, got, want)
	}
}

// dfsWay is how the 5 GHz radio r, as rendered, uses the DFS channels
// (0328), as the agent works it out: by internal/radio's DFSWay, from
// radio.5g.dfs, whether radio resource management moves radios, and the
// radio's channel, its channels and its width.
func dfsWay(doc map[string]any, r device) string {
	v, _ := obj(obj(doc, "radio"), "5g")["dfs"].(string)
	set := obj(doc, "rrm")
	channel := value(r.s, "channel")
	var chans []int
	for _, c := range r.s.List("channels") {
		if n, err := strconv.Atoi(c); err == nil {
			chans = append(chans, n)
		}
	}
	w := 20
	if m := htmodeRE.FindStringSubmatch(value(r.s, "htmode")); m != nil && m[2] != "" {
		w, _ = strconv.Atoi(m[2])
	}
	return radio.DFSWay(v, channel == "" || channel == "auto", set["enabled"] == true && set["moves"] != false, chans, w)
}

// dfsSaid is how each way of using the DFS channels is put (0328).
var dfsSaid = map[string]string{
	radio.DFSAvoid: "which avoids them",
	radio.DFSLook:  "which looks first here",
	radio.DFSPick:  "which lets hostapd pick here",
}

// dfs checks a 5 GHz radio against how it uses the DFS channels (0328):
// avoided (0071) or looked at first (0120), an automatic channel is picked
// outside them at the radio's start; picked, nothing holds it to that. With
// avoid, a channel the AP keeps as its own must not be a DFS one, whoever
// set it; otherwise a channel set is used as set.
func (k *checker) dfs(where string, r device, set map[string]any, way string) {
	v, _ := set["dfs"].(string)
	channel := value(r.s, "channel")
	auto := channel == "" || channel == "auto"
	if want := (way == radio.DFSAvoid || way == radio.DFSLook) && auto; r.s.Flag("acs_exclude_dfs") != want {
		k.add("%s: acs_exclude_dfs is %q, want it %s for radio.%s.dfs %s, %s (0328)", where, value(r.s, "acs_exclude_dfs"), onOff(want), r.band, cmp.Or(v, "allow"), dfsSaid[way])
	}
	ch, err := strconv.Atoi(channel)
	if v != "avoid" || err != nil {
		return
	}
	w := 20
	if m := htmodeRE.FindStringSubmatch(value(r.s, "htmode")); m != nil && m[2] != "" {
		w, _ = strconv.Atoi(m[2])
	}
	if radio.Radar(r.band, ch, w) {
		k.add("%s: channel %d at %d MHz uses DFS channels, but radio.%s.dfs is avoid", where, ch, w, r.band)
	}
}

// rrm checks radio resource management (0073): on, the agent's package has
// the daemon's section, which names the AP it advertises and holds the
// policy for moves, defaults written out; otherwise there is none, and the
// daemon stays idle. On an AP with a scan radio, whose serving radios never
// scan (0081), the section tells the daemon to listen through that radio,
// airscan's (0116); on any other AP it must not, or the daemon would hear
// nothing. Where a 5 GHz radio looks before it uses a DFS channel (look,
// 0120, 0328), the section lets the daemon move it to one, unless it moves
// no radio; nowhere else may it.
// hold checks a test window's section (0344): where the manager sends hold,
// aeolus_hold with when it ends, in Unix seconds, and why, if it says; none
// where it does not. aeolus-rrm and aeolus-steer read it.
func (k *checker) hold(want map[string]any) {
	const where = "aeolus.aeolus_hold"
	s := k.c.Package("aeolus").Named("aeolus_hold")
	until, ok := want["until"].(float64)
	if !ok {
		if s != nil {
			k.add("%s: no test window is on, but its section is there", where)
		}
		return
	}
	if s == nil || s.Type != "hold" {
		k.add("%s: a test window is on, but its section is missing", where)
		return
	}
	k.option(where, s, "until", strconv.FormatInt(int64(until), 10))
	if why, _ := want["why"].(string); why != "" {
		k.option(where, s, "why", why)
	} else {
		k.absent(where, s, "why")
	}
}

// rrm checks the agent's own section for radio resource management against
// its settings: there where it is on, and not there where it is not; and
// the channels kept for clients that keep to one (0411), from homes.
func (k *checker) rrm(set, apc map[string]any, look bool, wide string, homes map[string]any) {
	const where = "aeolus.aeolus_rrm"
	s := k.c.Package("aeolus").Named("aeolus_rrm")
	if set["enabled"] != true {
		if s != nil {
			k.add("%s: radio resource management is not on, but its section is there", where)
		}
		return
	}
	if s == nil || s.Type != "rrm" {
		k.add("%s: radio resource management is on, but its section is missing", where)
		return
	}
	k.option(where, s, "enabled", "1")
	if k.ap != "" {
		k.option(where, s, "ap", k.ap)
	}
	switch got, _ := s.Option("scan"); {
	case k.scanRadio() && got != "airscan":
		k.add("%s: scan is %q, want airscan: the AP has a scan radio, where the serving radios never scan (0081)", where, got)
	case !k.scanRadio() && got != "":
		k.add("%s: scan is %q, but the AP has no scan radio to listen through", where, got)
	}
	moves := "1"
	if set["moves"] == false {
		moves = "0"
	}
	k.option(where, s, "moves", moves)
	switch got, _ := s.Option("dfs"); {
	case look && moves == "1" && got != "1":
		k.add("%s: dfs is %q, want 1: the 5 GHz radio looks before it uses a DFS channel, and the daemon is what moves it to one (0120, 0328)", where, got)
	case !(look && moves == "1") && got != "":
		k.add("%s: dfs is %q, but nothing has the daemon move a radio to a DFS channel here", where, got)
	}
	// The width it widens the 5 GHz radio to, where that starts narrower
	// (0329).
	switch got, _ := s.Option("wide"); {
	case wide != "" && got != wide:
		k.add("%s: wide is %q, want %s: the 5 GHz radio starts at 80 MHz, and the daemon widens it (0329)", where, got, wide)
	case wide == "" && got != "":
		k.add("%s: wide is %q, but no radio here starts narrower than it is set", where, got)
	}
	// The channels kept for clients that keep to one (0411).
	for o, want := range map[string][]string{"keep": keptHere(homes), "keep_for": keptFor(homes)} {
		if got := s.List(o); !slices.Equal(got, want) {
			k.add("%s: %s is %q, want %q: the channels kept for clients that keep to one (0411)", where, o, got, want)
		}
	}
	k.option(where, s, "window", cmp.Or(text(set["window"]), "02:00-05:00"))
	k.option(where, s, "margin", cmp.Or(text(set["margin"]), "20"))
	k.option(where, s, "apart", cmp.Or(text(set["apart"]), "250"))
	// Power control (0077): on, its count and target, defaults written out;
	// off, none of them.
	if apc["enabled"] == true {
		k.option(where, s, "apc", "1")
		k.option(where, s, "apc_neighbours", cmp.Or(text(apc["neighbours"]), "3"))
		k.option(where, s, "apc_target", cmp.Or(text(apc["target"]), "-70"))
		// What it does for clients, and how long a step back holds (0206).
		k.option(where, s, "apc_clients", cmp.Or(text(apc["clients"]), "ask"))
		k.option(where, s, "apc_client_floor", cmp.Or(text(apc["client_floor"]), "-80"))
		k.option(where, s, "apc_hold", cmp.Or(text(apc["hold"]), "24"))
	} else {
		for _, o := range []string{"apc", "apc_neighbours", "apc_target", "apc_clients", "apc_client_floor", "apc_hold"} {
			if v, ok := s.Option(o); ok {
				k.add("%s: power control is not on, but %s is %q", where, o, v)
			}
		}
	}
}

// bonding checks that a 5 GHz radio's channel can carry its width, whoever
// set the channel: a width the channel cannot carry would leave the radio
// off the air while the AP still reaches the manager, so no revert would
// catch it.
func bonding(channel, htmode string) string {
	ch, err := strconv.Atoi(channel)
	if err != nil {
		return "" // auto, or not set: the radio picks a channel that fits
	}
	m := htmodeRE.FindStringSubmatch(htmode)
	if m == nil || m[1] == "NOHT" {
		return ""
	}
	w, _ := strconv.Atoi(m[2])
	if ok, why := radio.Fits("5g", ch, w); !ok {
		return why
	}
	return ""
}

// keepBands are the bands a channel may be kept on for a client (0411),
// and the channels each has: 2.4 GHz alone, for now.
var keepBands = map[string][2]int{"2g": {1, 14}}

// keptChannel is the channel a rule keeps on a band, or 0 where it keeps
// none there, or one the band does not have.
func keptChannel(keep map[string]any, band string) int {
	r, ok := keepBands[band]
	ch, isNum := keep[band].(float64)
	if !ok || !isNum || ch != float64(int(ch)) || int(ch) < r[0] || int(ch) > r[1] {
		return 0
	}
	return int(ch)
}

// keptHere is the channel this AP keeps on each band for a client that
// keeps to one (0411), where its keep names this AP (here in it, as the
// manager marks it): "<band> <channel>", the first rule by MAC of each
// band. As the agent renders it, in RRM's section.
func keptHere(homes map[string]any) []string {
	var out []string
	seen := map[string]bool{}
	for _, mac := range keys(homes) {
		h := obj(homes, mac)
		if !homeMAC.MatchString(mac) || obj(h, "keep")["here"] != true {
			continue
		}
		for _, band := range slices.Sorted(maps.Keys(keepBands)) {
			if ch := keptChannel(obj(h, "keep"), band); ch != 0 && !seen[band] {
				seen[band] = true
				out = append(out, band+" "+strconv.Itoa(ch))
			}
		}
	}
	return out
}

// keptFor is every client that keeps to a channel (0411): "<mac> <band>
// <channel>", by MAC.
func keptFor(homes map[string]any) []string {
	var out []string
	for _, mac := range keys(homes) {
		h := obj(homes, mac)
		if !homeMAC.MatchString(mac) {
			continue
		}
		for _, band := range slices.Sorted(maps.Keys(keepBands)) {
			if ch := keptChannel(obj(h, "keep"), band); ch != 0 {
				out = append(out, mac+" "+band+" "+strconv.Itoa(ch))
			}
		}
	}
	return out
}
