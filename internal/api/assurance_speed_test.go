package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// speedPair is two APs with scan radios that hear each other, each tested a
// quarter of an hour apart, with speed, against one server.
type speedPair struct {
	t            *testing.T
	f            *fixture
	north, south string
	token        map[string]string
	// none says whether a test of an AP's, joined on another or itself and
	// asked with speed, comes back with none (0407): where nil, none does.
	none func(ap, on string) bool
}

// speedAsked is what one AP was asked at a look.
type speedAsked struct {
	id     int64
	ap, on string
	speed  bool
}

func newSpeedPair(t *testing.T) *speedPair {
	t.Helper()
	f := newFixture(t)
	if code, b := f.change("griff", map[string]any{"kind": "add-builtins"}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	serving := map[string]any{"radio": "radio0", "band": "5g", "htmodes": []string{"HE20", "HE40", "HE80"}}
	spare := map[string]any{"radio": "radio2", "band": "5g", "htmodes": []string{"HE20"}, "reserved": true}
	north := strings.Split(f.enrollAt("North", "02:00:00:00:00:5a", "office", []any{serving, spare}, map[string]int{"5g": 36}), "|")
	south := strings.Split(f.enrollAt("South", "02:00:00:00:00:5b", "office", []any{serving, spare}, map[string]int{"5g": 44}), "|")
	p := &speedPair{t: t, f: f, north: north[0], south: south[0], token: map[string]string{north[0]: north[1], south[0]: south[1]}}
	p.all()
	for path, v := range map[string]any{"assurance.tests.every": 15, "assurance.tests.speed": true, "system.speed_server": "http://192.0.2.80"} {
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": path, "value": v}); code != 200 {
			t.Fatalf("%s: %d %v", path, code, b)
		}
	}
	p.all()
	return p
}

// say is one AP's state report: itself on the air, and the other heard well.
func (p *speedPair) say(ap, bssid, other string) {
	p.t.Helper()
	_, _, cfg := p.f.apDo("GET", "/v1/ap/config", p.token[ap], nil, nil)
	body := map[string]any{"version": cfg["version"], "uptime": 60, "bssids": []string{bssid}, "rrm": map[string]any{"address": "192.0.2.1", "advertised": []string{"5g"},
		"neighbours": []any{map[string]any{"ap": other, "address": "192.0.2.9", "state": "up", "chosen": true, "hello_ago": 3,
			"bands": []any{map[string]any{"band": "5g", "signal": -50, "their_signal": -50, "channel": 44, "width": 40}}}}, "ratings": []any{}, "moves": []any{}}}
	if code, _, b := p.f.apDo("POST", "/v1/ap/state", p.token[ap], body, nil); code != 200 {
		p.t.Fatalf("state: %d %v", code, b)
	}
}

func (p *speedPair) all() {
	p.t.Helper()
	p.say(p.north, "02:00:00:00:00:5a", p.south)
	p.say(p.south, "02:00:00:00:00:5b", p.north)
}

// look is what each AP was asked, by AP; each is then made and done. One
// asked with speed comes back with it, unless none says not.
func (p *speedPair) look() map[string]speedAsked {
	p.t.Helper()
	out := map[string]speedAsked{}
	for _, a := range p.f.api.assure(p.f.now()) {
		var q struct{ Network, On, Band, Speed string }
		json.Unmarshal(a.Params, &q)
		out[string(a.AP)] = speedAsked{id: a.ID, ap: string(a.AP), on: q.On, speed: q.Speed != ""}
	}
	for _, a := range out {
		p.f.apDo("GET", "/v1/ap/actions", p.token[a.ap], nil, nil)
		d := map[string]any{"v": 1, "ssid": "Home Wi-Fi", "band": "5g", "bssid": "02:00:00:00:00:5a", "channel": 36, "client": "02:00:00:00:00:fe",
			"outcome": "passed", "stage": "done", "reason": "", "steps": []any{}}
		if a.speed && p.none != nil && p.none(a.ap, a.on) {
			d["speed"] = map[string]any{"server": "http://192.0.2.80", "error": "it does not answer within 2 s"}
		} else if a.speed {
			d["speed"] = map[string]any{"server": "http://192.0.2.80", "down": 412.0, "up": 380.0}
		}
		if code, _, b := p.f.apDo("POST", fmt.Sprintf("/v1/ap/actions/%d", a.id), p.token[a.ap], map[string]any{"ok": true, "result": "passed", "detail": d}, nil); code != 200 {
			p.t.Fatalf("done: %d %v", code, b)
		}
	}
	return out
}

func (p *speedPair) later(d time.Duration) {
	p.t.Helper()
	*p.f.skew += d
	p.all()
}

