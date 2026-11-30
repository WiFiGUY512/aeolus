package api

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A radio's minutes as its soak says them (0396): a gap an agent update
// explains is counted apart, a radio whose minutes stopped while it should
// be on the air misses them now, one that should not was taken out of
// service, and of an AP not heard from neither is said.
func TestSoakRadios(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 30, 0, time.UTC)
	m := func(ago int) time.Time { return now.Truncate(time.Minute).Add(-time.Duration(ago) * time.Minute) }
	gap := func(ago, n int) conditions.MinuteGap { return conditions.MinuteGap{At: m(ago), Minutes: n} }
	span := func(radio string, last int, gaps ...conditions.MinuteGap) conditions.RadioSpan {
		return conditions.RadioSpan{Radio: radio, Band: "5g", Minutes: 100, First: m(600), Last: m(last), Gaps: gaps}
	}
	// An update heard of 100 s after the minute at -300 began.
	updates := []time.Time{m(300).Add(100 * time.Second)}
	up := map[string]bool{"radio0": true, "radio1": true, "radio2": false}
	got, ongoing, last := soakRadios([]conditions.RadioSpan{
		span("radio0", 1, gap(500, 4), gap(300, 1), gap(200, 2)),
		span("radio1", 30),
		span("radio2", 30),
		span("radio3", 30), // not in the report at all
		span("radio4", 1, gap(300, 3)),
	}, updates, nil, nil, up, true, now)
	if !ongoing {
		t.Error("radio1 is up and sends no minutes: that goes on")
	}
	if want := m(198); !last.Equal(want) {
		t.Errorf("the latest gap ended %s, want %s", last, want)
	}
	r := got[0]
	if r.Missed != 6 || r.AtUpdates != 1 || r.Ended || len(r.Gaps) != 3 || !r.Gaps[0].At.Equal(m(200)) || r.Gaps[0].Update || !r.Gaps[1].Update || r.Gaps[2].Minutes != 4 {
		t.Errorf("radio0: %+v", r)
	}
	if r = got[1]; r.Missed != 29 || r.Ended || len(r.Gaps) != 1 || !r.Gaps[0].Ongoing || !r.Gaps[0].At.Equal(m(29)) {
		t.Errorf("radio1: %+v", r)
	}
	for _, r := range got[2:4] {
		if r.Missed != 0 || !r.Ended || len(r.Gaps) != 0 {
			t.Errorf("%s: %+v", r.Radio, r)
		}
	}
	// Three minutes at an update are more than an update costs.
	if r = got[4]; r.Missed != 3 || r.AtUpdates != 0 || r.Gaps[0].Update {
		t.Errorf("radio4: %+v", r)
	}
	// A minute that is only a little late is none missing.
	got, ongoing, _ = soakRadios([]conditions.RadioSpan{span("radio0", 3)}, nil, nil, nil, up, true, now)
	if ongoing || got[0].Missed != 0 || got[0].Ended {
		t.Errorf("a minute three minutes old: %+v", got[0])
	}
	// An AP not heard from: its radios' minutes stopped, and whether they
	// are off the air or out of service no one can say.
	got, ongoing, _ = soakRadios([]conditions.RadioSpan{span("radio0", 300), span("radio2", 300)}, nil, nil, nil, up, false, now)
	if ongoing || got[0].Missed != 0 || got[0].Ended || got[1].Ended || len(got[0].Gaps) != 0 {
		t.Errorf("an AP not heard from: %+v", got)
	}
}

