package api

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// fleetOwn is what the APs together call their own (0105): every BSSID an
// AP's latest report names as its own, and every SSID of Aeolus's networks,
// as an AP hears it (alerts.Heard); and every address an AP said it has,
// and every BSSID, by its middle four bytes, which a BSSID made from it
// shares (0160).
func (s *Server) fleetOwn(state *change.State) *alerts.Fleet {
	f := &alerts.Fleet{BSSIDs: map[string]bool{}, SSIDs: map[string]bool{}, Addrs: map[string]bool{}}
	for b := range s.fleetBSSIDs(state) {
		f.BSSIDs[b] = true
		if m := alerts.Middle(b); m != "" {
			f.Addrs[m] = true
		}
	}
	for _, raw := range state.Facts {
		var facts struct {
			MAC  string   `json:"mac"`
			MACs []string `json:"macs"`
		}
		if json.Unmarshal(raw, &facts) != nil {
			continue
		}
		for _, m := range append(facts.MACs, facts.MAC) {
			if m := alerts.Middle(m); m != "" {
				f.Addrs[m] = true
			}
		}
	}
	state.Org.EachNetworkSet(func(_ hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		if ssid, ok := v.(string); ok && strings.HasPrefix(string(p), "network.") && strings.HasSuffix(string(p), ".ssid") {
			f.SSIDs[alerts.Heard(ssid)] = true
		}
	})
	return f
}

// fleetBSSIDs is every BSSID an AP's latest report names as its own, and
// the AP's.
func (s *Server) fleetBSSIDs(state *change.State) map[string]hierarchy.NodeID {
	out := map[string]hierarchy.NodeID{}
	for _, id := range state.Org.Locations.APs() {
		st, err := s.conds.LatestState(id)
		if err != nil || st == nil {
			continue
		}
		var r struct {
			BSSIDs []string `json:"bssids"`
		}
		if json.Unmarshal(st.Report, &r) == nil {
			for _, b := range r.BSSIDs {
				out[b] = id
			}
		}
	}
	return out
}

// fleetWide is what the alerts of every AP are worked out from that is
// worked out across the APs at once: the networks failing their client
// tests, the joins that go nowhere, the clients that rejoin, and those
// heard on a rogue.
type fleetWide struct {
	tests     map[hierarchy.NodeID][]alerts.FailingTest
	joins     map[hierarchy.NodeID][]alerts.FailingJoins
	rejoins   map[hierarchy.NodeID][]alerts.Rejoining
	stuck     map[hierarchy.NodeID][]alerts.Stuck
	struggles map[hierarchy.NodeID][]alerts.Struggling
	slow      map[hierarchy.NodeID][]alerts.SlowRadio
	onRogue   map[hierarchy.NodeID][]alerts.OnRogue
	attacks   map[hierarchy.NodeID][]alerts.Attack
	bleSilent map[hierarchy.NodeID][]alerts.BLESilent
	// How each AP stands in its folders' firmware rollout, where that is
	// not as it should be (0367).
	firmware map[hierarchy.NodeID]*alerts.Firmware
	// The APs' own test clients, by MAC (0393): what they ask a DHCP
	// server is no client's request.
	testers map[string]hierarchy.NodeID
	// Its radios on a channel another of the APs is on (0483).
	shared map[hierarchy.NodeID][]alerts.SharedChannel
}

// fleetWide works out, once for all the APs, what their alerts take from
// every AP's records: the tests and joins that fail, the clients that come
// back again and again or struggle, the radios that run slowly, the clients
// heard on rogues, and the Bluetooth radios that hear nothing.
func (s *Server) fleetWide(state *change.State, now time.Time) fleetWide {
	return fleetWide{tests: s.failingTests(state, now), joins: s.failingJoins(state, now), rejoins: s.rejoining(state, now), stuck: s.stuckClients(state, now), attacks: s.attacks(state, now),
		struggles: s.struggling(state, now), slow: s.slowRadios(state, now), onRogue: s.onRogues(state, now), bleSilent: s.bleSilent(now),
		firmware: s.firmwareStandings(state, now), testers: testClients(state), shared: s.sharedChannels(state, now)}
}