// A test on a schedule measures speed once in a while, and not each time
// (0406): each AP once in the time its folders say, four hours unless they
// do, at a moment of its own between three quarters and five quarters of it;
// never while another AP measures against the same server; and each time on
// the radio it measured longest ago. With speed_every 0, every test measures,
// as before.
func TestAssuranceSpeedOnceInAWhile(t *testing.T) {
	p := newSpeedPair(t)
	f, north, south := p.f, p.north, p.south
	speeds := func(got map[string]speedAsked) (n int, who string) {
		for ap, a := range got {
			if a.speed {
				n++
				who = ap
			}
		}
		return n, who
	}

	// Neither has measured: both are due, and one alone measures at this
	// look. The other measures at its next turn, the server free again.
	got := p.look()
	n, first := speeds(got)
	if len(got) != 2 || n != 1 {
		t.Fatalf("the first look: %+v", got)
	}
	second := south
	if first == south {
		second = north
	}
	measuredOn := map[string]string{first: got[first].on}
	t0 := f.now()
	p.later(16 * time.Minute)
	got = p.look()
	if n, who := speeds(got); len(got) != 2 || n != 1 || who != second {
		t.Fatalf("the next turn: %+v, want %s alone to measure", got, second)
	}
	measuredOn[second] = got[second].on
	t1 := f.now()
	// From then, tests go without for under three quarters of four hours.
	for f.now().Sub(t0) < 170*time.Minute {
		p.later(16 * time.Minute)
		if got = p.look(); len(got) != 2 {
			t.Fatalf("a turn: %+v", got)
		}
		if n, _ := speeds(got); n != 0 {
			t.Fatalf("%v after its measurement, measured again: %+v", f.now().Sub(t0), got)
		}
	}
	// Past five quarters of it both have measured again: each once, not at
	// the same look, and each the radio it had not measured.
	again := map[string]int{}
	for f.now().Sub(t1) < 5*time.Hour+20*time.Minute {
		p.later(16 * time.Minute)
		got = p.look()
		n, _ := speeds(got)
		if n > 1 {
			t.Fatalf("both measured at one look: %+v", got)
		}
		for ap, a := range got {
			if a.speed {
				again[ap]++
				if a.on == measuredOn[ap] {
					t.Errorf("%s measured %s again, and not the radio it measured longest ago", ap, a.on)
				}
			}
		}
	}
	if again[north] != 1 || again[south] != 1 {
		t.Fatalf("measured again: %v, want each once", again)
	}
	// What a tester says of itself.
	_, view := f.do("GET", "/v1/assurance", "griff", nil)
	for _, x := range view["testers"].([]any) {
		if m := x.(map[string]any); m["speed"] != true || m["speed_every"] != float64(240) {
			t.Fatalf("a tester: %v", m)
		}
	}
	// A wait of the AP's own: three quarters to five quarters of how often.
	for _, ap := range []hierarchy.NodeID{"ap-1", "ap-2", "ap-3"} {
		for i := 0; i < 50; i++ {
			w := speedWait(ap, t0.Add(time.Duration(i)*time.Hour), 4*time.Hour)
			if w < 3*time.Hour || w >= 5*time.Hour {
				t.Fatalf("%s waits %v", ap, w)
			}
		}
	}
	if a, b := speedWait("ap-1", t0, 4*time.Hour), speedWait("ap-2", t0, 4*time.Hour); a == b || a != speedWait("ap-1", t0, 4*time.Hour) {
		t.Errorf("two APs wait %v and %v: each its own, and the same at each look", a, b)
	}
	// With every test, where a folder says 0: both, at every look.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": "assurance.tests.speed_every", "value": 0}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	for i := 0; i < 2; i++ {
		p.later(16 * time.Minute)
		if got, n := p.look(), 0; len(got) != 2 {
			t.Fatalf("with every test: %+v", got)
		} else if n, _ = speeds(got); n != 2 {
			t.Fatalf("with every test, %d measured: %+v", n, got)
		}
	}
	// Not any number of minutes.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": "assurance.tests.speed_every", "value": 7}); code == 200 {
		t.Fatalf("every 7 minutes was taken: %v", b)
	}
}

// A test asked with speed that came back with none was no measurement
// (0407): the AP is due still, and measures at its next turn through
// another thing, the one that had none passed over. An AP none of whose
// tests can measure tries one again once in its wait, not at every turn.
func TestAssuranceSpeedPassesOverWhatCannotMeasure(t *testing.T) {
	p := newSpeedPair(t)
	// North measures nothing through South's radio, as on a network that
	// cannot reach the server there; South measures nothing at all.
	p.none = func(ap, on string) bool { return ap == p.south || on == p.south }
	t0 := p.f.now()
	var measured []time.Duration // when North measured
	fruitless, south := 0, 0     // North's tests with speed that had none, and South's
	step := func() {
		for ap, a := range p.look() {
			switch {
			case !a.speed:
			case ap == p.south:
				south++
			case a.on == p.south:
				fruitless++
			default:
				measured = append(measured, p.f.now().Sub(t0))
			}
		}
	}
	step()
	for p.f.now().Sub(t0) < 366*time.Minute {
		p.later(16 * time.Minute)
		step()
	}
	// North measured within turns of being due, not hours after its turn
	// was spent on what had none; and again once its wait had passed.
	if len(measured) != 2 || measured[0] > 50*time.Minute || measured[1]-measured[0] < 170*time.Minute {
		t.Errorf("North measured at %v, want within its first turns and once more after its wait", measured)
	}
	if fruitless > 1 {
		t.Errorf("North was asked for a speed %d times through what gave none, want it passed over after the first", fruitless)
	}
	// South tried each of its two things once, then one again in its wait.
	if south != 3 {
		t.Errorf("South, none of whose tests can measure, was asked for a speed %d times in six hours, want 3", south)
	}
}

