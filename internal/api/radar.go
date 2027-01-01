package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The radar survey (0490): what an AP's scan radio heard on the DFS channels
// the AP is not using.

// radarHours is the longest span GET /v1/radar reads, the 30 days the looks
// are kept unless set, and radarSpan what it reads unless asked: radar is
// rare, and a look hears one block for under a minute.
const (
	radarHours = 720
	radarSpan  = 336
)

// radarState is how the survey does on an AP that has it on: what its daemon
// is doing, why airscan refused a look where it did, and its latest looks.
type radarState struct {
	State string                 `json:"state"`
	Why   string                 `json:"why,omitempty"`
	Looks []conditions.RadarLook `json:"looks,omitempty"`
}

// radarStates: listening; waiting for its turn or for room between scans;
// held in a test window; no-radio, no scan radio that can; no-room, one set
// to scan too often; no-channels, none the country has; refused by airscan;
// and stopped, its daemon saying nothing.
var radarStates = map[string]bool{"listening": true, "waiting": true, "held": true, "no-radio": true, "no-room": true, "no-channels": true,
	"refused": true, "stopped": true}

// dfsChannel says whether a 5 GHz channel is one shared with radar.
func dfsChannel(c int) bool {
	return (c >= 52 && c <= 64 || c >= 100 && c <= 144) && c%4 == 0
}

// check holds what an AP says of its survey to what the agent writes.
func (r *radarState) check() error {
	if r == nil {
		return nil
	}
	bad := badRequest("radar: a state, why in at most 200 printable characters, and at most 24 looks, each when, a block of DFS channels at most 80 MHz wide, 0 to 120 seconds, and whether radar was found")
	if !radarStates[r.State] || !shortText(r.Why, 200) || len(r.Looks) > 24 {
		return bad
	}
	for _, l := range r.Looks {
		if l.At < 0 || !dfsChannel(l.Low) || !dfsChannel(l.High) || l.High < l.Low || l.High-l.Low > 12 || l.Seconds < 0 || l.Seconds > 120 {
			return bad
		}
	}
	return nil
}

// kept is the looks to keep at now: those of an AP whose clock is right, or
// was while it made them.
func (r *radarState) kept(now time.Time) []conditions.RadarLook {
	if r == nil {
		return nil
	}
	var out []conditions.RadarLook
	for _, l := range r.Looks {
		if at := time.Unix(l.At, 0); at.After(now.Add(-48*time.Hour)) && at.Before(now.Add(5*time.Minute)) {
			out = append(out, l)
		}
	}
	return out
}

// radarChanges is each time the survey found radar since the AP's last
// report (0490).
func radarChanges(prevAt time.Time, old, cur *radarState, at func(kind, format string, args ...any) conditions.APEvent) []conditions.APEvent {
	if cur == nil {
		return nil
	}
	was := map[conditions.RadarLook]bool{}
	if old != nil {
		for _, l := range old.Looks {
			was[l] = true
		}
	}
	var out []conditions.APEvent
	for _, l := range cur.Looks {
		when := time.Unix(l.At, 0)
		if !l.Hit || was[l] || when.Before(prevAt.Add(-5*time.Minute)) {
			continue
		}
		e := at("scan-radio", "the radar survey found radar on channels %s: no radio here may use them for 30 minutes", channelRange(l.Low, l.High))
		if when.Before(e.At) {
			e.At = when
		}
		out = append(out, e)
	}
	return out
}

func channelRange(low, high int) string {
	if low == high {
		return fmt.Sprint(low)
	}
	return fmt.Sprintf("%d–%d", low, high)
}

// radarBlock is what the looks at one block came to.
type radarBlock struct {
	Low     int        `json:"low"`
	High    int        `json:"high"`
	Looks   int        `json:"looks"`
	Seconds int64      `json:"seconds"`
	Hits    int        `json:"hits"`
	LastHit *time.Time `json:"last_hit"`
}

// radarAP is one AP's blocks, by channel.
type radarAP struct {
	AP     hierarchy.NodeID `json:"ap"`
	Name   string           `json:"ap_name"`
	Blocks []radarBlock     `json:"blocks"`
}

// radarView is what the radar survey heard (0490) on the APs the caller may
// view, below one Locations node where ?under= names it, over the last
// ?hours= (336 unless set, at most 720): GET /v1/radar.
func (s *Server) radarView(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, radarSpan, radarHours)
	if err != nil {
		return err
	}
	rows, err := s.conds.RadarSince(mayView(c, hierarchy.NodeID(r.URL.Query().Get("under"))), time.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		return err
	}
	name := namer(c.state.Org.Locations)
	aps := []radarAP{}
	for _, b := range rows {
		if len(aps) == 0 || aps[len(aps)-1].AP != b.AP {
			aps = append(aps, radarAP{AP: b.AP, Name: name(b.AP)})
		}
		a := &aps[len(aps)-1]
		blk := radarBlock{Low: b.Low, High: b.High, Looks: b.Looks, Seconds: b.Seconds, Hits: b.Hits}
		if b.LastHit > 0 {
			t := time.Unix(b.LastHit, 0).UTC()
			blk.LastHit = &t
		}
		a.Blocks = append(a.Blocks, blk)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hours": hours, "aps": aps})
	return nil
}
