package api

import (
	"context"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// One look forgets each kind of record at the age its own part keeps it
// for, and what the flags keep at the age they say.
func TestForgetDropsEachKindAtItsOwnAge(t *testing.T) {
	f := newFixture(t)
	const day = 24 * time.Hour
	const mac = "02:00:00:00:00:01"
	ap := hierarchy.NodeID("office-ap")
	aps := []hierarchy.NodeID{ap}
	// One of each kind three, ten and forty days old.
	for _, age := range []time.Duration{3 * day, 10 * day, 40 * day} {
		*f.skew = -age
		at := f.now().Truncate(time.Minute)
		must(t, f.conds.RecordHealth(ap, conditions.HealthPoint{Uptime: 60}, nil))
		must(t, f.conds.RecordAPCEvents(ap, []conditions.APCEvent{{AP: ap, At: at, Band: "5g", Why: "test"}}))
		must(t, f.conds.RecordMinutes(
			[]conditions.RadioMinute{{AP: ap, At: at, Radio: "radio0", Band: "5g"}},
			[]conditions.ClientMinute{{MAC: mac, At: at, AP: ap, Band: "5g", SSID: "Home Wi-Fi"}}))
		must(t, f.conds.RecordUplinkMinutes([]conditions.UplinkMinute{{AP: ap, At: at, Port: "eth0", Up: true}}))
		must(t, f.conds.RecordSwitchMinutes([]conditions.SwitchMinute{{Device: "sw1", At: at, Port: "Ethernet1", Up: true}}))
		must(t, f.conds.OpenRecording(ap, at, "busy", "", at.Add(-time.Minute), at.Add(time.Minute)))
	}
	*f.skew = 0
	kept := func() map[string]int {
		t.Helper()
		since := f.now().Add(-365 * day)
		n := map[string]int{}
		count := func(what string, rows int, err error) {
			t.Helper()
			must(t, err)
			n[what] = rows
		}
		health, err := f.conds.Health(ap, since)
		count("state reports", len(health), err)
		steps, err := f.conds.APCEvents(since, aps, 100)
		count("power steps", len(steps), err)
		radios, err := f.conds.RadioMinutes(since, aps, "")
		count("radio minutes", len(radios), err)
		clients, err := f.conds.ClientMinutes(mac, since, aps)
		count("client minutes", len(clients), err)
		uplinks, err := f.conds.UplinkMinutes(ap, since, 100)
		count("uplink minutes", len(uplinks), err)
		ports, err := f.conds.SwitchMinutes("sw1", "", since, 100)
		count("switch minutes", len(ports), err)
		recordings, err := f.conds.Recordings(since, aps, 100)
		count("recordings", len(recordings), err)
		return n
	}
	for what, n := range kept() {
		if n != 3 {
			t.Fatalf("before: %d of the %s, want 3", n, what)
		}
	}
	// The state reports are kept five days here, by the flag: a month would
	// have kept the one ten days old.
	f.api.forget(f.now(), Kept{States: 5 * day, Connections: 90 * day, Trends: 400 * day})
	want := map[string]int{
		"state reports": 1,
		"power steps":   2, "radio minutes": 2, "uplink minutes": 2, "recordings": 2, // a month
		"client minutes": 1, "switch minutes": 1, // a week
	}
	got := kept()
	for what, n := range want {
		if got[what] != n {
			t.Errorf("after: %d of the %s, want %d", got[what], what, n)
		}
	}
	// A second look finds nothing more to forget.
	f.api.forget(f.now(), Kept{States: 5 * day, Connections: 90 * day, Trends: 400 * day})
	for what, n := range kept() {
		if n != want[what] {
			t.Errorf("after a second look: %d of the %s, want %d", n, what, want[what])
		}
	}
}

// nowAndEvery does its work at once, again each interval, and ends with
// its context.
func TestNowAndEvery(t *testing.T) {
	wait := func(c <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-c:
		case <-time.After(10 * time.Second):
			t.Fatal(what)
		}
	}
	for _, every := range []time.Duration{time.Hour, time.Millisecond} {
		ctx, cancel := context.WithCancel(context.Background())
		ran := make(chan struct{}, 1000)
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			nowAndEvery(ctx, every, func() {
				select {
				case ran <- struct{}{}:
				default:
				}
			})
		}()
		wait(ran, "it did not run at once")
		if every == time.Millisecond {
			wait(ran, "it did not run again")
			wait(ran, "it did not run a third time")
		}
		cancel()
		wait(ended, "it did not end with its context")
	}
}
