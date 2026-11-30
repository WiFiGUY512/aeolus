package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// How each AP has held up on the firmware it runs (0396): since it came up
// on its build, the times it restarted, the times a radio's firmware
// crashed, and the minutes its radios have no record of. A build is tried
// on some APs before it is given to all; this is what says how that went,
// and no one has to ask each AP.

const (
	// soakKept is how far back the record reaches: as long as the radios'
	// minutes are kept. The alerts that ended are kept as long, what
	// happened to the APs longer.
	soakKept = radioMinutesKeep
	// soakListed is how many restarts, crashes and gaps are listed of each
	// AP or radio, the newest.
	soakListed = 50
	// soakTail is how old a radio's last minute may be before the minutes
	// since are missing: a minute comes within seconds of its end, and one
	// the AP could not send is sent with the next.
	soakTail = 3 * time.Minute
	// soakFresh is how new an AP's report must be to say which of its
	// radios should be on the air now. An AP whose last is older is not
	// heard from: of its radios' minutes since, nothing is said.
	soakFresh = 15 * time.Minute
	// A gap of up to soakUpdateMost minutes that an agent update's news
	// follows within soakUpdateAfter of its end is the record's and not the
	// radio's: before 0395 an update's restart of the daemon could cost
	// the minute it fell in.
	soakUpdateMost  = 2
	soakUpdateAfter = 3 * time.Minute
	// A gap or restart all in the AP's maintenance (0414) is a test
	// window's or a flash's: one runs from soakHeldBefore before it was set,
	// as a window is set just before its work, to soakHeldAfter after it
	// ended, as the AP's radios come back.
	soakHeldBefore = 2 * time.Minute
	soakHeldAfter  = 5 * time.Minute
	// soakFor is how long what was worked out of an AP is given again
	// before it is worked out anew: every minute of its radios is read for
	// it, and a page that shows it asks every few seconds.
	soakFor = 2 * time.Minute
)

// soakBook is what was last worked out of each AP, by the AP and the time
// it was asked since ("" for its own), and when.
type soakBook struct {
	mu   sync.Mutex
	held map[string]soakHeld
}

type soakHeld struct {
	at time.Time
	ap *soakAP
}

// of is what the book holds of key, where it is from the last soakFor.
func (b *soakBook) of(key string, now time.Time) (*soakAP, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h, ok := b.held[key]
	if !ok || now.Sub(h.at) > soakFor || now.Before(h.at) {
		return nil, false
	}
	return h.ap, true
}

// keep has the book hold a for key, and lets go of what is older than
// soakFor: a time asked since is seldom asked twice.
func (b *soakBook) keep(key string, a *soakAP, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held == nil {
		b.held = map[string]soakHeld{}
	}
	for k, h := range b.held {
		if now.Sub(h.at) > soakFor {
			delete(b.held, k)
		}
	}
	b.held[key] = soakHeld{at: now, ap: a}
}

// soakEvent is a restart: when, what the AP's timeline says of it, and
// whether it was in the AP's maintenance (0414): a test window's or a
// flash's, made on purpose, which says nothing of the build.
type soakEvent struct {
	At          time.Time `json:"at"`
	Text        string    `json:"text"`
	Maintenance bool      `json:"maintenance,omitempty"`
}

// soakCrash is a spell of a radio's firmware crashing, as its alert was
// logged: when it began and ended, and which radio, by the alert's key.
type soakCrash struct {
	At    time.Time  `json:"at"`
	Ended *time.Time `json:"ended,omitempty"`
	Key   string     `json:"key"`
	Text  string     `json:"text"`
}

// soakGap is a run of minutes a radio has no record of: its first, how
// many, whether an agent update explains it, whether it was all in the
// AP's maintenance (0414), whether the radio had no network to have on the
// air then (idle, 0414), and whether it still goes on.
type soakGap struct {
	At          time.Time `json:"at"`
	Minutes     int       `json:"minutes"`
	Update      bool      `json:"update,omitempty"`
	Maintenance bool      `json:"maintenance,omitempty"`
	Idle        bool      `json:"idle,omitempty"`
	Ongoing     bool      `json:"ongoing,omitempty"`
}

