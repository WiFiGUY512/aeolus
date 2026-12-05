package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The firmware the manager keeps for its APs, and the flashing of one from
// it (0361).

// WithFirmware gives the server the store of sysupgrade images it keeps.
func (s *Server) WithFirmware(store *firmware.Store) *Server {
	s.firmware = store
	return s
}

// firmwareState is what an AP says of the image it runs (0361): the words
// OpenWrt's own board description gives, by which an image the manager
// keeps is told to be the one it runs, or one for its board.
type firmwareState struct {
	Dist     string `json:"dist,omitempty"`
	Version  string `json:"version,omitempty"`
	Revision string `json:"revision,omitempty"`
	Target   string `json:"target,omitempty"`
	Board    string `json:"board,omitempty"`
	Kernel   string `json:"kernel,omitempty"`
	// Build is a port build's tag, where the image names one (0260).
	Build string `json:"build,omitempty"`
}

var firmwareWordRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._,+/-]{0,63}$`)

// read says whether what an AP says of its image is in the words such
// things are written with. One that is not is left out of the report, as
// an element of a list is (0290): an image that names itself some other
// way is no reason to refuse what else the AP reports.
func (f *firmwareState) read() bool {
	if f == nil {
		return false
	}
	for _, w := range []string{f.Dist, f.Version, f.Revision, f.Target, f.Board, f.Kernel, f.Build} {
		if w != "" && !firmwareWordRE.MatchString(w) {
			return false
		}
	}
	return true
}

// release names the release an AP runs, its version and revision, or "".
func (f *firmwareState) release() string {
	if f == nil {
		return ""
	}
	return firmware.ReleaseOf(f.Version, f.Revision)
}

// name names the build an AP runs, as an image names its own (0427): its
// release, and the tag of the port build it is where it says one; or "".
func (f *firmwareState) name() string {
	if f == nil {
		return ""
	}
	return firmware.NameOf(f.Version, f.Revision, f.Build)
}

// firmwareOf is what an AP's state report says of its image, or nil: an
// agent from before 0361 says only a version.
func firmwareOf(report json.RawMessage) *firmwareState {
	var r struct {
		Firmware *firmwareState `json:"firmware"`
	}
	if len(report) == 0 || json.Unmarshal(report, &r) != nil || !r.Firmware.read() || r.Firmware.release() == "" {
		return nil
	}
	return r.Firmware
}

// firmwareAsk is what an AP is handed to flash itself: the image, by its
// hash and size, and the release it is of.
type firmwareAsk struct {
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Release string `json:"release"`
	Name    string `json:"name,omitempty"`
}

// images is the images kept, or none where the manager keeps none.
func (s *Server) images() []firmware.Image {
	if s.firmware == nil {
		return nil
	}
	list, err := s.firmware.List()
	if err != nil {
		slog.Error("firmware: reading the images kept", "err", err)
	}
	return list
}

// firmwareFit is one release the manager has an image of for an AP's board.
type firmwareFit struct {
	Release  string    `json:"release"`
	Version  string    `json:"version"`
	Revision string    `json:"revision"`
	Build    string    `json:"build,omitempty"`
	SHA256   string    `json:"sha256"`
	Size     int64     `json:"size"`
	Added    time.Time `json:"added"`
	Compat   string    `json:"compat,omitempty"`
	Runs     bool      `json:"runs,omitempty"` // the AP runs this release now
}

// firmwareView is an AP's firmware for the fleet and its own page: what it
// says it runs, and the release that names. With fits, also the releases
// the manager has an image of for its board, the newest first, and the last
// flash asked of it with what came of it.
func (s *Server) firmwareView(ap hierarchy.NodeID, report json.RawMessage, reported time.Time, images []firmware.Image, fits bool, roll *rolloutAP) map[string]any {
	runs := firmwareOf(report)
	if runs == nil {
		// Its folders may name releases all the same (0367): it is said
		// that its agent does not tell which image it runs.
		if v := rolloutView(roll); v != nil {
			return map[string]any{"rollout": v}
		}
		return nil
	}
	out := map[string]any{"runs": runs, "release": runs.name()}
	if v := rolloutView(roll); v != nil {
		out["rollout"] = v
	}
	if !fits || s.firmware == nil {
		return out
	}
	list := []firmwareFit{}
	for _, r := range firmware.Releases(images) {
		if img, ok := firmware.Fit(r.Images, r.ID, runs.Board); ok {
			list = append(list, firmwareFit{Release: r.ID, Version: r.Version, Revision: r.Revision, Build: img.Build, SHA256: img.SHA256, Size: img.Size, Added: img.Added, Compat: img.Compat, Runs: firmware.Runs(r.ID, runs.name())})
		}
	}
	out["fits"] = list
	if asked := s.lastFlash(ap, runs, report, reported); asked != nil {
		out["asked"] = asked
	}
	return out
}

// flashWait is how long an AP that said it flashes is given to restart and
// report again, before it is said not to have.
const flashWait = 15 * time.Minute

// lastFlash is the last flash asked of an AP, with what came of it, as the
// AP's reports since tell: asked while the AP has not answered; refused,
// with why, where its own checks turned the image down; expired where it
// never took it up. Once it said it flashes: flashing until it has
// restarted and reported, flashWait at the most; then flashed where it
// reports the release, and not-taken where it reports another, or never
// restarted; and not-back where it has not been heard from since.
func (s *Server) lastFlash(ap hierarchy.NodeID, runs *firmwareState, report json.RawMessage, reported time.Time) map[string]any {
	list, err := s.conds.Actions(ap, 20)
	if err != nil {
		return nil
	}
	var up struct {
		Uptime int64 `json:"uptime"`
	}
	_ = json.Unmarshal(report, &up)
	for _, a := range list {
		if a.Kind != "firmware" {
			continue
		}
		var ask firmwareAsk
		_ = json.Unmarshal(a.Params, &ask)
		out := map[string]any{"id": a.ID, "at": a.At, "actor": a.Actor, "release": ask.Release, "result": a.Result}
		if a.DoneAt != nil {
			out["done_at"] = *a.DoneAt
		}
		out["state"] = flashState(a, ask.Release, runs.name(), reported, time.Duration(up.Uptime)*time.Second, time.Now())
		return out
	}
	return nil
}

// flashState is how a flash asked of an AP stands, from the action and the
// AP's latest report: the build it runs, by its name (0427), when it
// reported, and how long it had been up then.
func flashState(a conditions.Action, asked, runs string, reported time.Time, up time.Duration, now time.Time) string {
	// since says whether the AP has restarted since t, by its latest
	// report. Half a minute is allowed for between its clock and the
	// manager's.
	since := func(t time.Time) bool {
		return reported.After(t) && reported.Add(-up).After(t.Add(-30*time.Second))
	}
	switch a.State {
	case "pending":
		return "asked"
	case "running", "expired":
		// It took the flash up, restarted, and runs the release: it
		// flashed, though its word that it would never came, as where
		// it polls seldom and the flash did not wait for it.
		if since(a.At) && firmware.Runs(asked, runs) {
			return "flashed"
		}
		if a.State == "running" {
			return "asked"
		}
		return "expired"
	case "failed":
		return "refused"
	}
	if a.DoneAt == nil {
		return "asked"
	}
	// Restarted since it said it flashes: what it runs now is what came
	// of it.
	if since(*a.DoneAt) {
		if firmware.Runs(asked, runs) {
			return "flashed"
		}
		return "not-taken"
	}
	if now.Sub(*a.DoneAt) < flashWait {
		return "flashing"
	}
	if reported.After(*a.DoneAt) {
		return "not-taken"
	}
	return "not-back"
}

// transferLimit is how long an image may take to come or go: tens of
// megabytes, to or from a place whose link may be slow, where the server's
// own limits are those of a small answer.
const transferLimit = 15 * time.Minute

// slowTransfer gives the request and its answer transferLimit.
func slowTransfer(w http.ResponseWriter) {
	rc, by := http.NewResponseController(w), time.Now().Add(transferLimit)
	for _, set := range []func(time.Time) error{rc.SetReadDeadline, rc.SetWriteDeadline} {
		if err := set(by); err != nil && !errors.Is(err, http.ErrNotSupported) {
			slog.Warn("firmware: the time an image may take was not set", "err", err)
		}
	}
}

// firmwareList is the releases the manager keeps images of: GET
// /v1/firmware. Each with its images, and how many of the APs the caller
// may view run it; may_add says whether the caller may give it one, or let
// one go.
func (s *Server) firmwareList(w http.ResponseWriter, _ *http.Request, c call) error {
	rel := firmware.Releases(s.images())
	// Each AP under the release it runs (0427): the one of its build; else
	// one it runs as firmware.Runs says, as a release kept with no build
	// of a build it runs.
	runs, under := map[string]int{}, map[string]int{}
	for _, id := range mayView(c, "") {
		if l, err := s.conds.Latest(id); err == nil && l.State != nil {
			if f := firmwareOf(l.State.Report); f != nil {
				name := f.name()
				i := slices.IndexFunc(rel, func(r firmware.Release) bool { return r.ID == name })
				if i < 0 {
					i = slices.IndexFunc(rel, func(r firmware.Release) bool { return firmware.Runs(r.ID, name) })
				}
				if i < 0 {
					runs[name]++
				} else {
					under[rel[i].ID]++
				}
			}
		}
	}
	out := make([]map[string]any, 0, len(rel))
	for _, r := range rel {
		out = append(out, map[string]any{"id": r.ID, "dist": r.Dist, "version": r.Version, "revision": r.Revision, "build": r.Build,
			"added": r.Added, "images": r.Images, "aps": under[r.ID]})
	}
	// What the APs run that the manager has no image of, so the page can
	// say of each release there is how it stands beside what runs.
	others := []map[string]any{}
	for id, n := range runs {
		others = append(others, map[string]any{"id": id, "aps": n})
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": out, "running_only": others, "kept": s.firmware != nil, "may_add": s.firmware != nil && administers(c),
		"largest": firmware.MaxImage})
	return nil
}

// firmwareAdd takes a sysupgrade image: POST /v1/firmware?name=<its file's
// name>, the image the body. An admin at the Org gives one (0177). What the
// image is, it says itself; a file that does not is refused.
func (s *Server) firmwareAdd(w http.ResponseWriter, r *http.Request, c call) error {
	if s.firmware == nil {
		return &apiError{http.StatusNotFound, "this manager keeps no firmware images"}
	}
	if !administers(c) {
		return &apiError{http.StatusForbidden, "giving the manager a firmware image needs the administer right at the Org (0177)"}
	}
	name := r.URL.Query().Get("name")
	if err := plainText("name", name, 128); err != nil {
		return err
	}
	if r.ContentLength > firmware.MaxImage {
		return &apiError{http.StatusRequestEntityTooLarge, firmware.ErrTooLarge.Error()}
	}
	slowTransfer(w)
	img, kept, err := s.firmware.Add(http.MaxBytesReader(w, r.Body, firmware.MaxImage+1), name, string(c.actor))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, firmware.ErrTooLarge), errors.As(err, &tooLarge):
		return &apiError{http.StatusRequestEntityTooLarge, firmware.ErrTooLarge.Error()}
	case errors.Is(err, firmware.ErrNotImage):
		return badRequest("%s", "This file is "+err.Error()+". Give the build's sysupgrade image, not its factory or initramfs one")
	case err != nil:
		return err
	}
	if kept {
		slog.Info("firmware image kept", "release", img.Release(), "boards", img.Boards, "sha256", img.SHA256, "by", c.actor)
	}
	writeJSON(w, http.StatusOK, map[string]any{"image": img, "release": img.Release(), "kept": kept})
	return nil
}

// firmwareRemove lets go of an image: DELETE /v1/firmware/{sha256}.
func (s *Server) firmwareRemove(w http.ResponseWriter, r *http.Request, c call) error {
	if s.firmware == nil {
		return errNotFound
	}
	if !administers(c) {
		return &apiError{http.StatusForbidden, "letting go of a firmware image needs the administer right at the Org (0177)"}
	}
	sum := r.PathValue("sha256")
	img, ok := s.firmware.Find(sum)
	if !ok {
		return errNotFound
	}
	if err := s.firmware.Remove(sum); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errNotFound
		}
		return err
	}
	slog.Info("firmware image let go", "release", img.Release(), "boards", img.Boards, "sha256", sum, "by", c.actor)
	writeJSON(w, http.StatusOK, map[string]any{"removed": sum})
	return nil
}

// firmwareFile hands an AP an image, by its hash: GET
// /v1/firmware/files/{sha256}. No token is asked, as for a package from the
// feeds (0069): an image is no secret, a build of OpenWrt, and is named
// here by a hash no one can guess or list. The AP checks the hash of what
// it gets against the one it was asked to flash, over the manager's pinned
// certificate.
func (s *Server) firmwareFile(w http.ResponseWriter, r *http.Request) {
	if s.firmware == nil {
		http.NotFound(w, r)
		return
	}
	f, img, err := s.firmware.Open(strings.TrimSuffix(r.PathValue("sha256"), ".bin"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	slowTransfer(w)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", img.Added, f)
}

// flash asks an AP to flash itself with the image the manager keeps of a
// release for its board: POST /v1/aps/{ap}/firmware {release, again?}. It
// takes the aps right on the AP (0177). The AP checks the image itself
// before it writes anything, and says so; what it then runs, its reports
// tell. again asks for the release it runs already, as to put an image
// back.
func (s *Server) flash(w http.ResponseWriter, r *http.Request, c call) error {
	id := hierarchy.NodeID(r.PathValue("ap"))
	t := c.state.Org.Locations
	if err := apNode(c, id); err != nil {
		return err
	}
	if s.firmware == nil {
		return &apiError{http.StatusNotFound, "this manager keeps no firmware images"}
	}
	if !may(c, change.Locations, t, id, access.APs) {
		return &apiError{http.StatusForbidden, "flashing an AP needs the aps right on it (0177)"}
	}
	var body struct {
		Release string `json:"release"`
		Again   bool   `json:"again"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	l, err := s.conds.Latest(id)
	if err != nil {
		return err
	}
	var runs *firmwareState
	if l.State != nil {
		runs = firmwareOf(l.State.Report)
	}
	if runs == nil || runs.Board == "" {
		return &apiError{http.StatusConflict, "this AP has not said which image it runs and for which board: its agent is from before the manager flashed APs, or it has not reported yet"}
	}
	if heldAt(c.state, id, time.Now()) {
		return &apiError{http.StatusConflict, "this AP is in a test window (0344) and holds still until it ends"}
	}
	img, ok := firmware.Fit(s.images(), body.Release, runs.Board)
	if !ok {
		return &apiError{http.StatusConflict, "the manager keeps no image of " + printableText(body.Release, 80) + " for this AP's board, " + runs.Board}
	}
	if firmware.Runs(body.Release, runs.name()) && !body.Again {
		return &apiError{http.StatusConflict, "this AP runs " + body.Release + " already; ask with again to flash it once more"}
	}
	// Asked by the build of the image, which a release named without its
	// build may be any of (0427).
	params, err := json.Marshal(firmwareAsk{SHA256: img.SHA256, Size: img.Size, Release: img.Release(), Name: img.Name})
	if err != nil {
		return err
	}
	// It has no target, so that one flash at a time is open for an AP,
	// whichever image it is of. One that waits stands for every asking of
	// it (0104): another release asked meanwhile is told so, not that it
	// was asked.
	a, err := s.conds.AddActionWith(id, "firmware", "", string(c.actor), params)
	if err != nil {
		return err
	}
	if string(a.Params) != string(params) {
		return &apiError{http.StatusConflict, "a flash is asked of this AP already, and waits for it: let it be done, or wait for it to expire, before asking for another"}
	}
	s.tellWaits(id)
	slog.Info("flash asked", "ap", id, "release", img.Release(), "image", img.SHA256, "by", c.actor, "id", a.ID)
	writeJSON(w, http.StatusOK, map[string]any{"action": a})
	return nil
}

// buildSaid is the build's tag an AP's report names (0260), or "".
func buildSaid(st *stateReport) string {
	if st.Firmware == nil {
		return ""
	}
	return st.Firmware.Build
}

// firmwareSaid is the release an AP's report names for its timeline: the
// build where it says it, else the version alone, as before 0361.
func firmwareSaid(st *stateReport) string {
	if r := st.Firmware.release(); r != "" {
		return r
	}
	return st.OpenWrt
}
