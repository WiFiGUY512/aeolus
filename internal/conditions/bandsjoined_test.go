package conditions

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// BandsJoined (0436): the bands each client named joined on since a time,
// each once, in order; not one before it, nor one of a client not named.
func TestBandsJoined(t *testing.T) {
	s, clock := open(t)
	now := *clock
	one := func(mac, band string, ago time.Duration) {
		t.Helper()
		_, err := s.RecordConnections(hierarchy.NodeID("ap-1"), []Connection{{MAC: mac, Started: now.Add(-ago), Network: "home", SSID: "Home",
			Band: band, Outcome: "online", Stage: "dns", Record: json.RawMessage(`{"events":[]}`)}})
		must(t, err)
	}
	const phone, plug, other = "aa:bb:cc:00:00:01", "aa:bb:cc:00:00:02", "aa:bb:cc:00:00:03"
	one(phone, "5g", time.Hour)
	one(phone, "6g", 2*time.Hour)
	one(phone, "5g", 3*time.Hour)
	one(phone, "2g", 9*24*time.Hour) // before the week
	one(plug, "2g", 30*time.Minute)
	one(other, "5g", time.Hour)
	got, err := s.BandsJoined([]string{phone, plug, "aa:bb:cc:00:00:04"}, now.Add(-7*24*time.Hour))
	must(t, err)
	if len(got) != 2 || strings.Join(got[phone], ",") != "5g,6g" || strings.Join(got[plug], ",") != "2g" {
		t.Errorf("bands joined = %v", got)
	}
	if got, err := s.BandsJoined(nil, now); err != nil || len(got) != 0 {
		t.Errorf("none named = %v, %v", got, err)
	}
}
