package api

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
)

// The firmware a folder's APs run, and the manager's flashing of them in
// turn (0367): a folder names the releases its APs run; each AP runs the
// first of them that has an image for its board; and the manager flashes
// those that run another, in the folder's hours, one at a time of those the
// releases are named for together, the next only once the last is back,
// runs the release and is well.

const (
	// FirmwareReleasesPath is the Locations field that names the releases
	// a folder's APs run; FirmwareWindowsPath, the hours the manager may
	// flash one in.
	FirmwareReleasesPath hierarchy.Path = "system.firmware.releases"
	FirmwareWindowsPath  hierarchy.Path = "system.firmware.windows"

	// firmwareWindow is the hours an AP may be flashed in where none are
	// set, by its own time.
	firmwareWindow = "02:00-05:00"
	// firmwareSettle is how long an AP that came back on the release must
	// have been up, its networks on the air, before the next is flashed.
	firmwareSettle = 10 * time.Minute
	// firmwareAftermath is how long after a flash was asked a start of
	// the AP is taken to be the flash's own.
	firmwareAftermath = 45 * time.Minute
	// firmwareRetry is how long an AP that never took a flash up is left
	// before it is asked again.
	firmwareRetry = 30 * time.Minute
	// firmwareHeard is how lately an AP must have called to be asked.
	firmwareHeard = 3 * time.Minute
	// firmwareActor is who asks for a flash the manager asks by itself.
	firmwareActor = "aeolus"
)

// How an AP stands in its folder's rollout.
const (
	fwUnknown  = "unknown"   // its agent does not say which image it runs
	fwNoImage  = "no-image"  // none of the releases has an image for its board
	fwCurrent  = "current"   // it runs the release
	fwWaiting  = "waiting"   // it runs another, and waits to be flashed
	fwAsked    = "asked"     // a flash is asked of it, and it checks the image
	fwFlashing = "flashing"  // it said it flashes, and is not back yet
	fwSettling = "settling"  // it is back on the release, and not yet said to be well
	fwRefused  = "refused"   // its own checks turned the image down
	fwNotTaken = "not-taken" // it came back on another release, or never restarted
	fwNotBack  = "not-back"  // it has not been heard from since it said it flashes
)

// fwBusy are the standings that hold the rest of a rollout back: one AP at
// a time, and the next only once the last is well.
var fwBusy = map[string]bool{fwAsked: true, fwFlashing: true, fwSettling: true, fwNotTaken: true, fwNotBack: true}

// firmwareWant is what an AP's folders say of its firmware: the releases,
// the node they are named at, and the hours it may be flashed in.
type firmwareWant struct {
	From     hierarchy.NodeID
	Releases []string
	Windows  []string
	Zone     string
}

// FirmwareKindPath is the field that names the releases the APs of one
// kind run (0425): boards.<board>.system.firmware.releases.
func FirmwareKindPath(board string) hierarchy.Path {
	return change.BoardPath(board, FirmwareReleasesPath)
}

// firmwareKindOf says which kind of AP p names the releases of, where it is
// a kind's FirmwareKindPath.
func firmwareKindOf(p hierarchy.Path) (string, bool) {
	rest, ok := strings.CutPrefix(string(p), change.BoardsPrefix)
	if !ok {
		return "", false
	}
	board, field, ok := strings.Cut(rest, ".")
	if !ok || board == "" || field != string(FirmwareReleasesPath) {
		return "", false
	}
	return library.Board(board), true
}

// firmwareWants is what an AP's folders say of its firmware; ok is false
// where they name no release. Its kind's own releases (0425) go in place of
// those named for every kind on the same folder or above; those named on
// the AP itself, or closer to it, are its own.
func firmwareWants(st *change.State, ap hierarchy.NodeID) (firmwareWant, bool) {
	t := st.Org.Locations
	r, ok := st.ResolveKind(ap, st.Board(ap), FirmwareReleasesPath, false)
	if !ok {
		return firmwareWant{}, false
	}
	w := firmwareWant{From: r.From, Releases: textList(r.Value)}
	if len(w.Releases) == 0 {
		return firmwareWant{}, false
	}
	if v, ok := t.Resolve(ap, FirmwareWindowsPath); ok {
		w.Windows = textList(v.Value)
	}
	if len(w.Windows) == 0 {
		w.Windows = []string{firmwareWindow}
	}
	if v, ok := t.Resolve(ap, "system.tz"); ok {
		switch z := v.Value.(type) {
		case string:
			w.Zone = z
		case json.RawMessage:
			_ = json.Unmarshal(z, &w.Zone)
		}
	}
	return w, true
}

