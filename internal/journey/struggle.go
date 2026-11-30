package journey

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A client that struggles (0233): over the last two hours it went back and
// forth between an AP's bands again and again, or what was sent to it was
// sent again and again, or it ran slowly on 5 or 6 GHz for how well it
// heard the AP. Resends count again (0242): they were the one sign the
// Living Room AP's radio fault gave, on a phone, before 0236 took
// them out. Each of these can be told a minute at a time (0207), and none
// of them is an alert on its own, as rejoins are (0190): together over two
// hours, they are what a person calls bad Wi-Fi.
//
// These are the signs' trouble bars (0364), beside the bars worth a look
// that Resends and Build keep over a session: a client's own page and the
// alert of a client a person named (0306) both ask Struggles.
const (
	StruggleWindow = 2 * time.Hour
	// struggleFlips is how many times in the window a client must have
	// moved between the bands of one AP: four, two back and forth.
	struggleFlips = 4
	// A busy minute is one the client moved a megabyte in, as its journey
	// counts its retries over (0303); the resends and the rate are told
	// over StruggleMinutes of them at least.
	StruggleMinutes = 10
	// The share of frames to it sent again that is trouble is the
	// site's, Bars.ResentTrouble (0368): 30% where none is set.
	// On 5 or 6 GHz, a client heard at struggleHeard dBm or better whose
	// middle rate is under struggleRate Mbit/s is slow for its signal.
	// Heard less well, the bar falls by struggleSlope a dB, to its last at
	// struggleFloor dBm; heard less well than that, a client runs slowly
	// on any AP, and none is set (0242). Both stand 5 dB higher than 0242
	// set them, on ath11k's readings 5 dB low until port -62 (0250).
	struggleHeard = -60
	struggleRate  = 120.0
	struggleSlope = 6.5
	struggleFloor = -75
)

// The signs a client struggles by, as an issue's kind names each (0364).
const (
	BandFlips     = "band-flips"      // back and forth between one AP's bands
	Resent        = "resent"          // what was sent to it, sent again
	SlowForSignal = "slow-for-signal" // slow on 5 or 6 GHz for how well it heard the AP
)

// Struggle is one way a client struggles: the sign, what it came to, in
// words, and when the last of it happened (0401): its last move between
// the bands, or the last busy minute it stands on.
type Struggle struct {
	Kind string
	Why  string
	Last time.Time
}

// Struggles says how a client struggles, of its minutes and its attempts in
// the window, the oldest minute first and the latest attempt first; since
// when the first of what it says began; and the AP it struggles on (0306):
// the one whose bands it moved between, or else the one it was busy on the
// most minutes.
func Struggles(minutes []conditions.ClientMinute, attempts []conditions.Connection, name func(hierarchy.NodeID) string) ([]Struggle, time.Time, hierarchy.NodeID) {
	return StrugglesWith(minutes, attempts, name, DefaultBars)
}

// StrugglesWith is Struggles by a site's lines (0368): what is sent again
// too much is half as much again as what the site says is worth a look.
func StrugglesWith(minutes []conditions.ClientMinute, attempts []conditions.Connection, name func(hierarchy.NodeID) string, b Bars) ([]Struggle, time.Time, hierarchy.NodeID) {
	var why []Struggle
	first := minutes[len(minutes)-1].At
	seen := func(t time.Time) {
		if t.Before(first) {
			first = t
		}
	}
	// Back and forth between the bands of one AP: one attempt let on where
	// the one before it was let on, at the same AP, on another band.
	type at struct {
		ap    hierarchy.NodeID
		band  string
		start time.Time
	}
	var on []at
	for i := len(attempts) - 1; i >= 0; i-- {
		a := attempts[i]
		if a.Outcome == "online" || a.Outcome == "connected" {
			on = append(on, at{a.AP, a.Band, a.Started})
		}
	}
	flips := map[hierarchy.NodeID]int{}
	bands := map[hierarchy.NodeID]map[string]bool{}
	starts := map[hierarchy.NodeID]time.Time{}
	moved := map[hierarchy.NodeID]time.Time{} // when it last moved between an AP's bands
	for i := 1; i < len(on); i++ {
		p, c := on[i-1], on[i]
		if p.ap != c.ap || p.band == c.band {
			continue
		}
		flips[c.ap]++
		moved[c.ap] = c.start
		if bands[c.ap] == nil {
			bands[c.ap] = map[string]bool{}
			starts[c.ap] = p.start
		}
		bands[c.ap][p.band], bands[c.ap][c.band] = true, true
	}
	var most hierarchy.NodeID
	for ap, n := range flips {
		if n > flips[most] || (n == flips[most] && ap < most) {
			most = ap
		}
	}
	var where hierarchy.NodeID
	if flips[most] >= struggleFlips {
		where = most
		var bs []string
		for _, b := range []string{"2g", "5g", "6g"} {
			if bands[most][b] {
				bs = append(bs, bandName(b))
			}
		}
		why = append(why, Struggle{BandFlips, fmt.Sprintf("it moved between %s on %s %d times in %s", strings.Join(bs, " and "), name(most), flips[most], DurationWords(StruggleWindow)), moved[most]})
		seen(starts[most])
	}
	// Its busy minutes: frames to it sent again, and how fast it ran for
	// how well it heard the AP, a band at a time.
	var packets, retries int64
	var busy int
	byBand := map[string][]conditions.ClientMinute{}
	busyOn := map[hierarchy.NodeID]int{}
	var busyFirst, busyLast time.Time
	for _, m := range minutes {
		if m.TxBytes+m.RxBytes < BusyBytes {
			continue
		}
		if busy == 0 {
			busyFirst = m.At
		}
		busy++
		busyLast = m.At
		busyOn[m.AP]++
		packets += m.TxPackets
		retries += m.TxRetries
		if (m.Band == "5g" || m.Band == "6g") && m.Signal != nil && m.TxRate != nil {
			byBand[m.Band] = append(byBand[m.Band], m)
		}
	}
	if busy >= StruggleMinutes && packets > 0 && float64(retries)/float64(packets) >= b.ResentTrouble() {
		why = append(why, Struggle{Resent, fmt.Sprintf("%.0f%% of the frames sent to it were sent again", 100*float64(retries)/float64(packets)), busyLast})
		seen(busyFirst)
	}
	for _, b := range []string{"5g", "6g"} {
		ms := byBand[b]
		if len(ms) < StruggleMinutes {
			continue
		}
		var sig []int
		var rate []float64
		for _, m := range ms {
			sig = append(sig, *m.Signal)
			rate = append(rate, *m.TxRate)
		}
		sort.Ints(sig)
		sort.Float64s(rate)
		heard, ran := sig[len(sig)/2], rate[len(rate)/2]
		if bar, ok := SlowUnder(heard); ok && ran < bar {
			why = append(why, Struggle{SlowForSignal, fmt.Sprintf("on %s it ran at %.0f Mbit/s, heard at %d dBm, where under %.0f is slow", bandName(b), ran, heard, bar), ms[len(ms)-1].At})
			seen(ms[0].At)
		}
	}
	if where == "" && len(why) > 0 {
		for ap, n := range busyOn {
			if n > busyOn[where] || (n == busyOn[where] && ap < where) {
				where = ap
			}
		}
	}
	return why, first, where
}

