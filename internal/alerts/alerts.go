// Package alerts says what needs a person's attention across the fleet
// (0099): an AP that stopped calling, a config the manager holds or an AP
// refused or put back, an agent update rolled back, and what an AP's own
// last report says is wrong, such as a tunnel down or a VLAN the switch
// does not send. It reads only what the manager has already; it stores
// nothing, so an alert ends when its cause does.
package alerts

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/journey"
	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// The severities, most urgent first.
const (
	Critical = "critical" // clients are, or will be, without service
	Warning  = "warning"  // something is wrong that a person should look at
	Info     = "info"     // worth knowing, no harm yet
)

var rank = map[string]int{Critical: 0, Warning: 1, Info: 2}

// Alert is one thing that needs attention on one AP.
type Alert struct {
	AP       hierarchy.NodeID `json:"ap"`
	Name     string           `json:"name"`
	Severity string           `json:"severity"`
	Kind     string           `json:"kind"`
	Key      string           `json:"key"` // the kind, and what of the AP it is about: the same while the cause lasts
	// Short is the alert in a few words, as a list of them says it (0330):
	// what it is about and what is wrong, with the AP said beside it.
	// Message says it all.
	Short   string     `json:"short,omitempty"`
	Message string     `json:"message"`
	Since   *time.Time `json:"since,omitempty"`
	// Last is when the last of what the alert says happened (0398), for
	// one that stands on what happened over a stretch, as a client's joins
	// of the last hour or a test that failed, and not on what is so now. It
	// stands a while with nothing more happening. None for one that says
	// what is.
	Last *time.Time `json:"last,omitempty"`
	// Maintenance says the AP is in maintenance (0218), and why or until
	// when: its alert is listed and kept, and not sent or counted. So is
	// one whose Last was while the AP was in maintenance that has ended
	// since (0398): it says what the maintenance did, and
	// MaintenanceEnded when that ended.
	Maintenance      string     `json:"maintenance,omitempty"`
	MaintenanceEnded *time.Time `json:"maintenance_ended,omitempty"`
	// Acknowledged says a person has it in hand (0369), who and when: it
	// is listed and kept, and not sent or counted among what needs
	// attention.
	Acknowledged *Ack `json:"acknowledged,omitempty"`
}

// Ack is a person's word that they have an alert in hand (0369).
type Ack struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	Note string    `json:"note,omitempty"`
}

