package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// An asking has no longest (0466). The agent keeps one asking for as long
// as its client asks and the AP is up, so a week after an AP starts, each
// device near it that never stops asking has asked for a week: a
// neighbour's, set up with a name that is gone, and a device of ours that
// is stranded and that nobody has seen to. The manager took neither past
// seven days, nor past ten million probes: it left them out of the Heard
// page, ended the stuck alert of the one stranded longest, and said
// report-trimmed of an AP that had nothing wrong with it. Both are taken
// now, and nothing is said to be left out.
func TestAskingLongerThanAWeek(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const (
		opener    = "c0:00:00:00:00:51" // ours: was on twelve days ago, stranded for nine
		neighbour = "c0:00:00:00:00:52" // never ours: asks for a name of its own, for 130 days
	)
	now := time.Now()
	day := 24 * time.Hour
	// As it was recorded when it came online twelve days ago: an attempt
	// said now that is older than a week is taken as arriving now.
	if _, err := f.conds.RecordConnections(hierarchy.NodeID(ap), []conditions.Connection{{MAC: opener, Started: now.Add(-12 * day), Said: now.Add(-12 * day).UnixMilli(),
		Network: "sweet", SSID: "Home Wi-Fi", Band: "2g", Outcome: "online", Stage: "internet", TookMS: 3000, Record: json.RawMessage(`{}`), Host: "garage-door"}}); err != nil {
		t.Fatal(err)
	}
	// As the agent writes them: the opener about every 1.1 s, the neighbour
	// twice a second, which is past ten million probes in 130 days.
	const openerProbes, neighbourProbes = 706909, 22464000
	asking := func(mac, network string, began time.Duration, count int) map[string]any {
		return map[string]any{"mac": mac, "network": network, "band": "2g", "channel": 1, "signal": -62, "best": -55, "count": count,
			"first": now.Add(-began).UnixMilli(), "last": now.Add(-time.Second).UnixMilli()}
	}
	heard := func(mac, network string, ssids []string, began time.Duration, count int) map[string]any {
		h := asking(mac, network, began, count)
		h["ssids"], h["any"] = ssids, false
		return h
	}
	report := map[string]any{"version": version, "uptime": 60,
		"radios":   []any{map[string]any{"radio": "radio0", "band": "2g", "channel": 11, "width": 20, "clients": 0, "bss": 1, "bss_want": 1, "txpower": 15}},
		"unserved": []any{asking(opener, "sweet", 9*day, openerProbes)},
		"heard": []any{heard(opener, "sweet", []string{}, 9*day, openerProbes),
			heard(neighbour, "", []string{"TheirOldName"}, 130*day, neighbourProbes)}}
	code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil)
	if code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	if lo, _ := body["left_out"].([]any); len(lo) != 0 {
		t.Errorf("left out of the report: %v, want nothing", lo)
	}

	// The stranded one is still spoken for, by how long it has asked, and
	// nothing says the AP's report was trimmed.
	_, body = f.do("GET", "/v1/alerts", "griff", nil)
	stuck := ""
	for _, a := range body["alerts"].([]any) {
		m := a.(map[string]any)
		switch m["kind"] {
		case "stuck":
			stuck, _ = m["message"].(string)
		case "report-trimmed":
			t.Errorf("an alert says the report was trimmed: %v", m)
		}
	}
	if want := "garage-door (" + opener + ") has asked for \"Home Wi-Fi\" for 9 days and never tried to join"; !strings.Contains(stuck, want) {
		t.Errorf("the stuck alert says %q, not %q", stuck, want)
	}

	// Both are on the Heard page, each with what the AP counted.
	code, body = f.do("GET", "/v1/heard", "griff", nil)
	if code != 200 {
		t.Fatalf("heard: %d %v", code, body)
	}
	counts := map[string]float64{}
	for _, d := range body["devices"].([]any) {
		m := d.(map[string]any)
		if aps, _ := m["aps"].([]any); len(aps) == 1 && aps[0].(map[string]any)["ap"] == ap {
			counts[m["mac"].(string)], _ = aps[0].(map[string]any)["count"].(float64)
		}
	}
	if len(counts) != 2 || counts[opener] != openerProbes || counts[neighbour] != neighbourProbes {
		t.Errorf("heard: %v, want the opener with %d probes and the neighbour with %d", counts, openerProbes, neighbourProbes)
	}
}

// What an asking's times and count are still held to (0466): it began, it
// was last heard no earlier than it began, and it has a probe to it. How
// long it went on and how many probes it came to are not held to anything a
// real one reaches.
func TestAskingCheck(t *testing.T) {
	const began = int64(1795600000000) // ms by an AP's clock
	const day = int64(24 * 3600 * 1000)
	ch, sig := 1, -60
	for _, c := range []struct {
		what        string
		first, last int64
		count       int
		ok          bool
	}{
		{"twenty minutes", began, began + 20*60*1000, 1092, true},
		{"one probe", began, began, 1, true},
		{"a week and a minute", began, began + 7*day + 60000, 97881, true},
		{"a year, at twice a second", began, began + 365*day, 63072000, true},
		{"last heard before it began", began, began - 1, 5, false},
		{"begun at no time", 0, began, 5, false},
		{"no probe", began, began + 1000, 0, false},
	} {
		u := unservedClient{MAC: "02:00:00:00:00:51", Network: "sweet", Band: "2g", Channel: &ch, Signal: &sig, Best: &sig, Count: c.count, First: c.first, Last: c.last}
		if err := u.check(); (err == nil) != c.ok {
			t.Errorf("unserved, %s: %v, want taken %v", c.what, err, c.ok)
		}
		h := heardClient{MAC: u.MAC, SSIDs: []string{"TheirOldName"}, Band: "2g", Channel: &ch, Signal: &sig, Best: &sig, Count: c.count, First: c.first, Last: c.last}
		if err := h.check(); (err == nil) != c.ok {
			t.Errorf("heard, %s: %v, want taken %v", c.what, err, c.ok)
		}
	}
}
