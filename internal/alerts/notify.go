package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Dest is a place alerts are sent to: a webhook, an ntfy topic, addresses
// for mail, or any of them together.
type Dest struct {
	Webhook string
	Ntfy    string
	Email   []string
}

// any says whether there is anywhere to send to.
func (d Dest) any() bool { return d.Webhook != "" || d.Ntfy != "" || len(d.Email) > 0 }

// GroupDest is where the alerts of one group go (0369): a place of their
// own, or, off, nowhere.
type GroupDest struct {
	Dest
	Off bool
}

// Target is where one AP's alerts go (0101), as its folders' notify.*
// fields say: a webhook, an ntfy topic, addresses for mail, or any of them;
// the least severe alert sent; whether an alert's end is sent too; and
// whether the AP is in maintenance (0218), when no alert is sent. And by
// kind (0369): the kinds it sends none of, and the groups of alerts that go
// to a place of their own, or nowhere.
type Target struct {
	Webhook     string
	Ntfy        string
	Email       []string
	Mail        Mail   // the server its mail goes through
	Least       string // critical, warning or info; critical unless set
	Resolved    bool
	Maintenance bool
	Mute        map[string]bool      // kinds of alert not sent
	Groups      map[string]GroupDest // by group: its own place, or off
}

// dest is where the target sends an alert: nowhere, where its kind is
// muted or its group is off; its group's own place, where that has one; and
// otherwise the target's.
func (t Target) dest(a Alert) Dest {
	if t.Mute[a.Kind] {
		return Dest{}
	}
	if g, ok := t.Groups[GroupOf(a.Kind)]; ok {
		if g.Off {
			return Dest{}
		}
		if g.any() {
			return g.Dest
		}
	}
	return Dest{Webhook: t.Webhook, Ntfy: t.Ntfy, Email: t.Email}
}

// Takes says whether the target takes an alert now: not while its AP is in
// maintenance, and not one a person acknowledged (0369). One still there
// when the maintenance ends is sent then, unless it stands on what happened
// while the maintenance was on and nothing since (0398): that one says so,
// and is sent when more of it happens.
func (t Target) Takes(a Alert) bool {
	return !t.Maintenance && a.Maintenance == "" && a.Acknowledged == nil && t.reaches(a)
}

// reaches says whether the target takes such an alert at all: one sent
// before its AP went into maintenance, or before it was acknowledged, is
// said to end all the same, so whoever had it is not left waiting.
func (t Target) reaches(a Alert) bool {
	least := t.Least
	if least == "" {
		least = Critical
	}
	return t.dest(a).any() && rank[a.Severity] <= rank[least]
}

// Event is one message the notifier sends: an alert that began, or ended.
type Event struct {
	Kind   string    `json:"event"` // alert or resolved
	Alert  Alert     `json:"alert"`
	At     time.Time `json:"at"`
	Target Target    `json:"-"`
}

// Hold is how long an alert must last before it is sent, so a blip of one
// poll is not; Quiet is how long a key stays quiet after it ended, so an AP
// coming and going does not page someone every minute. Told is how long
// what an alert said it began at is kept once it ended: an alert of the
// same key back within it, saying it began then too, is the same episode,
// and is not sent again (0306).
const (
	Hold  = 2 * time.Minute
	Quiet = 15 * time.Minute
	Told  = 24 * time.Hour
)

// Notifier works out, from the alerts at each look, what to send. It is
// not safe for concurrent use. At its first look it takes what is already
// alerting as sent, so a restart of the manager sends nothing anew.
type Notifier struct {
	started bool
	first   map[string]time.Time // key -> when it was first seen, not yet sent
	sent    map[string]Alert     // key -> the alert sent, while it lasts
	quiet   map[string]time.Time // key -> until when it stays quiet
	told    map[string]episode   // key -> what the last sent said it began at, once it ended
}

// episode is when an alert sent said it began, and until when that is kept.
type episode struct{ since, until time.Time }

// NewNotifier is a Notifier that has sent nothing yet.
func NewNotifier() *Notifier {
	return &Notifier{first: map[string]time.Time{}, sent: map[string]Alert{}, quiet: map[string]time.Time{}, told: map[string]episode{}}
}

// sameEpisode says whether an alert is one already sent, come back: it
// says it began when the one sent said it did.
func (n *Notifier) sameEpisode(k string, a Alert) bool {
	e, ok := n.told[k]
	return ok && a.Since != nil && a.Since.Equal(e.since)
}

// eventKey is what makes two alerts the same one: its AP and its key.
func eventKey(a Alert) string { return string(a.AP) + "|" + a.Key }

