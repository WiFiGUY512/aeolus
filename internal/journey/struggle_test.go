package journey

import (
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Struggles names each sign it finds (0364), with the words an alert says:
// moves between one AP's bands, frames sent again, and a rate slow for the
// signal.
func TestStrugglesNamesItsSigns(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	name := func(id hierarchy.NodeID) string { return string(id) }
	var ms []conditions.ClientMinute
	for i := 12; i >= 1; i-- {
		sig, rate := -55, 97.0
		ms = append(ms, conditions.ClientMinute{MAC: "fe:8f:ee:d3:60:e3", At: now.Add(-time.Duration(i) * time.Minute), AP: "a", Band: "5g",
			Signal: &sig, TxRate: &rate, Secs: 60, Counts: conditions.Counts{TxPackets: 1000, TxRetries: 400, TxBytes: 3 << 20}})
	}
	var tried []conditions.Connection
	for i, band := range []string{"5g", "6g", "5g", "6g", "5g"} {
		tried = append([]conditions.Connection{{AP: "a", Band: band, Outcome: "connected", Started: now.Add(-time.Duration(100-20*i) * time.Minute)}}, tried...)
	}
	why, first, where := Struggles(ms, tried, name)
	if len(why) != 3 || where != "a" || !first.Equal(now.Add(-100*time.Minute)) {
		t.Fatalf("%v on %q since %v", why, where, first)
	}
	// Each with when the last of it happened (0401): its last move, twenty
	// minutes ago, and its last busy minute.
	for i, want := range []Struggle{
		{BandFlips, "it moved between 5 GHz and 6 GHz on a 4 times in 2 hours", now.Add(-20 * time.Minute)},
		{Resent, "40% of the frames sent to it were sent again", now.Add(-time.Minute)},
		{SlowForSignal, "on 5 GHz it ran at 97 Mbit/s, heard at -55 dBm, where under 120 is slow", now.Add(-time.Minute)},
	} {
		if why[i].Kind != want.Kind || why[i].Why != want.Why || !why[i].Last.Equal(want.Last) {
			t.Errorf("sign %d: %+v, want %+v", i, why[i], want)
		}
	}
}

// Struggling says the signs on a client's page (0364): each says it is of
// the last two hours; a client no one named is not said to be slow for its
// signal, and keeps its sessions' note of a low rate; one named is, and
// the note is taken back.
func TestStrugglingOnThePage(t *testing.T) {
	since := time.Now().Add(-90 * time.Minute)
	why := []Struggle{{Kind: BandFlips, Why: "it moved between 5 GHz and 6 GHz on a 4 times in 2 hours"}, {Kind: Resent, Why: "40% of the frames sent to it were sent again"},
		{Kind: SlowForSignal, Why: "on 5 GHz it ran at 20 Mbit/s, heard at -55 dBm, where under 120 is slow"}}
	note := Issue{Severity: "info", Kind: "slow", Message: "on a (5 GHz) it ran at 20 Mbit/s on average"}
	says := func(named bool) string {
		j := Journey{Issues: []Issue{note}}
		Struggling(&j, why, since, named)
		out := ""
		for _, i := range j.Issues {
			out += i.Kind + ": " + i.Message + "\n"
		}
		return out
	}
	if got, want := says(false), "slow: on a (5 GHz) it ran at 20 Mbit/s on average\n"+
		"band-flips: it moved between 5 GHz and 6 GHz on a 4 times in 2 hours\n"+
		"resent: 40% of the frames sent to it were sent again, over the last 2 hours\n"; got != want {
		t.Errorf("no one named it:\n%s", got)
	}
	if got, want := says(true), "band-flips: it moved between 5 GHz and 6 GHz on a 4 times in 2 hours\n"+
		"resent: 40% of the frames sent to it were sent again, over the last 2 hours\n"+
		"slow-for-signal: on 5 GHz it ran at 20 Mbit/s, heard at -55 dBm, where under 120 is slow, over the last 2 hours\n"; got != want {
		t.Errorf("named:\n%s", got)
	}
}

// The verdict is of now (0364): the worst bar crossed by an issue that
// began in the last two hours, or is of the session the client is in. An
// older one stays listed and is no part of it; nor is a note.
func TestWeigh(t *testing.T) {
	now := time.Now()
	old, lately := now.Add(-50*time.Hour), now.Add(-30*time.Minute)
	sessions := []Session{{From: now.Add(-60 * time.Hour)}, {From: now.Add(-5 * time.Hour)}}
	for _, c := range []struct {
		why     string
		issues  []Issue
		verdict string
		bars    string
	}{
		{"nothing", nil, Fine, ""},
		{"a note only", []Issue{{Severity: "info", Kind: "static", At: sessions[1].From}}, Fine, "-now "},
		{"rejoins of two days ago", []Issue{{Severity: "warning", Kind: "rejoins", At: old}}, Fine, "trouble "},
		{"rejoins of half an hour ago", []Issue{{Severity: "warning", Kind: "rejoins", At: lately}}, Trouble, "trouble-now "},
		{"a weak signal in the session it is in, begun five hours ago", []Issue{{Severity: "warning", Kind: "weak-signal", At: sessions[1].From}}, Look, "look-now "},
		{"a weak signal in a session before", []Issue{{Severity: "warning", Kind: "weak-signal", At: sessions[0].From}}, Fine, "look "},
		{"drops begun five hours ago, though the session is still on", []Issue{{Severity: "warning", Kind: "drops", At: sessions[1].From}}, Fine, "trouble "},
		{"a look and a trouble, both of now", []Issue{{Severity: "warning", Kind: "ping-pong", At: lately}, {Severity: "warning", Kind: Resent, At: lately}}, Trouble, "look-now trouble-now "},
		{"a trouble of old and a look of now", []Issue{{Severity: "warning", Kind: "drops", At: old}, {Severity: "warning", Kind: "retries", At: sessions[1].From}}, Look, "trouble look-now "},
	} {
		j := Journey{Sessions: sessions, Issues: c.issues}
		Weigh(&j, now)
		bars := ""
		for _, i := range j.Issues {
			bars += i.Bar
			if i.Now {
				bars += "-now"
			}
			bars += " "
		}
		if j.Verdict != c.verdict || bars != c.bars {
			t.Errorf("%s: verdict %q, bars %q; want %q, %q", c.why, j.Verdict, bars, c.verdict, c.bars)
		}
	}
}
