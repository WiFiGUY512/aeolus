package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Where a node's alerts go is read from its folders' settings (0369): the
// addresses, the kinds not sent, each group's own place, and the mail
// server; a kind there is none of is refused; and a test goes to each place.
func TestAlertsRouted(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	var hooked []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		hooked = append(hooked, r.URL.Path+" "+string(b))
		mu.Unlock()
	}))
	defer hook.Close()
	set := func(node string, values map[string]any) (int, map[string]any) {
		return f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": node, "values": values})
	}
	if code, b := set("example", map[string]any{"notify.email": []string{"it@example.com"}, "notify.severity": "warning",
		"system.mail.host": "mail.example.com", "system.mail.from": "aeolus@example.com", "system.mail.user": "aeolus", "system.mail.password": "a password"}); code != 200 {
		t.Fatalf("set at the Org: %d %v", code, b)
	}
	if code, b := set("office", map[string]any{"notify.webhook": hook.URL + "/office", "notify.mute": []string{"clock", "rejoins"},
		"notify.security.email": []string{"security@example.com"}, "notify.clients.off": true}); code != 200 {
		t.Fatalf("set at the office: %d %v", code, b)
	}
	// A kind there is none of is refused, with where to find those there are.
	if code, b := set("office", map[string]any{"notify.mute": []string{"clock", "nonsense"}}); code != 400 || !strings.Contains(b["error"].(string), "/v1/alerts/kinds") {
		t.Errorf("a kind there is none of: %d %v", code, b)
	}
	// The mail server's sign-in is an admin's to set.
	if code, _ := f.change("claude", map[string]any{"kind": "set", "tree": "locations", "node": "example", "values": map[string]any{"system.mail.host": "other.example.com"}}); code == 200 {
		t.Error("an operator set the mail server")
	}

	got := f.api.targetAt(f.log.Snapshot(), "office")
	if got.Webhook != hook.URL+"/office" || strings.Join(got.Email, ",") != "it@example.com" || got.Least != "warning" || !got.Resolved ||
		!got.Mute["clock"] || !got.Mute["rejoins"] || len(got.Mute) != 2 {
		t.Errorf("the office's target: %+v", got)
	}
	if g := got.Groups; len(g) != 2 || !g[alerts.GroupClients].Off || strings.Join(g[alerts.GroupSecurity].Email, ",") != "security@example.com" {
		t.Errorf("the office's groups: %+v", got.Groups)
	}
	if m := got.Mail; m.Host != "mail.example.com" || m.From != "aeolus@example.com" || m.User != "aeolus" || m.Password != "a password" || m.Port != 0 {
		t.Errorf("the mail server: %+v", m)
	}
	// The Org's own: no webhook, no kind muted, the mail still.
	if org := f.api.targetAt(f.log.Snapshot(), "example"); org.Webhook != "" || org.Mute != nil || org.Groups != nil || org.Mail.Host != "mail.example.com" {
		t.Errorf("the Org's target: %+v", org)
	}
	// Nowhere mailed, no mail server is read.
	if code, b := set("house", map[string]any{"notify.email": []string{}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	if house := f.api.targetAt(f.log.Snapshot(), "house"); len(house.Email) != 0 || house.Mail.Host != "" {
		t.Errorf("the house's target: %+v", house)
	}

	// The kinds there are, by group.
	code, kinds := f.do("GET", "/v1/alerts/kinds", "tenant", nil)
	if list, _ := kinds["kinds"].([]any); code != 200 || len(list) != len(alerts.AlertKinds) || len(kinds["groups"].([]any)) != len(alerts.Groups) {
		t.Errorf("kinds: %d %v", code, kinds)
	}

	// A test goes to each place a node's alerts go, and says of each
	// whether it went: the webhook takes it; the mail server is not there.
	if code, _ := f.do("POST", "/v1/notify/test", "tenant", map[string]any{"node": "office"}); code != 404 {
		t.Errorf("a tenant's test: %d", code)
	}
	if code, b := set("office", map[string]any{"notify.email": []string{"it@example.com"}, "system.mail.host": "127.0.0.1", "system.mail.port": 1, "system.mail.security": "none"}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	code, res := f.do("POST", "/v1/notify/test", "griff", map[string]any{"node": "office"})
	sent, _ := res["sent"].([]any)
	if code != 200 || len(sent) != 2 {
		t.Fatalf("test: %d %v", code, res)
	}
	for _, x := range sent {
		x := x.(map[string]any)
		switch x["to"] {
		case "webhook":
			if x["sent"] != true {
				t.Errorf("the webhook: %v", x)
			}
		case "email":
			if x["sent"] != false || !strings.Contains(x["error"].(string), "127.0.0.1") || strings.Contains(x["error"].(string), "a password") {
				t.Errorf("the mail: %v", x)
			}
		default:
			t.Errorf("sent to %v", x)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(hooked) != 1 || !strings.HasPrefix(hooked[0], "/office ") || !strings.Contains(hooked[0], `"kind":"test"`) || !strings.Contains(hooked[0], "nothing is wrong") {
		t.Errorf("the webhook got %v", hooked)
	}
}

// A person says they have an alert in hand (0369): it stays listed, with
// who and when, is counted apart, and its word ends with the alert.
func TestAlertAcknowledged(t *testing.T) {
	f := newFixture(t)
	ap, _, _ := f.adopted()
	list := func(as string) (map[string]map[string]any, map[string]any) {
		t.Helper()
		code, got := f.do("GET", "/v1/alerts", as, nil)
		if code != 200 {
			t.Fatalf("alerts: %d %v", code, got)
		}
		out := map[string]map[string]any{}
		for _, a := range got["alerts"].([]any) {
			a := a.(map[string]any)
			out[a["ap"].(string)+"|"+a["key"].(string)] = a
		}
		return out, got["counts"].(map[string]any)
	}
	// The office's own AP has never called: a warning that lasts.
	before, counts := list("griff")
	never := before["office-ap|never-seen"]
	if never == nil || counts["warning"] == float64(0) {
		t.Fatalf("no alert to acknowledge: %v", before)
	}
	warnings := counts["warning"].(float64)
	ack := func(as string, body map[string]any) (int, map[string]any) {
		return f.do("POST", "/v1/alerts/ack", as, body)
	}
	// Not yet in the alert log, as in its first two minutes: said so.
	if code, b := ack("griff", map[string]any{"ap": "office-ap", "key": "never-seen"}); code != 409 {
		t.Errorf("before it is kept: %d %v", code, b)
	}
	began := f.now().Add(-10 * time.Minute)
	if _, err := f.conds.BeginAlert(conditions.LoggedAlert{AP: "office-ap", Key: "never-seen", Kind: "never-seen", Severity: "warning", Message: "has never called the manager", Began: began}); err != nil {
		t.Fatal(err)
	}
	// Who may: one with the actions right there. A tenant sees none of it.
	if code, _ := ack("tenant", map[string]any{"ap": "office-ap", "key": "never-seen"}); code != 404 {
		t.Errorf("a tenant's: %d", code)
	}
	if code, b := ack("griff", map[string]any{"ap": "office-ap", "key": "never-seen", "note": "  it is in its box until the shelf is up  "}); code != 200 || b["acknowledged"] != true {
		t.Fatalf("acknowledge: %d %v", code, b)
	}
	after, counts := list("griff")
	a, _ := after["office-ap|never-seen"]["acknowledged"].(map[string]any)
	if a == nil || a["by"] != "griff" || a["note"] != "it is in its box until the shelf is up" || a["at"] == nil {
		t.Errorf("acknowledged: %v", after["office-ap|never-seen"])
	}
	if counts["acknowledged"] != float64(1) || counts["warning"] != warnings-1 {
		t.Errorf("counts: %v, of %v warnings before", counts, warnings)
	}
	// It is listed after those no one has in hand.
	_, raw := f.do("GET", "/v1/alerts", "griff", nil)
	all := raw["alerts"].([]any)
	if last := all[len(all)-1].(map[string]any); last["key"] != "never-seen" && last["maintenance"] == nil {
		t.Errorf("the acknowledged one is not last: %v", last["key"])
	}
	// Its history keeps who and when.
	_, hist := f.do("GET", "/v1/alerts/history?hours=24", "griff", nil)
	if b, _ := json.Marshal(hist); !strings.Contains(string(b), `"acked_by":"griff"`) || !strings.Contains(string(b), "until the shelf is up") {
		t.Errorf("the history: %s", b)
	}
	// Taken back; and there is none to take back twice.
	if code, b := f.do("DELETE", "/v1/alerts/ack?ap=office-ap&key=never-seen", "griff", nil); code != 200 || b["acknowledged"] != false {
		t.Errorf("taken back: %d %v", code, b)
	}
	if code, _ := f.do("DELETE", "/v1/alerts/ack?ap=office-ap&key=never-seen", "griff", nil); code != 409 {
		t.Errorf("taken back twice: %d", code)
	}
	if after, counts = list("griff"); after["office-ap|never-seen"]["acknowledged"] != nil || counts["acknowledged"] != float64(0) {
		t.Errorf("after taking it back: %v %v", after["office-ap|never-seen"], counts)
	}
	// An alert there is none of, a node there is none of.
	if code, _ := ack("griff", map[string]any{"ap": "office-ap", "key": "offline"}); code != 409 {
		t.Errorf("an alert that does not last: %d", code)
	}
	if code, _ := ack("griff", map[string]any{"ap": "nowhere", "key": "never-seen"}); code != 404 {
		t.Errorf("a node there is none of: %d", code)
	}
	// Its word ends with the alert: the row ended, a new one is not acknowledged.
	if code, _ := ack("griff", map[string]any{"ap": "office-ap", "key": "never-seen"}); code != 200 {
		t.Fatal("acknowledge again")
	}
	open, err := f.conds.OpenAlerts()
	must(t, err)
	for _, o := range open {
		must(t, f.conds.EndAlert(o.ID, f.now()))
	}
	if _, err := f.conds.BeginAlert(conditions.LoggedAlert{AP: hierarchy.NodeID("office-ap"), Key: "never-seen", Kind: "never-seen", Severity: "warning", Message: "has never called the manager", Began: f.now()}); err != nil {
		t.Fatal(err)
	}
	if after, _ = list("griff"); after["office-ap|never-seen"]["acknowledged"] != nil {
		t.Errorf("a new alert is acknowledged by the old one's word: %v", after["office-ap|never-seen"])
	}
	_ = ap
}