// soakRadio is one radio's minutes since the AP's since: how many there
// are, how many are missing (missed), how many more are missing at agent
// updates (at_updates) and in the AP's maintenance (at_maintenance, 0414),
// its first and last, and the gaps, the newest first. Ended says its
// minutes stopped and the AP's report gives it no networks to have on the
// air: taken out of service, which is no gap.
type soakRadio struct {
	Radio         string    `json:"radio"`
	Band          string    `json:"band"`
	Minutes       int       `json:"minutes"`
	Missed        int       `json:"missed"`
	AtUpdates     int       `json:"at_updates,omitempty"`
	AtMaintenance int       `json:"at_maintenance,omitempty"`
	AtIdle        int       `json:"at_idle,omitempty"`
	First         time.Time `json:"first"`
	Last          time.Time `json:"last"`
	Ended         bool      `json:"ended,omitempty"`
	Gaps          []soakGap `json:"gaps,omitempty"`
}

// soakAP is how one AP has held up since since. SinceIs says what since
// is: "flashed", the restart it came up on its build at; "asked", the time
// the caller gave; or "record", as far back as what is kept of it goes,
// its build being older than that or not told apart. Reported is when it
// last reported; SteadySince is left out while a radio's minutes are
// missing now, and of an AP not heard from, of which no one can say.
type soakAP struct {
	AP          hierarchy.NodeID `json:"ap"`
	Name        string           `json:"name"`
	Board       string           `json:"board,omitempty"`
	Release     string           `json:"release,omitempty"`
	Build       string           `json:"build,omitempty"`
	Since       time.Time        `json:"since"`
	SinceIs     string           `json:"since_is"`
	Reported    time.Time        `json:"reported"`
	UpSince     *time.Time       `json:"up_since,omitempty"`
	Restarts    []soakEvent      `json:"restarts"`
	Crashes     []soakCrash      `json:"fw_crashes"`
	Radios      []soakRadio      `json:"radios"`
	SteadySince *time.Time       `json:"steady_since,omitempty"`
}

// firmwareBuilt names the build an AP runs as closely as it says it: a
// port build's tag where its image names one (0260), which tells two
// builds of one OpenWrt revision apart, else its release. "" where it says
// neither.
func firmwareBuilt(f *firmwareState) string {
	if f == nil {
		return ""
	}
	if f.Build != "" {
		return f.Build
	}
	return f.release()
}

// soakUpTo is the time what happened to an AP is read before, to have all
// of it up to now: what happened in this very millisecond too, which a
// clock that ticks coarsely makes of a moment ago.
func soakUpTo(now time.Time) time.Time { return now.Add(time.Second) }

// soakSince is when an AP came up on the build it runs: the latest restart
// before which it reported another. Where none of the restarts kept is
// such a one, or what it ran before is not said, it is as far back as what
// is kept of the AP goes, and is "record". restarts are the newest first.
func (s *Server) soakSince(id hierarchy.NodeID, cur *firmwareState, restarts []conditions.APEvent, now, keep time.Time) (time.Time, string, error) {
	if runs := firmwareBuilt(cur); runs != "" {
		for _, r := range restarts {
			before, err := s.conds.StateBefore(id, r.At)
			if err != nil {
				return keep, "", err
			}
			if before == nil {
				break
			}
			ran := firmwareBuilt(firmwareOf(before.Report))
			if ran == "" {
				break
			}
			if ran != runs {
				return r.At, "flashed", nil
			}
		}
	}
	first, err := s.conds.EventsBefore(id, soakUpTo(now), []string{"first"}, 1)
	if err != nil {
		return keep, "", err
	}
	if len(first) > 0 && first[0].At.After(keep) {
		return first[0].At, "record", nil
	}
	return keep, "record", nil
}

