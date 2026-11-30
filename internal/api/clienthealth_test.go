package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/journey"
)

// The clients a fault touches are counted by cause, each judged where it
// was heard last by the lines its AP's folders set (0368): weak, slow on 5
// or 6 GHz, sent again too much, back again and again, and not getting on.
func TestClientsHealth(t *testing.T) {
	f := newFixture(t)
	if code, b := f.change("griff", map[string]any{"kind": "add-builtins"}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	radios := []any{map[string]any{"radio": "radio0", "band": "5g", "htmodes": []string{"HE20", "HE40"}}, map[string]any{"radio": "radio1", "band": "2g", "htmodes": []string{"HE20"}}}
	living := strings.Split(f.enrollAt("Living", "02:00:00:00:00:6a", "office", radios, map[string]int{"5g": 36, "2g": 1}), "|")
	ap := hierarchy.NodeID(living[0])
	const (
		weak, poor, fine, old2g = "02:aa:00:00:00:01", "02:aa:00:00:00:02", "02:aa:00:00:00:03", "02:aa:00:00:00:04"
		stuck, back             = "02:aa:00:00:00:05", "02:aa:00:00:00:06"
	)
	must(t, f.api.conds.NameClient(poor, "Sam's laptop", "griff"))
	now := time.Now()
	var minutes []conditions.ClientMinute
	add := func(mac, band string, sig int, rate float64, again int64) {
		for i := 11; i >= 0; i-- {
			s, r := sig, rate
			minutes = append(minutes, conditions.ClientMinute{MAC: mac, At: now.Add(-time.Duration(i+1) * time.Minute).Truncate(time.Minute), AP: ap, Band: band, SSID: "Home Wi-Fi",
				Signal: &s, TxRate: &r, Secs: 60, Counts: conditions.Counts{TxPackets: 1000, TxRetries: again, TxBytes: 3 << 20, RxBytes: 1 << 20}})
		}
	}
	add(weak, "5g", -84, 200, 100) // heard weakly
	add(poor, "5g", -60, 20, 400)  // slow, and two in five sent again
	add(fine, "5g", -55, 200, 50)  // nothing wrong
	add(old2g, "2g", -60, 20, 100) // slow is of 5 and 6 GHz alone
	add(back, "5g", -58, 200, 50)  // fine but for coming back
	must(t, f.api.conds.RecordMinutes(nil, minutes))
	conn := func(mac, outcome, stage, reason string, ago time.Duration) map[string]any {
		return map[string]any{"mac": mac, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g",
			"started": now.Add(-ago).UnixMilli(), "took_ms": 20, "outcome": outcome, "stage": stage, "reason": reason, "events": []any{}}
	}
	var recs []any
	// One that got on once, and has failed at DHCP since.
	recs = append(recs, conn(stuck, "online", "internet", "", 50*time.Minute), conn(stuck, "failed", "dhcp", "no answer to its 3 DHCP requests", 10*time.Minute))
	// One that came online 25 times in the hour.
	for i := 0; i < 25; i++ {
		recs = append(recs, conn(back, "online", "internet", "", time.Duration(55-2*i)*time.Minute))
	}
	// The named one came online in the ordinary way, an hour and a half ago.
	recs = append(recs, conn(poor, "online", "internet", "", 90*time.Minute))
	// One that failed first and got on after: it got on.
	recs = append(recs, conn(fine, "failed", "key", "wrong passphrase", 40*time.Minute), conn(fine, "online", "internet", "", 30*time.Minute))
	if code, _, b := f.apDo("POST", "/v1/ap/connections", living[1], map[string]any{"connections": recs}, nil); code != 200 {
		t.Fatalf("connections: %d %v", code, b)
	}

	health := func(as, query string) map[string]any {
		t.Helper()
		code, got := f.do("GET", "/v1/clients/health"+query, as, nil)
		if code != 200 {
			t.Fatalf("health: %d %v", code, got)
		}
		return got
	}
	said := func(got map[string]any) string {
		var out []string
		for _, c := range got["causes"].([]any) {
			c := c.(map[string]any)
			out = append(out, fmt.Sprintf("%s=%v", c["cause"], c["clients"]))
		}
		return strings.Join(out, " ")
	}
	listed := func(got map[string]any) string {
		var out []string
		for _, c := range got["list"].([]any) {
			c := c.(map[string]any)
			var causes []string
			for _, k := range c["causes"].([]any) {
				causes = append(causes, k.(string))
			}
			out = append(out, c["mac"].(string)[15:]+":"+strings.Join(causes, "+"))
		}
		return strings.Join(out, " ")
	}

	got := health("griff", "?under=office")
	if got["clients"] != float64(6) || got["affected"] != float64(4) || got["hours"] != float64(2) {
		t.Errorf("clients %v, affected %v, hours %v", got["clients"], got["affected"], got["hours"])
	}
	if s := said(got); s != "no-join=1 rejoins=1 weak=1 resent=1 slow=1" {
		t.Errorf("causes: %s", s)
	}
	// The one with two faults first; then by fault, in the order said.
	if s := listed(got); s != "02:resent+slow 05:no-join 06:rejoins 01:weak" {
		t.Errorf("listed: %s", s)
	}
	for _, c := range got["list"].([]any) {
		c := c.(map[string]any)
		switch c["mac"] {
		case poor:
			if c["name"] != "Sam's laptop" || c["band"] != "5g" || c["ap"] != string(ap) || c["ap_name"] != "Living" || c["signal"] != float64(-60) || c["rate"] != float64(20) || c["resent"] != 0.4 || c["busy"] != float64(12) {
				t.Errorf("the slow one: %v", c)
			}
		case stuck:
			if c["stage"] != "dhcp" || c["ssid"] != "Home Wi-Fi" || c["minutes"] != nil {
				t.Errorf("the one that does not get on: %v", c)
			}
		case back:
			if c["times"] != float64(25) {
				t.Errorf("the one that comes back: %v", c)
			}
		}
	}
	by := got["by"].(map[string]any)
	bands := map[string]string{}
	for _, b := range by["band"].([]any) {
		b := b.(map[string]any)
		bands[b["key"].(string)] = fmt.Sprintf("%v of %v", b["affected"], b["clients"])
	}
	if bands["5g"] != "3 of 4" || bands["2g"] != "0 of 1" {
		t.Errorf("by band: %v", bands)
	}
	if aps := by["ap"].([]any); len(aps) != 1 || aps[0].(map[string]any)["name"] != "Living" || aps[0].(map[string]any)["affected"] != float64(4) {
		t.Errorf("by AP: %v", aps)
	}
	// Under a folder that holds none of them, and for one who may view no
	// AP: nothing.
	if got := health("griff", "?under=landing-zone"); got["clients"] != float64(0) || len(got["list"].([]any)) != 0 {
		t.Errorf("under another folder: %v", got)
	}
	if got := health("tenant", ""); got["clients"] != float64(0) {
		t.Errorf("a tenant's: %v", got)
	}

	// The site sets its own lines, the nearest folder's first: nothing of
	// what the minutes say is a fault by them, and the one that does not
	// get on still is.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "house", "values": map[string]any{"health.weak_signal": -70, "health.rejoins": 30}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	if s := said(health("griff", "")); s != "no-join=1 rejoins=0 weak=1 resent=1 slow=1" {
		t.Errorf("with the house's lines: %s", s)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{"health.weak_signal": -85, "health.slow_rate": 10, "health.resent": 50}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	got = health("griff", "")
	if s := said(got); s != "no-join=1 rejoins=0 weak=0 resent=0 slow=0" || got["affected"] != float64(1) {
		t.Errorf("with the office's lines: %s, affected %v", s, got["affected"])
	}
	if b := barsAt(f.log.Snapshot(), ap); b != (journey.Bars{Weak: -85, Slow: 10, Resent: 0.5, Rejoins: 30}) {
		t.Errorf("the AP's lines: %+v", b)
	}
	if b := barsAt(f.log.Snapshot(), "example"); b != journey.DefaultBars {
		t.Errorf("the Org's lines: %+v", b)
	}
	// A line out of its range is refused.
	if code, _ := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{"health.weak_signal": -20}}); code == 200 {
		t.Error("a weak line of -20 dBm was taken")
	}
	// The lines are the manager's own: setting one gave the AP no new config.
	_, _, cfg := f.apDo("GET", "/v1/ap/config", living[1], nil, nil)
	before := cfg["version"]
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{"health.slow_rate": 25}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	if _, _, cfg := f.apDo("GET", "/v1/ap/config", living[1], nil, nil); cfg["version"] != before {
		t.Errorf("a line set gave the AP version %v, not %v", cfg["version"], before)
	}
}
