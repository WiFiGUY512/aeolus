package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// How alerts are handled (0369): where each kind goes, by mail too; which
// kinds are sent at all; and a person's word that they have one in hand.

// NotifyMutePath is the Locations field that names the kinds of alert not
// sent from a node.
const NotifyMutePath hierarchy.Path = "notify.mute"

// targetAt is where the alerts of a Locations node go, as the notify.*
// fields say there, nearest first (0101, 0369), the sealed URLs and the
// mail server's password opened: to send, and nowhere else.
func (s *Server) targetAt(state *change.State, node hierarchy.NodeID) alerts.Target {
	t := state.Org.Locations
	get := func(path string) (any, bool) {
		r, ok := t.Resolve(node, hierarchy.Path(path))
		return r.Value, ok
	}
	str := func(path string) string {
		v, ok := get(path)
		if !ok {
			return ""
		}
		switch x := v.(type) {
		case string:
			return x
		case json.RawMessage:
			var out string
			if json.Unmarshal(x, &out) == nil {
				return out
			}
		}
		if !secret.IsSealed(v) {
			return ""
		}
		opened, err := s.reveal(path, v)
		if err != nil {
			slog.Warn("alerts: a notify setting cannot be opened", "path", path, "err", err)
			return ""
		}
		out, _ := opened.(string)
		return out
	}
	list := func(path string) []string {
		v, _ := get(path)
		return textList(v)
	}
	flag := func(path string, unless bool) bool {
		if v, ok := get(path); ok {
			if b, isBool := v.(bool); isBool {
				return b
			}
		}
		return unless
	}
	target := alerts.Target{Ntfy: str("notify.ntfy"), Webhook: str("notify.webhook"), Email: list("notify.email"),
		Least: str("notify.severity"), Resolved: flag("notify.resolved", true)}
	for _, k := range list(string(NotifyMutePath)) {
		if target.Mute == nil {
			target.Mute = map[string]bool{}
		}
		target.Mute[k] = true
	}
	for _, g := range alerts.Groups {
		d := alerts.GroupDest{Off: flag("notify."+g+".off", false),
			Dest: alerts.Dest{Ntfy: str("notify." + g + ".ntfy"), Webhook: str("notify." + g + ".webhook"), Email: list("notify." + g + ".email")}}
		if d.Off || d.Ntfy != "" || d.Webhook != "" || len(d.Email) > 0 {
			if target.Groups == nil {
				target.Groups = map[string]alerts.GroupDest{}
			}
			target.Groups[g] = d
		}
	}
	// The mail server, read only where something is mailed.
	mailed := len(target.Email) > 0
	for _, d := range target.Groups {
		mailed = mailed || len(d.Email) > 0
	}
	if mailed {
		target.Mail = alerts.Mail{Host: str("system.mail.host"), Security: str("system.mail.security"), User: str("system.mail.user"),
			Password: str("system.mail.password"), From: str("system.mail.from")}
		if v, ok := get("system.mail.port"); ok {
			if n := number(v); n != nil {
				target.Mail.Port = int(*n)
			}
		}
	}
	return target
}

// checkMute refuses a kind of alert there is none of, when it is named;
// replaying old changes never checks, so a kind since gone stays a valid
// past change.
func checkMute(raw json.RawMessage) error {
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil // the schema says what form it takes
	}
	for _, k := range list {
		if !alerts.KnownKind(k) {
			return badRequest("there is no kind of alert called %s: GET /v1/alerts/kinds lists those there are, as an alert's own kind names it", printableText(k, 40))
		}
	}
	return nil
}

// alertKinds lists the kinds of alert there are, and the group each is of
// (0369): GET /v1/alerts/kinds. What notify.mute names, and what the
// groups under notify are of.
func (s *Server) alertKinds(w http.ResponseWriter, _ *http.Request, _ call) error {
	writeJSON(w, http.StatusOK, map[string]any{"groups": alerts.Groups, "kinds": alerts.AlertKinds})
	return nil
}

// acked marks, among alerts, those a person acknowledged (0369), by the
// alert log's open rows.
func (s *Server) acked(list []alerts.Alert) {
	open, err := s.conds.OpenAlerts()
	if err != nil {
		slog.Warn("alerts: the acknowledgements cannot be read", "err", err)
		return
	}
	by := map[string]*alerts.Ack{}
	for _, a := range open {
		if a.AckedAt != nil {
			by[string(a.AP)+"|"+a.Key] = &alerts.Ack{By: a.AckedBy, At: *a.AckedAt, Note: a.AckNote}
		}
	}
	for i, a := range list {
		list[i].Acknowledged = by[string(a.AP)+"|"+a.Key]
	}
}

