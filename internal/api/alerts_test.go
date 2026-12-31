package api

import (
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// GET /v1/alerts (0099): what needs attention on the APs the caller may
// view, most urgent first, with counts.
func TestAlerts(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	alertsOf := func(who, query string) []map[string]any {
		t.Helper()
		code, body := f.do("GET", "/v1/alerts"+query, who, nil)
		if code != 200 {
			t.Fatalf("%d %v", code, body)
		}
		var out []map[string]any
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["ap"] == ap {
				out = append(out, m)
			}
		}
		if body["counts"] == nil {
			t.Fatalf("no counts: %v", body)
		}
		return out
	}
	if got := alertsOf("griff", ""); len(got) != 0 {
		t.Fatalf("a healthy AP: %v", got)
	}
	// Its netifd lost network.wireless: critical, as the AP says so.
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 90, "wireless_missing": true}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	got := alertsOf("griff", "")
	if len(got) != 1 || got[0]["kind"] != "wireless-missing" || got[0]["severity"] != "critical" || got[0]["name"] != "ShedAP" {
		t.Fatalf("alerts = %v", got)
	}
	// Under a folder it isn't in, none of its alerts.
	if got := alertsOf("griff", "?under=no-such-folder"); len(got) != 0 {
		t.Fatalf("under another folder: %v", got)
	}
	// office has no role in Locations, so it sees no AP's alerts.
	if got := alertsOf("office", ""); len(got) != 0 {
		t.Fatalf("office sees %v", got)
	}
}

// Where an AP's alerts go (0101): the folders' notify.* fields, nearest
// first, the URLs sealed in the log and opened only to send, and never in
// an AP's config.
func TestNotifyTarget(t *testing.T) {
	f := newFixture(t)
	for _, op := range []map[string]any{
		{"kind": "set", "tree": "locations", "node": "example", "path": "notify.ntfy", "value": "https://ntfy.example/example-alerts"},
		{"kind": "set", "tree": "locations", "node": "house", "path": "notify.severity", "value": "warning"},
		{"kind": "set", "tree": "locations", "node": "house", "path": "notify.resolved", "value": false},
	} {
		if code, body := f.change("griff", op); code != 200 {
			t.Fatalf("%v: %d %v", op, code, body)
		}
	}
	got := f.api.notifyTarget(f.log.Snapshot(), "office-ap")
	if got.Ntfy != "https://ntfy.example/example-alerts" || got.Webhook != "" || got.Least != "warning" || got.Resolved {
		t.Fatalf("target = %+v", got)
	}
	// Sealed as it is kept, and shown so.
	_, page := f.do("GET", "/v1/trees/locations/nodes/example", "griff", nil)
	if v, _ := page["fields"].(map[string]any)["notify.ntfy"].(map[string]any)["value"].(map[string]any); v["sealed"] != true {
		t.Fatalf("notify.ntfy shows %v", page["fields"].(map[string]any)["notify.ntfy"])
	}
	// Not in the AP's config.
	_, cfg := f.do("GET", "/v1/aps/office-ap/config", "griff", nil)
	if doc, _ := cfg["document"].(map[string]any); doc["notify"] != nil {
		t.Fatalf("the AP's document has notify: %v", doc["notify"])
	}
}

// An alert calls a client a person named by that name, with its MAC after
// (0153); one already named, one no one named and a longer run of hex are
// left as they are.
func TestAlertsNameClients(t *testing.T) {
	f := newFixture(t)
	if err := f.api.conds.NameClient("a8:b5:8e:8c:93:89", "kettle", "griff"); err != nil {
		t.Fatal(err)
	}
	as := []alerts.Alert{
		{Message: "power control has 2.4 GHz at 8 dBm, where a8:b5:8e:8c:93:89, which no other AP hears better, hears it at -82 dBm"},
		{Message: "kettle (a8:b5:8e:8c:93:89) came online here 30 times in the last hour"},
		{Message: "30:86:2d:c3:0d:40, not one of the APs', is on your wire"},
		{Message: "a8:b5:8e:8c:93:89,24:58:7c:4e:ed:dc and fe80::a8:b5:8e:8c:93:89:aa"},
	}
	f.api.nameClients(as)
	want := []string{
		"power control has 2.4 GHz at 8 dBm, where kettle (a8:b5:8e:8c:93:89), which no other AP hears better, hears it at -82 dBm",
		"kettle (a8:b5:8e:8c:93:89) came online here 30 times in the last hour",
		"30:86:2d:c3:0d:40, not one of the APs', is on your wire",
		"kettle (a8:b5:8e:8c:93:89),24:58:7c:4e:ed:dc and fe80::a8:b5:8e:8c:93:89:aa",
	}
	for i, a := range as {
		if a.Message != want[i] {
			t.Errorf("%d: %q\nwant %q", i, a.Message, want[i])
		}
	}
}

