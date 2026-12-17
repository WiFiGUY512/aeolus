package alerts

import (
	"fmt"
	"sort"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The switches' ports as choke points (0357). Only a port that matters to
// Wi-Fi is judged: one an AP is plugged in to, a link to another switch
// the manager reads, or its uplink, the port its default route leaves by.
//
// A minute of such a port is full where it ran at SwitchFullPct of its link
// or more on average, either way: SwitchFullMinutes of them in the last
// UplinkBusyWindow are an alert. A switch is asked once a minute, so a
// minute has no busiest five seconds, as an AP's uplink has (0351), and the
// bar is the average's. SwitchDropsFewest frames discarded of what was to
// go out in that window are an alert too: the port was sent more than its
// link carries. Errors and links lost are counted as an uplink's are. A
// switch not read for SwitchUnreadAfter is said, as nothing of it is known.
const (
	SwitchFullPct     = 70
	SwitchFullMinutes = 3
	SwitchDropsFewest = 100
	SwitchUnreadAfter = 5 * time.Minute
)

// The parts a switch's port has in the APs' way out: its uplink is the
// port its default route leaves by.
const (
	PortAP      = "ap"      // an AP is plugged in to it
	PortSwitch  = "switch"  // it links to another switch the manager reads
	PortGateway = "gateway" // its uplink: the switch's default route leaves by it
)

// SwitchPort is a port of a switch that matters to Wi-Fi: its Role, and who
// is there, the AP by its name or what LLDP names.
type SwitchPort struct {
	Port string
	Role string
	Peer string
}

// SwitchInput is what the manager knows of one switch (0357): the Locations
// node it is set at, its address as set and the name it gives itself, the
// address where it was never read; why it cannot be read and since when,
// where it cannot; its ports that matter; and its ports' minutes over the
// last UplinkLossWindow.
type SwitchInput struct {
	Node    hierarchy.NodeID
	Address string
	Name    string
	Now     time.Time
	Err     string
	Failing time.Time
	Ports   []SwitchPort
	Minutes []conditions.SwitchMinute
}

// switchSaid is what a port's minutes came to: over the last
// UplinkBusyWindow, how many ran full, at its link's last Speed, the
// busiest it ran (Peak, in Mbit/s; PeakOut where that was out of the
// switch), its errors and what it discarded of what was to go out; over the
// last UplinkLossWindow, how often it lost its link.
type switchSaid struct {
	Speed   int
	Full    int
	Peak    float64
	PeakOut bool
	Errors  int64
	Drops   int64
	Losses  int64
}

// switchTrouble is what each port's minutes came to, by port.
func switchTrouble(ms []conditions.SwitchMinute, now time.Time) map[string]*switchSaid {
	by := map[string]*switchSaid{}
	changes := map[string]int64{}
	for _, m := range ms {
		if m.At.Before(now.Add(-UplinkLossWindow)) {
			continue
		}
		u := by[m.Port]
		if u == nil {
			u = &switchSaid{}
			by[m.Port] = u
		}
		changes[m.Port] += m.Changes
		if m.At.Before(now.Add(-UplinkBusyWindow)) {
			continue
		}
		u.Errors += m.Errors
		u.Drops += m.TxDrops
		if m.Speed == nil || *m.Speed <= 0 {
			continue
		}
		u.Speed = *m.Speed
		full := false
		for _, w := range []struct {
			avg *float64
			out bool
		}{{m.Rx, false}, {m.Tx, true}} {
			if w.avg == nil {
				continue
			}
			if *w.avg > u.Peak {
				u.Peak, u.PeakOut = *w.avg, w.out
			}
			if *w.avg*100 >= float64(*m.Speed)*SwitchFullPct {
				full = true
			}
		}
		if full {
			u.Full++
		}
	}
	for p, u := range by {
		// A link lost is two changes, down and up again.
		u.Losses = changes[p] / 2
	}
	return by
}

// portSaid says a port by what is there: "Ethernet28, its uplink, to
// tower-switch".
func portSaid(p SwitchPort) string {
	switch p.Role {
	case PortAP:
		return fmt.Sprintf("%s, where %s is plugged in", p.Port, p.Peer)
	case PortSwitch:
		return fmt.Sprintf("%s, its link to %s", p.Port, p.Peer)
	case PortGateway:
		if p.Peer != "" {
			return fmt.Sprintf("%s, its uplink, to %s", p.Port, p.Peer)
		}
		return p.Port + ", its uplink"
	}
	return p.Port
}

// ForSwitch is what needs a person's attention on one switch (0357), its
// alerts the node's it is set at, named by the switch: that it cannot be
// read; and of its ports that matter, one that ran full, discarded what it
// was to send, had errors, or lost its link. A port an AP is plugged in to
// is not said to be full or to have lost its link: the AP says both of its
// own uplink (0351), with its busiest five seconds.
func ForSwitch(in SwitchInput) []Alert {
	var out []Alert
	add := func(sev, kind, subject, short, msg string, since *time.Time) {
		out = append(out, Alert{AP: in.Node, Name: in.Name, Severity: sev, Kind: kind, Key: kind + ":" + subject, Short: short, Message: msg, Since: since})
	}
	if in.Err != "" && !in.Failing.IsZero() && in.Now.Sub(in.Failing) >= SwitchUnreadAfter {
		// In UTC, as every alert's since is said.
		since := in.Failing.UTC()
		add(Warning, "switch-unread", in.Address, "switch "+in.Name+" cannot be read",
			fmt.Sprintf("the manager cannot read the switch %s: %s. Its ports are not watched, and a client's Path stops at it", in.Address, in.Err), &since)
		return out
	}
	said := switchTrouble(in.Minutes, in.Now)
	ports := append([]SwitchPort{}, in.Ports...)
	sort.SliceStable(ports, func(a, b int) bool { return ports[a].Port < ports[b].Port })
	mins := int(UplinkBusyWindow / time.Minute)
	for _, p := range ports {
		u := said[p.Port]
		if u == nil {
			continue
		}
		subject := in.Address + "/" + p.Port
		where := in.Name + "'s " + portSaid(p)
		if p.Role != PortAP && u.Full >= SwitchFullMinutes {
			way := "into the switch"
			if u.PeakOut {
				way = "out of the switch"
			}
			add(Warning, "switch-port-full", subject, fmt.Sprintf("%s %s full", in.Name, p.Port),
				fmt.Sprintf("%s, ran at %d%% or more of its %s in %d minutes of the last %d, at %s at its busiest, %s: there the wire held back every client behind it",
					where, SwitchFullPct, linkRate(u.Speed), u.Full, mins, mbitRate(u.Peak), way), nil)
		}
		if u.Drops >= SwitchDropsFewest {
			add(Warning, "switch-port-drops", subject, fmt.Sprintf("%s %s discards", in.Name, p.Port),
				fmt.Sprintf("%s, discarded %d frames it was to send in the last %d minutes: it was sent more than its link carries, in bursts at the least, and what it discards is sent again or lost",
					where, u.Drops, mins), nil)
		}
		if u.Errors >= UplinkErrorsFewest {
			add(Warning, "switch-port-errors", subject, fmt.Sprintf("%s %s: %d errors", in.Name, p.Port, u.Errors),
				fmt.Sprintf("%s, had %d errors in the last %d minutes: a cable, a connector or a port is at fault, and what they spoil is sent again", where, u.Errors, mins), nil)
		}
		if p.Role != PortAP && u.Losses >= UplinkLossesFewest {
			add(Warning, "switch-port-flaps", subject, fmt.Sprintf("%s %s lost its link %d times", in.Name, p.Port, u.Losses),
				fmt.Sprintf("%s, lost its link %d times in the last hour: each time, what is behind it reaches nothing until it is back. A cable, a connector, a port, or the power at the far end", where, u.Losses), nil)
		}
	}
	return out
}
