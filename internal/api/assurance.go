package api

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"log/slog"
	"slices"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// Service assurance (0123): the service tried from a client's side, on a
// schedule. Where a folder says how often (assurance.tests.every), the
// manager asks each AP there that can make one for a client test that
// often, of the tests the folder asks for (0131): through the air, one with
// a scan radio (0121), each time one network, on one AP, on one band; over
// the wire, any whose agent can (0128), each time one network; turn and
// turn about. What a test finds is kept as any client test's is. A network that
// fails twice running where it is tested, or as many times as its folders or
// the network say (0182), is an alert (0099) on the AP it failed on.

const (
	// assureFloor is the weakest an AP may be heard, in dBm, to be tested
	// from here: weaker, a test fails for the distance and says nothing
	// of the service.
	assureFloor = -75
	// assureRetry is how soon a test that failed for the first time is
	// made again, to tell a network that does not work from one bad try.
	assureRetry = 2 * time.Minute
	// assureWindow is how far back the tests count for what is failing, at
	// the least: further where an AP's round is long, to three rounds of it.
	assureWindow = 24 * time.Hour
	// assureKeep is how long a client test is kept.
	assureKeep = 30 * 24 * time.Hour
	// assureSlack is how much sooner than its wait a test may be asked:
	// the manager looks once a minute, and a look that comes a moment
	// short of the wait would else put the test off a whole minute, every
	// time, so that every 15 minutes were every 16.
	assureSlack = 10 * time.Second
	// speedEveryUnset is how often one AP's tests on a schedule measure
	// speed where its folders do not say (0406): a measurement fills a
	// radio's air for some twelve seconds, and with every test, each a
	// quarter of an hour, that was the network's clients' to bear.
	speedEveryUnset = 4 * time.Hour
	// speedApart is how long after one speed measurement was asked for no
	// other is asked for against the same server (0406): a test with its
	// speeds takes a minute or two, and two at once measure each other.
	speedApart = 3 * time.Minute
)

// assureCombo is one thing tested: a network, the AP it is joined on, the
// tester itself among them, and a band.
type assureCombo struct {
	Network string `json:"network"`
	On      string `json:"on"`
	Band    string `json:"band"`
}

// testRecord is one client test, asked of an AP: what was asked and, once
// it is done, what it found.
type testRecord struct {
	conditions.Action
	ask    clientTestAsk
	detail *clientTest
}

// readTest is a client test as it was asked, from its action's params, and
// what came of it, from its detail, where it has one that reads.
func readTest(a conditions.Action) testRecord {
	r := testRecord{Action: a}
	json.Unmarshal(a.Params, &r.ask)
	if len(a.Detail) > 0 {
		var d clientTest
		if json.Unmarshal(a.Detail, &d) == nil {
			r.detail = &d
		}
	}
	return r
}

// combo is what the test was of: its network, the AP it joined on, and the band.
func (r testRecord) combo() assureCombo {
	return assureCombo{Network: r.ask.Network, On: r.ask.On, Band: r.ask.Band}
}

// ran says whether the test was made: the radio taken, and the network
// looked for. One that never had the radio, or that its AP never took up,
// says nothing of the network.
func (r testRecord) ran() bool { return r.detail != nil && r.detail.Client != "" }

// failed says the test ran and did not pass.
func (r testRecord) failed() bool { return r.ran() && r.detail.Outcome != "passed" }

// open says the test is still to be made, or being made.
func (r testRecord) open() bool { return r.State == "pending" || r.State == "running" }

// measured says a test asked with a speed measurement came back with one,
// or may yet, being open still (0407). One that is done and has none
// measured nothing: its network could not reach the server, or the test
// did not get so far.
func (r testRecord) measured() bool {
	if len(r.ask.measures()) == 0 {
		return false
	}
	if r.open() {
		return true
	}
	got := func(s *testSpeed) bool { return s != nil && (s.Down != nil || s.Up != nil) }
	return r.detail != nil && (got(r.detail.Speed) || got(r.detail.SpeedRemote))
}

// Which tests an AP is asked for (0131): through the air, with its scan
// radio (0121); over the wire, from its uplink (0128); or both.
const (
	overAir  = "air"
	overWire = "wire"
	overBoth = "both"
)

// byAir and byWire say whether tests through the air, and over the wire,
// are among those asked for.
func byAir(over string) bool  { return over != overWire }
func byWire(over string) bool { return over != overAir }

