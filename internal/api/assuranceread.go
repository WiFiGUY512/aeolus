package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Service assurance as a person reads it (0123): the APs that test, what
// each thing's tests came to, and the tests in brief.

// assuranceView is one AP that tests, for a person.
type assuranceTester struct {
	AP    hierarchy.NodeID `json:"ap"`
	Name  string           `json:"name"`
	Every int              `json:"every"` // minutes; 0 where it is not asked on a schedule
	Speed bool             `json:"speed"`
	// SpeedEvery is how often, in minutes, its tests on a schedule measure
	// that speed (0406): 0 for with every test.
	SpeedEvery int      `json:"speed_every"`
	Remote     bool     `json:"speed_remote"`     // those tests measure against the remote speed server too (0134)
	Things     int      `json:"things"`           // how many things it tests in turn
	Air        bool     `json:"air"`              // it has a scan radio, to test through the air with
	Wire       bool     `json:"wire"`             // it is asked for tests over the wire, and can make them (0128)
	CanWire    bool     `json:"can_wire"`         // its agent can test over the wire, asked on a schedule or not
	Round      int      `json:"round"`            // how many things it tests in a round asked by hand, of both (0129)
	Over       string   `json:"over"`             // which tests its folders ask for on a schedule: air, wire or both (0131)
	Paused     bool     `json:"paused"`           // its folders pause its schedule, which is kept (0180)
	Bands      []string `json:"bands,omitempty"`  // the bands its tests through the air join on, where its folders say (0181)
	Window     string   `json:"window,omitempty"` // when its tests on a schedule are asked, in its local time (0181)
	// Its blocks of time, which take the window's place, and when a run of
	// tests asked for a while ends (0188).
	Windows []string   `json:"windows,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
	// Whether a test on a schedule may be asked now: not paused, in its
	// window or a block, and its run not over (0188).
	Running bool `json:"running"`
}

// assuranceCheck is one thing tested by one AP, and what its tests of the
// time come to.
type assuranceCheck struct {
	Tester     hierarchy.NodeID   `json:"tester"`
	TesterName string             `json:"tester_name"`
	Network    string             `json:"network"`
	SSID       string             `json:"ssid,omitempty"`
	On         string             `json:"on"`
	OnName     string             `json:"on_name"`
	Band       string             `json:"band,omitempty"`
	Scheduled  bool               `json:"scheduled"` // among what the AP is asked for in turn now
	Failing    bool               `json:"failing"`
	Since      *time.Time         `json:"since,omitempty"`
	Passed     int                `json:"passed"`
	Failed     int                `json:"failed"`
	Last       *conditions.Action `json:"last,omitempty"`
	Runs       []assuranceRun     `json:"runs,omitempty"`
	// Way is its tests' way online, a point at a time (0130): how many
	// passed each, how long it typically took them, and how many stopped
	// at it, over the tests of the time asked.
	Way []wayTypical `json:"way,omitempty"`
}

// briefChecks is the checks as the Overview needs them (0285): each with
// its counts and whether it fails, and its last test in brief; not its
// runs or its way online.
func briefChecks(checks []assuranceCheck) []assuranceCheck {
	out := make([]assuranceCheck, len(checks))
	for i, ch := range checks {
		ch.Runs, ch.Way = nil, nil
		out[i] = ch
	}
	return out
}

// briefTest is a client test as a line of a list says it (0287): how it
// came out, where it stopped and why, and what it was of; not its steps,
// its way online or what it found, which the line fetches when it is
// opened (GET /v1/aps/{ap}/actions/{id}).
func briefTest(a conditions.Action) conditions.Action {
	var d struct {
		Outcome string `json:"outcome,omitempty"`
		Stage   string `json:"stage,omitempty"`
		Reason  string `json:"reason,omitempty"`
		TookMS  int64  `json:"took_ms,omitempty"`
	}
	var p struct {
		Network string `json:"network,omitempty"`
		On      string `json:"on,omitempty"`
		SSID    string `json:"ssid,omitempty"`
		Band    string `json:"band,omitempty"`
		Round   bool   `json:"round,omitempty"`
	}
	if len(a.Detail) > 0 && json.Unmarshal(a.Detail, &d) == nil {
		a.Detail, _ = json.Marshal(d)
	} else {
		a.Detail = nil
	}
	if len(a.Params) > 0 && json.Unmarshal(a.Params, &p) == nil {
		a.Params, _ = json.Marshal(p)
	} else {
		a.Params = nil
	}
	return a
}

// assuranceRun is one test of a thing in brief, for how it did over the
// time asked: when, whether it passed, where it stopped if not, and how
// long each step took, in ms, with its speed in Mbit/s where measured.
type assuranceRun struct {
	At        time.Time `json:"at"`
	Passed    bool      `json:"passed"`
	Stage     string    `json:"stage,omitempty"`
	JoinedMS  int64     `json:"joined_ms,omitempty"`
	DHCPMS    int64     `json:"dhcp_ms,omitempty"`
	GatewayMS *float64  `json:"gateway_ms,omitempty"`
	DNSMS     *int64    `json:"dns_ms,omitempty"`
	Down      *float64  `json:"down,omitempty"`
	Up        *float64  `json:"up,omitempty"`
	// The same against the remote speed server (0134); and that it was
	// asked for and could not be measured, which fails no test.
	RemoteDown   *float64 `json:"remote_down,omitempty"`
	RemoteUp     *float64 `json:"remote_up,omitempty"`
	RemoteFailed bool     `json:"remote_failed,omitempty"`
}

// assuranceRunsMost is how many tests of a thing are given in brief.
const assuranceRunsMost = 48

// runOf is a test in brief.
func runOf(r testRecord) assuranceRun {
	d := r.detail
	out := assuranceRun{At: r.At, Passed: d.Outcome == "passed", JoinedMS: d.JoinedMS}
	if !out.Passed {
		out.Stage = d.Stage
	}
	if d.DHCP != nil {
		out.DHCPMS = d.DHCP.MS
	}
	if d.Gateway != nil {
		// Its pings, or over the wire (0128) its ARP answer.
		if out.GatewayMS = d.Gateway.Avg; out.GatewayMS == nil {
			out.GatewayMS = d.Gateway.ARPMS
		}
	}
	if d.DNS != nil {
		out.DNSMS = d.DNS.MS
	}
	if d.Speed != nil {
		out.Down, out.Up = d.Speed.Down, d.Speed.Up
	}
	if d.SpeedRemote != nil {
		out.RemoteDown, out.RemoteUp = d.SpeedRemote.Down, d.SpeedRemote.Up
		// Of a test that passed: one that failed before it has its own reason.
		out.RemoteFailed = out.Passed && d.SpeedRemote.Error != ""
	}
	return out
}

// assurance is the client tests of the APs the caller may view, below one
// Locations node where ?under= names it, over ?hours= (24 unless set, at
// most 720): GET /v1/assurance. testers are the APs that can test, through the air or over the wire (0128);
// checks, each thing one of them is asked for in turn, or was, or that is
// failing, with what its tests come to and the latest 48 of them in brief
// (runs), the failing first; tests, the latest 50 of them, by hand or on
// the schedule, newest first; joins, how the clients' own attempts to come
// online went over the time asked, by network (0127).
func (s *Server) assurance(w http.ResponseWriter, r *http.Request, c call) error {
	t := c.state.Org.Locations
	under := hierarchy.NodeID(r.URL.Query().Get("under"))
	hours, err := hoursOf(r, 24, 720)
	if err != nil {
		return err
	}
	// The Overview asks only how the tests stand (0285); the Assurance tab
	// asks for each test in brief, and fetches one in full when it opens it
	// (0287). Unasked, each is given in full, as a tool reads it.
	brief := r.URL.Query().Get("brief") == "1"
	lean := brief || r.URL.Query().Get("tests") == "brief"
	shown := withWay
	if lean {
		shown = briefTest
	}
	now := time.Now()
	from := now.Add(-time.Duration(hours) * time.Hour)
	docs := map[hierarchy.NodeID]map[string]any{}
	// What is failing is worked out as an alert is, over three rounds of
	// the schedule; the counts and the tests listed are of the time asked.
	turns, inTurn, window := s.assureRounds(c.state, docs)
	list, err := s.tests(now.Add(-max(window, now.Sub(from))))
	if err != nil {
		return err
	}
	// An AP the caller may not view is shown neither as a tester nor as
	// where a test joined: not its name, nor its BSSIDs.
	views := func(id string) bool {
		return id == "" || may(c, change.Locations, t, hierarchy.NodeID(id), access.View)
	}
	view := map[hierarchy.NodeID]bool{}
	testers := []assuranceTester{}
	checks := []assuranceCheck{}
	name := namer(t)
	seen := map[assureKey]bool{}
	verdicts := assureVerdicts(list, from, newThresholds(c.state).after)
	// Each thing's latest tests of the time asked, in brief: read once, as
	// the tests are many.
	runs := map[assureKey][]assuranceRun{}
	ways := map[assureKey]*wayTally{}
	for _, r := range list {
		if r.At.Before(from) || !r.ran() {
			continue
		}
		k := assureKey{tester: hierarchy.NodeID(r.AP), combo: r.combo()}
		if len(runs[k]) < assuranceRunsMost {
			runs[k] = append(runs[k], runOf(r))
		}
		if ways[k] == nil {
			kind := wayAir
			if r.detail.Band == wireBand {
				kind = wayWire
			}
			ways[k] = newWayTally(kind)
		}
		ways[k].add(testWay(r.detail))
	}
	// The round asked by hand that the APs shown are in (0129), the latest
	// where they are in more than one, and how far it has got. It is of the
	// tests those APs are asked for in it (0131).
	var inRound *roundView
	roundAir, roundWire := false, false
	for _, id := range t.APs() {
		// An AP that can test: on a schedule, or only when asked, as one
		// with no scan radio whose folders ask for no tests over the wire.
		canWire := s.wireTests(id)
		if !may(c, change.Locations, t, id, access.View) || !(scanRadio(c.state, id) || canWire) {
			continue
		}
		if under != "" && under != id && !slices.Contains(t.Ancestry(id), under) {
			continue
		}
		view[id] = true
		every, speed, over := assureSettings(c.state, id)
		if !s.tester(c.state, id) {
			every = 0
		}
		ctl := assureControls(c.state, id)
		combos := s.assureCombos(c.state, id, docs)
		could := s.roundCombos(c.state, id, docs, overBoth)
		things := len(could)
		if every > 0 {
			things = len(combos)
		}
		var until *time.Time
		if ctl.until > 0 {
			u := time.Unix(ctl.until, 0).UTC()
			until = &u
		}
		testers = append(testers, assuranceTester{AP: id, Name: name(id), Every: int(every / time.Minute), Speed: speed.Local, SpeedEvery: int(speedEvery(c.state, id) / time.Minute), Remote: speed.Remote, Things: things, Paused: ctl.paused, Bands: ctl.bands, Window: ctl.window,
			Windows: ctl.windows, Until: until, Running: every > 0 && !ctl.paused && ctl.open(now),
			Air: scanRadio(c.state, id), Wire: byWire(over) && canWire, CanWire: canWire, Round: len(could), Over: over})
		// An AP is in a round where the round asks something of it: one
		// through the air says nothing of an AP with no scan radio. The
		// round said of it is the one asked last of those that do: where,
		// when and by whom are that one's. Two kinds asked at one node are
		// one round there.
		airRound, wireRound, ok := s.rounds.of(t, id, now)
		var mine []assureCombo
		if ok {
			for _, cb := range s.roundCombos(c.state, id, docs, roundsOver(airRound, wireRound)) {
				if roundKeeps(airRound, wireRound, cb) {
					mine = append(mine, cb)
				}
			}
		}
		var one round
		hasAir, hasWire := false, false
		for _, cb := range mine {
			if cb.Band == wireBand {
				hasWire = true
			} else {
				hasAir = true
			}
		}
		if hasAir {
			one = airRound
		}
		if hasWire && wireRound.At.After(one.At) {
			one = wireRound
		}
		if len(mine) > 0 {
			if inRound == nil || one.At.After(inRound.At) {
				// A round asked at a folder above is said to have been
				// asked, and when: its folder's name and who asked it only
				// to one who may view that folder, as the tree names it to
				// no other.
				inRound = &roundView{round: round{Node: one.Node, At: one.At, Filter: one.Filter}}
				roundAir, roundWire = false, false
				if may(c, change.Locations, t, one.Node, access.View) {
					inRound.Name, inRound.By = name(one.Node), one.By
				}
			}
			if one.At.Equal(inRound.At) && one.Node == inRound.Node {
				// What this AP tests in it: of the tests the round asked for.
				could := mine
				inRound.Of += len(could)
				roundAir, roundWire = roundAir || hasAir, roundWire || hasWire
				// Each thing once, by the first test of it since its kind
				// was asked for, which is the round's: the tests come newest
				// first, and the schedule may have come to the thing again.
				first := map[assureCombo]*testRecord{}
				for i := range list {
					r := &list[i]
					if hierarchy.NodeID(r.AP) == id && r.Actor == change.SystemActor && slices.Contains(could, r.combo()) && !r.At.Before(roundSince(airRound, wireRound, r.combo())) {
						first[r.combo()] = r
					}
				}
				for _, r := range first {
					inRound.Asked++
					if !r.open() {
						inRound.Done++
					}
				}
			}
		}
		ssid := func(network string) string {
			n, _ := docs[id][network].(map[string]any)
			v, _ := n["ssid"].(string)
			return v
		}
		add := func(k assureKey, scheduled bool) {
			if seen[k] || !views(k.combo.On) {
				return
			}
			seen[k] = true
			ch := assuranceCheck{Tester: id, TesterName: name(id), Network: k.combo.Network, SSID: ssid(k.combo.Network), On: k.combo.On,
				OnName: name(hierarchy.NodeID(k.combo.On)), Band: k.combo.Band, Scheduled: scheduled}
			if k.combo.On == "" {
				ch.OnName = ""
			}
			if v := verdicts[k]; v != nil {
				// Failing is said for as long as its alert is (0123): of a
				// thing no longer tested, not for as long as its last tests
				// are in the time shown.
				ch.Failing, ch.Passed, ch.Failed = v.failing && verdictStands(now, v.last.At, turnOf(turns, inTurn, k)), v.passed, v.failed
				if ch.Failing {
					since := v.since
					ch.Since = &since
				}
				last := shown(v.last.Action)
				ch.Last = &last
				if w := ways[k]; w != nil {
					ch.Way = w.typical()
				}
				if ch.SSID == "" {
					ch.SSID = v.last.ask.SSID
				}
				// Its tests of the time asked, in brief, the oldest first.
				ch.Runs = slices.Clone(runs[k])
				sort.SliceStable(ch.Runs, func(i, j int) bool { return ch.Runs[i].At.Before(ch.Runs[j].At) })
			}
			checks = append(checks, ch)
		}
		// What it is asked for in turn; and what it was, or that fails,
		// though it is asked for no longer. A thing a person tried once by
		// hand is among the tests, not here.
		if every > 0 {
			for _, combo := range combos {
				add(assureKey{tester: id, combo: combo}, true)
			}
		}
		for k, v := range verdicts {
			if k.tester == id && (v.failing || v.last.Actor == change.SystemActor) {
				add(k, false)
			}
		}
	}
	sort.SliceStable(checks, func(i, j int) bool {
		a, b := checks[i], checks[j]
		if a.Failing != b.Failing {
			return a.Failing
		}
		if a.TesterName != b.TesterName {
			return a.TesterName < b.TesterName
		}
		if a.SSID != b.SSID {
			return a.SSID < b.SSID
		}
		if a.OnName != b.OnName {
			return a.OnName < b.OnName
		}
		return a.Band < b.Band
	})
	// The Overview asks only how the tests stand (0285): not the tests
	// themselves, the clients' joins or the tests' roams, which are most of
	// the work and of the answer.
	if brief {
		writeJSON(w, http.StatusOK, map[string]any{"testers": testers, "checks": briefChecks(checks), "hours": hours})
		return nil
	}
	tests := []conditions.Action{}
	for _, r := range list {
		if view[hierarchy.NodeID(r.AP)] && views(r.ask.On) && !r.At.Before(from) && len(tests) < 50 {
			tests = append(tests, shown(r.Action))
		}
	}
	// And how the clients' own attempts to come online went (0127).
	joins, err := s.joinsView(c, under, from, now)
	if err != nil {
		return err
	}
	if inRound != nil {
		inRound.Over = overAir
		if roundWire {
			inRound.Over = overWire
			if roundAir {
				inRound.Over = overBoth
			}
		}
	}
	visible := func(r *testRecord) bool {
		if !view[hierarchy.NodeID(r.AP)] || !views(r.ask.On) {
			return false
		}
		for _, id := range r.ask.RoamOn {
			if !views(id) {
				return false
			}
		}
		return true
	}
	measured, err := s.roamsMeasured(c, list, from, visible)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"testers": testers, "checks": checks, "tests": tests, "joins": joins, "hours": hours, "round": inRound,
		"roams": testRoams(list, from, visible, measured)})
	return nil
}