// An AP in maintenance (0218): its alerts are listed, said to be in
// maintenance and counted apart; past until, it is in service again.
func TestAlertsInMaintenance(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 90, "wireless_missing": true}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	set := func(values map[string]any) {
		t.Helper()
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "values": values}); code != 200 {
			t.Fatalf("set: %d %v", code, b)
		}
	}
	look := func() (map[string]any, map[string]any) {
		t.Helper()
		_, body := f.do("GET", "/v1/alerts", "griff", nil)
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["ap"] == ap && m["kind"] == "wireless-missing" {
				return m, body["counts"].(map[string]any)
			}
		}
		t.Fatalf("no wireless-missing alert: %v", body)
		return nil, nil
	}
	set(map[string]any{"maintenance.on": true, "maintenance.until": "2099-01-01T12:00Z", "maintenance.why": "moving it"})
	a, c := look()
	if a["maintenance"] != "in maintenance until 2099-01-01 12:00 UTC: moving it" || c["critical"] != 0.0 || c["maintenance"] != 1.0 {
		t.Fatalf("in maintenance: %v, counts %v", a, c)
	}
	set(map[string]any{"maintenance.until": "2020-01-01"})
	if a, c := look(); a["maintenance"] != nil || c["critical"] != 1.0 || c["maintenance"] != 0.0 {
		t.Fatalf("past until: %v, counts %v", a, c)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "values": map[string]any{"maintenance.until": "2026-13-01"}}); code == 200 {
		t.Fatalf("a month that is none: %d %v", code, b)
	}
}

// A radio whose minutes say it sent at no power, three running, is an
// alert on its AP (0408), from the minutes the manager keeps; gone once a
// minute says its power again.
func TestRadioNoPowerAlert(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 3600,
		"radios": []any{map[string]any{"radio": "radio0", "band": "5g", "channel": 36, "width": 80, "clients": 0, "bss": 1, "bss_want": 1, "txpower": 0}}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	minute := time.Now().Truncate(time.Minute)
	said := func(ago, power int) conditions.RadioMinute {
		return conditions.RadioMinute{AP: hierarchy.NodeID(ap), At: minute.Add(-time.Duration(ago) * time.Minute), Radio: "radio0", Band: "5g", Power: &power}
	}
	found := func() map[string]any {
		t.Helper()
		_, body := f.do("GET", "/v1/alerts", "griff", nil)
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["kind"] == "radio-no-power" {
				return m
			}
		}
		return nil
	}
	// Two minutes at none, as a radio that starts: nothing yet.
	if err := f.api.conds.RecordMinutes([]conditions.RadioMinute{said(5, 17), said(4, 0), said(3, 0)}, nil); err != nil {
		t.Fatal(err)
	}
	if a := found(); a != nil {
		t.Fatalf("two minutes: %v", a)
	}
	if err := f.api.conds.RecordMinutes([]conditions.RadioMinute{said(2, 0)}, nil); err != nil {
		t.Fatal(err)
	}
	a := found()
	if a == nil || a["key"] != "radio-no-power:5g" || a["severity"] != "warning" || a["ap"] != ap ||
		!strings.Contains(a["message"].(string), "its 5 GHz radio (radio0) has its networks on the air and says it sends at 0 dBm") {
		t.Fatalf("three minutes: %v", a)
	}
	if err := f.api.conds.RecordMinutes([]conditions.RadioMinute{said(1, 17)}, nil); err != nil {
		t.Fatal(err)
	}
	if a := found(); a != nil {
		t.Fatalf("at its power again: %v", a)
	}
}

