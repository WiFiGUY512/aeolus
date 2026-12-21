package api

import (
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// An AP removed within the hour its clients came online in (0465): what
// the manager keeps of them still names it. The manager's own look at its
// alerts, which it makes as it starts and every minute after, read each
// such AP's settings from the tree, where it no longer is, and the manager
// fell over: then and at every start, until the hour had passed. Found on
// the first AP ever removed from a manager with a client on it.
func TestAnAPRemovedWithClientsLately(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const phone = "02:00:00:00:00:41"
	if code, _, _ := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "clients": []any{
		map[string]any{"mac": phone, "host": "phone", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -50, "signal_avg": -50,
			"tx_rate": 65, "rx_rate": 65, "connected": 30, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1}}}, nil); code != 200 {
		t.Fatalf("state: %d", code)
	}
	now := time.Now()
	var list []any
	// It came online there again and again: an alert of that AP's, while
	// the AP was there to have one.
	for i := 0; i < 25; i++ {
		list = append(list, map[string]any{"mac": phone, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g",
			"started": now.Add(-time.Duration(25-i) * time.Minute).UnixMilli(), "took_ms": 3000, "outcome": "online", "stage": "internet", "reason": "", "events": []any{}})
	}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": list}, nil); code != 200 {
		t.Fatalf("connections: %d %v", code, body)
	}
	if before := f.api.fleetWide(f.log.Snapshot(), now); len(before.rejoins[hierarchy.NodeID(ap)]) != 1 {
		t.Fatalf("before the AP is removed, its alerts for clients that come back: %v", before.rejoins)
	}
	if code, body := f.change("griff", map[string]any{"kind": "remove-ap", "node": ap}); code != 200 {
		t.Fatalf("remove the AP: %d %v", code, body)
	}
	state := f.log.Snapshot()
	if _, there := state.Org.Locations.Node(hierarchy.NodeID(ap)); there {
		t.Fatal("the AP is still in the tree")
	}

	// The look the manager makes by itself: it comes back, and says nothing
	// of an AP that is gone.
	found := f.api.fleetWide(state, now)
	for _, list := range [][]hierarchy.NodeID{apsOf(found.rejoins), apsOf(found.joins)} {
		for _, id := range list {
			if id == hierarchy.NodeID(ap) {
				t.Fatalf("an alert is worked out for the AP that was removed: %v", id)
			}
		}
	}
	// And what a person reads, on each page that judged its clients by its
	// settings.
	for _, path := range []string{"/v1/alerts", "/v1/clients/health", "/v1/clients?hours=24", "/v1/clients/" + phone, "/v1/connections?hours=1",
		"/v1/summary?of=overview&node=example&hours=24", "/v1/summary?of=clients&node=example", "/v1/roaming?under=example&hours=24", "/v1/usage?under=example&hours=24"} {
		if code, body := f.do("GET", path, "griff", nil); code != 200 {
			t.Errorf("GET %s after the AP was removed: %d %v", path, code, body)
		}
	}
}

func apsOf[V any](m map[hierarchy.NodeID]V) []hierarchy.NodeID {
	out := make([]hierarchy.NodeID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
