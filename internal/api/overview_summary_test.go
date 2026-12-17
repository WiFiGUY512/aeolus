package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

func readOverview(t *testing.T, f *fixture, actor, query string) overviewAnswer {
	t.Helper()
	code, b := f.do("GET", "/v1/summary?of=overview&node=example"+query, actor, nil)
	if code != 200 {
		t.Fatalf("%s: %d %v", query, code, b)
	}
	data, err := json.Marshal(b)
	must(t, err)
	for _, private := range []string{passphrase, "never in", "hidden host", "192.0.2.4", "fingerprint", "Hidden network"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("exposed %q", private)
		}
	}
	var out overviewAnswer
	must(t, json.Unmarshal(data, &out))
	if out.Warning != "" || out.Counts == nil {
		t.Fatalf("overview: %s", data)
	}
	return out
}

func TestOverviewScope(t *testing.T) {
	f := newFixture(t)
	for _, op := range []change.Op{
		{Kind: change.AddAP, Tree: change.Locations, Node: "other", Name: "Other", Parent: "house"},
		{Kind: change.GrantRole, Account: "tenant", Tree: change.Locations, Node: "office", Role: "viewer"},
	} {
		_, err := f.log.Commit("griff", "fixture", op)
		must(t, err)
	}
	summaryReport(t, f, "other", wifiClient{MAC: "02:00:00:00:00:01", SSID: "Hidden network", Band: "6g", Host: "hidden host"})
	busy := 89.0
	must(t, f.conds.RecordMinutes([]conditions.RadioMinute{{AP: "other", At: time.Now().Add(-time.Minute), Radio: "radio1", Band: "5g", Busy: &busy}}, nil))
	const query = "&band=5g"
	o := readOverview(t, f, "tenant", query)
	if o.Coverage.Total != 1 || o.Coverage.Unheard != 1 || o.Counts.Clients != nil || len(o.Rows) != 1 || o.Rows[0].ID != "office-ap" || o.Air.Radios != 0 {
		t.Fatal(o)
	}
	if b := readOverview(t, f, "office", query); b.Coverage.Total != 0 || len(b.Rows) != 0 || b.Air.Radios != 0 {
		t.Fatal(b)
	}
	*f.skew = -time.Hour
	summaryReport(t, f, "office-ap", wifiClient{MAC: "02:00:00:00:00:02"})
	*f.skew = 0
	o = readOverview(t, f, "griff", query)
	if o.Coverage.Unheard != 1 || o.Counts.Up != 1 || *o.Counts.Clients != 1 || o.Air.Fresh != 1 || o.Air.AP != "other" {
		t.Fatal(o)
	}
	must(t, f.conds.Seen("office-ap", "192.0.2.1"))
	if b := readOverview(t, f, "tenant", query); b.Rows[0].Status != "Reports stopped" || b.Counts.Clients != nil {
		t.Fatal(b)
	}
	must(t, f.conds.RecordState("office-ap", 1, []byte("{")))
	if b := readOverview(t, f, "tenant", query); b.Coverage.Failed != 1 || b.Counts.Clients != nil || b.Rows[0].Status != "Not read" {
		t.Fatal(b)
	}
	summaryReport(t, f, "office-ap")
	if b := readOverview(t, f, "tenant", query); b.Coverage.Heard != 1 || *b.Counts.Clients != 0 {
		t.Fatal(b)
	}
}