// assureSettings are an AP's, from its folders: how often it is asked for
// a test, none for never; whether a test on a schedule measures speed,
// against the local server and against the remote one (0134); and which
// tests it is asked for (0131): through the air unless said. The setting
// before, tests over the wire too (0128), says both where which is not
// said.
func assureSettings(state *change.State, ap hierarchy.NodeID) (every time.Duration, speed speedWant, over string) {
	over = overAir
	cfg, err := state.Org.ResolveAP(ap)
	if err != nil || cfg.Unassigned {
		return 0, speed, over
	}
	if r, ok := cfg.Location["assurance.tests.every"]; ok {
		switch v := r.Value.(type) {
		case float64:
			every = time.Duration(v) * time.Minute
		case int:
			every = time.Duration(v) * time.Minute
		case json.Number:
			if n, err := v.Int64(); err == nil {
				every = time.Duration(n) * time.Minute
			}
		}
	}
	if r, ok := cfg.Location["assurance.tests.speed"]; ok {
		speed.Local, _ = r.Value.(bool)
	}
	if r, ok := cfg.Location["assurance.tests.speed_remote"]; ok {
		speed.Remote, _ = r.Value.(bool)
	}
	if r, ok := cfg.Location["assurance.tests.wire"]; ok {
		if wire, _ := r.Value.(bool); wire {
			over = overBoth
		}
	}
	if r, ok := cfg.Location["assurance.tests.over"]; ok {
		if v, _ := r.Value.(string); v == overAir || v == overWire || v == overBoth {
			over = v
		}
	}
	return every, speed, over
}

// speedEvery is how often an AP's tests on a schedule measure speed, from
// its folders (assurance.tests.speed_every, in minutes; 0406): four hours
// where none says, and 0 for with every test, as it was before.
func speedEvery(state *change.State, ap hierarchy.NodeID) time.Duration {
	r, ok := state.Org.Locations.Resolve(ap, hierarchy.Path("assurance.tests.speed_every"))
	if !ok {
		return speedEveryUnset
	}
	switch v := r.Value.(type) {
	case float64:
		return time.Duration(v) * time.Minute
	case int:
		return time.Duration(v) * time.Minute
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return time.Duration(n) * time.Minute
		}
	}
	return speedEveryUnset
}

// speedWait is how long after an AP's last speed measurement on a schedule
// its next is due (0406): three quarters to five quarters of how often its
// folders say, a time of the AP's own each time, worked out from the AP and
// that measurement, so it is the same at every look and after a restart.
// The APs of a site so drift apart, and do not measure together.
func speedWait(ap hierarchy.NodeID, last time.Time, every time.Duration) time.Duration {
	h := fnv.New32a()
	h.Write([]byte(ap))
	h.Write([]byte(last.UTC().Format(time.RFC3339)))
	return every*3/4 + time.Duration(float64(every/2)*float64(h.Sum32()%1000)/1000)
}

// measures says a test was asked with a speed measurement, and against
// which servers: the local one's URL, and the remote one's host.
func (a clientTestAsk) measures() []string {
	var out []string
	if a.Speed != "" {
		out = append(out, a.Speed)
	}
	if a.SpeedRemote != nil {
		out = append(out, "remote:"+a.SpeedRemote.Host)
	}
	return out
}

// roamsOn says whether an AP's folders ask its tests through the air to
// roam, once on, as a client walking about would (0225).
func roamsOn(state *change.State, ap hierarchy.NodeID) bool {
	cfg, err := state.Org.ResolveAP(ap)
	if err != nil || cfg.Unassigned {
		return false
	}
	on, _ := cfg.Location["assurance.tests.roam"].Value.(bool)
	return on
}

// roamOf is where a test of a thing roams to once on (0225): each other AP
// of all the tester tests the same network on, on the same band, in the
// order all has them, by the BSSIDs its latest report says are its own; an
// AP that has said none yet is left out. At most roamMost.
func (s *Server) roamOf(c assureCombo, all []assureCombo) (bssids [][]string, on []string) {
	for _, o := range all {
		if o.Network != c.Network || o.Band != c.Band || o.On == c.On || o.Band == wireBand || slices.Contains(on, o.On) {
			continue
		}
		st, err := s.conds.LatestState(hierarchy.NodeID(o.On))
		if err != nil || st == nil {
			continue
		}
		var rep struct {
			BSSIDs []string `json:"bssids"`
		}
		if json.Unmarshal(st.Report, &rep) != nil || len(rep.BSSIDs) == 0 {
			continue
		}
		bssids = append(bssids, rep.BSSIDs[:min(len(rep.BSSIDs), 32)])
		on = append(on, o.On)
		if len(on) == roamMost {
			break
		}
	}
	return bssids, on
}

