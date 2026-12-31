package alerts

import (
	"testing"
	"time"
)

// What an alert of a shared channel says (0483): the others and how they
// are heard, the cause, and what mends it.
func TestSharedAlerts(t *testing.T) {
	as := sharedAlerts(Input{AP: "ap-1", Name: "Lobby", Shared: []SharedChannel{
		{Band: "5g", Channel: 36, Why: SharedOff, With: []SharedWith{{Name: "Bar", Channel: 36, Signal: -58, Off: true}, {Name: "Hall", Channel: 44, Signal: -71}}},
		{Band: "6g", Channel: 37, Why: SharedClock, Skew: -5 * time.Minute, With: []SharedWith{{Name: "Bar", Channel: 37, Signal: -61}}},
	}})
	want := []string{
		"its 5 GHz radio is on channel 36 and shares its airtime with Bar (-58 dBm) and Hall (-71 dBm, channel 44). AP coordination is off for it, and for Bar, so nothing moves them apart. Turn on AP coordination under Radios (rrm.enabled)",
		"its 6 GHz radio is on channel 37 and shares its airtime with Bar (-61 dBm). AP coordination is on, but its clock is 5 minutes behind theirs, and APs refuse each other's messages past 60 seconds. Check that it reaches a time server",
	}
	if len(as) != 2 || as[0].Key != "channel-shared:5g" || as[1].Key != "channel-shared:6g" || as[0].Short != "shares 5 GHz channel 36" {
		t.Fatalf("alerts = %+v", as)
	}
	for i, a := range as {
		if a.Message != want[i] || a.Severity != Warning || a.Kind != "channel-shared" {
			t.Errorf("%d: %s %s %q\nwant %q", i, a.Severity, a.Kind, a.Message, want[i])
		}
	}
}