// A client of the APs' heard on a rogue in the last quarter hour is an
// alert on the AP that heard it (0160): not one no AP served, nor one on a
// BSSID its folders know, nor on one of the APs' own, nor one heard long
// ago.
func TestClientOnRogue(t *testing.T) {
	f := newFixture(t)
	ap, _, _ := f.adopted()
	id := hierarchy.NodeID(ap)
	c := f.api.conds
	if err := c.SeeClients(id, []conditions.ClientSeen{{MAC: "a8:b5:8e:8c:93:89", SSID: "Home Wi-Fi", Host: "kettle"}, {MAC: "24:58:7c:4e:ed:dc", SSID: "Home Wi-Fi"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.NameClient("24:58:7c:4e:ed:dc", "closet UPS", "griff"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := c.RecordRogueClients(id, []conditions.RogueClient{
		{MAC: "a8:b5:8e:8c:93:89", BSSID: "30:86:2d:c3:0d:50", SSID: "C230-test", LastAt: now, Frames: 40},
		{MAC: "24:58:7c:4e:ed:dc", BSSID: "aa:aa:aa:aa:aa:01", SSID: "Known", LastAt: now, Frames: 9},
		{MAC: "e2:e3:40:cb:59:c5", BSSID: "30:86:2d:c3:0d:50", SSID: "C230-test", LastAt: now, Frames: 107},
		{MAC: "24:58:7c:4e:ed:dc", BSSID: "30:86:2d:c3:0d:40", SSID: "C230-test", LastAt: now.Add(-time.Hour), Frames: 3},
	}); err != nil {
		t.Fatal(err)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "path": "rogues.known", "value": []string{"AA:AA:AA:AA:AA:01"}}); code != 200 {
		t.Fatalf("known: %d %v", code, b)
	}
	got := f.api.onRogues(f.api.log.Snapshot(), now)[id]
	if len(got) != 1 || got[0].MAC != "a8:b5:8e:8c:93:89" || got[0].Who != "kettle (a8:b5:8e:8c:93:89)" || got[0].BSSID != "30:86:2d:c3:0d:50" || got[0].SSID != "C230-test" {
		t.Fatalf("on rogues = %+v", got)
	}
	_, body := f.do("GET", "/v1/alerts", "griff", nil)
	var keys []string
	for _, a := range body["alerts"].([]any) {
		if m := a.(map[string]any); m["kind"] == "client-on-rogue" {
			keys = append(keys, m["key"].(string))
			if !strings.Contains(m["message"].(string), `kettle (a8:b5:8e:8c:93:89), a client of the APs', was heard sending to 30:86:2d:c3:0d:50 ("C230-test")`) {
				t.Errorf("message = %s", m["message"])
			}
			// When it was last heard there (0401).
			if m["last"] == nil {
				t.Errorf("no last: %v", m)
			}
		}
	}
	if strings.Join(keys, " ") != "client-on-rogue:a8:b5:8e:8c:93:89@30:86:2d:c3:0d:50" {
		t.Fatalf("alerts = %v", keys)
	}
}

// An AP that runs RRM's planned moves by its own clock, with no zone set
// and its clock on UTC, says so (0262); its window is the field's default
// where none is set, a zone set ends it, and the tests on a schedule go by
// system.tz whatever its clock.
func TestClockZoneAlert(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	set := func(values map[string]any) float64 {
		t.Helper()
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "values": values}); code != 200 {
			t.Fatalf("set: %d %v", code, b)
		}
		v, _ := f.api.log.Version(hierarchy.NodeID(ap))
		return float64(v)
	}
	said := func(rule any) string {
		t.Helper()
		if code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 90,
			"time": map[string]any{"synced": true, "zone": "UTC", "rule": rule}}, nil); code != 200 {
			t.Fatalf("state: %d %v", code, body)
		}
		_, body := f.do("GET", "/v1/alerts", "griff", nil)
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["ap"] == ap && m["kind"] == "clock-zone" {
				return m["message"].(string)
			}
		}
		return ""
	}
	version = set(map[string]any{"rrm.enabled": false}) // on unless turned off (0482)
	if got := said("GMT0"); got != "" {
		t.Fatalf("nothing by local hours: %s", got)
	}
	version = set(map[string]any{"rrm.enabled": true})
	if got := said("GMT0"); !strings.Contains(got, "RRM's planned moves (02:00-05:00) happen at those hours in UTC") {
		t.Fatalf("RRM on: %q", got)
	}
	if got := said("CST6CDT,M3.2.0,M11.1.0"); got != "" {
		t.Fatalf("its clock has a zone: %s", got)
	}
	// An agent that does not say its clock's zone says nothing.
	if got := said(nil); got != "" {
		t.Fatalf("no rule: %s", got)
	}
	version = set(map[string]any{"assurance.tests.every": 15, "assurance.tests.window": "01:00-05:00", "rrm.window": "03:00-04:00"})
	if got := said("CST6CDT,M3.2.0,M11.1.0"); !strings.Contains(got, "so the client tests on a schedule (01:00-05:00) happen") || strings.Contains(got, "RRM") {
		t.Fatalf("by the manager: %q", got)
	}
	if got := said("UTC0"); !strings.Contains(got, "RRM's planned moves (03:00-04:00) and the client tests on a schedule (01:00-05:00)") {
		t.Fatalf("both: %q", got)
	}
	version = set(map[string]any{"system.tz": "America/Chicago"})
	if got := said("UTC0"); got != "" {
		t.Fatalf("a zone set: %s", got)
	}
}