// Step takes the alerts now, and each AP's target, and returns what to send.
func (n *Notifier) Step(now time.Time, current []Alert, target func(Alert) Target) []Event {
	var out []Event
	seen := map[string]bool{}
	for _, a := range current {
		k := eventKey(a)
		seen[k] = true
		// At the first look, what its target would have had counts as sent;
		// what nothing would have had waits, so an endpoint added later, or
		// a severity lowered, still hears of it.
		if !n.started && target(a).Takes(a) {
			n.sent[k] = a
			continue
		}
		if _, done := n.sent[k]; done {
			continue
		}
		t := target(a)
		if !t.Takes(a) || now.Before(n.quiet[k]) || n.sameEpisode(k, a) {
			continue
		}
		if _, ok := n.first[k]; !ok {
			n.first[k] = now
		}
		if now.Sub(n.first[k]) >= Hold {
			out = append(out, Event{Kind: "alert", Alert: a, At: now, Target: t})
			n.sent[k] = a
			delete(n.first, k)
		}
	}
	for k := range n.first {
		if !seen[k] {
			delete(n.first, k)
		}
	}
	for k, a := range n.sent {
		if seen[k] {
			continue
		}
		delete(n.sent, k)
		n.quiet[k] = now.Add(Quiet)
		if a.Since != nil {
			n.told[k] = episode{*a.Since, now.Add(Told)}
		}
		if t := target(a); n.started && t.Resolved && t.reaches(a) {
			out = append(out, Event{Kind: "resolved", Alert: a, At: now, Target: t})
		}
	}
	for k, until := range n.quiet {
		if !now.Before(until) {
			delete(n.quiet, k)
		}
	}
	for k, e := range n.told {
		if !now.Before(e.until) {
			delete(n.told, k)
		}
	}
	n.started = true
	return out
}

// Send delivers one event where its target sends such an alert: to the
// webhook as JSON, to the ntfy topic as a push, its priority by severity,
// and to the addresses as mail (0369). It returns the first error; the
// event is not tried again.
func Send(ctx context.Context, c *http.Client, e Event) error {
	return SendTo(ctx, c, e, e.Target.dest(e.Alert))
}

// SendTo delivers one event to a place, whatever its target would do with
// it: as Send does, and as a test of a place does (0369).
func SendTo(ctx context.Context, c *http.Client, e Event, d Dest) error {
	var firstErr error
	note := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if d.Webhook != "" {
		body, _ := json.Marshal(e)
		note(post(ctx, c, d.Webhook, "application/json", body, nil))
	}
	title, msg := Text(e)
	if d.Ntfy != "" {
		prio, tags := map[string]string{Critical: "5", Warning: "4", Info: "3"}[e.Alert.Severity], map[string]string{Critical: "rotating_light", Warning: "warning", Info: "information_source"}[e.Alert.Severity]
		if e.Kind == "resolved" {
			prio, tags = "3", "white_check_mark"
		}
		note(post(ctx, c, d.Ntfy, "text/plain; charset=utf-8", []byte(msg), map[string]string{"Title": title, "Priority": prio, "Tags": tags}))
	}
	if len(d.Email) > 0 {
		note(SendMail(ctx, e.Target.Mail, d.Email, title, mailBody(e, msg)))
	}
	return firstErr
}

// mailBody is an event as a mail says it: what is wrong, then which AP,
// how bad, what kind of alert, and since when.
func mailBody(e Event, msg string) string {
	lines := []string{msg, "", "AP: " + e.Alert.Name, "Severity: " + e.Alert.Severity, "Kind: " + e.Alert.Kind}
	if e.Alert.Since != nil {
		lines = append(lines, "Since: "+e.Alert.Since.UTC().Format("2006-01-02 15:04 UTC"))
	}
	return strings.Join(append(lines, "Sent: "+e.At.UTC().Format("2006-01-02 15:04 UTC")), "\n")
}

// Text is an event as people read it: a title and a line.
func Text(e Event) (title, msg string) {
	title = fmt.Sprintf("Aeolus: %s", e.Alert.Name)
	if e.Kind == "resolved" {
		return title + " is all right again", "resolved: " + e.Alert.Message
	}
	if e.Alert.Short != "" {
		title += ": " + e.Alert.Short
	}
	return fmt.Sprintf("%s (%s)", title, e.Alert.Severity), e.Alert.Message
}

// origin is a target URL as it may be logged: its scheme and host, without
// the path or query, which may hold the topic or token it is sealed for.
func origin(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return "the alert target"
	}
	return u.Scheme + "://" + u.Host
}

// post sends one alert. A redirect is refused rather than followed: Go
// would follow it as a GET, without the alert, and call it sent. Errors
// name only the target's origin.
func post(ctx context.Context, c *http.Client, target, kind string, body []byte, headers map[string]string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%s: the URL does not parse", origin(target))
	}
	req.Header.Set("Content-Type", kind)
	req.Header.Set("User-Agent", "aeolus-alerts")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	nr := *c
	nr.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := nr.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s: %w", origin(target), err)
	}
	res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s answered %s", origin(target), res.Status)
	}
	return nil
}
