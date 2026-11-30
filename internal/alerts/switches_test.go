package alerts

import (
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// A switch's ports that matter are judged by their minutes (0357): one that
// ran full, discarded what it was to send, had errors, or lost its link;
// and a switch that cannot be read is said, once it has not been for five
// minutes.
func TestForSwitch(t *testing.T) {
	speed, full := 10000, true
	f := func(v float64) *float64 { return &v }
	m := func(port string, ago time.Duration, rx, tx float64, errs, drops, changes int64) conditions.SwitchMinute {
		return conditions.SwitchMinute{Device: "sw1.example.com", At: now.Add(-ago), Port: port, Up: true, Speed: &speed, Full: &full, Secs: 60,
			Rx: f(rx), Tx: f(tx), Errors: errs, TxDrops: drops, Changes: changes}
	}
	var ms []conditions.SwitchMinute
	for i := 1; i <= 4; i++ {
		ago := time.Duration(i) * time.Minute
		// The way out: three of four minutes at 70% or more out, and drops.
		tx := 7500.0
		if i == 4 {
			tx = 100
		}
		ms = append(ms, m("Ethernet28", ago, 200, tx, 0, 40, 0))
		// An AP's port: full and flapping, which its AP says of itself; and
		// errors, which only the switch hears this way.
		ms = append(ms, m("Ethernet17", ago, 9000, 9000, 4, 0, 2))
		// A link to another switch, quiet but for its link lost twice.
		ms = append(ms, m("Ethernet27", ago, 1, 1, 0, 0, 1))
		// A port that matters to no AP, full and erroring: not judged.
		ms = append(ms, m("Ethernet3", ago, 9900, 9900, 50, 500, 4))
	}
	// Before the busy window, within the hour: only its lost links count.
	ms = append(ms, m("Ethernet27", 40*time.Minute, 9999, 9999, 99, 999, 2))
	// Before the hour: nothing of it counts.
	ms = append(ms, m("Ethernet28", 90*time.Minute, 9999, 9999, 99, 999, 8))
	in := SwitchInput{Node: "home", Address: "sw1.example.com", Name: "sw1", Now: now, Minutes: ms, Ports: []SwitchPort{
		{Port: "Ethernet28", Role: PortGateway, Peer: "core.example.com"}, {Port: "Ethernet17", Role: PortAP, Peer: "Living Room"}, {Port: "Ethernet27", Role: PortSwitch, Peer: "sw2"}}}
	as := ForSwitch(in)
	var got []string
	for _, a := range as {
		got = append(got, a.Key)
		if a.AP != "home" || a.Name != "sw1" || a.Severity != Warning {
			t.Errorf("%s: of %s, named %s, %s", a.Key, a.AP, a.Name, a.Severity)
		}
	}
	want := "switch-port-errors:sw1.example.com/Ethernet17 switch-port-flaps:sw1.example.com/Ethernet27 switch-port-full:sw1.example.com/Ethernet28 switch-port-drops:sw1.example.com/Ethernet28"
	if strings.Join(got, " ") != want {
		t.Fatalf("alerts =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.ReplaceAll(want, " ", "\n"))
	}
	for key, part := range map[string]string{
		"switch-port-full:sw1.example.com/Ethernet28":   "sw1's Ethernet28, its way out, to core.example.com, ran at 70% or more of its 10 Gbit/s in 3 minutes of the last 15, at 7.5 Gbit/s at its busiest, out of the switch",
		"switch-port-drops:sw1.example.com/Ethernet28":  "discarded 160 frames it was to send in the last 15 minutes",
		"switch-port-errors:sw1.example.com/Ethernet17": "sw1's Ethernet17, where Living Room is plugged in, had 16 errors in the last 15 minutes",
		"switch-port-flaps:sw1.example.com/Ethernet27":  "sw1's Ethernet27, its link to sw2, lost its link 3 times in the last hour",
	} {
		found := false
		for _, a := range as {
			if a.Key == key {
				found = strings.Contains(a.Message, part)
				if !found {
					t.Errorf("%s says %q, want %q in it", key, a.Message, part)
				}
			}
		}
		if !found {
			t.Errorf("%s: not said so", key)
		}
	}

	// Not read for four minutes, nothing is said yet; for six, that alone,
	// since it began.
	in.Err, in.Failing = "sw1.example.com refuses the user or password", now.Add(-4*time.Minute)
	if as := ForSwitch(in); len(as) != 4 {
		t.Errorf("not read for four minutes: %v", kinds(as))
	}
	// Said in UTC, whatever zone the manager's clock is read in.
	in.Failing = now.Add(-6 * time.Minute).In(time.FixedZone("CST", -6*3600))
	as = ForSwitch(in)
	if len(as) != 1 || as[0].Key != "switch-unread:sw1.example.com" || !as[0].Since.Equal(in.Failing) || as[0].Since.Location() != time.UTC || as[0].Short != "switch sw1 cannot be read" ||
		!strings.Contains(as[0].Message, "the manager cannot read the switch sw1.example.com: sw1.example.com refuses the user or password. Its ports are not watched") {
		t.Errorf("not read for six minutes: %+v", as)
	}
	// One with no minutes and nothing wrong has nothing said of it.
	if as := ForSwitch(SwitchInput{Node: "home", Address: "sw3", Name: "sw3", Now: now, Ports: in.Ports}); len(as) != 0 {
		t.Errorf("a quiet switch: %+v", as)
	}
}