// A gap all in the AP's maintenance (0414) is a test window's: counted
// apart, as one at an update is, and no part of when it last held steady;
// so is a radio off the air in maintenance now. One that runs past the
// window is the radio's.
func TestSoakRadiosInMaintenance(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 30, 0, time.UTC)
	m := func(ago int) time.Time { return now.Truncate(time.Minute).Add(-time.Duration(ago) * time.Minute) }
	gap := func(ago, n int) conditions.MinuteGap { return conditions.MinuteGap{At: m(ago), Minutes: n} }
	span := func(radio string, last int, gaps ...conditions.MinuteGap) conditions.RadioSpan {
		return conditions.RadioSpan{Radio: radio, Band: "5g", Minutes: 100, First: m(600), Last: m(last), Gaps: gaps}
	}
	// A window from -120 to -60, and one open since -20.
	held := func(from, to time.Time) bool {
		return (!from.Before(m(120)) && !to.After(m(60))) || !from.Before(m(20))
	}
	up := map[string]bool{"radio0": true, "radio1": true}
	got, ongoing, last := soakRadios([]conditions.RadioSpan{
		span("radio0", 1, gap(300, 5), gap(110, 12), gap(70, 15)),
		span("radio1", 10),
	}, nil, held, nil, up, true, now)
	if ongoing {
		t.Error("radio1 is off the air in the open window: no gap goes on against the build")
	}
	if want := m(55); !last.Equal(want) {
		t.Errorf("the latest gap that counts ended %s, want %s (the one at -70, past the window's end)", last, want)
	}
	r := got[0]
	if r.Missed != 20 || r.AtMaintenance != 12 || !r.Gaps[1].Maintenance || r.Gaps[0].Maintenance || r.Gaps[2].Maintenance {
		t.Errorf("radio0: %+v, want the gap at -110 in the window and the one at -70 past its end", r)
	}
	if r = got[1]; r.Missed != 0 || r.AtMaintenance != 9 || len(r.Gaps) != 1 || !r.Gaps[0].Maintenance || !r.Gaps[0].Ongoing {
		t.Errorf("radio1: %+v", r)
	}
}

// A gap the radio had no network to have on the air in (0414), by the AP's
// report from within it, is idle: counted apart, and no part of when it
// last held steady.
func TestSoakRadiosIdle(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 30, 0, time.UTC)
	m := func(ago int) time.Time { return now.Truncate(time.Minute).Add(-time.Duration(ago) * time.Minute) }
	gap := func(ago, n int) conditions.MinuteGap { return conditions.MinuteGap{At: m(ago), Minutes: n} }
	span := conditions.RadioSpan{Radio: "radio3", Band: "6g", Minutes: 100, First: m(600), Last: m(1), Gaps: []conditions.MinuteGap{gap(400, 236), gap(100, 20)}}
	// The first gap was between test networks; in the second, a network
	// was on and the radio sent nothing.
	idle := func(radio string, from, to time.Time) bool { return radio == "radio3" && from.Equal(m(400)) }
	got, _, last := soakRadios([]conditions.RadioSpan{span}, nil, nil, idle, map[string]bool{"radio3": true}, true, now)
	r := got[0]
	if r.AtIdle != 236 || r.Missed != 20 || !r.Gaps[1].Idle || r.Gaps[0].Idle {
		t.Errorf("radio3: %+v, want the gap at -400 idle and the one at -100 missed", r)
	}
	if want := m(80); !last.Equal(want) {
		t.Errorf("the latest gap that counts ended %s, want %s", last, want)
	}
}

// Which radios a report gives networks to have on the air (0414): where
// any radio says how many, one that does not has none, as the agent says
// it only of a radio that has some; of an agent that says it of none, one
// that is up.
func TestSoakServes(t *testing.T) {
	yes, two := true, 2
	got := soakServes([]radioState{{Radio: "radio0", Up: &yes, BSSWant: &two}, {Radio: "radio1", Up: &yes}})
	if !got["radio0"] || got["radio1"] {
		t.Errorf("an agent that says it: %v, want radio0 alone", got)
	}
	got = soakServes([]radioState{{Radio: "radio0", Up: &yes}, {Radio: "radio1"}})
	if !got["radio0"] || got["radio1"] {
		t.Errorf("an agent that says it of none: %v, want the radio that is up", got)
	}
}