// tester says whether an AP can be asked for client tests on a schedule,
// of those its folders ask for (0131): through the air, where it has a
// scan radio to test with (0121); over the wire, where its agent can make
// them (0128).
func (s *Server) tester(state *change.State, ap hierarchy.NodeID) bool {
	_, _, over := assureSettings(state, ap)
	return (byAir(over) && scanRadio(state, ap)) || (byWire(over) && s.wireTests(ap))
}

// assureCombos are what an AP tests on its schedule, in the order it takes
// them, of the tests its folders ask for (0131). Through the air, one with
// a scan radio: each network it offers that a test can join, on itself and
// on each AP it hears well enough that offers it too, on each band the
// network is on there. Over the wire, one whose agent can (0128): each
// network it offers, after those. Its folders' controls (0180) narrow them:
// the networks, and the APs joined on and how weak.
func (s *Server) assureCombos(state *change.State, ap hierarchy.NodeID, docs map[hierarchy.NodeID]map[string]any) []assureCombo {
	_, _, over := assureSettings(state, ap)
	return s.combosOf(state, ap, docs, over, assureControls(state, ap))
}

// roundCombos are what an AP tests in a round asked by hand (0129), of the
// tests the round was asked for (0131), both unless it said: all it can of
// them, whatever its folders ask for on a schedule.
func (s *Server) roundCombos(state *change.State, ap hierarchy.NodeID, docs map[hierarchy.NodeID]map[string]any, over string) []assureCombo {
	if over == "" {
		over = overBoth
	}
	return s.combosOf(state, ap, docs, over, anyControls)
}

// combosOf is what an AP can test of the tests asked for: through the air,
// over the wire, or both, as ctl allows.
func (s *Server) combosOf(state *change.State, ap hierarchy.NodeID, docs map[hierarchy.NodeID]map[string]any, over string, ctl controls) []assureCombo {
	var out []assureCombo
	if byAir(over) && scanRadio(state, ap) {
		out = s.airCombos(state, ap, docs, ctl)
	}
	if byWire(over) && s.wireTests(ap) {
		if _, ok := docs[ap]; !ok {
			var nets map[string]any
			if res, err := s.compose(state, ap, s.reveal); err == nil && !res.Unassigned {
				nets, _ = res.Doc["network"].(map[string]any)
			}
			docs[ap] = nets
		}
		ids := make([]string, 0, len(docs[ap]))
		for id := range docs[ap] {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			// Not one turned off here (0012), nor one left out (0180).
			if n, _ := docs[ap][id].(map[string]any); n["enabled"] != false && ctl.tests(id) {
				out = append(out, assureCombo{Network: id, On: string(ap), Band: wireBand})
			}
		}
	}
	return out
}

