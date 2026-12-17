package conditions

import (
	"strings"
	"testing"
)

// The reads that ran on every AP's page and every agent poll each use the
// index that finds a few rows, never one by AP that reads all an AP kept:
// what aps heard since a time by when it was heard, an AP's open actions by
// actions_open (2026-12-10); the bands a map's clients joined on, by
// client (0436).
func TestReadsByTheirIndex(t *testing.T) {
	s, _ := open(t)
	for _, c := range []struct {
		sql   string
		args  []any
		index string
	}{
		{heardSince, []any{`["ap-1"]`, 0, 10}, "USING INDEX heard_clients_last"},
		{expireOpen, []any{"now", "ap-1", "then"}, "USING INDEX actions_open"},
		{`SELECT id` + pendingOpen, []any{"ap-1"}, "USING INDEX actions_open"},
		{bandsJoined, []any{`["aa:bb:cc:00:00:01"]`, 0}, "USING INDEX connections_mac"},
	} {
		rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+c.sql, c.args...)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		if !strings.Contains(strings.Join(plan, "\n"), c.index) {
			t.Errorf("%s: plan %q", c.sql, plan)
		}
	}
}