// How an AP has held up on the firmware it runs (0396): since the restart
// it came up on its build at, the restarts after it, the crashes of its
// radios' firmware, and the minutes its radios have no record of.
func TestFirmwareSoak(t *testing.T) {
	f := newFixture(t)
	id, token, version := f.adopted()
	ap := hierarchy.NodeID(id)
	now := time.Now().UTC().Truncate(time.Minute)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	const was, runs = "v2026.10.17.1-150-g0123456", "v2026.10.17.1-159-ge6a703e"
	said := func(build string, uptime int) map[string]any {
		t := true
		return map[string]any{"version": version, "uptime": uptime, "openwrt": "SNAPSHOT",
			"firmware": map[string]any{"dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r38195-7edc67adad", "target": "ipq806x/generic", "board": "netgear,r7800", "build": build},
			"radios": []any{
				map[string]any{"radio": "radio0", "band": "5g", "channel": 36, "width": 80, "clients": 1, "up": t, "bss": 1, "bss_want": 1},
				map[string]any{"radio": "radio1", "band": "2g", "channel": 6, "width": 20, "clients": 0, "up": t, "bss": 1, "bss_want": 1}}}
	}
	// What it reported before: the build before, then this one after a
	// restart two days ago, and again after a restart ten hours ago.
	for _, r := range []struct {
		ago    time.Duration
		build  string
		uptime int
	}{{50 * time.Hour, was, 100000}, {47 * time.Hour, runs, 3600}, {11 * time.Hour, runs, 37 * 3600}, {10*time.Hour - 5*time.Minute, runs, 300}} {
		raw, err := json.Marshal(said(r.build, r.uptime))
		must(t, err)
		*f.skew = -r.ago
		must(t, f.conds.RecordState(ap, int64(version), raw))
	}
	*f.skew = 0
	must(t, f.conds.AddEvents(ap, []conditions.APEvent{
		{At: ago(70 * time.Hour), Kind: "restart", Text: "restarted: it had been up 3 days"},
		{At: ago(48 * time.Hour), Kind: "restart", Text: "restarted: it had been up 20 h"},
		{At: ago(10 * time.Hour), Kind: "restart", Text: "restarted: it had been up 38 h"},
		{At: ago(30*time.Hour - 100*time.Second), Kind: "agent", Text: "agent updated from v1 to v2"},
	}))
	// Its radios' minutes since: radio0 misses the minute an agent update
	// fell in and three about the restart; radio1 is whole; radio2 ran
	// for an hour and is no longer there.
	var rows []conditions.RadioMinute
	for at := ago(48*time.Hour - 3*time.Minute); at.Before(now); at = at.Add(time.Minute) {
		d := now.Sub(at)
		update := d == 30*time.Hour
		restart := d <= 10*time.Hour+time.Minute && d > 10*time.Hour-2*time.Minute
		if !update && !restart {
			rows = append(rows, conditions.RadioMinute{AP: ap, At: at, Radio: "radio0", Band: "5g"})
		}
		rows = append(rows, conditions.RadioMinute{AP: ap, At: at, Radio: "radio1", Band: "2g"})
		if d <= 40*time.Hour && d > 39*time.Hour {
			rows = append(rows, conditions.RadioMinute{AP: ap, At: at, Radio: "radio2", Band: "6g"})
		}
	}
	must(t, f.conds.RecordMinutes(rows, nil))
	// A crash before it came up on this build, and one since.
	for _, c := range []struct{ began, ended time.Duration }{{60 * time.Hour, 54 * time.Hour}, {20 * time.Hour, 14 * time.Hour}} {
		n, err := f.conds.BeginAlert(conditions.LoggedAlert{AP: ap, Key: "fw-crash:radio0", Kind: "fw-crash", Severity: "warning", Short: "5 GHz firmware crashed, back", Message: "m", Began: ago(c.began)})
		must(t, err)
		must(t, f.conds.EndAlert(n, ago(c.ended)))
	}
	// Its report now: up ten hours, on the build.
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, said(runs, 36000), nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	// A second AP that never reported is not listed.
	if code, _, b := f.apDo("POST", "/v1/enroll", "", map[string]any{"mac": "02:00:00:00:00:02", "hostname": "Second", "board": "netgear,r7800"}, nil); code != 201 {
		t.Fatalf("enroll: %d %v", code, b)
	}

	stamp := func(v any) time.Time {
		t.Helper()
		s, _ := v.(string)
		at, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatalf("a time: %v", v)
		}
		return at
	}
	near := func(what string, v any, want time.Time) {
		t.Helper()
		if d := stamp(v).Sub(want); d < -2*time.Second || d > 2*time.Second {
			t.Errorf("%s: %v, want %s", what, v, want.Format(time.RFC3339))
		}
	}
	read := func(query string) map[string]any {
		t.Helper()
		code, body := f.do("GET", "/v1/firmware/soak"+query, "griff", nil)
		if code != 200 {
			t.Fatalf("soak%s: %d %v", query, code, body)
		}
		aps := body["aps"].([]any)
		if len(aps) != 1 {
			t.Fatalf("soak%s: %d APs, want the one that reported: %v", query, len(aps), aps)
		}
		return aps[0].(map[string]any)
	}
	a := read("")
	if a["ap"] != id || a["build"] != runs || a["release"] != "SNAPSHOT-r38195-7edc67adad" || a["board"] != "netgear,r7800" || a["since_is"] != "flashed" {
		t.Errorf("the AP: %v", a)
	}
	near("since", a["since"], ago(48*time.Hour))
	near("reported", a["reported"], time.Now())
	near("up since", a["up_since"], time.Now().Add(-36000*time.Second))
	if rs := a["restarts"].([]any); len(rs) != 1 {
		t.Errorf("restarts: %v", rs)
	} else {
		near("the restart", rs[0].(map[string]any)["at"], ago(10*time.Hour))
	}
	if cs := a["fw_crashes"].([]any); len(cs) != 1 || cs[0].(map[string]any)["key"] != "fw-crash:radio0" || cs[0].(map[string]any)["text"] != "5 GHz firmware crashed, back" {
		t.Errorf("crashes: %v", cs)
	} else {
		near("the crash", cs[0].(map[string]any)["at"], ago(20*time.Hour))
	}
	radios := a["radios"].([]any)
	if len(radios) != 3 {
		t.Fatalf("radios: %v", radios)
	}
	r0, r1, r2 := radios[0].(map[string]any), radios[1].(map[string]any), radios[2].(map[string]any)
	if r0["radio"] != "radio0" || r0["missed"] != 3.0 || r0["at_updates"] != 1.0 || r0["ended"] != nil {
		t.Errorf("radio0: %v", r0)
	}
	if gaps, _ := r0["gaps"].([]any); len(gaps) != 2 {
		t.Errorf("radio0's gaps: %v", r0["gaps"])
	} else {
		newest, older := gaps[0].(map[string]any), gaps[1].(map[string]any)
		near("the gap at the restart", newest["at"], ago(10*time.Hour+time.Minute))
		if newest["minutes"] != 3.0 || newest["update"] != nil || older["minutes"] != 1.0 || older["update"] != true {
			t.Errorf("radio0's gaps: %v", gaps)
		}
	}
	if r1["missed"] != 0.0 || r1["gaps"] != nil || r1["ended"] != nil {
		t.Errorf("radio1: %v", r1)
	}
	if r2["band"] != "6g" || r2["minutes"] != 60.0 || r2["missed"] != 0.0 || r2["ended"] != true {
		t.Errorf("radio2: %v", r2)
	}
	// Steady since the last thing that happened: the gap about the restart
	// ended two minutes after it.
	near("steady since", a["steady_since"], ago(10*time.Hour-2*time.Minute))

	// Counted from a time the caller gives.
	a = read("?since=" + url.QueryEscape(ago(5*time.Hour).Format(time.RFC3339)))
	if a["since_is"] != "asked" || len(a["restarts"].([]any)) != 0 || len(a["fw_crashes"].([]any)) != 0 || a["radios"].([]any)[0].(map[string]any)["missed"] != 0.0 {
		t.Errorf("since five hours: %v", a)
	}
	near("since, asked", a["since"], ago(5*time.Hour))
	near("steady since, asked", a["steady_since"], ago(5*time.Hour))
	// One older than what is kept is as far back as that goes.
	a = read("?since=" + url.QueryEscape(ago(90*24*time.Hour).Format(time.RFC3339)))
	if a["since_is"] != "record" || len(a["restarts"].([]any)) != 3 || len(a["fw_crashes"].([]any)) != 2 {
		t.Errorf("since before the record: %v", a)
	}
	// Only the APs below a node; and a time that is none, or to come, is
	// refused.
	if code, body := f.do("GET", "/v1/firmware/soak?under=landing-zone", "griff", nil); code != 200 || len(body["aps"].([]any)) != 0 {
		t.Errorf("under Landing Zone: %d %v", code, body)
	}
	if aps := read("?under=office"); aps["ap"] != id {
		t.Errorf("under the office: %v", aps)
	}
	for _, bad := range []string{"yesterday", time.Now().Add(time.Hour).UTC().Format(time.RFC3339)} {
		if code, body := f.do("GET", "/v1/firmware/soak?since="+url.QueryEscape(bad), "griff", nil); code != 400 {
			t.Errorf("since=%s: %d %v", bad, code, body)
		}
	}
	if code, _ := f.do("GET", "/v1/firmware/soak", "", nil); code != 401 {
		t.Errorf("no one: %d", code)
	}
}

