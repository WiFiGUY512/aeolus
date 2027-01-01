package alerts

import (
	"fmt"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// The alerts an AP's minutes give: radios that stopped sending them, and
// what each uplink port's came to (0351).

// minutesStopped is the alert of an AP whose radios serve networks and
// whose minutes do not come (0311): of all its radios, where it sent none
// for MinutesQuiet; else of each radio that serves networks and sent none
// for as long, while the others' come. Only of an AP that calls, has been
// up MinutesQuiet, and sent minutes before: an AP's agent sends them from
// its start. A radio is quiet from its newest minute's end, and not before
// the AP started, nor, as one its config may have just turned on, before
// its current version was made, nor MinutesLooked ago.
func minutesStopped(in Input, st *conditions.State, r report) []Alert {
	m := in.Minutes
	if m == nil || m.Last.IsZero() || r.Uptime == nil || in.Latest.Seen == nil || in.Now.Sub(in.Latest.Seen.At) > Offline(in.Poll) {
		return nil
	}
	boot := st.At.Add(-time.Duration(*r.Uptime) * time.Second)
	if in.Now.Sub(boot) < MinutesQuiet {
		return nil
	}
	alert := func(key, short, msg string, since time.Time) Alert {
		return Alert{AP: in.AP, Name: in.Name, Severity: Warning, Kind: "minutes-stopped", Key: key, Short: short, Message: msg, Since: &since}
	}
	serves := 0
	for _, rd := range r.Radios {
		if rd.BSS != nil && *rd.BSS > 0 {
			serves++
		}
	}
	if serves == 0 {
		return nil
	}
	const lost = "Aeolus has no charts, power history, client journeys or struggling alerts of it since"
	if end := m.Last.Add(time.Minute); in.Now.Sub(end) >= MinutesQuiet {
		return []Alert{alert("minutes-stopped", "no minutes for "+ago(in.Now.Sub(end)), fmt.Sprintf("has sent no minute of its radios for %s, though it calls and serves networks: %s. Its agent starts the sampler (aeolus-live) again after 5 minutes without one (0307), and that has not brought them back",
			ago(in.Now.Sub(end)), lost), end)}
	}
	var out []Alert
	for _, rd := range r.Radios {
		if rd.BSS == nil || *rd.BSS == 0 {
			continue
		}
		since := latestOf(boot, in.Since, in.Now.Add(-MinutesLooked))
		if t, ok := m.Radios[rd.Radio]; ok {
			since = latestOf(since, t.Add(time.Minute))
		}
		if in.Now.Sub(since) < MinutesQuiet {
			continue
		}
		nets := fmt.Sprintf("%d networks", *rd.BSS)
		if *rd.BSS == 1 {
			nets = "a network"
		}
		out = append(out, alert("minutes-stopped:"+rd.Radio, bandName(rd.Band)+" sends no minutes", fmt.Sprintf("its %s radio (%s) has sent no minute for %s, though it serves %s and its other radios' minutes come: %s",
			bandName(rd.Band), rd.Radio, ago(in.Now.Sub(since)), nets, lost), since))
	}
	return out
}

// latestOf is the latest of times.
func latestOf(times ...time.Time) time.Time {
	var out time.Time
	for _, t := range times {
		if t.After(out) {
			out = t
		}
	}
	return out
}

// uplinkSaid is what an uplink port's minutes came to (0351): over the last
// UplinkBusyWindow, how many minutes ran full, at its
// link's last Speed, the busiest it ran (Peak, in Mbit/s; PeakOut where
// that was out of the AP) and its errors; over the last UplinkLossWindow,
// how often it lost its link. Air is the share of what the wire carried
// in its full minutes, the way each was full, that the AP's Wi-Fi clients
// sent or were sent (0404): nil where the radios' minutes are not known
// for each of them.
type uplinkSaid struct {
	Port      string
	Speed     int
	Full      int
	Peak      float64
	PeakOut   bool
	Errors    int64
	Losses    int64
	Air       *float64
	changes   int64
	wire, air int64 // bytes in its full minutes, the way each was full: the wire's, and the Wi-Fi clients'
	unknown   bool  // a full minute the radios' minutes do not have
}

// noPowerSaid is a radio at no power (0408): what its newest minute said it
// sent at, and when its unbroken run of such minutes began.
type noPowerSaid struct {
	Radio, Band string
	Power       int
	Since       time.Time
}

// noPower is the radios that said RadioNoPower dBm or less in each of their
// newest RadioNoPowerMinutes minutes, of their minutes of the last
// RadioMinutesWindow, by radio (0408). A radio has minutes while it has
// networks on the air: one that said no power in a minute and its power in
// the next was starting, and one that says no power minute after minute
// serves at a fraction of its reach.
func noPower(ms []conditions.RadioMinute, now time.Time) []noPowerSaid {
	by := map[string][]conditions.RadioMinute{}
	var order []string
	for _, m := range ms {
		if m.At.Before(now.Add(-RadioMinutesWindow)) {
			continue
		}
		if _, known := by[m.Radio]; !known {
			order = append(order, m.Radio)
		}
		by[m.Radio] = append(by[m.Radio], m)
	}
	sort.Strings(order)
	var out []noPowerSaid
	for _, radio := range order {
		l := by[radio]
		sort.SliceStable(l, func(i, j int) bool { return l[i].At.Before(l[j].At) })
		run := 0
		for i := len(l) - 1; i >= 0 && l[i].Power != nil && *l[i].Power <= RadioNoPower; i-- {
			run++
		}
		if run < RadioNoPowerMinutes {
			continue
		}
		newest := l[len(l)-1]
		out = append(out, noPowerSaid{Radio: radio, Band: newest.Band, Power: *newest.Power, Since: l[len(l)-run].At})
	}
	return out
}

// UplinkRanFull says whether an uplink port ran full for long enough to
// be said (0351), so that whose traffic it was is worth looking up (0404).
func UplinkRanFull(ms []conditions.UplinkMinute, now time.Time) bool {
	for _, u := range uplinkTrouble(ms, nil, nil, now) {
		if u.Full >= UplinkFullMinutes {
			return true
		}
	}
	return false
}

// UplinkFlapped says whether an uplink port lost its link often enough to be
// said (0351), whatever made it, so that when Aeolus restarted the AP's
// network itself is worth looking up (0487).
func UplinkFlapped(ms []conditions.UplinkMinute, now time.Time) bool {
	for _, u := range uplinkTrouble(ms, nil, nil, now) {
		if u.Losses >= UplinkLossesFewest {
			return true
		}
	}
	return false
}

// OwnRestart is a stretch in which Aeolus itself restarted or reloaded an
// AP's network (0487), which takes its uplink's link away and brings it back.
type OwnRestart struct{ From, To time.Time }

// OwnRestarts is those of an AP, by when it enrolled and what it said of its
// applies (0487). The join restarts the network as the agent enrolls. An
// apply is said once the AP has reached the manager again and its Wi-Fi is
// back, minutes after its network reloaded at the most.
func OwnRestarts(enrolled []time.Time, applies []conditions.Apply) []OwnRestart {
	var out []OwnRestart
	for _, at := range enrolled {
		out = append(out, OwnRestart{at.Add(-OwnSlack), at.Add(OwnJoin)})
	}
	for _, a := range applies {
		out = append(out, OwnRestart{a.At.Add(-OwnApply), a.At.Add(OwnSlack)})
	}
	return out
}

// uplinkTrouble is what each uplink port's minutes came to, by port; air,
// what the AP's Wi-Fi clients moved in those minutes, where it is known;
// own, when Aeolus restarted the AP's network itself: OwnLosses links lost
// in each such stretch are its doing, and not counted (0487). More than
// that in one, or any outside them, is.
func uplinkTrouble(ms []conditions.UplinkMinute, air []AirMinute, own []OwnRestart, now time.Time) []uplinkSaid {
	type stretch struct {
		port string
		i    int
	}
	taken := map[stretch]int64{} // changes of link put down to each stretch, by port
	moved := map[int64]AirMinute{}
	for _, a := range air {
		moved[a.At.Unix()] = a
	}
	by := map[string]*uplinkSaid{}
	var order []string
	for _, m := range ms {
		if m.At.Before(now.Add(-UplinkLossWindow)) {
			continue
		}
		u := by[m.Port]
		if u == nil {
			u = &uplinkSaid{Port: m.Port}
			by[m.Port] = u
			order = append(order, m.Port)
		}
		changes := m.Changes
		for i, o := range own {
			if changes == 0 {
				break
			}
			if !m.At.Before(o.To) || !m.At.Add(time.Minute).After(o.From) {
				continue
			}
			k := stretch{m.Port, i}
			n := min(changes, 2*OwnLosses-taken[k])
			taken[k] += n
			changes -= n
		}
		u.changes += changes
		if m.At.Before(now.Add(-UplinkBusyWindow)) {
			continue
		}
		u.Errors += m.Errors
		if m.Speed == nil || *m.Speed <= 0 {
			continue
		}
		u.Speed = *m.Speed
		link := float64(*m.Speed)
		full := false
		a, known := moved[m.At.Unix()]
		for _, w := range []struct {
			avg, most *float64
			out       bool
			wire, air int64
		}{{m.Rx, m.RxMax, false, m.RxBytes, a.In}, {m.Tx, m.TxMax, true, m.TxBytes, a.Out}} {
			if w.most != nil && *w.most > u.Peak {
				u.Peak, u.PeakOut = *w.most, w.out
			}
			if (w.most != nil && *w.most*100 >= link*UplinkFullPct) || (w.avg != nil && *w.avg*100 >= link*UplinkAvgPct) {
				full = true
				// Whose it was, that way (0404).
				u.wire += w.wire
				u.air += w.air
				if !known {
					u.unknown = true
				}
			}
		}
		if full {
			u.Full++
		}
	}
	out := make([]uplinkSaid, 0, len(order))
	sort.Strings(order)
	for _, p := range order {
		u := by[p]
		// A link lost is two changes, down and up again.
		u.Losses = u.changes / 2
		if u.wire > 0 && !u.unknown {
			share := min(1, float64(u.air)/float64(u.wire))
			u.Air = &share
		}
		out = append(out, *u)
	}
	return out
}