// soakRadios is each radio's minutes as its soak says them, whether one of
// them sends no minutes now though it should be on the air, and the end of
// the latest gap that no agent update and no maintenance explains, or the
// zero time. updates are when the agent's updates were heard of; held says
// whether a run of time was all in the AP's maintenance (0414), and may be
// nil; serves is which radios the AP's last report gives networks to have
// on the air, and fresh whether that report is new enough to say so; idle
// says whether a radio had no network to have on the air in a gap, by the
// AP's report from within it (0414), and may be nil.
func soakRadios(spans []conditions.RadioSpan, updates []time.Time, held func(from, to time.Time) bool, idle func(radio string, from, to time.Time) bool, serves map[string]bool, fresh bool, now time.Time) ([]soakRadio, bool, time.Time) {
	if held == nil {
		held = func(time.Time, time.Time) bool { return false }
	}
	if idle == nil {
		idle = func(string, time.Time, time.Time) bool { return false }
	}
	out := []soakRadio{}
	var ongoing bool
	var last time.Time
	for _, sp := range spans {
		r := soakRadio{Radio: sp.Radio, Band: sp.Band, Minutes: sp.Minutes, First: sp.First, Last: sp.Last}
		for _, g := range sp.Gaps {
			end := g.At.Add(time.Duration(g.Minutes) * time.Minute)
			sg := soakGap{At: g.At, Minutes: g.Minutes}
			sg.Update = g.Minutes <= soakUpdateMost && slices.ContainsFunc(updates, func(u time.Time) bool {
				return !u.Before(g.At) && u.Before(end.Add(soakUpdateAfter))
			})
			sg.Maintenance = !sg.Update && held(g.At, end)
			sg.Idle = !sg.Update && !sg.Maintenance && idle(sp.Radio, g.At, end)
			if sg.Update {
				r.AtUpdates += g.Minutes
			} else if sg.Maintenance {
				r.AtMaintenance += g.Minutes
			} else if sg.Idle {
				r.AtIdle += g.Minutes
			} else {
				r.Missed += g.Minutes
				if end.After(last) {
					last = end
				}
			}
			r.Gaps = append(r.Gaps, sg)
		}
		// Its last minute is old: missing since, where the AP says the
		// radio has networks to have on the air; else it was taken out of
		// service, and its record ends there. Of an AP not heard from,
		// neither is said.
		if since := sp.Last.Add(time.Minute); fresh && now.Sub(since) > soakTail {
			if n := int(now.Sub(since) / time.Minute); serves[sp.Radio] && held(since, now) {
				// Off the air in the AP's maintenance now (0414): a test
				// window's doing, not the build's.
				r.Gaps = append(r.Gaps, soakGap{At: since, Minutes: n, Maintenance: true, Ongoing: true})
				r.AtMaintenance += n
			} else if serves[sp.Radio] {
				r.Gaps = append(r.Gaps, soakGap{At: since, Minutes: n, Ongoing: true})
				r.Missed += n
				ongoing = true
			} else {
				r.Ended = true
			}
		}
		slices.Reverse(r.Gaps)
		if len(r.Gaps) > soakListed {
			r.Gaps = r.Gaps[:soakListed]
		}
		out = append(out, r)
	}
	return out, ongoing, last
}

// soakServes is which radios a report gives networks to have on the air
// (0216). An agent says how many a radio should have only of one that has
// some, so where any radio of the report says it, one that does not has
// none (0414): the Gate's 5 GHz once it was turned off, a C-460's 6 GHz
// with no network on it. Of an agent that says it of none, a radio that
// is up.
func soakServes(radios []radioState) map[string]bool {
	says := slices.ContainsFunc(radios, func(r radioState) bool { return r.BSSWant != nil })
	out := map[string]bool{}
	for _, r := range radios {
		switch {
		case r.BSSWant != nil:
			out[r.Radio] = *r.BSSWant > 0
		case says:
			out[r.Radio] = false
		default:
			out[r.Radio] = r.Up != nil && *r.Up
		}
	}
	return out
}

