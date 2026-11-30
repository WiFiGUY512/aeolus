package alerts

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// How an alert says things: times, lists, speeds, clients, VLANs, switch
// ports and names, as a person reads them.

// stageNames are the stages of coming online (0118), as an alert says them.
var stageNames = map[string]string{"auth": "authentication", "assoc": "association", "signin": "the sign-in", "key": "the keys",
	"dhcp": "DHCP", "gateway": "the gateway", "dns": "DNS", "internet": "the first connection"}

// lasted says seconds the way people say them, as ago does.
func lasted(secs int) string { return ago(time.Duration(secs) * time.Second) }

// utcRule is a POSIX TZ rule that keeps UTC all year: a name, or none, with
// no offset or one of zero, and no summer time; or no rule at all (0262).
var utcRule = regexp.MustCompile(`^(<[^>]*>|[A-Za-z]{3,})?([+-]?0{1,2}(:00){0,2})?$`)

// clientsSaid names lonely clients: one, two, or the first and how many
// more.
func clientsSaid(macs []string) string {
	switch len(macs) {
	case 1:
		return macs[0]
	case 2:
		return macs[0] + " and " + macs[1]
	}
	return fmt.Sprintf("%s and %d more", macs[0], len(macs)-1)
}

// distressSaid says how clients took a step down badly (0206).
func distressSaid(why string, scanning, left int, ratio []*float64) string {
	switch why {
	case "scanning":
		return fmt.Sprintf("began looking for another AP: %d of them sent many more probe requests", scanning)
	case "leaving":
		return fmt.Sprintf("began to leave: %d left or came back", left)
	case "retries":
		if len(ratio) == 2 && ratio[0] != nil && ratio[1] != nil {
			return fmt.Sprintf("needed more tries: %.0f%% of what was sent to them was tried again or lost, from %.0f%%", *ratio[1]*100, *ratio[0]*100)
		}
		return "needed more tries"
	}
	return "did worse"
}

// speedPair says a speed each way, down/up in Mbit/s to a tenth, a dash
// for a way not measured.
func speedPair(down, up *float64) string {
	mbit := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return strconv.FormatFloat(math.Round(*v*10)/10, 'f', -1, 64)
	}
	return mbit(down) + "/" + mbit(up)
}

// andList says a list as a sentence does: "a", "a and b", "a, b and c".
func andList(each []string) string {
	if len(each) < 2 {
		return strings.Join(each, "")
	}
	return strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1]
}

// macLike is a port named by a MAC, as a Ruckus ICX names each of its ports
// by the switch's own.
var macLike = regexp.MustCompile(`^[0-9a-fA-F]{2}([:-][0-9a-fA-F]{2}){5}$`)

// switchPort names the switch port the uplink is on, as its LLDP says:
// "Lab 2's port 2.5GigabitEthernet1/1/1", or "" where nothing is heard.
// The port by its name, as an Arista's Ethernet17; where that is a MAC, by
// its description.
func switchPort(n *lldpNeighbor) string {
	if n == nil {
		return ""
	}
	port := n.Port
	if port == "" || macLike.MatchString(port) {
		port = n.PortDescription
	}
	sw := n.System
	if sw == "" {
		sw = n.Chassis
	}
	switch {
	case sw != "" && port != "":
		return sw + "'s port " + port
	case port != "":
		return "switch port " + port
	case sw != "":
		return "its port on " + sw
	}
	return ""
}

// vlanSilent says a VLAN is silent on the uplink (0064, 0352): nothing on
// it reaches the AP from the switch, by the port the switch names, and
// what the switch says that port carries, where it says.
func vlanSilent(vlan int, n *lldpNeighbor) string {
	where := switchPort(n)
	if where == "" {
		return fmt.Sprintf("VLAN %d is silent on the uplink: the switch port may not carry it", vlan)
	}
	msg := fmt.Sprintf("VLAN %d is silent on the uplink: nothing on it reaches the AP, so %s may not carry it", vlan, where)
	if len(n.VLANs) > 0 && !slices.Contains(n.VLANs, vlan) {
		msg += fmt.Sprintf("; the switch says that port carries %s", vlanList(n.VLANs))
	}
	return msg
}