// What happened while an AP was in maintenance is no alert after it
// (0398). A radio's firmware that crashed and came back is said for six
// hours: where the crash was in a spell that has ended, the alert says so,
// with when that ended, and is counted with those in maintenance; where it
// was before the spell, or after it, or the spell has not ended as the
// manager has it, it is an alert as any. One that says what is so now, as a
// radio not back, is never of a spell. Nor is one the alert log has from
// before the spell (0400): it was there without it.
func TestAlertsOfMaintenanceOver(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	id := hierarchy.NodeID(ap)
	report := func(ago int, recovered bool) {
		t.Helper()
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 90000, "fw_crashes": []any{
			map[string]any{"ago": ago, "driver": "ath11k", "device": "c000000.wifi", "recovered": recovered, "radios": []string{"radio0"}, "bands": []string{"5g"}},
		}}, nil); code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
	}
	look := func() (map[string]any, map[string]any) {
		t.Helper()
		_, body := f.do("GET", "/v1/alerts", "griff", nil)
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["ap"] == ap && m["kind"] == "fw-crash" {
				return m, body["counts"].(map[string]any)
			}
		}
		t.Fatalf("no fw-crash alert: %v", body)
		return nil, nil
	}
	// It crashed 40 minutes ago and came back; no maintenance is known.
	report(40*60, true)
	a, c := look()
	warnings := c["warning"].(float64) // this one, and what else the fixture's AP has
	if a["maintenance"] != nil || a["maintenance_ended"] != nil || a["last"] == nil || warnings < 1 || c["maintenance"] != 0.0 {
		t.Fatalf("no maintenance known: %v, counts %v", a, c)
	}
	// A test window from 50 to 30 minutes ago: the crash was in it.
	began, ended := time.Now().Add(-50*time.Minute), time.Now().Add(-30*time.Minute)
	must(t, f.conds.BeginSpell(conditions.Spell{AP: id, Began: began, Held: true, Why: "a module tried"}))
	if a, c := look(); a["maintenance"] != nil || c["warning"] != warnings {
		t.Fatalf("a spell not ended as the manager has it, the AP not in maintenance: %v, counts %v", a, c)
	}
	must(t, f.conds.EndSpell(id, began, ended))
	a, c = look()
	want := "happened in a test window that ended " + ended.UTC().Format("2006-01-02 15:04") + " UTC, and not since: a module tried"
	if a["maintenance"] != want || a["maintenance_ended"] == nil || c["warning"] != warnings-1 || c["maintenance"] != 1.0 {
		t.Fatalf("of the test window: %v, counts %v, want %q", a, c, want)
	}
	// It crashed again ten minutes ago, after the window: an alert as any.
	report(10*60, true)
	if a, c := look(); a["maintenance"] != nil || a["maintenance_ended"] != nil || c["warning"] != warnings || c["maintenance"] != 0.0 {
		t.Fatalf("again after the window: %v, counts %v", a, c)
	}
	// One an hour ago, before the window: not the window's.
	report(60*60, true)
	if a, _ := look(); a["maintenance"] != nil {
		t.Fatalf("before the window: %v", a)
	}
	// One in the window that the radio is not back from says what is so
	// now: critical, and no one's but the radio's.
	report(40*60, false)
	if a, c := look(); a["maintenance"] != nil || a["last"] != nil || a["severity"] != "critical" || c["critical"] != 1.0 || c["maintenance"] != 0.0 {
		t.Fatalf("not back: %v, counts %v", a, c)
	}
	// Maintenance that was no test window says so.
	began2, ended2 := time.Now().Add(-25*time.Minute), time.Now().Add(-15*time.Minute)
	must(t, f.conds.BeginSpell(conditions.Spell{AP: id, Began: began2}))
	must(t, f.conds.EndSpell(id, began2, ended2))
	report(20*60, true)
	a, _ = look()
	if a["maintenance"] != "happened in maintenance that ended "+ended2.UTC().Format("2006-01-02 15:04")+" UTC, and not since" {
		t.Fatalf("of maintenance: %v", a)
	}
	// The alert log has it from 40 minutes ago, before that maintenance: it
	// was there without it, and is an alert as any (0400), since when the
	// log says. One the log has begun in the maintenance is its doing.
	key := a["key"].(string)
	before := time.Now().Add(-40 * time.Minute)
	lid, err := f.conds.BeginAlert(conditions.LoggedAlert{AP: id, Key: key, Kind: "fw-crash", Severity: "warning", Message: "its firmware crashed", Began: before})
	must(t, err)
	if a, c := look(); a["maintenance"] != nil || a["maintenance_ended"] != nil || c["maintenance"] != 0.0 || a["since"] != before.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("there before the maintenance: %v, counts %v", a, c)
	}
	must(t, f.conds.EndAlert(lid, time.Now().Add(-30*time.Minute)))
	_, err = f.conds.BeginAlert(conditions.LoggedAlert{AP: id, Key: key, Kind: "fw-crash", Severity: "warning", Message: "its firmware crashed", Began: time.Now().Add(-22 * time.Minute)})
	must(t, err)
	if a, c := look(); a["maintenance"] == nil || a["maintenance_ended"] == nil || c["maintenance"] != 1.0 {
		t.Fatalf("begun in the maintenance: %v, counts %v", a, c)
	}
}