// An AP that never restarted onto another build in what is kept of it has
// held up as far back as its record goes (0396): here, its first report.
func TestFirmwareSoakFromTheRecord(t *testing.T) {
	f := newFixture(t)
	id, token, version := f.adopted()
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 500, "openwrt": "25.12.5",
		"firmware": map[string]any{"dist": "OpenWrt", "version": "25.12.5", "revision": "r33051-f5dae5ece4", "target": "ipq806x/generic", "board": "netgear,r7800"}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	code, body := f.do("GET", "/v1/firmware/soak", "griff", nil)
	if code != 200 || len(body["aps"].([]any)) != 1 || body["kept_hours"] != 720.0 {
		t.Fatalf("soak: %d %v", code, body)
	}
	a := body["aps"].([]any)[0].(map[string]any)
	if a["ap"] != id || a["since_is"] != "record" || a["release"] != "25.12.5-r33051-f5dae5ece4" || a["build"] != nil ||
		len(a["restarts"].([]any)) != 0 || len(a["fw_crashes"].([]any)) != 0 || len(a["radios"].([]any)) != 0 {
		t.Errorf("the AP: %v", a)
	}
	for _, k := range []string{"since", "steady_since"} {
		at, err := time.Parse(time.RFC3339Nano, a[k].(string))
		if d := time.Since(at); err != nil || d < 0 || d > time.Minute {
			t.Errorf("%s: %v, want its first report's time, now", k, a[k])
		}
	}
}

