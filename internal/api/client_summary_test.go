package api

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

func summaryReport(t *testing.T, f *fixture, ap hierarchy.NodeID, clients ...wifiClient) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"clients": clients, "unrelated": "never in the list"})
	must(t, err)
	must(t, f.conds.Seen(ap, "192.0.2.1"))
	must(t, f.conds.RecordState(ap, 1, b))
}

func readSummary(t *testing.T, f *fixture, who, query string) map[string]any {
	t.Helper()
	code, b := f.do("GET", "/v1/summary?of=clients&node=example"+query, who, nil)
	if code != 200 {
		t.Fatalf("%s: %d %v", query, code, b)
	}
	return b
}

func TestClientSummaryPages(t *testing.T) {
	f := newFixture(t)
	var clients []wifiClient
	for i := 0; i < 605; i++ {
		sig := -65
		cl := wifiClient{MAC: fmt.Sprintf("02:00:00:00:%02x:%02x", i/256, i%256), Host: fmt.Sprintf("tablet-%03d", i), Band: "5g", SSID: "Staff", Signal: &sig}
		if i >= 600 {
			cl.Band = "2g"
			cl.SSID = "Guest"
		}
		clients = append(clients, cl)
	}
	summaryReport(t, f, "office-ap", clients...)
	mac := clients[599].MAC
	now := time.Now()
	_, err := f.conds.RecordConnections("office-ap", []conditions.Connection{
		{MAC: mac, Started: now.Add(-time.Minute), Outcome: "failed"},
		{MAC: mac, Started: now.Add(-2 * time.Hour), Outcome: "online"},
	})
	must(t, err)
	must(t, f.conds.NameClient(mac, "Named tablet", "griff"))
	for i := 0; i < 3; i++ {
		b := readSummary(t, f, "griff", fmt.Sprintf("&band=5g&cursor=%d", 200*i))
		rows := b["rows"].([]any)
		counts := b["counts"].(map[string]any)
		if len(rows) != 200 || counts["total"] != 605.0 || counts["matching"] != 600.0 || counts["band"].(map[string]any)["2g"] != 5.0 || counts["network"].(map[string]any)["Staff"] != 600.0 || counts["health"].(map[string]any)["reported"] != 605.0 {
			t.Fatalf("rows %d counts %v", len(rows), counts)
		}
		if i < 2 && b["next"] != float64((i+1)*200) || i == 2 && b["next"] != nil {
			t.Fatalf("next %v", b["next"])
		}
		for j, x := range rows {
			row := x.(map[string]any)
			if row["mac"] != clients[200*i+j].MAC || row["at"] == nil {
				t.Fatalf("page %d row %d: %v", i, j, row)
			}
		}
	}
	for _, q := range []string{"&q=NAMED+tableT", "&sort=joins&dir=desc&limit=1", "&q=tablet-599&network=Staff&ap=office-ap"} {
		b := readSummary(t, f, "griff", q+"&hours=1")
		rows := b["rows"].([]any)
		if len(rows) != 1 {
			t.Fatalf("%s: %d", q, len(rows))
		}
		row := rows[0].(map[string]any)
		if row["mac"] != mac || row["recent"].(map[string]any)["failed"] != 1.0 || row["recent"].(map[string]any)["attempts"] != 1.0 || row["first_seen"] == nil {
			t.Fatalf("row %v", row)
		}
	}
	window := "&since=" + url.QueryEscape(now.Add(-3*time.Hour).Format(time.RFC3339)) + "&until=" + url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339))
	row := readSummary(t, f, "griff", "&q=tablet-599"+window)["rows"].([]any)[0].(map[string]any)
	if row["recent"].(map[string]any)["failed"] != 0.0 || row["recent"].(map[string]any)["attempts"] != 1.0 {
		t.Fatal(row)
	}
	for _, query := range []string{"&limit=201", "&cursor=-1", "&cursor=1&offset=1", "&sort=unknown", "&dir=down", "&band=7g", "&hours=0", "&since=x", window + "&hours=1"} {
		if code, _ := f.do("GET", "/v1/summary?of=clients&node=example"+query, "griff", nil); code != 400 {
			t.Errorf("%s got %d", query, code)
		}
	}
}