// The manager keeps when each AP was in maintenance (0398), from whether
// it is at each look: a spell begins when it first sees the AP in
// maintenance, with whether it holds still and why, and ends when it first
// sees it out, at the maintenance's own end where that has come; a manager
// that starts again goes on from the spells the store has open.
func TestSpellsKept(t *testing.T) {
	f := newFixture(t)
	ap, _, _ := f.adopted()
	id := hierarchy.NodeID(ap)
	set := func(values map[string]any) {
		t.Helper()
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": ap, "values": values}); code != 200 {
			t.Fatalf("set: %d %v", code, b)
		}
	}
	open := func() []conditions.Spell {
		t.Helper()
		got, err := f.conds.OpenSpells()
		must(t, err)
		return got
	}
	k := newSpellKeeper()
	t0 := time.Date(2026, 11, 21, 13, 56, 0, 0, time.UTC)
	f.api.keepSpells(k, f.log.Snapshot(), t0)
	if got := open(); len(got) != 0 {
		t.Fatalf("none in maintenance: %+v", got)
	}
	set(map[string]any{"maintenance.on": true, "maintenance.hold": true, "maintenance.until": "2026-11-21T14:28Z", "maintenance.why": "a module tried"})
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(time.Minute))
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(2*time.Minute))
	if got := open(); len(got) != 1 || got[0].AP != id || !got[0].Began.Equal(t0.Add(time.Minute)) || !got[0].Held || got[0].Why != "a module tried" {
		t.Fatalf("in a test window: %+v", got)
	}
	// Its end came between two looks: it ended then, not at the look.
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(32*time.Minute+40*time.Second))
	if got := open(); len(got) != 0 {
		t.Fatalf("past its end: %+v", got)
	}
	if sp, ok, err := f.conds.SpellAt(id, t0.Add(10*time.Minute), 0); err != nil || !ok || sp.Ended == nil || !sp.Ended.Equal(time.Date(2026, 11, 21, 14, 28, 0, 0, time.UTC)) {
		t.Fatalf("the spell kept: %+v %v %v", sp, ok, err)
	}
	// Maintenance whose end has not come, taken away: it ends at the look
	// that sees it gone. A keeper made anew meanwhile goes on from what is open.
	set(map[string]any{"maintenance.on": true, "maintenance.hold": false, "maintenance.until": "2099-01-01T12:00Z", "maintenance.why": "moving it"})
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(60*time.Minute))
	if got := open(); len(got) != 1 || got[0].Held || got[0].Why != "moving it" {
		t.Fatalf("in maintenance: %+v", got)
	}
	k = newSpellKeeper()
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(61*time.Minute))
	if got := open(); len(got) != 1 || !got[0].Began.Equal(t0.Add(60*time.Minute)) {
		t.Fatalf("a manager started again, still in maintenance: %+v", got)
	}
	set(map[string]any{"maintenance.on": false})
	f.api.keepSpells(k, f.log.Snapshot(), t0.Add(70*time.Minute))
	if sp, ok, _ := f.conds.SpellAt(id, t0.Add(65*time.Minute), 0); !ok || sp.Ended == nil || !sp.Ended.Equal(t0.Add(70*time.Minute)) || len(open()) != 0 {
		t.Fatalf("taken away: %+v %v, open %+v", sp, ok, open())
	}
}