// open says whether an AP may be flashed at now, by its folders' hours.
func (w firmwareWant) open(now time.Time) bool {
	return slices.ContainsFunc(w.Windows, func(b string) bool { return blockOpen(b, w.Zone, now) })
}

// checkFirmwareReleases refuses a release the manager keeps no image of,
// when it is named; and, named for one kind of AP (0425), a release it
// keeps no image of for that board. Replaying old changes never checks,
// so a release since let go stays a valid past change (as an agent's,
// 0079).
func (s *Server) checkFirmwareReleases(raw json.RawMessage, board string) error {
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil || s.firmware == nil {
		return nil // the schema says what form it takes
	}
	images := s.images()
	var names, fits []string
	for _, r := range firmware.Releases(images) {
		names = append(names, r.ID)
		if _, ok := firmware.Fit(images, r.ID, board); ok {
			fits = append(fits, r.ID)
		}
	}
	for _, id := range list {
		// A release named without its build names any build of it (0427),
		// as every name did before.
		if !slices.ContainsFunc(names, func(n string) bool { return firmware.Names(id, n) }) {
			if len(names) == 0 {
				return badRequest("the manager keeps no image of %s: it keeps none at all. Give it the release's images first, on the Org's Settings", id)
			}
			return badRequest("the manager keeps no image of %s; it has %s", id, strings.Join(names, ", "))
		}
		if _, ok := firmware.Fit(images, id, board); board != "" && !ok {
			if len(fits) == 0 {
				return badRequest("the manager keeps no image of %s for %s: it keeps none for that kind of AP. Give it one first, on the Org's Settings", id, board)
			}
			return badRequest("the manager keeps no image of %s for %s; for it, it has %s", id, board, strings.Join(fits, ", "))
		}
	}
	return nil
}

// rolloutAP is what the manager knows of one AP whose folders name
// releases, and how it stands.
type rolloutAP struct {
	ID       hierarchy.NodeID
	Name     string
	Want     firmwareWant
	Runs     *firmwareState     // nil where its agent does not say
	Named    string             // the first of its releases that has an image for its board, as it is named (0427)
	Image    *firmware.Image    // the image for it, of that release
	Last     *conditions.Action // its latest flash, asked by anyone
	Seen     time.Time          // when it last called
	Reported time.Time          // its latest state report
	Up       time.Duration      // how long it had been up then
	Well     bool               // its latest report has every serving radio up with its networks
	Clients  int
	Held     bool // in a test window (0344)
	Maint    bool // in maintenance (0218)

	State string
	Why   string // what it waits for, or why it was not flashed
}

// release is the build the AP is flashed with: its image's, or "". It runs
// what is named where it runs any build that names (0427).
func (a *rolloutAP) release() string {
	if a.Image == nil {
		return ""
	}
	return a.Image.Release()
}

