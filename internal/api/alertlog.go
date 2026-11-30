package api

import (
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// alertRecorder keeps the alert log (0109) from the alerts at each look:
// an alert that has lasted alerts.Hold is logged as beginning when it was
// first seen, or when it says it began if that is earlier, and its end
// when it is gone. A blip shorter than that is not logged. At its first
// look it takes up the alerts the log has open: those still alerting go on,
// the others end then. One that comes back saying it began when a row of it
// that ended began is that row taken up again (0306): the same episode,
// whose cause flickered, and not a new one.
type alertRecorder struct {
	started bool
	first   map[string]time.Time // key -> when first seen, not yet logged
	open    map[string]int64     // key -> its row in the log
}

// newAlertRecorder is a recorder that has seen nothing yet.
func newAlertRecorder() *alertRecorder {
	return &alertRecorder{first: map[string]time.Time{}, open: map[string]int64{}}
}

// recordAlerts keeps the alert log (0109) to what is alerting now: one that
// has lasted alerts.Hold is logged, or taken up again where the log has it
// from the same beginning; one that is no more is ended. Its first look
// reads what the log has open, so a manager that restarted goes on where
// it was.
func (s *Server) recordAlerts(r *alertRecorder, now time.Time, current []alerts.Alert) {
	if !r.started {
		open, err := s.conds.OpenAlerts()
		if err != nil {
			slog.Warn("alert log: cannot read what is open", "err", err)
			return
		}
		for _, a := range open {
			r.open[string(a.AP)+"|"+a.Key] = a.ID
		}
		r.started = true
	}
	seen := map[string]bool{}
	for _, a := range current {
		k := string(a.AP) + "|" + a.Key
		seen[k] = true
		if _, ok := r.open[k]; ok {
			continue
		}
		began, ok := r.first[k]
		if !ok {
			began = now
			r.first[k] = now
		}
		if a.Since != nil && a.Since.Before(began) {
			began = *a.Since
		}
		if now.Sub(began) < alerts.Hold {
			continue
		}
		if a.Since != nil && began.Equal(*a.Since) {
			if id, ok, err := s.conds.ReopenAlert(a.AP, a.Key, began); err != nil {
				slog.Warn("alert log: cannot take one up again", "ap", a.AP, "key", a.Key, "err", err)
			} else if ok {
				r.open[k] = id
				delete(r.first, k)
				continue
			}
		}
		id, err := s.conds.BeginAlert(conditions.LoggedAlert{AP: a.AP, Key: a.Key, Kind: a.Kind, Severity: a.Severity, Short: a.Short, Message: a.Message, Began: began})
		if err != nil {
			slog.Warn("alert log: cannot log one", "ap", a.AP, "key", a.Key, "err", err)
			continue
		}
		r.open[k] = id
		delete(r.first, k)
	}
	for k := range r.first {
		if !seen[k] {
			delete(r.first, k)
		}
	}
	for k, id := range r.open {
		if seen[k] {
			continue
		}
		if err := s.conds.EndAlert(id, now); err != nil {
			slog.Warn("alert log: cannot end one", "id", id, "err", err)
			continue
		}
		delete(r.open, k)
	}
}

// alertHistory is the alerts that lasted on the APs the caller may view
// (0109), below one Locations node where ?under= names it, at some time in
// the last ?hours= (24 unless set, at most 720), newest first, at most 500:
// GET /v1/alerts/history. Each says when it began and, unless it lasts
// still, when it ended.
func (s *Server) alertHistory(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, 24, 720)
	if err != nil {
		return err
	}
	t := c.state.Org.Locations
	under := hierarchy.NodeID(r.URL.Query().Get("under"))
	// The APs it may read, picked before the log is, so that alerts of
	// APs it may not see never crowd out its own.
	ids := mayView(c, under)
	// And the nodes the switches read for them are set at, whose alerts
	// are those nodes' (0357).
	shown := switchesShown(c, under)
	for _, site := range s.switchSites(c.state) {
		if shown(site) && !slices.Contains(ids, site.node) {
			ids = append(ids, site.node)
		}
	}
	logged, err := s.conds.AlertLog(time.Now().Add(-time.Duration(hours)*time.Hour), ids, 500)
	if err != nil {
		return err
	}
	type entry struct {
		conditions.LoggedAlert
		Name string `json:"name"`
	}
	out := []entry{}
	for _, a := range logged {
		n, _ := t.Node(a.AP)
		out = append(out, entry{a, n.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": out})
	return nil
}