func TestClientSummaryScopeAndCoverage(t *testing.T) {
	f := newFixture(t)
	for _, op := range []change.Op{
		{Kind: change.AddAP, Tree: change.Locations, Node: "other", Name: "Other", Parent: "house"},
		{Kind: change.GrantRole, Account: "tenant", Tree: change.Locations, Node: "office", Role: "viewer"},
	} {
		_, err := f.log.Commit("griff", "fixture", op)
		must(t, err)
	}
	const mac = "02:03:04:05:06:07"
	summaryReport(t, f, "other", wifiClient{MAC: "02:03:04:05:06:08", SSID: "Hidden", Band: "6g"})
	_, err := f.conds.RecordConnections("other", []conditions.Connection{{MAC: mac, Started: time.Now().Add(-time.Minute), Outcome: "failed", Host: "Hidden"}})
	must(t, err)
	b := readSummary(t, f, "tenant", "")
	if b["coverage"].(map[string]any)["unheard"] != 1.0 || b["counts"] != nil {
		t.Fatalf("missing report: %v", b)
	}
	summaryReport(t, f, "office-ap", wifiClient{MAC: mac, SSID: "Staff", Band: "5g", Network: "sweet", VendorClass: "fingerprint", Params: "1,2,3"})
	b = readSummary(t, f, "tenant", "")
	data, _ := json.Marshal(b)
	for _, private := range []string{"Hidden", "never in", passphrase, "other", "vendor_class", "params", "block_at"} {
		if strings.Contains(string(data), private) {
			t.Errorf("unexpected %q in %s", private, data)
		}
	}
	if b["coverage"].(map[string]any)["total"] != 1.0 || b["counts"].(map[string]any)["total"] != 1.0 ||
		b["rows"].([]any)[0].(map[string]any)["recent"].(map[string]any)["attempts"] != 0.0 {
		t.Fatalf("outside scope: %s", data)
	}
	if b := readSummary(t, f, "office", ""); b["coverage"].(map[string]any)["total"] != 0.0 || len(b["rows"].([]any)) != 0 {
		t.Fatal(b)
	}
	if code, b := f.do("GET", "/v1/summary?of=clients&node=office", "griff", nil); code != 200 || b["coverage"].(map[string]any)["total"] != 1.0 || b["counts"].(map[string]any)["total"] != 1.0 {
		t.Fatalf("folder: %d %v", code, b)
	}
	if code, b := f.do("GET", "/v1/summary?of=clients&node=other", "tenant", nil); code != 200 || b["coverage"].(map[string]any)["total"] != 0.0 {
		t.Fatalf("unavailable AP: %d %v", code, b)
	}
	if code, _ := f.do("GET", "/v1/summary?of=clients&node=example", "", nil); code != 401 {
		t.Fatalf("unauthenticated: %d", code)
	}
	must(t, f.conds.RecordState("other", 1, []byte("{")))
	b = readSummary(t, f, "griff", "")
	if b["coverage"].(map[string]any)["failed"] != 1.0 || b["counts"].(map[string]any)["total"] != 1.0 {
		t.Fatal(b)
	}
	*f.skew = -time.Hour
	summaryReport(t, f, "office-ap", wifiClient{MAC: mac})
	b = readSummary(t, f, "griff", "")
	if b["coverage"].(map[string]any)["unheard"] != 1.0 || b["counts"] != nil || len(b["rows"].([]any)) != 0 {
		t.Fatal(b)
	}
	*f.skew = 0
	summaryReport(t, f, "office-ap")
	b = readSummary(t, f, "tenant", "")
	if b["counts"].(map[string]any)["total"] != 0.0 {
		t.Fatalf("real zero: %v", b)
	}
}

func TestClientSummaryRoam(t *testing.T) {
	f := newFixture(t)
	_, err := f.log.Commit("griff", "fixture", change.Op{Kind: change.AddAP, Tree: change.Locations, Node: "other", Name: "Other", Parent: "house"})
	must(t, err)
	cl := wifiClient{MAC: "02:03:04:05:06:07", Band: "5g", SSID: "Staff", Host: "tablet", Address: "192.0.2.4", InactiveMS: 1}
	summaryReport(t, f, "office-ap", cl)
	cl.InactiveMS = 5000
	summaryReport(t, f, "other", cl)
	b := readSummary(t, f, "griff", "")
	if rows := b["rows"].([]any); len(rows) != 1 || rows[0].(map[string]any)["ap"] != "office-ap" {
		t.Fatal(b)
	}
	summaryReport(t, f, "other")
	m := conditions.ClientMinute{MAC: cl.MAC, At: time.Now(), Band: "6g", SSID: "Guest", Secs: 1, Counts: conditions.Counts{RxPackets: 1}}
	f.api.active.minutes("other", []conditions.ClientMinute{m})
	b = readSummary(t, f, "griff", "")
	rows := b["rows"].([]any)
	if len(rows) != 1 {
		t.Fatal(b)
	}
	row := rows[0].(map[string]any)
	if row["arrived"] != true || row["host"] != "tablet" || row["ap"] != "other" || row["address"] != "" || row["band"] != "6g" {
		t.Fatal(row)
	}
	m.At = m.At.Add(2 * time.Second)
	f.api.active.moved("other", []clientMove{{ClientMinute: m, Left: true}})
	if b = readSummary(t, f, "griff", ""); len(b["rows"].([]any)) != 0 {
		t.Fatal(b)
	}
}