// A build of the same OpenWrt revision as the one before is a change of
// firmware on the AP's timeline (0396), as a port's builds are.
func TestBuildChangeIsAFirmwareChange(t *testing.T) {
	report := func(build string) *stateReport {
		return &stateReport{Uptime: 1000, OpenWrt: "SNAPSHOT", Firmware: &firmwareState{Version: "SNAPSHOT", Revision: "r38195-7edc67adad", Build: build}}
	}
	for name, c := range map[string]struct {
		was, now string
		want     string
	}{
		"another build":           {"v2026.10.17.1-150-g0123456", "v2026.10.17.1-159-ge6a703e", "firmware changed from build v2026.10.17.1-150-g0123456 to v2026.10.17.1-159-ge6a703e"},
		"the same build":          {"v2026.10.17.1-159-ge6a703e", "v2026.10.17.1-159-ge6a703e", ""},
		"a build named only now":  {"", "v2026.10.17.1-159-ge6a703e", ""},
		"a build no longer named": {"v2026.10.17.1-159-ge6a703e", "", ""},
	} {
		raw, err := json.Marshal(report(c.was))
		must(t, err)
		now := time.Now()
		got := ""
		for _, e := range changes(&conditions.State{At: now.Add(-5 * time.Minute), Report: raw}, now, report(c.now), func(hierarchy.NodeID) string { return "" }) {
			if e.Kind == "firmware" {
				got = e.Text
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