// Which thing an AP's speed turn goes to, and when (0406, 0407).
func TestSpeedTurn(t *testing.T) {
	const ap = hierarchy.NodeID("ap-1")
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	own := assureCombo{Network: "home", On: "ap-1", Band: "5g"}
	tunnel := assureCombo{Network: "tunnelled", On: "ap-1", Band: "5g"}
	other := assureCombo{Network: "home", On: "ap-2", Band: "2g"}
	otherTunnel := assureCombo{Network: "tunnelled", On: "ap-2", Band: "2g"}
	wire := assureCombo{Network: "home", On: "ap-1", Band: wireBand}
	ready := []assureCombo{tunnel, own, wire, otherTunnel, other}
	// rec is a test of a thing asked with speed, so long ago: "got", back
	// with a speed; "none", back with none; "never", never made; "open",
	// being made.
	rec := func(c assureCombo, ago time.Duration, how string) testRecord {
		r := testRecord{Action: conditions.Action{AP: string(ap), Actor: change.SystemActor, At: now.Add(-ago), State: "done"},
			ask: clientTestAsk{Network: c.Network, On: c.On, Band: c.Band, Speed: "http://192.0.2.80"}}
		down := 412.0
		switch how {
		case "got":
			r.detail = &clientTest{Client: "02:00:00:00:00:fe", Outcome: "passed", Speed: &testSpeed{Server: "http://192.0.2.80", Down: &down}}
		case "none":
			r.detail = &clientTest{Client: "02:00:00:00:00:fe", Outcome: "passed", Speed: &testSpeed{Server: "http://192.0.2.80", Error: "it does not answer within 2 s"}}
		case "never":
			r.State = "expired"
		case "open":
			r.State = "running"
		}
		return r
	}
	const m, h = time.Minute, time.Hour
	for name, c := range map[string]struct {
		list []testRecord
		want *assureCombo
	}{
		"nothing asked yet: the first thing through the air": {nil, &tunnel},
		"what had none is passed over, and the AP due still": {[]testRecord{rec(tunnel, 16*m, "none")}, &own},
		"measured a quarter of an hour ago: not due":         {[]testRecord{rec(own, 16*m, "got"), rec(tunnel, 32*m, "none")}, nil},
		"due again: the radio never measured, through what is not known to have none": {
			[]testRecord{rec(own, 6*h, "got"), rec(otherTunnel, 6*h+30*m, "none"), rec(tunnel, 7*h, "none")}, &other},
		"due again: the radio measured longest ago, through what measured": {
			[]testRecord{rec(other, 6*h, "got"), rec(own, 7*h, "got"), rec(tunnel, 8*h, "none")}, &own},
		"a later test that had none does not undo a radio's measurement": {
			[]testRecord{rec(tunnel, 6*h, "none"), rec(other, 6*h+30*m, "got"), rec(own, 7*h, "got")}, &own},
		"nothing known to measure, and one tried ten minutes ago: not now": {
			[]testRecord{rec(other, 10*m, "none"), rec(otherTunnel, 20*m, "none"), rec(own, 30*m, "none"), rec(tunnel, 40*m, "none")}, nil},
		"nothing known to measure, the wait over: the one tried longest ago": {
			[]testRecord{rec(other, 6*h, "none"), rec(otherTunnel, 7*h, "none"), rec(tunnel, 8*h, "none"), rec(own, 9*h, "none")}, &own},
		"a test never made says nothing of its thing":   {[]testRecord{rec(tunnel, 16*m, "never")}, &tunnel},
		"one being made may measure yet: not due":       {[]testRecord{rec(own, 1*m, "open")}, nil},
		"what had none, then measured: measured it is":  {[]testRecord{rec(other, 5*h+30*m, "got"), rec(tunnel, 6*h, "got"), rec(tunnel, 7*h, "none")}, &tunnel},
		"what measured, then had none: passed over now": {[]testRecord{rec(tunnel, 6*h, "none"), rec(tunnel, 7*h, "got"), rec(other, 6*h+30*m, "got")}, &own},
	} {
		got, due := speedTurn(ap, ready, c.list, nil, nil, 4*time.Hour, now)
		switch {
		case c.want == nil && due:
			t.Errorf("%s: %+v, want none", name, got)
		case c.want != nil && (!due || got != *c.want):
			t.Errorf("%s: %+v (due %v), want %+v", name, got, due, *c.want)
		}
	}
	// Nothing to test through the air: no speed.
	if got, due := speedTurn(ap, []assureCombo{wire}, nil, nil, nil, 4*time.Hour, now); due {
		t.Errorf("over the wire alone: %+v", got)
	}
}
