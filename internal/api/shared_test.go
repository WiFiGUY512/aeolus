package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Two of the Org's APs on one channel (0483): said on the AP that has
// coordination off, where one hears the other well enough; with it on,
// only where a clock is too far off, on the AP whose clock that is.
func TestSharedChannels(t *testing.T) {
	const ida, idb = hierarchy.NodeID("ap-02000000000a"), hierarchy.NodeID("ap-02000000000b")
	f := newFixture(t)
	for _, id := range []hierarchy.NodeID{ida, idb} {
		if code, body := f.change("griff", map[string]any{"kind": "add-ap", "tree": "locations", "node": string(id), "name": string(id), "parent": "office"}); code != 200 {
			t.Fatalf("add %s: %d %v", id, code, body)
		}
	}
	set := func(ap hierarchy.NodeID, values map[string]any) {
		t.Helper()
		if code, body := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": string(ap), "values": values}); code != 200 {
			t.Fatalf("set on %s: %d %v", ap, code, body)
		}
	}
	type said struct {
		channel, width int
		hears          float64 // the other's radio, by its scan radio; 0 for not at all
		clock          time.Duration
		state          string // the other's, as coordination has it; "" where it is off
		down           bool
	}
	bssid := map[hierarchy.NodeID]string{ida: "02:00:00:00:00:0a", idb: "02:00:00:00:00:0b"}
	now := time.Now()
	report := func(ap, other hierarchy.NodeID, x said) {
		t.Helper()
		r := map[string]any{"bssids": []string{bssid[ap]}, "radios": []any{map[string]any{"radio": "radio1", "band": "5g", "channel": x.channel, "width": x.width, "up": !x.down}},
			"time": map[string]any{"synced": true, "now": now.Add(x.clock).Unix()}}
		if x.hears != 0 {
			r["airscan"] = map[string]any{"bss": []any{map[string]any{"bssid": bssid[other], "ssid": "x", "band": "5g", "channel": 36, "signal": x.hears, "ago": 20}}}
		}
		if x.state != "" {
			r["rrm"] = map[string]any{"neighbours": []any{map[string]any{"ap": string(other), "state": x.state, "bands": []any{}}}}
		}
		b, err := json.Marshal(r)
		must(t, err)
		must(t, f.api.conds.RecordState(ap, 1, b))
	}
	who := func(m map[hierarchy.NodeID][]alerts.SharedChannel) string {
		var out []string
		for _, id := range []hierarchy.NodeID{ida, idb} {
			for _, s := range m[id] {
				out = append(out, map[hierarchy.NodeID]string{ida: "a", idb: "b"}[id]+":"+s.Why)
			}
		}
		return strings.Join(out, " ")
	}
	for _, ap := range []hierarchy.NodeID{ida, idb} {
		set(ap, map[string]any{"rrm.enabled": false, "radio.5g.channel": "auto"})
	}
	check := func(what string, x, y said, want string) {
		t.Helper()
		report(ida, idb, x)
		report(idb, ida, y)
		if got := who(f.api.sharedChannels(f.log.Snapshot(), time.Now())); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	on := said{channel: 36, width: 80, hears: -60}
	deaf := said{channel: 36, width: 80}
	check("both off, one hears", on, deaf, "a:off b:off")
	check("neither hears", deaf, deaf, "")
	check("heard too weakly", said{channel: 36, width: 80, hears: -88}, deaf, "")
	check("one block, two channels", on, said{channel: 48, width: 80}, "a:off b:off")
	check("two blocks", on, said{channel: 149, width: 80}, "")
	check("its radio off", on, said{channel: 36, width: 80, down: true}, "")
	set(ida, map[string]any{"rrm.enabled": true})
	check("off for one", on, deaf, "b:off")
	set(idb, map[string]any{"rrm.enabled": true})
	heard, up := on, on
	heard.state, up.state = "heard", "up"
	check("on, clocks alike", heard, heard, "")
	late := heard
	late.clock = -5 * time.Minute
	check("on, one clock late", late, heard, "a:clock")
	check("the other late", heard, late, "b:clock")
	near := heard
	near.clock = 50 * time.Second
	check("within what hellos allow", near, heard, "")
	late.state = "up"
	check("hellos still come", late, up, "")
	for _, ap := range []hierarchy.NodeID{ida, idb} {
		set(ap, map[string]any{"rrm.enabled": false, "radio.5g.channel": 36, "radio.5g.width": 80})
	}
	check("both set by hand", on, deaf, "")
}