// soak is how one AP has held up, or nil where it never reported. asked
// is the time the caller wants it since, or nil for since it came up on
// its build.
func (s *Server) soak(st *change.State, id hierarchy.NodeID, asked *time.Time, now time.Time) (*soakAP, error) {
	l, err := s.conds.Latest(id)
	if err != nil || l.State == nil {
		return nil, err
	}
	var rep struct {
		Uptime int64        `json:"uptime"`
		Radios []radioState `json:"radios"`
	}
	_ = json.Unmarshal(l.State.Report, &rep)
	keep := now.Add(-soakKept)
	n, _ := st.Org.Locations.Node(id)
	a := &soakAP{AP: id, Name: n.Name, Since: keep, SinceIs: "record", Reported: l.State.At, Restarts: []soakEvent{}, Crashes: []soakCrash{}}
	fw := firmwareOf(l.State.Report)
	if fw != nil {
		a.Board, a.Release, a.Build = fw.Board, fw.release(), fw.Build
	}
	if rep.Uptime > 0 {
		t := l.State.At.Add(-time.Duration(rep.Uptime) * time.Second)
		a.UpSince = &t
	}
	restarts, err := s.conds.EventsBefore(id, soakUpTo(now), []string{"restart"}, soakListed+1)
	if err != nil {
		return nil, err
	}
	restarts = slices.DeleteFunc(restarts, func(e conditions.APEvent) bool { return !e.At.After(keep) })
	if asked != nil {
		if asked.After(keep) {
			a.Since, a.SinceIs = *asked, "asked"
		}
	} else if a.Since, a.SinceIs, err = s.soakSince(id, fw, restarts, now, keep); err != nil {
		return nil, err
	}
	steady := a.Since
	later := func(t time.Time) {
		if t.After(steady) {
			steady = t
		}
	}
	// The AP's maintenance since (0414): a test window, or a flash by hand,
	// is what someone did on purpose. Each runs from a little before it was
	// set, as a window is set just before its work, to a few minutes after
	// it ended, as the AP's radios come back.
	spells, err := s.conds.SpellsSince(id, a.Since)
	if err != nil {
		return nil, err
	}
	held := func(from, to time.Time) bool {
		return slices.ContainsFunc(spells, func(sp conditions.Spell) bool {
			end := now
			if sp.Ended != nil {
				end = sp.Ended.Add(soakHeldAfter)
			}
			return !from.Before(sp.Began.Add(-soakHeldBefore)) && !to.After(end)
		})
	}
	for _, r := range restarts {
		if r.At.After(a.Since) && len(a.Restarts) < soakListed {
			e := soakEvent{At: r.At, Text: r.Text, Maintenance: held(r.At, r.At)}
			a.Restarts = append(a.Restarts, e)
			if !e.Maintenance {
				later(r.At)
			}
		}
	}
	crashes, err := s.conds.AlertsOfKind(id, "fw-crash", a.Since, soakListed)
	if err != nil {
		return nil, err
	}
	for _, c := range crashes {
		text := c.Short
		if text == "" {
			text = c.Message
		}
		a.Crashes = append(a.Crashes, soakCrash{At: c.Began, Ended: c.Ended, Key: c.Key, Text: text})
		later(c.Began)
	}
	events, err := s.conds.EventsBefore(id, soakUpTo(now), []string{"agent"}, 500)
	if err != nil {
		return nil, err
	}
	var updates []time.Time
	for _, e := range events {
		if e.At.After(a.Since) {
			updates = append(updates, e.At)
		}
	}
	spans, err := s.conds.RadioSpans(id, a.Since)
	if err != nil {
		return nil, err
	}
	fresh := now.Sub(l.State.At) <= soakFresh
	var ongoing bool
	var gapEnd time.Time
	// Whether a radio had no network to have on the air in a gap (0414),
	// by the AP's last report from within it: a radio between test
	// networks, as a C-460's 6 GHz with none of its own, sends no minutes,
	// which is no fault. Where no report came in the gap, it is not known.
	idle := func(radio string, from, to time.Time) bool {
		st, err := s.conds.StateBefore(id, to)
		if err != nil || st == nil || st.At.Before(from) {
			return false
		}
		var r struct {
			Radios []radioState `json:"radios"`
		}
		if json.Unmarshal(st.Report, &r) != nil {
			return false
		}
		serves, ok := soakServes(r.Radios)[radio]
		return ok && !serves
	}
	a.Radios, ongoing, gapEnd = soakRadios(spans, updates, held, idle, soakServes(rep.Radios), fresh, now)
	later(gapEnd)
	if fresh && !ongoing {
		a.SteadySince = &steady
	}
	return a, nil
}

// firmwareSoak is how the APs the caller may view have held up on the
// firmware they run: GET /v1/firmware/soak, with ?under= those below a
// Locations node, and ?since= a time to count from in place of each AP's
// own.
func (s *Server) firmwareSoak(w http.ResponseWriter, r *http.Request, c call) error {
	now := time.Now().UTC()
	var asked *time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil || t.After(now) {
			return badRequest("since: a time as 2026-11-12T03:00:00Z, and not after now")
		}
		asked = &t
	}
	out := []*soakAP{}
	for _, id := range mayView(c, hierarchy.NodeID(r.URL.Query().Get("under"))) {
		key := string(id) + " " + r.URL.Query().Get("since")
		a, ok := s.soaks.of(key, now)
		if !ok {
			var err error
			if a, err = s.soak(c.state, id, asked, now); err != nil {
				return err
			}
			s.soaks.keep(key, a, now)
		}
		if a != nil {
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"aps": out, "kept_hours": int(soakKept / time.Hour)})
	return nil
}
