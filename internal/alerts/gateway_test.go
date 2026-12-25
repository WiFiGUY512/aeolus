package alerts

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// An internet gateway's alerts (0470).
func TestGatewayAlerts(t *testing.T) {
	conn := func(id, state string) map[string]any {
		return map[string]any{"id": id, "port": "lan3", "state": state, "ago": 90, "link": state != "no-link", "address": "192.168.1.77/24"}
	}
	gw := func(online bool, active string, conns ...map[string]any) map[string]any {
		return map[string]any{"running": true, "online": online, "active": active, "since": 60, "connections": conns}
	}
	for _, c := range []struct {
		name   string
		uptime int
		gw     map[string]any
		want   string // the alerts
		says   string // in the first one's message
	}{
		{"no gateway", 9000, nil, "", ""},
		{"all well", 9000, gw(true, "fiber", conn("fiber", "up"), conn("sat", "up")), "", ""},
		{"a spare still being looked at", 9000, gw(true, "fiber", conn("fiber", "up"), conn("sat", "checking")), "", ""},
		{"on a backup", 9000, gw(true, "sat", conn("fiber", "down"), conn("sat", "up")), "warning:on-backup",
			"the internet is by Starlink, a backup connection, not Fiber: it is connected, and nothing on the internet answers over it"},
		{"on a backup, the first back", 9000, gw(true, "sat", conn("fiber", "up"), conn("sat", "up")), "warning:on-backup", "it works again"},
		{"a backup unplugged", 9000, gw(true, "fiber", conn("fiber", "up"), conn("sat", "no-link")), "warning:connection-down",
			"Starlink, one of its internet connections, does not work: nothing is connected on lan3, or it is off. The internet is by Fiber"},
		{"a cable back into the network", 9000, gw(true, "fiber", conn("fiber", "up"), conn("sat", "overlap")), "warning:connection-down", "192.168.1.77/24, is one of your network's own"},
		{"none works", 9000, gw(false, "fiber", conn("fiber", "down"), conn("sat", "no-address")), "critical:no-internet",
			"; Fiber: it is connected, and nothing on the internet answers over it; Starlink: what is on lan3 gives it no address"},
		{"none works yet, just started", 60, gw(false, "", conn("fiber", "checking")), "", ""},
		{"nothing looks after them", 9000, map[string]any{"running": false, "online": false, "connections": []any{}}, "warning:gateway-unwatched", "aeolus-gateway did not start"},
		{"nor yet, just started", 60, map[string]any{"running": false, "online": false, "connections": []any{}}, "", ""},
	} {
		raw, err := json.Marshal(map[string]any{"version": 7, "uptime": c.uptime, "gateway": c.gw})
		if err != nil {
			t.Fatal(err)
		}
		in := Input{AP: "ap-1", Name: "Gateway", Now: now, Connections: map[string]string{"fiber": "Fiber", "sat": "Starlink"}}
		got := fromReport(in, &conditions.State{At: now.Add(-time.Minute), Version: 7, Report: raw})
		if kinds(got) != c.want {
			t.Errorf("%s: %q, want %q", c.name, kinds(got), c.want)
		} else if len(got) > 0 && !strings.Contains(got[0].Message, c.says) {
			t.Errorf("%s: %s\nwant %q in it", c.name, got[0].Message, c.says)
		}
	}
}
