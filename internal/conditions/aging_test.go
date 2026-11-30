package conditions

import (
	"strings"
	"testing"
	"time"
)

// everyAging is every table that ages out, as aging.go lists them.
func everyAging() []aging {
	all := []aging{agedAPC, agedRadioMinutes, agedClientMinutes, agedUplinkMinutes, agedSwitchMinutes, agedRecordings, agedRelayClients}
	all = append(all, agedStates...)
	all = append(all, agedConnections...)
	return append(all, agedTrends...)
}

// Each rule says how its column keeps a time as the column's own type has
// it: text for a stamp, a whole number for milliseconds or seconds. A rule
// of the wrong kind would forget every row, or none.
func TestAgingKeepsTimeAsItsColumnDoes(t *testing.T) {
	s, _ := open(t)
	seen := map[string]bool{}
	for _, a := range everyAging() {
		if seen[a.table] {
			t.Errorf("%s ages out twice", a.table)
		}
		seen[a.table] = true
		var typ string
		if err := s.db.QueryRow(`SELECT type FROM pragma_table_info(?) WHERE name = ?`, a.table, a.column).Scan(&typ); err != nil {
			t.Errorf("%s.%s: %v", a.table, a.column, err)
			continue
		}
		want := "INTEGER"
		if a.kept == asStamp {
			want = "TEXT"
		}
		if strings.ToUpper(typ) != want {
			t.Errorf("%s.%s is %s, and its rule keeps time as %s", a.table, a.column, typ, want)
		}
	}
	if len(seen) < 25 {
		t.Fatalf("only %d tables age out", len(seen))
	}
}

// What is old is forgotten and what is new is kept, in each table as its
// own writer wrote it: the rule's way of keeping time is the writer's. Here
// are the tables no other test trims: an AP's health and what happened to
// it, its usage and its clients', an alert that ended, the clients'
// attempts and what happened to them, a capture, and a recording with its
// points.
func TestForgetsTheOldOfEachTable(t *testing.T) {
	s, clock := open(t)
	const day = 24 * time.Hour
	old := *clock
	write := func(when time.Time, mac string) {
		t.Helper()
		*clock = when
		must(t, s.RecordHealth("ap-1", HealthPoint{Uptime: 60}, []APEvent{{At: when, Kind: "reboot", Text: "it started"}}))
		must(t, s.RecordUse("ap-1", 1, map[string]int{"5g": 1}, []ClientUse{{MAC: mac, Down: 10, Up: 5}}))
		id, err := s.BeginAlert(LoggedAlert{AP: "ap-1", Key: "offline", Kind: "offline", Severity: "critical", Message: "it is offline", Began: when.Add(-time.Hour)})
		must(t, err)
		must(t, s.EndAlert(id, when))
		_, err = s.RecordConnections("ap-1", []Connection{{MAC: mac, Started: when, Network: "home", SSID: "Home", Band: "5g", Outcome: "failed", Stage: "key", Record: []byte(`{}`)}})
		must(t, err)
		must(t, s.RecordClientEvents([]ClientEvent{{AP: "ap-1", MAC: mac, At: when, Kind: "left", Band: "5g", SSID: "Home"}}))
		kept, err := s.RecordCapture(Capture{AP: "ap-1", MAC: mac, Said: when.UnixMilli(), Frames: 1, Radio: 1, File: []byte{1}})
		if err != nil || !kept {
			t.Fatalf("the capture at %v: %v %v", when, kept, err)
		}
		must(t, s.OpenRecording("ap-1", when, "busy", "", when.Add(-time.Minute), when.Add(time.Minute)))
		n, err := s.RecordPoints("ap-1", map[time.Time][]byte{when: []byte(`{}`)})
		if err != nil || n != 1 {
			t.Fatalf("the recording's point at %v: %d %v", when, n, err)
		}
	}
	write(old, "02:00:00:00:00:01")
	write(old.Add(10*day), "02:00:00:00:00:02")
	tables := []string{"health", "ap_events", "usage", "client_usage", "alert_log", "connections", "client_events", "captures", "recordings", "recording_points"}
	count := func(want int, when string) {
		t.Helper()
		for _, table := range tables {
			var n int
			must(t, s.db.QueryRow(`SELECT count(*) FROM `+table).Scan(&n))
			if n != want {
				t.Errorf("%s: %d of %s, want %d", when, n, table, want)
			}
		}
	}
	count(2, "before")
	// The clock stands at the new rows: what is five days old goes.
	if n, err := s.TrimStates(5 * day); err != nil {
		t.Fatal(n, err)
	}
	if n, err := s.TrimConnections(5 * day); err != nil || n != 1 {
		t.Fatalf("attempts forgotten: %d %v", n, err)
	}
	if n, err := s.PruneRecordings(clock.Add(-5 * day)); err != nil || n != 1 {
		t.Fatalf("recordings forgotten: %d %v", n, err)
	}
	count(1, "after")
	// And nothing more a second time.
	if n, err := s.TrimConnections(5 * day); err != nil || n != 0 {
		t.Fatalf("attempts forgotten again: %d %v", n, err)
	}
	count(1, "after a second time")
}