// airCombos are what an AP with a scan radio tests through the air, as ctl
// allows: on the APs it joins on, heard at its floor or better.
func (s *Server) airCombos(state *change.State, ap hierarchy.NodeID, docs map[hierarchy.NodeID]map[string]any, ctl controls) []assureCombo {
	doc := func(id hierarchy.NodeID) map[string]any {
		if d, ok := docs[id]; ok {
			return d
		}
		var nets map[string]any
		if res, err := s.compose(state, id, s.reveal); err == nil && !res.Unassigned {
			nets, _ = res.Doc["network"].(map[string]any)
		}
		docs[id] = nets
		return nets
	}
	// offered says whether a network, as an AP's config has it, is on a band there.
	offered := func(n map[string]any, band string) bool {
		sec, _ := n["security"].(string)
		if _, six := radio.SixGHzEncryption(sec); band == "6g" && !six {
			return false
		}
		list, ok := n["bands"].([]any)
		return !ok || slices.Contains(list, any(band))
	}
	type place struct {
		ap    hierarchy.NodeID
		bands []string
		off   map[string]bool // the networks it has off the air (0201)
	}
	var places []place
	if ctl.joinsOn(ap, ap) {
		places = append(places, place{ap: ap, bands: servingBands(state, ap)})
	}
	if st, err := s.conds.LatestState(ap); err == nil && st != nil && ctl.on != onSelf {
		var rep struct {
			RRM struct {
				Neighbours []rrmNeighbour `json:"neighbours"`
			} `json:"rrm"`
		}
		json.Unmarshal(st.Report, &rep)
		for _, n := range rep.RRM.Neighbours {
			id := hierarchy.NodeID(n.AP)
			if node, ok := state.Org.Locations.Node(id); !ok || node.Kind != hierarchy.KindAP || n.State == "down" || id == ap || !ctl.joinsOn(ap, id) {
				continue
			}
			// Heard at the floor or better both ways: a test client's
			// frames go to the AP as much as the AP's come to it, and an
			// AP across a yard heard at -73 that hears the tester at -78
			// failed its tests at DHCP for the distance, not the service.
			// Where the AP has not said how it hears the tester, as on a
			// neighbour heard one way, its own signal is taken alone.
			p := place{ap: id}
			for _, b := range n.Bands {
				if b.Signal != nil && *b.Signal >= ctl.floor && (b.TheirSignal == nil || *b.TheirSignal >= ctl.floor) {
					p.bands = append(p.bands, b.Band)
				}
			}
			if len(p.bands) > 0 {
				places = append(places, p)
			}
		}
	}
	for i := range places {
		places[i].off = s.offAir(places[i].ap)
	}
	// Itself first, where it joins on itself; the others by ID.
	sort.SliceStable(places, func(i, j int) bool {
		if (places[i].ap == ap) != (places[j].ap == ap) {
			return places[i].ap == ap
		}
		return places[i].ap < places[j].ap
	})
	mine := doc(ap)
	ids := make([]string, 0, len(mine))
	for id := range mine {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []assureCombo
	for _, id := range ids {
		n, _ := mine[id].(map[string]any)
		// Not one turned off here (0012), nor one a test cannot join, nor
		// one left out (0180).
		if n["enabled"] == false || !ctl.tests(id) || cannotTest(state, ap, id, n) != "" {
			continue
		}
		for _, p := range places {
			theirs, _ := doc(p.ap)[id].(map[string]any)
			if theirs == nil || theirs["ssid"] != n["ssid"] || theirs["enabled"] == false || p.off[id] {
				continue
			}
			for _, band := range []string{"2g", "5g", "6g"} {
				if slices.Contains(p.bands, band) && offered(theirs, band) && ctl.onBand(band) {
					out = append(out, assureCombo{Network: id, On: string(p.ap), Band: band})
				}
			}
		}
	}
	return out
}

// pollOf is how often an AP calls in, by its folders: a minute unless set.
func pollOf(state *change.State, ap hierarchy.NodeID) time.Duration {
	if r, ok := state.Org.Locations.Resolve(ap, hierarchy.Path("system.poll")); ok {
		if v, ok := r.Value.(float64); ok && v > 0 {
			return time.Duration(v) * time.Second
		}
	}
	return time.Minute
}

// servingBands are the bands an AP says it has a radio on that serves
// clients: not one another service owns (0081).
func servingBands(state *change.State, ap hierarchy.NodeID) []string {
	var f struct {
		Radios []struct {
			Band     string `json:"band"`
			Reserved bool   `json:"reserved"`
		} `json:"radios"`
	}
	json.Unmarshal(state.Facts[ap], &f)
	var out []string
	for _, r := range f.Radios {
		if !r.Reserved && bands[r.Band] && !slices.Contains(out, r.Band) {
			out = append(out, r.Band)
		}
	}
	return out
}

// assureRounds is how long each AP that is asked for tests takes to come
// back to the same thing, how often it is asked times how many things it
// tests; the things each is asked for in turn; and how far back the tests
// must be read for three rounds of the longest: a day at the least, and no
// further than tests are kept.
func (s *Server) assureRounds(state *change.State, docs map[hierarchy.NodeID]map[string]any) (map[hierarchy.NodeID]time.Duration, map[assureKey]bool, time.Duration) {
	rounds := map[hierarchy.NodeID]time.Duration{}
	inTurn := map[assureKey]bool{}
	window := assureWindow
	for _, ap := range state.Org.Locations.APs() {
		every, _, _ := assureSettings(state, ap)
		if every <= 0 || !s.tester(state, ap) {
			continue
		}
		combos := s.assureCombos(state, ap, docs)
		for _, c := range combos {
			inTurn[assureKey{tester: ap, combo: c}] = true
		}
		rounds[ap] = every * time.Duration(max(1, len(combos)))
		window = max(window, min(3*rounds[ap]+time.Hour, assureKeep))
	}
	return rounds, inTurn, window
}

// verdictStands says whether what a thing's latest test came to is said
// still: for three rounds of its AP's schedule and an hour after that
// test, or for an hour where the AP is asked for none. After that nothing
// is testing it, and what it last came to is old news.
func verdictStands(now, last time.Time, round time.Duration) bool {
	return now.Sub(last) <= 3*round+time.Hour
}

// turnOf is the round a thing's verdict stands for: its tester's, where
// the thing is among what that AP is asked for in turn; none where it is
// not, as where the AP no longer hears the AP it joined on, so a failure
// nothing tests again ends an hour after its last test, not three of the
// tester's rounds after, which may be a day and more.
func turnOf(rounds map[hierarchy.NodeID]time.Duration, inTurn map[assureKey]bool, k assureKey) time.Duration {
	if !inTurn[k] {
		return 0
	}
	return rounds[k.tester]
}

// assureVerdict is what the tests of one thing, by one AP, come to.
type assureVerdict struct {
	last    *testRecord // the latest that was made
	failing bool        // the latest made failed, as many running as make an alert (0182)
	since   time.Time   // when the first of the failures running was asked
	passed  int         // of those asked since the time counted from
	failed  int
}

// assureKey is one thing tested by one AP.
type assureKey struct {
	tester hierarchy.NodeID
	combo  assureCombo
}

// assureVerdicts reads the tests of a time, newest first, into what each
// thing tested by each AP comes to. One failure is not yet a network that
// does not work; two running are, or as many as the tester's folders, or
// the network, say (0182): after, where it is not nil. Passes and failures
// are counted from a time on, which may be later than the tests go back.
func assureVerdicts(list []testRecord, from time.Time, after func(hierarchy.NodeID, assureCombo) int) map[assureKey]*assureVerdict {
	out := map[assureKey]*assureVerdict{}
	run := map[assureKey]int{}    // the failures running, from the latest back
	ended := map[assureKey]bool{} // a test that passed has ended them
	for i := range list {
		r := list[i]
		if !r.ran() {
			continue
		}
		k := assureKey{tester: hierarchy.NodeID(r.AP), combo: r.combo()}
		v := out[k]
		if v == nil {
			v = &assureVerdict{last: &list[i]}
			out[k] = v
		}
		if !r.failed() {
			if !r.At.Before(from) {
				v.passed++
			}
			ended[k] = true
			continue
		}
		if !r.At.Before(from) {
			v.failed++
		}
		if !ended[k] {
			run[k]++
			v.since = r.At
		}
	}
	for k, v := range out {
		need := 2
		if after != nil {
			need = after(k.tester, k.combo)
		}
		if v.failing = run[k] >= need; !v.failing {
			v.since = time.Time{}
		}
	}
	return out
}

// tests are the client tests of a time, newest first, read.
func (s *Server) tests(since time.Time) ([]testRecord, error) {
	heads, err := s.conds.ClientTestHeads(since)
	if err != nil {
		return nil, err
	}
	return s.read.tests(heads, s.conds.ActionsByID, time.Now())
}

// assure asks each AP for the client test it is due, and returns what it
// asked. An AP is due when its folders say how often, it can make a test
// of those they ask for (0131), it has called in lately and runs its
// config, and no test of it is open.
// What it tests next is the thing it tested longest ago; but a thing that
// failed for the first time is tested again within minutes, and one that
// is failing every other time, so its mending is seen soon.
func (s *Server) assure(now time.Time) []conditions.Action {
	state := s.log.Snapshot()
	if state == nil {
		return nil
	}
	docs := map[hierarchy.NodeID]map[string]any{}
	_, _, window := s.assureRounds(state, docs)
	list, err := s.tests(now.Add(-window))
	if err != nil {
		slog.Warn("assurance: cannot read the tests", "err", err)
		return nil
	}
	verdicts := assureVerdicts(list, time.Time{}, newThresholds(state).after)
	// When a speed measurement was last asked for against each server, by
	// whichever AP and whoever asked (0406): no other is asked for
	// against it for speedApart, nor while that test is open.
	measuring := map[string]time.Time{}
	for i := range list {
		r := &list[i]
		at := r.At
		if r.open() {
			at = now
		}
		for _, server := range r.ask.measures() {
			if at.After(measuring[server]) {
				measuring[server] = at
			}
		}
	}
	var asked []conditions.Action
	loads := map[hierarchy.NodeID]*load{}
	for _, ap := range state.Org.Locations.APs() {
		every, speed, _ := assureSettings(state, ap)
		// Paused (0180), or out of its window (0181): nothing on the
		// schedule now, which is kept for after.
		ctl := assureControls(state, ap)
		// Nor while the AP is in a test window (0344).
		scheduled := every > 0 && !ctl.paused && ctl.open(now) && s.tester(state, ap) && !heldAt(state, ap, now)
		// A round asked by hand (0129) is worked at whatever the schedule.
		airRound, wireRound, inRound := s.rounds.of(state.Org.Locations, ap, now)
		if !scheduled && !inRound {
			continue
		}
		l, err := s.conds.Latest(ap)
		version, _ := s.log.Version(ap)
		if err != nil || l.Seen == nil || now.Sub(l.Seen.At) > alerts.Offline(pollOf(state, ap)) || l.Seen.Running == nil || *l.Seen.Running != version {
			continue
		}
		var last *testRecord // the latest the manager asked itself
		open := false
		for i := range list {
			r := &list[i]
			if hierarchy.NodeID(r.AP) != ap {
				continue
			}
			open = open || r.open()
			if last == nil && r.Actor == change.SystemActor {
				last = r
			}
		}
		// Not while one is open.
		if open {
			continue
		}
		// When each thing was last asked for by the manager: the one asked
		// longest ago comes first, and one never asked before any.
		at := map[assureCombo]time.Time{}
		for i := range list {
			r := &list[i]
			if hierarchy.NodeID(r.AP) == ap && r.Actor == change.SystemActor {
				if _, ok := at[r.combo()]; !ok {
					at[r.combo()] = r.At
				}
			}
		}
		// The first of an order that can be asked: one that cannot, as its
		// AP has not said its BSSIDs yet, does not hold up the others. Where
		// its folders say, a test through the air roams, once on, to the
		// other APs of all it tests the network on, on that band (0225).
		roams := roamsOn(state, ap)
		pick := func(order, all []assureCombo, speed speedWant) (clientTestAsk, *assureCombo) {
			for i := range order {
				c := order[i]
				ask, err := s.clientTestOf(state, ap, c.Network, c.On, c.Band, speed, func(hierarchy.NodeID) bool { return true })
				if err == nil {
					if roams && c.Band != wireBand {
						ask.Roam, ask.RoamOn = s.roamOf(c, all)
					}
					return ask, &c
				}
				slog.Debug("assurance: a test cannot be asked", "ap", ap, "network", c.Network, "on", c.On, "band", c.Band, "err", err)
			}
			return clientTestAsk{}, nil
		}
		// What a round asked by hand (0129) has not had asked since comes
		// before anything on the schedule, and waits for no turn.
		var ask clientTestAsk
		var next *assureCombo
		if inRound {
			var due []assureCombo
			all := s.roundCombos(state, ap, docs, roundsOver(airRound, wireRound))
			for _, c := range all {
				if roundKeeps(airRound, wireRound, c) && at[c].Before(roundSince(airRound, wireRound, c)) {
					due = append(due, c)
				}
			}
			if ask, next = pick(due, all, speed); next != nil {
				ask.Round = true
			}
		}
		// Nothing of a round to ask, or nothing of it that can be asked
		// now: the schedule's turn, which a round does not hold up. On the
		// schedule, no sooner than any wait could end.
		if next == nil {
			if !scheduled || (last != nil && now.Sub(last.At) < min(every, assureRetry)-assureSlack) {
				continue
			}
			// What its radios' load puts off waits for a look when it is
			// lighter (0180); the next thing in turn goes first.
			var ready []assureCombo
			all := s.assureCombos(state, ap, docs)
			for _, c := range scheduledOrder(ap, slices.Clone(all), verdicts, last, at, every, now) {
				why := s.putOff(ap, c, ctl, loads)
				// An AP in a test window (0344) is not tested from another.
				if why == "" && heldAt(state, hierarchy.NodeID(c.On), now) {
					why = "the AP it joins on is in a test window"
				}
				// The scan radio's budget for the hour spent (0182): a test
				// over the wire uses none.
				if why == "" && c.Band != wireBand && ctl.spent(list, ap, now) {
					why = "its scan radio's tests this hour are per_hour already"
				}
				if why != "" {
					slog.Debug("assurance: a test is put off", "ap", ap, "network", c.Network, "on", c.On, "band", c.Band, "why", why)
					continue
				}
				ready = append(ready, c)
			}
			// Its speed is measured once in a while, at a time of its own,
			// and not with every test (0406): the test whose turn it is
			// goes without, unless this is that time. Then the thing whose
			// radio it measured longest ago is tested, out of its turn.
			want := speed
			if often := speedEvery(state, ap); often > 0 && (speed.Local || speed.Remote) {
				want = speedWant{}
				if c, due := speedTurn(ap, ready, list, last, verdicts, often, now); due {
					with, on := pick(append([]assureCombo{c}, ready...), all, speed)
					busy := false
					for _, server := range with.measures() {
						busy = busy || now.Sub(measuring[server]) < speedApart
					}
					// Not while another measures against the same server:
					// it stays due, and waits for this AP's next turn.
					if on != nil && *on == c && len(with.measures()) > 0 && !busy {
						ask, next = with, on
						for _, server := range with.measures() {
							measuring[server] = now
						}
					}
				}
			}
			if next == nil {
				ask, next = pick(ready, all, want)
			}
		}
		if next == nil {
			continue
		}
		params, err := json.Marshal(ask)
		if err != nil {
			continue
		}
		a, err := s.conds.AddActionWith(ap, "client-test", "", change.SystemActor, params)
		if err != nil {
			slog.Warn("assurance: a test was not asked", "ap", ap, "err", err)
			continue
		}
		slog.Info("assurance: test asked", "ap", ap, "network", next.Network, "on", next.On, "band", next.Band, "id", a.ID)
		asked = append(asked, a)
	}
	return asked
}

// speedTurn says whether an AP's test on a schedule is to measure speed now
// (0406), and of which thing: of those it can test through the air now,
// the one whose radio, an AP and a band, it measured longest ago, one never
// measured before any. It is due once speedWait has passed since the last
// measurement the manager asked of it, and at once where it has none in
// the time it looks back over. Not while a thing that failed for the first
// time is to be tried again: that goes first, and the speed waits a turn.
//
// A measurement is a test that came back with a speed (0407). One asked
// with speed that came back with none, as of a network that cannot reach
// the server, was none: the AP is due still, and at its next turn measures
// through another thing, that one passed over for as long as its test is
// looked back on. Where nothing it can test now is known to measure, the
// thing tried longest ago is tried again, once in the wait and not at
// every turn.
func speedTurn(ap hierarchy.NodeID, ready []assureCombo, list []testRecord, last *testRecord, verdicts map[assureKey]*assureVerdict,
	often time.Duration, now time.Time) (assureCombo, bool) {
	if last != nil && last.failed() {
		if v := verdicts[assureKey{tester: ap, combo: last.combo()}]; v != nil && !v.failing {
			return assureCombo{}, false
		}
	}
	type radioOf struct{ on, band string }
	var measured, asked time.Time        // its latest measurement, and when one was last asked for
	at := map[radioOf]time.Time{}        // when each radio was last measured
	tried := map[assureCombo]time.Time{} // when each thing's latest test with speed was asked, of those made
	none := map[assureCombo]bool{}       // whether that test came back with no speed
	for i := range list {
		r := &list[i]
		if hierarchy.NodeID(r.AP) != ap || r.Actor != change.SystemActor || len(r.ask.measures()) == 0 {
			continue
		}
		if r.At.After(asked) {
			asked = r.At
		}
		if r.measured() {
			if r.At.After(measured) {
				measured = r.At
			}
			if k := (radioOf{r.ask.On, r.ask.Band}); r.At.After(at[k]) {
				at[k] = r.At
			}
		}
		// A test that was never made says nothing of the thing.
		if c := r.combo(); (r.open() || r.ran()) && r.At.After(tried[c]) {
			tried[c], none[c] = r.At, !r.measured()
		}
	}
	if !measured.IsZero() && now.Sub(measured) < speedWait(ap, measured, often)-assureSlack {
		return assureCombo{}, false
	}
	var pick *assureCombo
	for i := range ready {
		c := &ready[i]
		if c.Band == wireBand || none[*c] {
			continue
		}
		if pick == nil || at[radioOf{c.On, c.Band}].Before(at[radioOf{pick.On, pick.Band}]) {
			pick = c
		}
	}
	if pick != nil {
		return *pick, true
	}
	// Nothing it can test now is known to measure: one is tried again.
	if !asked.IsZero() && now.Sub(asked) < speedWait(ap, asked, often)-assureSlack {
		return assureCombo{}, false
	}
	for i := range ready {
		c := &ready[i]
		if c.Band == wireBand {
			continue
		}
		if pick == nil || tried[*c].Before(tried[*pick]) {
			pick = c
		}
	}
	if pick == nil {
		return assureCombo{}, false
	}
	return *pick, true
}

// scheduledOrder is what an AP on a schedule is asked next, the likeliest
// first: nothing where nothing is due yet. combos are what it tests; last,
// the latest test the manager asked of it; at, when each thing was last
// asked for.
func scheduledOrder(ap hierarchy.NodeID, combos []assureCombo, verdicts map[assureKey]*assureVerdict, last *testRecord,
	at map[assureCombo]time.Time, every time.Duration, now time.Time) []assureCombo {
	if len(combos) == 0 {
		return nil
	}
	oldest := func(of []assureCombo) []assureCombo {
		sort.SliceStable(of, func(i, j int) bool { return at[of[i]].Before(at[of[j]]) })
		return of
	}
	var failing, rest []assureCombo
	for _, c := range combos {
		if v := verdicts[assureKey{tester: ap, combo: c}]; v != nil && v.failing {
			failing = append(failing, c)
		} else {
			rest = append(rest, c)
		}
	}
	// What to ask, the likeliest first. A thing that failed for the first
	// time is asked again, soon; else a failing thing every other time, and
	// the rest in their turn.
	var order []assureCombo
	wait := every
	if last != nil {
		v := verdicts[assureKey{tester: ap, combo: last.combo()}]
		if last.failed() && v != nil && !v.failing && slices.Contains(combos, last.combo()) {
			wait = min(every, assureRetry)
			order = []assureCombo{last.combo()}
		}
		if now.Sub(last.At) < wait-assureSlack {
			return nil
		}
	}
	if wasFailing := last != nil && slices.Contains(failing, last.combo()); len(failing) > 0 && !wasFailing {
		return append(append(order, oldest(failing)...), oldest(rest)...)
	}
	return append(append(order, oldest(rest)...), oldest(failing)...)
}

// AssureAt asks what is due at a time, once, and says how many tests it
// asked: for whoever drives the schedule by hand. The local UI harness
// (cmd/uidev, kept out of the repository) seeds a history of tests so, which
// is why it stays though nothing here calls it.
func (s *Server) AssureAt(now time.Time) int { return len(s.assure(now)) }

// Assure asks the client tests the folders want on a schedule (0123),
// looking every interval until ctx ends.
func (s *Server) Assure(ctx context.Context, every time.Duration) {
	// Once ever (0141).
	s.countKeptTests()
	nowAndEvery(ctx, every, func() { s.assure(time.Now()) })
}

// withinReach is list without the tests through the air that failed with
// the AP they joined heard below their tester's floor: such a test failed
// for the distance and says nothing of the service (0180). It happens
// where power control has just turned that AP down (0077) and the tester's
// smoothed reading of it has not caught up, so the tester asked for it at
// a strength it no longer has. They are no evidence for an alert; the
// assurance page still shows them.
func withinReach(state *change.State, list []testRecord) []testRecord {
	floors := map[hierarchy.NodeID]int{}
	out := make([]testRecord, 0, len(list))
	for _, r := range list {
		if r.failed() && r.ask.Band != wireBand {
			if sig := r.detail.signal(); sig != nil {
				tester := hierarchy.NodeID(r.AP)
				f, ok := floors[tester]
				if !ok {
					f = assureControls(state, tester).floor
					floors[tester] = f
				}
				if *sig < float64(f) {
					continue
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// failingTests are the things failing now, by the AP each fails on, for
// its alerts (0099): the network, where, and what the latest test said. A
// verdict stands while its AP is still asked for tests of that thing, or
// for an hour after the last of them.
func (s *Server) failingTests(state *change.State, now time.Time) map[hierarchy.NodeID][]alerts.FailingTest {
	out := map[hierarchy.NodeID][]alerts.FailingTest{}
	rounds, inTurn, window := s.assureRounds(state, map[hierarchy.NodeID]map[string]any{})
	list, err := s.tests(now.Add(-window))
	if err != nil {
		return out
	}
	list = withinReach(state, list)
	t := state.Org.Locations
	var owners map[string]hierarchy.NodeID // whose each BSSID is, read once if it is needed
	off := map[hierarchy.NodeID]map[string]bool{}
	for k, v := range assureVerdicts(list, time.Time{}, newThresholds(state).after) {
		if !v.failing {
			continue
		}
		tester, ok := t.Node(k.tester)
		if !ok {
			continue
		}
		if !verdictStands(now, v.last.At, turnOf(rounds, inTurn, k)) {
			continue
		}
		on := hierarchy.NodeID(k.combo.On)
		if k.combo.On == "" {
			// The strongest AP it heard: the one whose BSSID it joined, or
			// tried to. One that is no AP's here is nobody's alert.
			if owners == nil {
				owners = s.fleetBSSIDs(state)
			}
			if on, ok = owners[v.last.detail.BSSID]; !ok {
				continue
			}
		} else if _, ok := t.Node(on); !ok {
			continue
		}
		// One through the air of a network that AP has off the air (0201):
		// the off-air alert says why it was not found.
		if k.combo.Band != wireBand {
			if _, ok := off[on]; !ok {
				off[on] = s.offAir(on)
			}
			if off[on][k.combo.Network] {
				continue
			}
		}
		since, last := v.since, v.last.At
		out[on] = append(out[on], alerts.FailingTest{
			Network: k.combo.Network, SSID: v.last.ask.SSID, Band: k.combo.Band, Tester: tester.Name, Itself: on == k.tester,
			Signal: v.last.detail.signal(), Stage: v.last.detail.Stage, Reason: v.last.detail.Reason, Since: &since, Last: &last,
		})
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Network != list[j].Network {
				return list[i].Network < list[j].Network
			}
			return list[i].Band < list[j].Band
		})
	}
	return out
}