// vlanList says which VLANs: "VLAN 10", "VLANs 10 and 20", or "a VLAN"
// where none is said.
func vlanList(vs []int) string {
	switch len(vs) {
	case 0:
		return "a VLAN"
	case 1:
		return fmt.Sprintf("VLAN %d", vs[0])
	}
	each := make([]string, len(vs))
	for i, v := range vs {
		each[i] = fmt.Sprint(v)
	}
	return "VLANs " + strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1]
}

// ssidsOn names the Wi-Fi networks on a network, with the verb: "Sweet
// Spot" is, "A" and "B" are, "A", "B" and 3 more are.
func ssidsOn(ssids []string) string {
	each := make([]string, len(ssids))
	for i, s := range ssids {
		each[i] = named(s)
	}
	switch len(each) {
	case 1:
		return each[0] + " is"
	case 2, 3:
		return strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1] + " are"
	}
	return fmt.Sprintf("%s, %s and %d more are", each[0], each[1], len(each)-2)
}

// whoName is a client as a short says it (0330): the name a person gave
// it, without the MAC that follows it in who, or its MAC where it has none.
func whoName(who, mac string) string {
	if n := strings.TrimSuffix(who, " ("+mac+")"); n != "" {
		return n
	}
	return mac
}

// named is an SSID as a message says it: quoted, or a hidden name.
func named(ssid string) string {
	if ssid == "" {
		return "a hidden name"
	}
	return fmt.Sprintf("%q", ssid)
}

// seenAt is when an AP was last seen, or nil where it never was.
func seenAt(s *conditions.Seen) *time.Time {
	if s == nil {
		return nil
	}
	return &s.At
}

// ago writes a duration the way people say it: 12 minutes, 3 hours, 2 days.
func ago(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// sortedKeys is a map's keys, sorted.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// linkSpeedRE is a port's speed as the agent says it (0053): Mbit/s, then
// F for full duplex or H for half.
var linkSpeedRE = regexp.MustCompile(`^([0-9]+)([FH])$`)

// linkRate says a link's speed, given in Mbit/s.
func linkRate(mbit int) string {
	if mbit >= 1000 {
		return strconv.FormatFloat(float64(mbit)/1000, 'f', -1, 64) + " Gbit/s"
	}
	return strconv.Itoa(mbit) + " Mbit/s"
}

// mbitRate says a rate, given in Mbit/s: to a tenth of a Gbit/s from 1000.
func mbitRate(mbit float64) string {
	if mbit >= 1000 {
		return strconv.FormatFloat(math.Round(mbit/100)/10, 'f', -1, 64) + " Gbit/s"
	}
	return strconv.FormatFloat(math.Round(mbit), 'f', -1, 64) + " Mbit/s"
}

// bandName is a band as a message says it.
var bandName = radio.BandSaid

// stuckSaid is what an alert says of a client that asks for its network and
// never tries to join (0410): for how long, where it is heard asking and on
// which channel most, where it was last on and that AP's channel now, and
// what brings such a client back.
func stuckSaid(r Stuck, now time.Time) string {
	msg := fmt.Sprintf("%s has asked for %s", r.Who, named(r.SSID))
	if r.Since != nil {
		msg += " for " + ago(now.Sub(*r.Since))
	}
	msg += " and never tried to join"
	if r.Channel > 0 {
		msg += fmt.Sprintf(". It asks on channel %d of %s most", r.Channel, bandName(r.Band))
	}
	var heard []string
	for _, h := range r.Heard {
		x := fmt.Sprintf("%s (channel %d", h.AP, h.Channel)
		if h.Best != nil {
			x += fmt.Sprintf(", at best %d dBm", *h.Best)
		}
		heard = append(heard, x+fmt.Sprintf(", %d times)", h.Count))
	}
	if len(heard) > 0 {
		msg += ", heard by " + andList(heard)
	}
	if r.LastOn != "" {
		msg += ". It was last on " + r.LastOn
		if r.LastSeen != nil {
			msg += ", " + ago(now.Sub(*r.LastSeen)) + " ago"
		}
		if r.LastOnChannel > 0 && r.LastOnChannel != r.Channel {
			msg += fmt.Sprintf(", whose %s is on channel %d now", bandName(r.Band), r.LastOnChannel)
		}
	}
	return msg + ". A device that keeps to the channel it was set up on joins only an AP that serves its network on that channel, near enough: a channel kept on its rule keeps one there"
}