// For is the alerts for one AP, most urgent first.
func For(in Input) []Alert {
	var out []Alert
	add := func(sev, kind, short, msg string, since *time.Time) {
		out = append(out, Alert{AP: in.AP, Name: in.Name, Severity: sev, Kind: kind, Key: kind, Short: short, Message: msg, Since: since})
	}
	l := in.Latest
	if in.Unassigned {
		add(Info, "unassigned", "waiting to be adopted", "waiting in Landing Zone to be adopted", seenAt(l.Seen))
		return out
	}
	if in.Again != "" {
		// It calls, as another box would that says it is this AP: until a
		// person lets it back in, it is as good as offline (0223).
		add(Critical, "again", "enrolled again: waits to be let in", fmt.Sprintf("enrolled again from %s, its token gone as after a reflash or a reset: it waits for a person to let it back in, on its page", in.Again), seenAt(l.Seen))
	} else if l.Seen == nil {
		add(Warning, "never-seen", "never called the manager", "has never called the manager", nil)
	} else if silent := in.Now.Sub(l.Seen.At); silent > Offline(in.Poll) {
		add(Critical, "offline", "offline for "+ago(silent), fmt.Sprintf("offline: last heard %s ago, from %s", ago(silent), l.Seen.Source), &l.Seen.At)
	}
	if len(in.Problems) > 0 {
		more := ""
		if len(in.Problems) > 1 {
			more = fmt.Sprintf(" (and %d more)", len(in.Problems)-1)
		}
		add(Warning, "held", "config held", fmt.Sprintf("config held: %s%s", in.Problems[0], more), nil)
	}
	failed := false
	if c := l.Check; c != nil && c.Version == in.Version && c.Result != conditions.OK && c.Result != conditions.Stale {
		failed = true
		why := c.Result
		if len(c.Problems) > 0 {
			why = c.Problems[0]
		}
		add(Critical, "refused", fmt.Sprintf("version %d refused", c.Version), fmt.Sprintf("version %d was refused by the render check: %s", c.Version, why), &c.At)
		out[len(out)-1].Key = fmt.Sprintf("refused:%d", c.Version) // each version's failure its own
	}
	if a := l.Apply; a != nil && a.Version == in.Version && !a.OK {
		failed = true
		add(Critical, "apply-failed", fmt.Sprintf("version %d did not apply", a.Version), fmt.Sprintf("version %d did not apply: %s", a.Version, a.Error), &a.At)
		out[len(out)-1].Key = fmt.Sprintf("apply-failed:%d", a.Version)
	}
	// Behind, with no reason above: it has not taken up the current version
	// for three polls since that version was made, though it calls in.
	if s := l.Seen; s != nil && !failed && len(in.Problems) == 0 && s.Running != nil && *s.Running != in.Version &&
		!in.Since.IsZero() && in.Now.Sub(in.Since) > Offline(in.Poll) && in.Now.Sub(s.At) <= Offline(in.Poll) {
		since := in.Since
		add(Warning, "behind", fmt.Sprintf("on version %d, not %d", *s.Running, in.Version), fmt.Sprintf("runs version %d, not the current %d", *s.Running, in.Version), &since)
	}
	if st := l.State; st != nil && in.Now.Sub(st.At) <= 3*StateEvery {
		out = append(out, fromReport(in, st)...)
		out = append(out, sharedAlerts(in)...)
	} else if s := l.Seen; st != nil && s != nil && in.Now.Sub(s.At) <= Offline(in.Poll) {
		// It calls and its reports stopped (0315): what is shown of it is
		// from its last, and nothing its reports would say is said. On
		// 2026-11-05 three APs' agents hung after a sysupgrade while their
		// live daemons went on calling, and nothing said so for half an
		// hour.
		since := st.At
		add(Warning, "reports-stopped", "no state report for "+ago(in.Now.Sub(st.At)), fmt.Sprintf("has sent no state report for %s, though it calls the manager: what Aeolus shows of it is from then, and the alerts its reports would raise are not raised",
			ago(in.Now.Sub(st.At))), &since)
	}
	// Its firmware, where its flash did not go as it should (0367). One at
	// a time is flashed of those its folder's releases are named for, so
	// one that came back wrong holds the rest.
	if f := in.Firmware; f != nil {
		held := ""
		if f.Waiting > 0 {
			held = fmt.Sprintf(" The other %d that wait for the same releases are not flashed until it runs the release and is well, or is put in maintenance", f.Waiting)
			if f.Waiting == 1 {
				held = " The other AP that waits for the same releases is not flashed until it runs the release and is well, or is put in maintenance"
			}
		}
		switch f.State {
		case "refused":
			add(Warning, "firmware-refused", "not flashed: its checks refused the image", fmt.Sprintf("was not flashed with %s: %s. Nothing was written. It is not asked again until the manager has another image of the release for its board", f.Release, f.Why), f.Since)
		case "not-taken":
			add(Warning, "firmware-failed", "its flash did not take", fmt.Sprintf("its flash with %s did not take: %s.%s", f.Release, f.Why, held), f.Since)
		case "not-back":
			add(Warning, "firmware-failed", "not back from its flash", fmt.Sprintf("has not been heard from since it said it flashes %s: it may hang as it restarts, and want its power taken away and given back.%s", f.Release, held), f.Since)
		case "no-image":
			add(Info, "firmware-no-image", "no firmware image for its board", fmt.Sprintf("its folders name the firmware %s, and %s: it keeps what it runs", f.Release, f.Why), nil)
		}
	}
	// State reports the manager could not take, or took in part (0290):
	// what it shows of the AP is then older, or less, than the AP says.
	if t := in.Reports; t != nil {
		if t.Refused > 0 {
			since := t.Since
			add(Warning, "reports-refused", fmt.Sprintf("%d state reports refused", t.Refused), fmt.Sprintf("the manager refused %d of the %d state reports it sent in the last %s, and kept nothing of those: %s. What Aeolus shows of this AP may be out of date",
				t.Refused, t.Reports, ago(ReportTroubleFor), t.Why), &since)
		}
		for _, r := range t.Trimmed {
			what := fmt.Sprintf("%d of the %d in its latest", r.Dropped, r.Of)
			if r.Whole {
				what = "in its latest it was no list at all, and was left out whole"
			}
			if r.Part {
				what = "in its latest it was not as the manager knows it, and was left out whole"
			}
			since := r.Since
			add(Warning, "report-trimmed", "state reports trimmed: "+r.Field, fmt.Sprintf("its state reports' %s held what the manager could not take, which it left out, keeping the rest of each report: %s, in %d reports in the last %s: %s",
				r.Field, what, r.Reports, ago(ReportTroubleFor), r.Why), &since)
			out[len(out)-1].Key = "report-trimmed:" + r.Field
		}
	}
	// A network that failed its last two client tests here (0123): tried as
	// a client would, it does not work, whatever the AP says of itself.
	for _, t := range in.Tests {
		// Over the wire (0128): no radio had a part in it.
		if t.Band == "wire" {
			add(Warning, "client-test", t.SSID+" fails its wired test", fmt.Sprintf("%s does not work here over the wire, tried from this AP's uplink as a client would: it failed at %s: %s", t.SSID, t.Stage, t.Reason), t.Since)
			out[len(out)-1].Key = fmt.Sprintf("client-test:%s:%s:%s", t.Network, t.Band, t.Tester)
			out[len(out)-1].Last = t.Last
			continue
		}
		from := "from " + t.Tester
		if t.Itself {
			from = "from its own scan radio"
		} else if t.Signal != nil {
			from += fmt.Sprintf(", at %.0f dBm", *t.Signal)
		}
		on := ""
		if t.Band != "" {
			on = " on " + radio.BandName(t.Band)
		}
		add(Warning, "client-test", t.SSID+" fails its client test"+on, fmt.Sprintf("%s does not work here%s, tried as a client %s: it failed at %s: %s", t.SSID, on, from, t.Stage, t.Reason), t.Since)
		out[len(out)-1].Key = fmt.Sprintf("client-test:%s:%s:%s", t.Network, t.Band, t.Tester)
		out[len(out)-1].Last = t.Last
	}
	// A network clients cannot get on here (0127): by their own attempts,
	// as the AP recorded them (0118).
	for _, j := range in.Joins {
		where := ""
		if j.Stage != "" {
			where = fmt.Sprintf("; most stopped at %s: %s", stageNames[j.Stage], j.Reason)
		}
		add(Warning, "joins-failing", fmt.Sprintf("%d of %d cannot get on %s", j.Failed, j.LetOn, j.SSID), fmt.Sprintf("%d of the %d clients let on to %s here in the last hour got no further%s", j.Failed, j.LetOn, j.SSID, where), j.Since)
		id := j.Network
		if id == "" {
			id = "ssid:" + j.SSID
		}
		out[len(out)-1].Key = "joins-failing:" + id
		out[len(out)-1].Last = j.Last
	}
	// A client that comes online here again and again (0190): it got on,
	// and gave up on the connection itself, which the AP does not say. It
	// blames this AP's radio only where the client stayed on another AP in
	// that hour, and the client or what is beyond the APs where it did the
	// same on every other it joined (0200).
	// A Bluetooth device a person named that has gone quiet (0220).
	for _, b := range in.BLESilent {
		last := b.LastAt
		add(Info, "ble-silent", b.Name+" silent a day", fmt.Sprintf("Bluetooth device %s (%s), which this AP heard last, has not been heard by any AP for a day or more: a sensor whose battery ran down, or one taken away", b.Name, b.MAC), &last)
		out[len(out)-1].Key = "ble-silent:" + b.MAC
	}
	// What the failed tries to join one of its networks look like an
	// attack of (0377).
	for _, a := range in.Attacks {
		mins := int(AttackWindow / time.Minute)
		first, last := a.First, a.Last
		switch {
		case a.Kind == Guessing && a.MAC != "":
			add(Warning, Guessing, fmt.Sprintf("passphrase guessed at for %q", a.SSID), fmt.Sprintf("%s tried %d wrong passphrases for %q here in the last %d minutes: someone guessing at it, or a device that keeps trying an old one. If it is not yours, block it on the network",
				a.MAC, a.Tries, a.SSID, mins), &first)
			out[len(out)-1].Key = Guessing + ":" + a.Network + ":" + a.MAC
			out[len(out)-1].Last = &last
		case a.Kind == Guessing:
			add(Warning, Guessing, fmt.Sprintf("passphrase guessed at for %q", a.SSID), fmt.Sprintf("%d devices tried %d wrong passphrases for %q here in the last %d minutes: more than mistyping makes. Someone guessing at it under addresses that change, or its passphrase was changed and its devices not told",
				a.Devices, a.Tries, a.SSID, mins), &first)
			out[len(out)-1].Key = Guessing + ":" + a.Network
			out[len(out)-1].Last = &last
		case a.Kind == JoinFlood:
			add(Warning, JoinFlood, fmt.Sprintf("a flood of joins to %q", a.SSID), fmt.Sprintf("%d devices began to join %q here in the last %d minutes, in %d tries, and none got as far as its keys: a flood of made-up devices, which fills the radio's list of clients and keeps real ones off, or a crowd at the edge of its reach",
				a.Devices, a.SSID, mins, a.Tries), &first)
			out[len(out)-1].Key = JoinFlood + ":" + a.Network
			out[len(out)-1].Last = &last
		}
	}
	// A client of the APs' heard on a rogue (0160).
	for _, r := range in.OnRogue {
		named := r.BSSID
		if r.SSID != "" {
			named += fmt.Sprintf(" (%q)", r.SSID)
		}
		add(Warning, "client-on-rogue", whoName(r.Who, r.MAC)+" on a rogue AP", fmt.Sprintf("%s, a client of the APs', was heard sending to %s, which is not one of the APs': an evil twin of one of your networks, or a network it was given by hand. Mark the AP known (rogues.named, with what it is) if it is yours", r.Who, named), r.Since)
		out[len(out)-1].Key = "client-on-rogue:" + r.MAC + "@" + r.BSSID
		out[len(out)-1].Last = r.Last
	}
	for _, r := range in.Struggles {
		msg := fmt.Sprintf("%s struggles: %s", r.Who, strings.Join(r.Why, "; "))
		if b := r.Better; b != nil {
			msg += fmt.Sprintf(". In the last two days it did better on %s (%s): heard at %d dBm, %.0f%% sent again over %d busy minutes. It may be stuck here: sticky steering on its network (0289) would move it",
				b.AP, bandName(b.Band), b.Signal, 100*b.Resent, b.Minutes)
		}
		add(Warning, "struggling", whoName(r.Who, r.MAC)+" struggles", msg, r.Since)
		out[len(out)-1].Key = "struggling:" + r.MAC
		out[len(out)-1].Last = r.Last
	}
	// A client pinned here that has moved (0340): its pin keeps it on an AP
	// that may no longer be its best (Griff, 2026-11-08).
	for _, r := range in.PinsMoved {
		msg := fmt.Sprintf("%s is pinned here, and over the last half hour it was heard on %s at %d dBm, %d dB weaker than its usual %d dBm here: it may have been moved, and be pinned to an AP that is no longer its best",
			r.Who, bandName(r.Band), r.Now, r.Usual-r.Now, r.Usual)
		if b := r.Better; b != nil {
			msg += fmt.Sprintf(". In the last day it did better on %s (%s), at %d dBm over %d minutes", b.AP, bandName(b.Band), b.Signal, b.Minutes)
		}
		add(Warning, "pin-moved", whoName(r.Who, r.MAC)+" pinned, moved?", msg+". Its pin is in its Steering", r.Since)
		out[len(out)-1].Key = "pin-moved:" + r.MAC
		out[len(out)-1].Last = r.Last
	}
	// A radio that runs slowly (0242): its last client tests, a client at
	// a place that does not move, each got under a third of the usual.
	for _, r := range in.SlowRadios {
		got := make([]string, len(r.Tests))
		var usual []string
		said := map[string]bool{}
		down, up := true, true
		for i, t := range r.Tests {
			got[i] = speedPair(t.Down, t.Up)
			down, up = down && t.SlowDown, up && t.SlowUp
			if !said[t.Tester] {
				said[t.Tester] = true
				usual = append(usual, speedPair(t.UsualDown, t.UsualUp)+" from "+t.Tester)
			}
		}
		what := "its clients get little from it"
		switch {
		case down && up:
			what = "it sends and receives slowly"
		case down:
			what = "it sends slowly"
		case up:
			what = "it receives slowly"
		}
		// One tester's tests alone may be its way to the radio, not the
		// radio (0308): the alert says so, and what would tell.
		if len(said) == 1 {
			who := r.Tests[0].Tester
			what += fmt.Sprintf(". All are %s's tests, so it may be %s's way to it and not the radio: a test from another AP would tell", who, who)
		}
		add(Warning, "slow-radio", "slow on "+bandName(r.Band), fmt.Sprintf("its last %d client tests on %s ran %s Mbit/s down/up, each under a third of what its testers usually get here (%s): %s",
			len(got), bandName(r.Band), andList(got), strings.Join(usual, ", "), what), r.Since)
		out[len(out)-1].Key = "slow-radio:" + r.Band
		out[len(out)-1].Last = r.Last
	}
	for _, r := range in.Rejoins {
		add(Warning, "rejoins", fmt.Sprintf("%s rejoins: %d times in an hour", whoName(r.Who, r.MAC), r.Times), fmt.Sprintf("%s came online here %d times in the last hour, about every %s", r.Who, r.Times, r.Every.Round(time.Second))+journey.Blame("this AP", r.Same, r.Stays, r.Heard), r.Since)
		out[len(out)-1].Key = "rejoins:" + r.MAC
		out[len(out)-1].Last = r.Last
	}
	// A client that asks for its network and never tries to join (0410).
	for _, r := range in.Stuck {
		add(Warning, "stuck", whoName(r.Who, r.MAC)+" stuck: never joins", stuckSaid(r, in.Now), r.Since)
		out[len(out)-1].Key = "stuck:" + r.MAC
		out[len(out)-1].Last = r.Last
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Severity] < rank[out[j].Severity] })
	return out
}