// stand works out how an AP stands in its rollout at now.
func (a *rolloutAP) stand(now time.Time) {
	a.State, a.Why = "", ""
	switch {
	case a.Runs == nil:
		a.State, a.Why = fwUnknown, "its agent does not say which image it runs"
		return
	case a.Image == nil:
		a.State, a.Why = fwNoImage, "none of the releases has an image for its board, "+a.Runs.Board
		return
	}
	// What it should run, as named, and what it runs, by build (0427).
	want, runs := a.Named, a.Runs.name()
	// Its latest flash, where that was of the release it should run.
	if l := a.Last; l != nil {
		var ask firmwareAsk
		_ = json.Unmarshal(l.Params, &ask)
		mine := firmware.Names(want, ask.Release)
		// A flash with another release, as one asked from its page, that
		// is still under way: it is let finish, and is the one AP of its
		// rollout that is busy.
		if !mine {
			switch flashState(*l, ask.Release, runs, a.Reported, a.Up, now) {
			case "asked", "flashing":
				a.State, a.Why = fwAsked, "a flash with "+ask.Release+", asked of it apart from its folders, is under way"
				return
			}
		}
		if mine {
			switch fs := flashState(*l, ask.Release, runs, a.Reported, a.Up, now); fs {
			case "asked":
				a.State = fwAsked
				return
			case "flashing":
				a.State = fwFlashing
				return
			case "not-taken":
				a.State, a.Why = fwNotTaken, "it runs "+runs+" after its flash"
				if a.Reported.Add(-a.Up).Before(l.At) {
					a.Why = "it said it flashes, and never restarted"
				}
				return
			case "not-back":
				a.State, a.Why = fwNotBack, "it has not been heard from since it said it flashes"
				return
			case "refused":
				// Its own checks turned this image down: not asked again
				// until there is another.
				if ask.SHA256 == a.Image.SHA256 && !firmware.Runs(want, runs) {
					a.State, a.Why = fwRefused, l.Result
					return
				}
			case "expired":
				if !firmware.Runs(want, runs) && now.Sub(l.At) < firmwareRetry {
					a.State, a.Why = fwWaiting, "it did not take the last asking up; it is asked again later"
					return
				}
			case "flashed":
				// Back on the release: well once it has been up a while
				// with its networks on the air. Only of its first start
				// after the flash: a restart long after is not the
				// flash's, and holds no other AP back.
				if a.Reported.Add(-a.Up).Sub(l.At) < firmwareAftermath && (a.Up < firmwareSettle || !a.Well) {
					a.State = fwSettling
					if !a.Well {
						a.Why = "its radios are not all up with their networks"
					}
					return
				}
			}
		}
	}
	if firmware.Runs(want, runs) {
		a.State = fwCurrent
		return
	}
	a.State = fwWaiting
	switch {
	case a.Held:
		a.Why = "it is in a test window, and holds still"
	case a.Maint:
		a.Why = "it is in maintenance"
	case now.Sub(a.Seen) > firmwareHeard:
		a.Why = "it has not called lately"
	case !a.Want.open(now):
		a.Why = "its hours: " + strings.Join(a.Want.Windows, ", ")
	}
}

// ready says whether an AP that waits may be asked now: nothing of its own
// holds it back.
func (a *rolloutAP) ready() bool { return a.State == fwWaiting && a.Why == "" }

// rollout is every AP whose folders name releases, as each stands at now,
// by AP; and, of those the releases are named for at one node, which holds
// the others back, if one does.
func (s *Server) rollout(st *change.State, now time.Time) (map[hierarchy.NodeID]*rolloutAP, map[hierarchy.NodeID]*rolloutAP) {
	out := map[hierarchy.NodeID]*rolloutAP{}
	if s.firmware == nil || st == nil {
		return out, nil
	}
	t := st.Org.Locations
	var images []firmware.Image
	var last map[hierarchy.NodeID]conditions.Action
	for _, id := range t.APs() {
		want, ok := firmwareWants(st, id)
		if !ok {
			continue
		}
		if images == nil {
			images = s.images()
			var err error
			if last, err = s.conds.LatestActions("firmware"); err != nil {
				slog.Error("firmware: reading the flashes asked", "err", err)
				return out, nil
			}
		}
		n, _ := t.Node(id)
		a := &rolloutAP{ID: id, Name: n.Name, Want: want, Held: heldAt(st, id, now)}
		if m, ok := apMaintenance(st, id); ok && m.In(now) {
			a.Maint = true
		}
		if l, err := s.conds.Latest(id); err == nil {
			if l.Seen != nil {
				a.Seen = l.Seen.At
			}
			if l.State != nil {
				a.Runs, a.Reported = firmwareOf(l.State.Report), l.State.At
				a.Up, a.Well, a.Clients = reportStanding(l.State.Report)
			}
		}
		if a.Runs != nil {
			for _, rel := range want.Releases {
				if img, ok := firmware.Fit(images, rel, a.Runs.Board); ok {
					a.Named, a.Image = rel, &img
					break
				}
			}
		}
		if act, ok := last[id]; ok {
			a.Last = &act
		}
		a.stand(now)
		out[id] = a
	}
	// One AP at a time of those the releases are named for at one node: an
	// AP that is mid-flash, or came back wrong, holds the others back. One
	// in maintenance is passed over: a person has taken it in hand.
	busy := map[hierarchy.NodeID]*rolloutAP{}
	for _, a := range sortedRollout(out) {
		if fwBusy[a.State] && !a.Maint && busy[a.Want.From] == nil {
			busy[a.Want.From] = a
		}
	}
	for _, a := range out {
		if b := busy[a.Want.From]; b != nil && b != a && a.ready() {
			a.Why = "its turn, after " + b.Name
		}
	}
	return out, busy
}

