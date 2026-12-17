package conditions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A report arriving during a fleet read must be able to write, without
// changing the second half of this answer underneath it.
func TestClientSnapshotConsistentRead(t *testing.T) {
	s, clock := open(t)
	const mac = "02:00:00:00:00:01"
	must(t, s.Seen("office", "192.0.2.1"))
	must(t, s.RecordState("office", 1, []byte("{}")))
	must(t, s.SeeClients("office", []ClientSeen{{MAC: mac, Host: "first"}}))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	read := func(ctx context.Context, write bool) (map[string]ClientDetails, error) {
		return s.ClientSnapshot(ctx, []hierarchy.NodeID{"office"}, clock.Add(-time.Hour), clock.Add(time.Minute), func(ap hierarchy.NodeID, l Latest, bad bool) []string {
			if bad || ap != "office" || l.State == nil || l.Seen == nil {
				t.Fatalf("snapshot: %q %+v", ap, l)
			}
			if write {
				_, err := s.RecordConnections("office", []Connection{{MAC: mac, Host: "second", Started: clock.Add(time.Second), Outcome: "failed"}})
				must(t, err)
			}
			return []string{mac}
		}, nil)
	}
	first, err := read(ctx, true)
	must(t, err)
	second, err := read(ctx, false)
	must(t, err)
	if first[mac].Host != "first" || first[mac].Attempts != 0 || second[mac].Host != "second" || second[mac].Failed != 1 {
		t.Fatalf("changed within a read or did not refresh: %+v then %+v", first, second)
	}
	cancel()
	if _, err := read(ctx, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
}