// alertAck is a person's word that they have an alert in hand (0369): POST
// /v1/alerts/ack {ap, key, note?}, and DELETE /v1/alerts/ack?ap=&key= to
// take it back. It takes the actions right on the alert's node. The alert
// stays listed and kept, with who and when; it is no longer counted among
// what needs attention, and is not sent, though its end still is where it
// was sent before. The word lasts as long as the alert does: one that ends
// and comes back is a new one.
func (s *Server) alertAck(w http.ResponseWriter, r *http.Request, c call) error {
	var body struct {
		AP   string `json:"ap"`
		Key  string `json:"key"`
		Note string `json:"note"`
	}
	if r.Method == http.MethodDelete {
		body.AP, body.Key = r.URL.Query().Get("ap"), r.URL.Query().Get("key")
	} else if err := readJSON(r, &body); err != nil {
		return err
	}
	if err := plainText("note", body.Note, 200); err != nil {
		return err
	}
	if body.Key == "" || len(body.Key) > 200 || !printable(body.Key) {
		return badRequest("key: the alert's own, as the list of alerts gives it")
	}
	node := hierarchy.NodeID(body.AP)
	t := c.state.Org.Locations
	if _, ok := t.Node(node); !ok || !may(c, change.Locations, t, node, access.View) {
		return errNotFound
	}
	if !may(c, change.Locations, t, node, access.Act) {
		return &apiError{http.StatusForbidden, "acknowledging an alert needs the actions right where it is (0177)"}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.conds.UnackAlert(node, body.Key)
	} else {
		err = s.conds.AckAlert(node, body.Key, string(c.actor), strings.TrimSpace(body.Note), time.Now())
	}
	if errors.Is(err, conditions.ErrNoAlert) {
		return &apiError{http.StatusConflict, "no such alert lasts there, or none that was acknowledged: one is kept from when it has lasted two minutes, and its acknowledgement ends with it"}
	}
	if err != nil {
		return err
	}
	slog.Info("alert acknowledgement", "node", node, "key", body.Key, "by", c.actor, "taken_back", r.Method == http.MethodDelete)
	writeJSON(w, http.StatusOK, map[string]any{"acknowledged": r.Method != http.MethodDelete})
	return nil
}

// notifyTest sends a test alert where a Locations node's alerts go (0369):
// POST /v1/notify/test {node}, to its webhook, its ntfy topic and its
// addresses, each tried and each said to have gone or why not. It takes the
// configure right there. Nothing of where they go is said back: only the
// kind of place.
func (s *Server) notifyTest(w http.ResponseWriter, r *http.Request, c call) error {
	var body struct {
		Node string `json:"node"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	node := hierarchy.NodeID(body.Node)
	t := c.state.Org.Locations
	n, ok := t.Node(node)
	if !ok || !may(c, change.Locations, t, node, access.View) {
		return errNotFound
	}
	if !may(c, change.Locations, t, node, access.Configure) {
		return &apiError{http.StatusForbidden, "sending a test alert needs the configure right there (0177)"}
	}
	target := s.targetAt(c.state, node)
	e := alerts.Event{Kind: "alert", At: time.Now(), Target: target, Alert: alerts.Alert{AP: node, Name: n.Name, Severity: alerts.Info, Kind: "test", Key: "test",
		Short: "a test", Message: "a test of where Aeolus sends the alerts of " + n.Name + ", asked by " + string(c.actor) + ": nothing is wrong"}}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second}
	out := []map[string]any{}
	try := func(to string, d alerts.Dest) {
		res := map[string]any{"to": to, "sent": true}
		if err := alerts.SendTo(ctx, client, e, d); err != nil {
			res["sent"], res["error"] = false, err.Error()
		}
		out = append(out, res)
	}
	if target.Webhook != "" {
		try("webhook", alerts.Dest{Webhook: target.Webhook})
	}
	if target.Ntfy != "" {
		try("ntfy", alerts.Dest{Ntfy: target.Ntfy})
	}
	if len(target.Email) > 0 {
		try("email", alerts.Dest{Email: target.Email})
	}
	slog.Info("alerts: a test sent", "node", node, "by", c.actor, "places", len(out))
	writeJSON(w, http.StatusOK, map[string]any{"sent": out})
	return nil
}