// sortedRollout is a rollout's APs in a steady order: by ID.
func sortedRollout(all map[hierarchy.NodeID]*rolloutAP) []*rolloutAP {
	out := make([]*rolloutAP, 0, len(all))
	for _, a := range all {
		out = append(out, a)
	}
	slices.SortFunc(out, func(x, y *rolloutAP) int { return cmp.Compare(x.ID, y.ID) })
	return out
}

// reportStanding reads from an AP's state report how long it had been up,
// whether every radio that serves networks is up with all of them, and how
// many clients are on it.
func reportStanding(report json.RawMessage) (up time.Duration, well bool, clients int) {
	var r struct {
		Uptime int64 `json:"uptime"`
		Radios []struct {
			Up      *bool `json:"up"`
			Clients int   `json:"clients"`
			BSS     *int  `json:"bss"`
			BSSWant *int  `json:"bss_want"`
		} `json:"radios"`
	}
	if json.Unmarshal(report, &r) != nil {
		return 0, false, 0
	}
	well = true
	for _, rd := range r.Radios {
		clients += rd.Clients
		if rd.BSSWant != nil && *rd.BSSWant > 0 && (rd.Up == nil || !*rd.Up || rd.BSS == nil || *rd.BSS < *rd.BSSWant) {
			well = false
		}
	}
	return time.Duration(r.Uptime) * time.Second, well, clients
}

// rolloutStep asks the next AP of each rollout to flash itself, where one
// may be asked at now: none of its rollout is mid-flash or came back
// wrong, and of those that wait and may be flashed now, the one with the
// fewest clients on it.
func (s *Server) rolloutStep(now time.Time) {
	st := s.log.Snapshot()
	all, busy := s.rollout(st, now)
	next := map[hierarchy.NodeID]*rolloutAP{}
	for _, a := range sortedRollout(all) {
		if !a.ready() || busy[a.Want.From] != nil {
			continue
		}
		if b := next[a.Want.From]; b == nil || a.Clients < b.Clients {
			next[a.Want.From] = a
		}
	}
	for _, a := range next {
		params, err := json.Marshal(firmwareAsk{SHA256: a.Image.SHA256, Size: a.Image.Size, Release: a.release(), Name: a.Image.Name})
		if err != nil {
			continue
		}
		act, err := s.conds.AddActionWith(a.ID, "firmware", "", firmwareActor, params)
		if err != nil {
			slog.Error("firmware: asking an AP to flash", "ap", a.ID, "err", err)
			continue
		}
		s.tellWaits(a.ID)
		slog.Info("flash asked", "ap", a.ID, "release", a.release(), "image", a.Image.SHA256, "by", firmwareActor, "id", act.ID, "clients", a.Clients, "from", a.Want.From)
	}
}

// Rollouts flashes the APs whose folders name releases, in turn (0367),
// looking every so often until ctx ends.
func (s *Server) Rollouts(ctx context.Context, every time.Duration) {
	if s.firmware == nil {
		return
	}
	nowAndEvery(ctx, every, func() { s.rolloutStep(time.Now()) })
}

// rolloutView is how an AP stands in its folders' rollout, for its page and
// the fleet's: the release it should run, the node that names it, how it
// stands and why; nil where its folders name none.
func rolloutView(a *rolloutAP) map[string]any {
	if a == nil {
		return nil
	}
	out := map[string]any{"from": a.Want.From, "releases": a.Want.Releases, "windows": a.Want.Windows, "state": a.State}
	// The release as named: one named without its build is any build of
	// it (0427), whichever its image is.
	if r := cmp.Or(a.Named, a.release()); r != "" {
		out["release"] = r
	}
	if a.Why != "" {
		out["why"] = a.Why
	}
	if a.Want.Zone != "" {
		out["zone"] = a.Want.Zone
	}
	return out
}