// bleSilent is, by the AP that heard each last, the Bluetooth devices
// people named that no AP has heard for alerts.BLESilentAfter, and for no
// longer than alerts.BLESilentFor (0220).
func (s *Server) bleSilent(now time.Time) map[hierarchy.NodeID][]alerts.BLESilent {
	out := map[hierarchy.NodeID][]alerts.BLESilent{}
	named, err := s.conds.BluetoothNamed()
	if err != nil {
		return out
	}
	for _, n := range named {
		if quiet := now.Sub(n.LastAt); n.Heard && quiet >= alerts.BLESilentAfter && quiet < alerts.BLESilentFor {
			out[n.LastAP] = append(out[n.LastAP], alerts.BLESilent{MAC: n.MAC, Name: n.Name, LastAt: n.LastAt})
		}
	}
	return out
}

// onRogues is, by AP, the clients the APs serve that its scan radio heard
// sending to a rogue or a suspect in the last OnRogueFor (0160): not the
// APs' own BSSIDs, nor those its folders know, nor the APs' test clients.
// A client is one of the APs' where the manager has seen one of them
// serve it.
func (s *Server) onRogues(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.OnRogue {
	out := map[hierarchy.NodeID][]alerts.OnRogue{}
	rows, err := s.conds.RogueClients(now.Add(-alerts.OnRogueFor), state.Org.Locations.APs(), 500)
	if err != nil || len(rows) == 0 {
		return out
	}
	own := testClients(state)
	fleet := s.fleetBSSIDs(state)
	known := map[hierarchy.NodeID]alerts.KnownSet{}
	who := map[string]string{} // by MAC: how a client of the APs' is called; "" for one that is not
	for _, row := range rows {
		mac, bssid := strings.ToLower(row.MAC), strings.ToLower(row.BSSID)
		if _, test := own[mac]; test {
			continue
		}
		if _, ours := fleet[bssid]; ours {
			continue
		}
		if known[row.AP] == nil {
			known[row.AP] = knownRogues(state, row.AP, now)
		}
		if known[row.AP].Has(bssid) {
			continue
		}
		w, seen := who[mac]
		if !seen {
			if cl, ok, err := s.conds.ClientOf(mac); err == nil && ok {
				w = mac
				if n, named, err := s.conds.ClientNamed(mac); err == nil && named && n.Name != "" {
					w = n.Name + " (" + mac + ")"
				} else if cl.Host != "" {
					w = cl.Host + " (" + mac + ")"
				}
			}
			who[mac] = w
		}
		if w == "" {
			continue
		}
		first, last := row.FirstAt, row.LastAt
		out[row.AP] = append(out[row.AP], alerts.OnRogue{MAC: mac, Who: w, BSSID: bssid, SSID: row.SSID, Since: &first, Last: &last})
	}
	return out
}

// dhcpServers is, by network, the DHCP servers each of an AP's networks
// says it has (0160), in lower case.
func dhcpServers(state *change.State, id hierarchy.NodeID) map[string][]string {
	out := map[string][]string{}
	cfg, err := state.Org.ResolveAP(id)
	if err != nil {
		return out
	}
	for net, n := range cfg.Networks {
		r, ok := n.Fields["dhcp_servers"]
		if !ok {
			continue
		}
		switch v := r.Value.(type) {
		case []any:
			for _, x := range v {
				if s, ok := x.(string); ok {
					out[net] = append(out[net], strings.ToLower(s))
				}
			}
		case []string:
			for _, s := range v {
				out[net] = append(out[net], strings.ToLower(s))
			}
		}
	}
	return out
}

// attacks is what the tries to join that failed in the last ten minutes
// look like an attack of, an AP at a time (0377): a passphrase guessed at,
// a flood of joins. The APs' own test clients are left out.
func (s *Server) attacks(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.Attack {
	rows, err := s.conds.FailedJoins(now.Add(-alerts.AttackWindow))
	if err != nil {
		slog.Warn("alerts: the failed joins not looked up", "err", err)
		return nil
	}
	own := testClients(state)
	return alerts.Attacks(rows, func(mac string) bool {
		_, test := own[mac]
		return test
	})
}

// knownGrace is how long a network known until a time stays known past it
// (0417): the scan radios hold a network they heard for a few minutes after
// it goes, until they next look on its channel, and a test AP taken away
// at its window's end would otherwise be called a rogue on the wire.
const knownGrace = 10 * time.Minute

// knownRogues is the BSSIDs an AP's folders say are no rogues at now, in
// lower case as the APs report them: each whole, or the first bytes of
// those it covers (0377). Those of rogues.known (0106), and of
// rogues.named (0417) each one with no until, or whose until, with
// knownGrace, has not come.
func knownRogues(state *change.State, id hierarchy.NodeID, now time.Time) alerts.KnownSet {
	out := alerts.KnownSet{}
	cfg, err := state.Org.ResolveAP(id)
	if err != nil {
		return out
	}
	if r, ok := cfg.Location["rogues.known"]; ok {
		switch v := r.Value.(type) {
		case []any:
			for _, b := range v {
				if s, ok := b.(string); ok {
					out[strings.ToLower(s)] = true
				}
			}
		case []string:
			for _, b := range v {
				out[strings.ToLower(b)] = true
			}
		}
	}
	for b, n := range namedRogues(cfg.Location) {
		if n.Until.IsZero() || now.Before(n.Until.Add(knownGrace)) {
			out[b] = true
		}
	}
	return out
}

// knownNamed is rogues.named as an AP's folders say it (0417), by BSSID or
// its first bytes, in lower case.
func knownNamed(state *change.State, id hierarchy.NodeID) map[string]namedRogue {
	cfg, err := state.Org.ResolveAP(id)
	if err != nil {
		return nil
	}
	return namedRogues(cfg.Location)
}

// namedOf is the rogues.named entry that names a BSSID, whole or by its
// first five, four or three bytes, as KnownSet.Has finds it.
func namedOf(named map[string]namedRogue, bssid string) (namedRogue, bool) {
	if n, ok := named[bssid]; ok {
		return n, true
	}
	for _, k := range []int{14, 11, 8} {
		if len(bssid) > k {
			if n, ok := named[bssid[:k]]; ok {
				return n, true
			}
		}
	}
	return namedRogue{}, false
}

// namedRogue is a network rogues.named says is known (0417): what it is,
// and until when, zero for good.
type namedRogue struct {
	Name  string
	Until time.Time
}

// namedRogues reads rogues.named from an AP's resolved settings, by BSSID
// or its first bytes, in lower case: each entry's fields are set as
// rogues.named.<bssid>.name and .until.
func namedRogues(loc map[hierarchy.Path]hierarchy.Resolved) map[string]namedRogue {
	const prefix = "rogues.named."
	out := map[string]namedRogue{}
	for p, r := range loc {
		rest, ok := strings.CutPrefix(string(p), prefix)
		if !ok {
			continue
		}
		dot := strings.LastIndexByte(rest, '.')
		if dot < 0 {
			continue
		}
		b, field := strings.ToLower(rest[:dot]), rest[dot+1:]
		n := out[b]
		switch field {
		case "name":
			n.Name, _ = r.Value.(string)
		case "until":
			if s, _ := r.Value.(string); s != "" {
				n.Until, _ = compose.ParseUntil(s)
			}
		}
		out[b] = n
	}
	return out
}

// alertsOf is what needs attention on one AP now (0099).
func (s *Server) alertsOf(state *change.State, id hierarchy.NodeID, now time.Time, fleet *alerts.Fleet, w fleetWide) ([]alerts.Alert, error) {
	n, _ := state.Org.Locations.Node(id)
	version, _ := s.log.Version(id)
	res, err := s.compose(state, id, s.reveal)
	if err != nil {
		return nil, err
	}
	l, err := s.conds.Latest(id)
	if err != nil {
		return nil, err
	}
	poll := time.Minute
	sys, _ := res.Doc["system"].(map[string]any)
	if p, ok := sys["poll"].(float64); ok && p > 0 {
		poll = time.Duration(p) * time.Second
	}
	// The agent bundle it should run, as the fleet view has it (0079).
	wants := ""
	if s.agents != nil {
		if b, _, ok := s.agentFor(state, id); ok {
			wants = b.Hash
		}
	}
	in := alerts.Input{
		AP: id, Name: n.Name, Now: now, Poll: poll, Unassigned: res.Unassigned,
		Version: version, Since: s.log.VersionSince(id), WantsAgent: wants, Problems: res.Problems, Latest: l, Fleet: fleet,
		Known: knownRogues(state, id, now), Tests: w.tests[id], Joins: w.joins[id], Rejoins: w.rejoins[id], Stuck: w.stuck[id], Struggles: w.struggles[id], SlowRadios: w.slow[id], OnRogue: w.onRogue[id], Attacks: w.attacks[id], BLESilent: w.bleSilent[id],
		DHCPServers: dhcpServers(state, id), Again: againFrom(state, id), Reports: s.reports.of(id, now), Firmware: w.firmware[id], Shared: w.shared[id],
		Testers: func(mac string) bool { _, is := w.testers[mac]; return is },
	}
	in.NoCountry = sys["country"] == nil
	in.OneNetwork, in.OneNetworkVLAN = compose.OneNetwork(compose.Live(res.Doc, now))
	for _, c := range compose.Connections(res.Doc) {
		if in.Connections == nil {
			in.Connections = map[string]string{}
		}
		in.Connections[c.ID], _ = c.Set["name"].(string)
	}
	in.Zone, in.OnClock, in.ByZone = s.localTimes(state, id)
	// When its radios' newest minutes began (0311).
	if radios, last, err := s.conds.LastMinutes(id, now.Add(-alerts.MinutesLooked)); err != nil {
		slog.Warn("alerts: minutes not looked up", "ap", id, "err", err)
	} else {
		in.Minutes = &alerts.Minutes{Radios: radios, Last: last}
	}
	// The clients pinned here that seem to have moved (0340).
	in.PinsMoved = s.pinsMoved(state, id, res.Doc, now)
	// What its radios' beacons came to over the last half hour (0339).
	if b, err := s.conds.BeaconsSince(id, now.Add(-alerts.BeaconsWindow)); err != nil {
		slog.Warn("alerts: beacons not looked up", "ap", id, "err", err)
	} else {
		in.Beacons = b
	}
	// What its radios' minutes came to over the last quarter hour: the
	// power each said it sent at (0408).
	rm, rerr := s.conds.RadioMinutes(now.Add(-max(alerts.RadioMinutesWindow, alerts.UplinkBusyWindow)), []hierarchy.NodeID{id}, "")
	if rerr != nil {
		slog.Warn("alerts: radio minutes not looked up", "ap", id, "err", rerr)
	} else {
		in.RadioMinutes = rm
	}
	// What its uplink ports' minutes came to over the last hour (0351).
	if u, err := s.conds.UplinkMinutes(id, now.Add(-alerts.UplinkLossWindow), uplinkMinutesMost); err != nil {
		slog.Warn("alerts: uplink minutes not looked up", "ap", id, "err", err)
	} else {
		in.Uplink = u
		// Its link lost: not where Aeolus took it (0487).
		if alerts.UplinkFlapped(u, now) {
			in.Own = s.ownRestarts(id, now)
		}
		// Whose traffic it was where it ran full (0404): what its Wi-Fi
		// clients moved in those minutes, worked out only then.
		if rerr == nil && alerts.UplinkRanFull(u, now) {
			in.Air = airOf(rm)
		}
	}
	as := alerts.For(in)
	s.nameClients(as)
	if said, on := maintenanceOf(state, id, now); on {
		for i := range as {
			as[i].Maintenance = said
		}
	} else {
		s.ofSpells(id, as)
	}
	return as, nil
}

// ownRestarts is when Aeolus restarted an AP's network itself over the time
// its uplink's losses are counted (0487): as it enrolled, and at its applies.
func (s *Server) ownRestarts(id hierarchy.NodeID, now time.Time) []alerts.OwnRestart {
	since := now.Add(-alerts.UplinkLossWindow - alerts.OwnJoin)
	var enrolled []time.Time
	list, err := s.log.OfKind(change.Enroll)
	if err != nil {
		slog.Warn("alerts: when the AP enrolled not looked up", "ap", id, "err", err)
	}
	for _, e := range list {
		if e.Op.Node == id && e.At.After(since) {
			enrolled = append(enrolled, e.At)
		}
	}
	applies, err := s.conds.AppliesSince(id, since, ownAppliesMost)
	if err != nil {
		slog.Warn("alerts: applies not looked up", "ap", id, "err", err)
	}
	return alerts.OwnRestarts(enrolled, applies)
}

// ownAppliesMost is how many of an AP's applies of the last hour are looked
// at for its own restarts (0487).
const ownAppliesMost = 100

// airOf is what an AP's Wi-Fi clients were sent and sent, all its radios
// together, a minute at a time (0404), of its radios' minutes: the oldest
// first.
func airOf(rm []conditions.RadioMinute) []alerts.AirMinute {
	by := map[int64]*alerts.AirMinute{}
	var out []alerts.AirMinute
	for _, m := range rm {
		a := by[m.At.Unix()]
		if a == nil {
			out = append(out, alerts.AirMinute{At: m.At})
			by[m.At.Unix()] = &out[len(out)-1]
			a = by[m.At.Unix()]
		}
		a.In += m.TxBytes
		a.Out += m.RxBytes
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// spellSlack is how far outside a spell of maintenance, as the manager saw
// it begin and end, a thing may have happened and be of it still: it looks
// once a minute, and an AP's clock is not the manager's.
const spellSlack = 90 * time.Second

// ofSpells marks the alerts of an AP that is in no maintenance now, and
// that stand on what happened while it was in one (0398): each says when
// the last of what it says happened (Last), and where that was in a spell
// that has ended, nothing of it has happened since. It is the
// maintenance's doing, as a client that rejoined at each restart of a radio
// in a test window: listed and kept, and not counted or sent. More of it
// after the spell moves its Last out, and it is an alert as any.
//
// One the alert log has from before the spell was there without it, and is
// not its doing, whatever more of it happened in the spell (0400): a network
// that has failed its tests for days, last tested in a window, has failed
// them for days.
func (s *Server) ofSpells(id hierarchy.NodeID, as []alerts.Alert) {
	var began map[string]time.Time // when the alert log has each of the AP's open alerts begun, by key: read once, where one is asked of
	for i := range as {
		if as[i].Last == nil {
			continue
		}
		sp, ok, err := s.conds.SpellAt(id, *as[i].Last, spellSlack)
		if err != nil {
			slog.Warn("alerts: the AP's maintenance not looked up", "ap", id, "err", err)
			return
		}
		if !ok || sp.Ended == nil {
			continue
		}
		if began == nil {
			open, err := s.conds.OpenAlerts()
			if err != nil {
				slog.Warn("alerts: the alert log not looked up", "ap", id, "err", err)
				return
			}
			began = map[string]time.Time{}
			for _, a := range open {
				if a.AP == id {
					began[a.Key] = a.Began
				}
			}
		}
		if b, logged := began[as[i].Key]; logged && b.Before(sp.Began.Add(-spellSlack)) {
			continue
		}
		said := "happened in maintenance that ended "
		if sp.Held {
			said = "happened in a test window that ended "
		}
		said += sp.Ended.UTC().Format("2006-01-02 15:04") + " UTC, and not since"
		if sp.Why != "" {
			said += ": " + sp.Why
		}
		as[i].Maintenance, as[i].MaintenanceEnded = said, sp.Ended
	}
}

// spellKeeper keeps when each AP was in maintenance (0398), from whether it
// is at each look: one that is and was not has begun, one that was and is
// not has ended, at its own end where it had one that has come. At its
// first look it takes up the spells the store has open, so a manager that
// restarted goes on where it was.
type spellKeeper struct {
	started bool
	open    map[hierarchy.NodeID]openSpell
}

// openSpell is a spell going on: when it began, and when it ends by itself.
type openSpell struct{ began, until time.Time }

func newSpellKeeper() *spellKeeper { return &spellKeeper{open: map[hierarchy.NodeID]openSpell{}} }

// keepSpells brings the spells kept to which APs are in maintenance at now.
func (s *Server) keepSpells(k *spellKeeper, state *change.State, now time.Time) {
	if !k.started {
		open, err := s.conds.OpenSpells()
		if err != nil {
			slog.Warn("maintenance: cannot read what is open", "err", err)
			return
		}
		for _, sp := range open {
			k.open[sp.AP] = openSpell{began: sp.Began}
		}
		k.started = true
	}
	in := map[hierarchy.NodeID]bool{}
	for _, id := range state.Org.Locations.APs() {
		m, ok := apMaintenance(state, id)
		if !ok || !m.In(now) {
			continue
		}
		in[id] = true
		if o, has := k.open[id]; has {
			o.until = m.Until
			k.open[id] = o
			continue
		}
		if err := s.conds.BeginSpell(conditions.Spell{AP: id, Began: now, Held: m.Window(), Why: m.Why}); err != nil {
			slog.Warn("maintenance: cannot keep that one began", "ap", id, "err", err)
			continue
		}
		k.open[id] = openSpell{began: now, until: m.Until}
	}
	for id, o := range k.open {
		if in[id] {
			continue
		}
		ended := now
		if !o.until.IsZero() && o.until.Before(now) && o.until.After(o.began) {
			ended = o.until
		}
		if err := s.conds.EndSpell(id, o.began, ended); err != nil {
			slog.Warn("maintenance: cannot keep that one ended", "ap", id, "err", err)
			continue
		}
		delete(k.open, id)
	}
}

// localWindow is a window an AP's config may run by local hours (0262):
// what it is called; whether it is on; its window's field, its blocks by day
// where it has them, and whether an unset window is the field's default or
// no window at all; and whether the AP's own clock keeps it, or the manager
// does by system.tz.
type localWindow struct {
	what            string
	on              func(get func(hierarchy.Path) any) bool
	window, windows hierarchy.Path
	byDefault       bool
	onClock         bool
}

var localWindows = []localWindow{
	{what: "RRM's planned moves", window: "rrm.window", byDefault: true, onClock: true,
		on: func(get func(hierarchy.Path) any) bool {
			return get("rrm.enabled") != false && get("rrm.moves") != false
		}},
	{what: "the client tests on a schedule", window: "assurance.tests.window", windows: "assurance.tests.windows",
		on: func(get func(hierarchy.Path) any) bool {
			n := number(get("assurance.tests.every"))
			return n != nil && *n > 0 && get("assurance.tests.paused") != true
		}},
}

// localTimes is an AP's zone, system.tz, and what its config has run by
// local hours (0262): by the AP's own clock, and by the manager for it.
func (s *Server) localTimes(state *change.State, id hierarchy.NodeID) (zone string, onClock, byZone []string) {
	cfg, err := state.Org.ResolveAP(id)
	if err != nil || cfg.Unassigned {
		return "", nil, nil
	}
	get := func(p hierarchy.Path) any {
		if r, ok := cfg.Location[p]; ok {
			return r.Value
		}
		return nil
	}
	zone, _ = get("system.tz").(string)
	for _, w := range localWindows {
		if !w.on(get) {
			continue
		}
		hours := textList(get(w.windows))
		if v, _ := get(w.window).(string); len(v) == 11 && v[:5] == v[6:] {
			// One that starts where it ends is the whole day.
		} else if v != "" {
			hours = append([]string{v}, hours...)
		} else if w.byDefault && len(hours) == 0 && s.schema != nil {
			if d, ok := s.schema.Default(w.window); ok {
				if v, _ := d.(string); v != "" {
					hours = []string{v}
				}
			}
		}
		if len(hours) == 0 {
			continue
		}
		said := w.what + " (" + strings.Join(hours, ", ") + ")"
		if w.onClock {
			onClock = append(onClock, said)
		} else {
			byZone = append(byZone, said)
		}
	}
	return zone, onClock, byZone
}

// againFrom is where an AP that enrolled again, and waits to be let back in,
// enrolled from (0223); "" for one that does not wait.
func againFrom(state *change.State, id hierarchy.NodeID) string {
	raw, ok := state.Again[id]
	if !ok {
		return ""
	}
	var f facts
	json.Unmarshal(raw, &f)
	return cmp.Or(f.Source, "an address not known")
}

// maintenanceOf says whether an AP is in maintenance now (0218), as its
// folders' maintenance.* fields say, and how: in a test window (0344) or
// not, why, and until when.
func maintenanceOf(state *change.State, id hierarchy.NodeID, now time.Time) (string, bool) {
	m, ok := apMaintenance(state, id)
	if !ok || !m.In(now) {
		return "", false
	}
	said := "in maintenance"
	if m.Window() {
		said = "in a test window, held still"
	}
	if !m.Until.IsZero() {
		said += " until " + m.Until.Format("2006-01-02 15:04") + " UTC"
	}
	if m.Why != "" {
		said += ": " + m.Why
	}
	return said, true
}

// apMaintenance is an AP's maintenance as its folders say (0218, 0344).
func apMaintenance(state *change.State, id hierarchy.NodeID) (compose.Maintenance, bool) {
	cfg, err := state.Org.ResolveAP(id)
	if err != nil || cfg.Unassigned {
		return compose.Maintenance{}, false
	}
	return compose.MaintenanceOf(func(p string) any {
		if r, ok := cfg.Location[hierarchy.Path(p)]; ok {
			return r.Value
		}
		return nil
	}), true
}

// heldAt says whether an AP holds still at now, in a test window (0344):
// the manager offers it no other agent and asks it for no client test on a
// schedule, nor any other AP for one of its networks, until it ends.
func heldAt(state *change.State, id hierarchy.NodeID, now time.Time) bool {
	m, ok := apMaintenance(state, id)
	return ok && m.Held(now)
}

// macIn is a MAC in an alert's message.
var macIn = regexp.MustCompile(`[0-9a-f]{2}(?::[0-9a-f]{2}){5}`)

// nameClients calls each client an alert says by its MAC alone by the name
// a person gave it, with its MAC after, as the rest of the manager does
// (0153): in the list, the history and what is sent. A MAC already in
// brackets after a name, or part of a longer run of hex, is left; so is one
// no one named, as a rogue's BSSID.
func (s *Server) nameClients(as []alerts.Alert) {
	named := map[string]string{}
	hex := func(c byte) bool { return c == ':' || c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }
	for i := range as {
		msg := as[i].Message
		var b strings.Builder
		last := 0
		for _, at := range macIn.FindAllStringIndex(msg, -1) {
			from, to := at[0], at[1]
			if from > 0 && (msg[from-1] == '(' || hex(msg[from-1])) || to < len(msg) && hex(msg[to]) {
				continue
			}
			mac := msg[from:to]
			name, ok := named[mac]
			if !ok {
				if n, has, err := s.conds.ClientNamed(mac); err == nil && has {
					name = n.Name
				}
				named[mac] = name
			}
			if name == "" {
				continue
			}
			b.WriteString(msg[last:from])
			b.WriteString(name + " (" + mac + ")")
			last = to
		}
		if last > 0 {
			b.WriteString(msg[last:])
			as[i].Message = b.String()
		}
		// In its few words (0330), the name alone.
		if mac := macIn.FindString(as[i].Short); mac != "" {
			name, ok := named[mac]
			if !ok {
				if n, has, err := s.conds.ClientNamed(mac); err == nil && has {
					name = n.Name
				}
				named[mac] = name
			}
			if name != "" {
				as[i].Short = strings.Replace(as[i].Short, mac, name, 1)
			}
		}
	}
}

// alertsList is what needs attention on the APs the caller may view (0099),
// below one Locations node where ?under= names it: GET /v1/alerts. It is
// worked out on each call from what the manager has, so an alert ends when
// its cause does.
func (s *Server) alertsList(w http.ResponseWriter, r *http.Request, c call) error {
	under := hierarchy.NodeID(r.URL.Query().Get("under"))
	now := time.Now()
	fleet := s.fleetOwn(c.state)
	wide := s.fleetWide(c.state, now)
	out := []alerts.Alert{}
	for _, id := range mayView(c, under) {
		as, err := s.alertsOf(c.state, id, now, fleet, wide)
		if err != nil {
			return err
		}
		out = append(out, as...)
	}
	// The switches read for those APs (0357): their alerts are the node's
	// they are set at.
	out = append(out, s.switchAlerts(c.state, now, switchesShown(c, under))...)
	// The manager's own (0374), the Org's: an admin's there.
	if root := c.state.Org.Locations.Root(); (under == "" || under == root) && administers(c) {
		out = append(out, s.managerAlerts(c.state, now)...)
	}
	// Since is when the alert began, where the alert log has it earlier:
	// what a report says of some causes is when they were last seen, as a
	// rogue heard at the latest scan, not when they began (0109).
	if open, err := s.conds.OpenAlerts(); err == nil {
		began := map[string]time.Time{}
		for _, a := range open {
			began[string(a.AP)+"|"+a.Key] = a.Began
		}
		for i, a := range out {
			if b, ok := began[string(a.AP)+"|"+a.Key]; ok && (a.Since == nil || b.Before(*a.Since)) {
				out[i].Since = &b
			}
		}
	}
	// Those a person has in hand (0369).
	s.acked(out)
	rank := map[string]int{alerts.Critical: 0, alerts.Warning: 1, alerts.Info: 2}
	// Those of APs in maintenance come last, and are counted apart (0218):
	// they need no one's attention. Those acknowledged come before them,
	// after the rest, and are counted apart too (0369).
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := out[i].Maintenance != "", out[j].Maintenance != ""; a != b {
			return b
		}
		if a, b := out[i].Acknowledged != nil, out[j].Acknowledged != nil; a != b {
			return b
		}
		if a, b := rank[out[i].Severity], rank[out[j].Severity]; a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	counts := map[string]int{alerts.Critical: 0, alerts.Warning: 0, alerts.Info: 0, "maintenance": 0, "acknowledged": 0}
	for _, a := range out {
		if a.Maintenance != "" {
			counts["maintenance"]++
			continue
		}
		if a.Acknowledged != nil {
			counts["acknowledged"]++
			continue
		}
		counts[a.Severity]++
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": out, "counts": counts})
	return nil
}

// notifyTarget is where an AP's alerts go, as the notify.* fields of its
// folders say, nearest first (0101, 0369): none while it is in maintenance.
func (s *Server) notifyTarget(state *change.State, id hierarchy.NodeID) alerts.Target {
	t := s.targetAt(state, id)
	_, t.Maintenance = maintenanceOf(state, id, time.Now())
	return t
}

// notifyTargetAt is where the alerts of a Locations node that is no AP go,
// as a switch's are the node's it is set at (0357): as the notify.* fields
// say there.
func (s *Server) notifyTargetAt(state *change.State, node hierarchy.NodeID) alerts.Target {
	return s.targetAt(state, node)
}

// Notify sends alerts where each AP's folders say (0101), and keeps the
// alert log (0109), looking every interval until ctx ends. A send that
// fails is logged and not tried again.
func (s *Server) Notify(ctx context.Context, every time.Duration) {
	n := alerts.NewNotifier()
	rec := newAlertRecorder()
	spells := newSpellKeeper()
	client := &http.Client{Timeout: 10 * time.Second}
	look := func() {
		now := time.Now()
		state := s.log.Snapshot()
		// Which APs are in maintenance, before their alerts are worked out:
		// one that has just left it has its spell ended (0398).
		s.keepSpells(spells, state, now)
		var all []alerts.Alert
		targets := map[hierarchy.NodeID]alerts.Target{}
		fleet := s.fleetOwn(state)
		wide := s.fleetWide(state, now)
		for _, id := range state.Org.Locations.APs() {
			as, err := s.alertsOf(state, id, now, fleet, wide)
			if err != nil {
				slog.Warn("alerts: cannot work out an AP's", "ap", id, "err", err)
				continue
			}
			all = append(all, as...)
			targets[id] = s.notifyTarget(state, id)
		}
		// The switches' (0357), sent where the node they are set at says.
		for _, a := range s.switchAlerts(state, now, func(switchSite) bool { return true }) {
			if _, ok := targets[a.AP]; !ok {
				targets[a.AP] = s.notifyTargetAt(state, a.AP)
			}
			all = append(all, a)
		}
		// The manager's own (0374), sent where the Org says.
		for _, a := range s.managerAlerts(state, now) {
			if _, ok := targets[a.AP]; !ok {
				targets[a.AP] = s.notifyTargetAt(state, a.AP)
			}
			all = append(all, a)
		}
		s.recordAlerts(rec, now, all)
		// Those a person acknowledged (0369) are not sent.
		s.acked(all)
		for _, e := range n.Step(now, all, func(a alerts.Alert) alerts.Target { return targets[a.AP] }) {
			if err := alerts.Send(ctx, client, e); err != nil {
				slog.Warn("alerts: not sent", "ap", e.Alert.Name, "event", e.Kind, "key", e.Alert.Key, "err", err)
			} else {
				slog.Info("alerts: sent", "ap", e.Alert.Name, "event", e.Kind, "key", e.Alert.Key)
			}
		}
	}
	nowAndEvery(ctx, every, look)
}