func TestOverviewPages(t *testing.T) {
	f := newFixture(t)
	_, err := f.log.Commit("griff", "fixture", change.Op{Kind: change.AddAP, Tree: change.Locations, Node: "other", Name: "Other", Parent: "house"})
	must(t, err)
	report := func(id hierarchy.NodeID, inactive int, channel int) {
		b, err := json.Marshal(map[string]any{
			"openwrt": "24.10", "uptime": 900, "scan_radio": map[string]any{},
			"radios":  []any{map[string]any{"radio": "scan", "band": "5g"}, map[string]any{"radio": "radio1", "band": "5g", "channel": channel, "width": 80, "txpower": 0}},
			"clients": []any{map[string]any{"mac": "02:00:00:00:00:01", "host": "phone", "band": "5g", "signal": -80, "inactive_ms": inactive, "address": "192.0.2.4", "vendor_class": "fingerprint"}},
		})
		must(t, err)
		must(t, f.conds.Seen(id, "192.0.2.1"))
		must(t, f.conds.RecordState(id, 1, b))
	}
	report("office-ap", 0, 36)
	report("other", 300000, 149)
	now := time.Now().UTC().Truncate(time.Minute)
	sample := func(id hierarchy.NodeID, ago int, busy float64, noise int) conditions.RadioMinute {
		return conditions.RadioMinute{AP: id, At: now.Add(-time.Duration(ago) * time.Minute), Radio: "radio1", Band: "5g", Busy: &busy, Noise: &noise}
	}
	must(t, f.conds.RecordMinutes([]conditions.RadioMinute{sample("office-ap", 20, 99, -101), sample("office-ap", 2, 11, -83), sample("office-ap", 1, 35, -90), sample("other", 9, 87, -110)}, nil))
	const page = "&band=5g&hours=8760&limit=1&sort=airtime"
	b := readOverview(t, f, "griff", page)
	if b.Next != 1 || len(b.Rows) != 1 || b.Coverage.Total != 2 || b.Coverage.Heard != 2 || b.Until.Sub(b.Since) != 8760*time.Hour || !b.Until.Equal(b.AsOf) {
		t.Fatal(b)
	}
	row := b.Rows[0]
	if row.ID != "office-ap" || row.At == nil || *row.Clients != 1 || len(row.Radios) != 1 || *row.Radios[0].Power != 0 || row.Radios[0].Floor.DBm != -83 || !row.Radios[0].Floor.Loud {
		t.Fatal(row)
	}
	if *b.Counts.Clients != 1 || b.Counts.Weak != 1 || b.Counts.Weakest[0].AP != "office-ap" || b.Counts.Band["5g"] != 1 || b.Air.Fresh != 1 || b.Air.Middle != 35 || len(b.Air.Minutes) != 3 {
		t.Fatal(b)
	}
	b = readOverview(t, f, "griff", page+"&cursor=1&dir=desc")
	if b.Next != 0 || b.Offset != 1 || b.Rows[0].ID != "other" || *b.Rows[0].Clients != 0 || b.Rows[0].Radios[0].Air != nil || *b.Counts.Clients != 1 {
		t.Fatal(b)
	}
	b = readOverview(t, f, "griff", "&band=5g&sort=channel&dir=desc&limit=1")
	if b.Rows[0].ID != "other" {
		t.Fatal(b)
	}
	m := conditions.ClientMinute{MAC: "02:00:00:00:00:01", At: time.Now().Add(time.Second), Band: "2g", Secs: 1, Counts: conditions.Counts{RxPackets: 1}}
	summaryReport(t, f, "other")
	f.api.active.minutes("other", []conditions.ClientMinute{m})
	b = readOverview(t, f, "griff", "&band=6g&cursor=999")
	if b.Offset != 0 || b.Air.Radios != 0 || b.Counts.Band["2g"] != 1 || *b.Counts.Clients != 1 || b.Rows[0].Clients != nil {
		t.Fatal(b)
	}
}

func TestOverviewRequest(t *testing.T) {
	f := newFixture(t)
	const path = "/v1/summary?of=overview"
	if code, _ := f.do("GET", path+"&node=example", "", nil); code != 401 {
		t.Fatal(code)
	}
	for _, q := range []string{"&limit=201", "&cursor=-1", "&sort=ssld", "&band=all", "&hours=8761", "&hours=0", "&dir=up", "&offset=1", "&since=yesterday", "&q=text"} {
		if code, _ := f.do("GET", path+"&node=example"+q, "griff", nil); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}
	if code, _ := f.do("GET", path, "griff", nil); code != 400 {
		t.Fatal(code)
	}
}