// firmwareRollout is how the APs the caller may view stand in their
// folders' rollouts: GET /v1/firmware/rollout, with ?under= those below a
// Locations node. Only the APs whose folders name releases are listed.
func (s *Server) firmwareRollout(w http.ResponseWriter, r *http.Request, c call) error {
	under := hierarchy.NodeID(r.URL.Query().Get("under"))
	all, _ := s.rollout(c.state, time.Now())
	out := []map[string]any{}
	for _, id := range mayView(c, under) {
		a := all[id]
		if a == nil {
			continue
		}
		v := rolloutView(a)
		v["ap"], v["name"], v["clients"] = a.ID, a.Name, a.Clients
		if a.Runs != nil {
			v["runs"], v["board"] = a.Runs.name(), a.Runs.Board
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"aps": out})
	return nil
}

// kindRelease is the releases a kind of AP runs at a node, as one field
// resolves there: the releases, the node they are named at, whether they
// are locked there, and the one of them its APs run: the first with an
// image for its board.
type kindRelease struct {
	Releases []string         `json:"releases"`
	From     hierarchy.NodeID `json:"from"`
	Locked   bool             `json:"locked,omitempty"`
	Release  string           `json:"release,omitempty"`
}

// pick sets the release a kind's APs run of those named, by the images.
func (k *kindRelease) pick(images []firmware.Image, board string) {
	if k == nil {
		return
	}
	for _, rel := range k.Releases {
		if _, ok := firmware.Fit(images, rel, board); ok {
			k.Release = rel
			return
		}
	}
}

// kindReleaseOf is r as a kindRelease; nil where nothing is named.
func kindReleaseOf(r hierarchy.Resolved, ok bool) *kindRelease {
	if !ok {
		return nil
	}
	return &kindRelease{Releases: releaseList(r.Value), From: r.From, Locked: r.Origin == hierarchy.OriginLocked}
}

// releaseList is a list of releases, empty and not null where none is
// named: an empty list named is "keep what it runs".
func releaseList(v hierarchy.Value) []string {
	if l := textList(v); l != nil {
		return l
	}
	return []string{}
}

// kindOffer is a release the manager keeps an image of for a kind of AP.
type kindOffer struct {
	ID       string `json:"id"`
	Dist     string `json:"dist,omitempty"`
	Version  string `json:"version"`
	Revision string `json:"revision"`
	Build    string `json:"build,omitempty"`
}

// firmwareKind is one kind of AP at a node (0425): its APs there and below
// and the releases they run, what is named for it on the node itself, what
// it runs there and what it would run with that unset, whether a lock above
// holds it, and the releases the manager keeps an image of for its board.
type firmwareKind struct {
	Board  string           `json:"board"`
	Model  string           `json:"model,omitempty"`
	Target string           `json:"target,omitempty"` // the target its APs run, as they say: what a source's images are by (0426)
	APs    int              `json:"aps"`
	Runs   map[string]int   `json:"runs,omitempty"`
	Path   hierarchy.Path   `json:"path"`
	Here   any              `json:"here"` // the list named on the node itself, or null
	Now    *kindRelease     `json:"now"`
	Above  *kindRelease     `json:"above"`
	Held   hierarchy.NodeID `json:"held,omitempty"` // the node whose lock holds it
	Offers []kindOffer      `json:"offers"`
}