// SlowUnder is the rate under which a client heard at sig dBm runs slowly
// on 5 or 6 GHz (0242, 0250): 120 Mbit/s heard at -60 dBm or better, less
// by 6.5 a dB below that, to 22.5 at -75; and none heard less well, where a
// client runs slowly whatever the AP. On the Living Room AP's faulty radio,
// named clients ran at 32 Mbit/s heard at -61 to -65 dBm, the middle of a
// week; on ce7f's, at 34 heard at -76 to -80: ath11k's readings then, 5 dB
// low (B110), put right.
func SlowUnder(sig int) (float64, bool) {
	switch {
	case sig >= struggleHeard:
		return struggleRate, true
	case sig < struggleFloor:
		return 0, false
	}
	return struggleRate - struggleSlope*float64(struggleHeard-sig), true
}

// DurationWords says a whole number of hours, or of minutes.
func DurationWords(d time.Duration) string {
	if d%time.Hour == 0 {
		if d == time.Hour {
			return "an hour"
		}
		return fmt.Sprintf("%d hours", int(d/time.Hour))
	}
	return fmt.Sprintf("%d minutes", int(d/time.Minute))
}

// How a client is (0364), by the worst of what is true of it now.
const (
	Fine    = "ok"
	Look    = "look"    // something of it is worth a look
	Trouble = "trouble" // it is in trouble: what an alert says of a client, or as bad
)

// troubles are the kinds of issue that are trouble: coming back again and
// again (0190), dropping again and again (0259), and the signs it
// struggles by (0233). Any other warning is worth a look; an info is a
// note, and no part of the verdict.
var troubles = map[string]bool{"rejoins": true, "drops": true, BandFlips: true, Resent: true, SlowForSignal: true}

// ofSession are the kinds of issue that are of one session, each timed at
// its session's start: of the session a client is in, or was last in, they
// are of now however long it has lasted.
var ofSession = map[string]bool{"weak-signal": true, "slow": true, "no-dhcp": true, "static": true, "retries": true}

// Struggling adds an issue for each way a client struggles, from since
// when its window began (0364). Its page says them of any client; one a
// person has not named is not said to be slow for its signal, since that
// bar was set by phones and laptops (0242), and a client of one stream or
// 20 MHz runs under it on any AP. Where it is said, the sessions' own
// notes of a low rate are taken back: slow is said once.
func Struggling(j *Journey, why []Struggle, since time.Time, named bool) {
	for _, w := range why {
		msg := w.Why
		switch w.Kind {
		case SlowForSignal:
			if !named {
				continue
			}
			j.Issues = slicesDelete(j.Issues, "slow")
			msg += ", over the last " + DurationWords(StruggleWindow)
		case Resent:
			msg += ", over the last " + DurationWords(StruggleWindow)
		}
		j.Issues = append(j.Issues, Issue{Severity: "warning", Kind: w.Kind, At: since, Message: msg})
	}
}

// slicesDelete is issues without those of a kind.
func slicesDelete(issues []Issue, kind string) []Issue {
	out := issues[:0]
	for _, i := range issues {
		if i.Kind != kind {
			out = append(out, i)
		}
	}
	return out
}

// Weigh says which bar each issue crossed and whether it is of now, and
// from those the journey's verdict (0364). An issue is of now where it
// began within StruggleWindow of now, or is of the session the client is
// in or was last in: one of last Tuesday stays listed, with its time, and
// does not make a client that is fine today read as in trouble.
func Weigh(j *Journey, now time.Time) {
	j.Verdict = Fine
	var last time.Time
	if n := len(j.Sessions); n > 0 {
		last = j.Sessions[n-1].From
	}
	for i := range j.Issues {
		x := &j.Issues[i]
		switch {
		case troubles[x.Kind]:
			x.Bar = Trouble
		case x.Severity == "warning":
			x.Bar = Look
		default:
			x.Bar = ""
		}
		x.Now = !x.At.Before(now.Add(-StruggleWindow)) || (ofSession[x.Kind] && !last.IsZero() && x.At.Equal(last))
		if !x.Now {
			continue
		}
		if x.Bar == Trouble || (x.Bar == Look && j.Verdict == Fine) {
			j.Verdict = x.Bar
		}
	}
}