// firmwareKinds is the firmware of each kind of AP at a Locations node
// (0425): GET /v1/firmware/kinds?at=, the Org's where none is named. A kind
// is listed where an AP of it is at the node or below, or where its
// releases are named on the node itself.
func (s *Server) firmwareKinds(w http.ResponseWriter, r *http.Request, c call) error {
	st := c.state
	t := st.Org.Locations
	at := hierarchy.NodeID(r.URL.Query().Get("at"))
	if at == "" {
		at = t.Root()
	}
	if _, ok := t.Node(at); !ok || !may(c, change.Locations, t, at, access.View) {
		return errNotFound
	}
	by := map[string]*firmwareKind{}
	kind := func(board string) *firmwareKind {
		k := by[board]
		if k == nil {
			k = &firmwareKind{Board: board, Path: FirmwareKindPath(board), Offers: []kindOffer{}}
			by[board] = k
		}
		return k
	}
	for _, ap := range t.APs() {
		if t.InIsolated(ap) || (ap != at && !slices.Contains(t.Ancestry(ap), at)) {
			continue
		}
		board := st.Board(ap)
		if board == "" {
			continue // it never said what it is
		}
		k := kind(board)
		k.APs++
		if k.Model == "" {
			k.Model = st.Model(ap)
		}
		if l, err := s.conds.Latest(ap); err == nil && l.State != nil {
			if f := firmwareOf(l.State.Report); f != nil {
				if k.Runs == nil {
					k.Runs = map[string]int{}
				}
				k.Runs[f.name()]++
				if k.Target == "" {
					k.Target = f.Target
				}
			}
		}
	}
	t.EachSet(func(node hierarchy.NodeID, p hierarchy.Path, _ hierarchy.Value) {
		if board, ok := firmwareKindOf(p); ok && node == at {
			kind(board)
		}
	})
	images := s.images()
	releases := firmware.Releases(images)
	out := make([]*firmwareKind, 0, len(by))
	for board, k := range by {
		if v, ok := t.Own(at, k.Path); ok {
			k.Here = releaseList(v)
		}
		k.Now = kindReleaseOf(st.ResolveKind(at, board, FirmwareReleasesPath, false))
		k.Above = kindReleaseOf(st.ResolveKind(at, board, FirmwareReleasesPath, true))
		k.Now.pick(images, board)
		k.Above.pick(images, board)
		// A lock above, on the kind's own or on what every kind runs,
		// holds what is named here (0092).
		for _, p := range []hierarchy.Path{k.Path, FirmwareReleasesPath} {
			if x, ok := t.Resolve(at, p); ok && x.Origin == hierarchy.OriginLocked && x.From != at && k.Held == "" {
				k.Held = x.From
			}
		}
		for _, rel := range releases {
			if _, ok := firmware.Fit(images, rel.ID, board); ok {
				k.Offers = append(k.Offers, kindOffer{ID: rel.ID, Dist: rel.Dist, Version: rel.Version, Revision: rel.Revision, Build: rel.Build})
			}
		}
		out = append(out, k)
	}
	slices.SortFunc(out, func(x, y *firmwareKind) int { return cmp.Or(cmp.Compare(y.APs, x.APs), cmp.Compare(x.Board, y.Board)) })
	writeJSON(w, http.StatusOK, map[string]any{"at": at, "kinds": out, "may_fetch": s.mayFetch(c) == nil})
	return nil
}

// firmwareStandings is, by AP, what its alerts are told of its firmware
// (0367): only for those that do not stand as they should.
func (s *Server) firmwareStandings(st *change.State, now time.Time) map[hierarchy.NodeID]*alerts.Firmware {
	all, busy := s.rollout(st, now)
	out := map[hierarchy.NodeID]*alerts.Firmware{}
	for id, a := range all {
		behind := 0
		if busy[a.Want.From] == a {
			for _, o := range all {
				if o != a && o.Want.From == a.Want.From && o.State == fwWaiting {
					behind++
				}
			}
		}
		if f := firmwareStanding(a, behind); f != nil {
			out[id] = f
		}
	}
	return out
}

// firmwareStanding is what an AP's alerts are told of its firmware (0367):
// nil where its folders name no release, or it stands as it should.
func firmwareStanding(a *rolloutAP, busyFor int) *alerts.Firmware {
	if a == nil {
		return nil
	}
	switch a.State {
	case fwRefused, fwNotTaken, fwNotBack, fwNoImage:
	default:
		return nil
	}
	f := &alerts.Firmware{State: a.State, Release: a.release(), Why: a.Why, Waiting: busyFor}
	if a.Runs != nil {
		f.Runs = a.Runs.name()
	}
	if a.Last != nil && a.State != fwNoImage {
		at := a.Last.At
		f.Since = &at
	}
	if a.State == fwNoImage {
		f.Release = strings.Join(a.Want.Releases, ", ")
	}
	return f
}
