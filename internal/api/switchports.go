package api

import (
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/eapi"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// What is read of the switches' ports at once (0357): the most minutes, a
// day of a hundred ports; the most hours the list looks over, and a port's
// chart; and the most points a chart has.
const (
	switchMinutesMost = 24 * 60 * 100
	switchListHours   = 24
	switchChartHours  = 168
	switchPoints      = 720
)

// switchesSeen is each switch as last read, by its address: a copy, for
// what looks at them while they are read anew.
func (s *Server) switchesSeen() map[string]switchSeen {
	s.switches.Lock()
	defer s.switches.Unlock()
	out := make(map[string]switchSeen, len(s.switches.seen))
	for addr, seen := range s.switches.seen {
		out[addr] = *seen
	}
	return out
}

// apPlug is where an AP says it is plugged in (0064, 0096): the switch, as
// its LLDP names itself to the AP, and that switch's port.
type apPlug struct {
	ap      hierarchy.NodeID
	name    string
	system  string
	chassis string
	manage  []string
	port    string
}

// apPlugs is where each of aps says it is plugged in, by its latest report:
// its uplink's switch port, and, where more than one Ethernet port is under
// its uplink, each one's.
func (s *Server) apPlugs(state *change.State, aps []hierarchy.NodeID) []apPlug {
	name := namer(state.Org.Locations)
	var out []apPlug
	for _, ap := range aps {
		st, err := s.conds.LatestState(ap)
		if err != nil || st == nil {
			continue
		}
		var rep struct {
			UplinkNeighbor *uplinkNeighbor `json:"uplink_neighbor"`
			Ports          []portState     `json:"ports"`
		}
		if json.Unmarshal(st.Report, &rep) != nil {
			continue
		}
		if n := rep.UplinkNeighbor; n != nil && n.Port != "" {
			p := apPlug{ap: ap, name: name(ap), system: n.System, port: n.Port}
			if n.ChassisKind == "" || n.ChassisKind == "mac" {
				p.chassis = n.Chassis
			}
			for _, m := range n.Management {
				p.manage = append(p.manage, m.Address)
			}
			out = append(out, p)
		}
		for _, p := range rep.Ports {
			if n := p.Neighbor; n != nil && n.Port != "" {
				out = append(out, apPlug{ap: ap, name: name(ap), system: n.System, port: n.Port})
			}
			if p.Bond == nil {
				continue
			}
			for _, m := range p.Bond.Members {
				if n := m.Neighbor; n != nil && n.Port != "" {
					out = append(out, apPlug{ap: ap, name: name(ap), system: n.System, port: n.Port})
				}
			}
		}
	}
	return out
}

// on says whether the switch an AP says it is plugged in to is sw: by the
// name it gives, its chassis MAC, or an address it is managed at.
func (p apPlug) on(sw *eapi.Switch) bool {
	if sw.Names(p.system) {
		return true
	}
	if m, ok := eapi.MAC(p.chassis); ok && m == sw.MAC {
		return true
	}
	return slices.ContainsFunc(p.manage, sw.Owns)
}

// portsThatMatter are the ports of sw that matter to Wi-Fi (0357), by port:
// one an AP is plugged in to, as the AP says, or as the switch's own LLDP
// names an AP (aps, their names by their names in small letters); the
// ports its way out leaves by; and its links to the other switches read. A
// port is the first of these it is.
func portsThatMatter(sw *eapi.Switch, others []*eapi.Switch, plugs []apPlug, aps map[string]string) map[string]alerts.SwitchPort {
	has := map[string]bool{}
	for _, p := range sw.Ports {
		has[p.Name] = true
	}
	out := map[string]alerts.SwitchPort{}
	for _, p := range plugs {
		if _, taken := out[p.port]; !taken && has[p.port] && p.on(sw) {
			out[p.port] = alerts.SwitchPort{Port: p.port, Role: alerts.PortAP, Peer: p.name}
		}
	}
	// An AP names itself to the switch by its host name, with its domain
	// or without.
	short := func(s string) string {
		s, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(s)), ".")
		return s
	}
	for _, n := range sw.Neighbors {
		if name, ok := aps[short(n.Device)]; ok && has[n.Port] {
			if _, taken := out[n.Port]; !taken {
				out[n.Port] = alerts.SwitchPort{Port: n.Port, Role: alerts.PortAP, Peer: name}
			}
		}
	}
	for _, g := range sw.GatewayPorts() {
		if _, taken := out[g]; taken || !has[g] {
			continue
		}
		peer := ""
		if n, ok := sw.On(g); ok {
			peer = n.Device
		}
		out[g] = alerts.SwitchPort{Port: g, Role: alerts.PortGateway, Peer: peer}
	}
	for _, n := range sw.Neighbors {
		if _, taken := out[n.Port]; taken || !has[n.Port] {
			continue
		}
		for _, o := range others {
			if o != sw && o.Names(n.Device) {
				out[n.Port] = alerts.SwitchPort{Port: n.Port, Role: alerts.PortSwitch, Peer: o.Hostname}
				break
			}
		}
	}
	return out
}

// switchLook is one switch as the manager has it now (0357): where it is
// set, as last read, and its ports that matter.
type switchLook struct {
	site   switchSite
	addr   string
	seen   switchSeen
	matter map[string]alerts.SwitchPort
}

// name is the name the switch gives itself, or its address where it was
// never read.
func (l switchLook) name() string {
	if l.seen.sw != nil && l.seen.sw.Hostname != "" {
		return l.seen.sw.Hostname
	}
	return l.addr
}

// switchLooks is every switch set, each once, as last read, with its ports
// that matter.
func (s *Server) switchLooks(state *change.State) []switchLook {
	seen := s.switchesSeen()
	t := state.Org.Locations
	var out []switchLook
	done := map[string]bool{}
	for _, site := range s.switchSites(state) {
		var read []*eapi.Switch
		for _, addr := range site.addrs {
			if k, ok := seen[addr]; ok && k.sw != nil {
				read = append(read, k.sw)
			}
		}
		plugs := s.apPlugs(state, site.aps)
		aps := map[string]string{}
		for _, ap := range site.aps {
			if n, ok := t.Node(ap); ok {
				aps[strings.ToLower(n.Name)] = n.Name
			}
		}
		for _, addr := range site.addrs {
			if done[addr] {
				continue
			}
			done[addr] = true
			l := switchLook{site: site, addr: addr, seen: seen[addr]}
			if l.seen.sw != nil {
				l.matter = portsThatMatter(l.seen.sw, read, plugs, aps)
			}
			out = append(out, l)
		}
	}
	return out
}

// switchesShown says which switches' alerts a caller sees below under: those
// set at under, or below it, and read for an AP the caller may view.
func switchesShown(c call, under hierarchy.NodeID) func(switchSite) bool {
	t := c.state.Org.Locations
	may := mayView(c, "")
	return func(site switchSite) bool {
		if under != "" && site.node != under && !slices.Contains(t.Ancestry(site.node), under) {
			return false
		}
		return slices.ContainsFunc(site.aps, func(ap hierarchy.NodeID) bool { return slices.Contains(may, ap) })
	}
}

// switchAlerts is what needs attention on the switches (0357), of each one
// whose site shown says may be seen: the alerts are the node's the switch
// is set at, named by the switch.
func (s *Server) switchAlerts(state *change.State, now time.Time, shown func(switchSite) bool) []alerts.Alert {
	var out []alerts.Alert
	for _, l := range s.switchLooks(state) {
		if !shown(l.site) {
			continue
		}
		in := alerts.SwitchInput{Node: l.site.node, Address: l.addr, Name: l.name(), Now: now, Err: l.seen.err, Failing: l.seen.failing}
		for _, p := range l.matter {
			in.Ports = append(in.Ports, p)
		}
		if len(in.Ports) > 0 {
			ms, err := s.conds.SwitchMinutes(l.addr, "", now.Add(-alerts.UplinkLossWindow), switchMinutesMost)
			if err != nil {
				slog.Warn("alerts: a switch's minutes not looked up", "switch", l.addr, "err", err)
			}
			in.Minutes = ms
		}
		out = append(out, alerts.ForSwitch(in)...)
	}
	return out
}

// switchPortSaid is one of a switch's ports over the hours asked for
// (0357): what a person wrote of it; its part in the APs' way out (ap,
// switch or gateway) and who is there, the AP by its ID too; its link as
// last read; its Mbit/s each way over the latest minute, and over its
// busiest; its errors, what it discarded each way, and how often it lost
// its link; and how many minutes that is of.
type switchPortSaid struct {
	Port        string           `json:"port"`
	Description string           `json:"description,omitempty"`
	Role        string           `json:"role,omitempty"`
	Peer        string           `json:"peer,omitempty"`
	AP          hierarchy.NodeID `json:"ap,omitempty"`
	Up          bool             `json:"up"`
	Speed       int              `json:"speed,omitempty"`
	Full        bool             `json:"full"`
	Rx          *float64         `json:"rx"`
	Tx          *float64         `json:"tx"`
	RxMost      *float64         `json:"rx_most"`
	TxMost      *float64         `json:"tx_most"`
	Errors      int64            `json:"errors"`
	RxDrops     int64            `json:"rx_drops"`
	TxDrops     int64            `json:"tx_drops"`
	Lost        int64            `json:"lost"`
	Minutes     int              `json:"minutes"`
}

// switchesList is the switches read for the APs the caller may view (0357),
// below one Locations node where ?under= names it, and their ports over the
// last ?hours= (1 unless set, at most 24): GET /v1/switches. Each switch
// {node, address, name, login?, login_for?, model?, at?, error?,
// failing_since?, last_read?, ports}: the node it is set at, the Library's
// login it is read with (0440), where not its site's own user and
// password, and whether that login is its site's or its own ("site",
// "switch"), when it was last asked, and why it could
// not be read, since when, and when it was last read, if in the week kept. ports are those with a link or a minute in the hours, those
// that matter first, each as switchPortSaid has it.
func (s *Server) switchesList(w http.ResponseWriter, r *http.Request, c call) error {
	hours, err := hoursOf(r, 1, switchListHours)
	if err != nil {
		return err
	}
	now := time.Now()
	name := namer(c.state.Org.Locations)
	may := map[hierarchy.NodeID]bool{}
	byName := map[string]hierarchy.NodeID{}
	for _, id := range mayView(c, hierarchy.NodeID(r.URL.Query().Get("under"))) {
		may[id] = true
		byName[name(id)] = id
	}
	out := []map[string]any{}
	for _, l := range s.switchLooks(c.state) {
		if !slices.ContainsFunc(l.site.aps, func(ap hierarchy.NodeID) bool { return may[ap] }) {
			continue
		}
		one := map[string]any{"node": l.site.node, "address": l.addr, "name": l.name(), "ports": []switchPortSaid{}}
		if how := l.site.hows[l.addr]; how.login != "" {
			one["login"], one["login_for"] = how.login, "site"
			if how.picked {
				one["login_for"] = "switch"
			}
		}
		if !l.seen.at.IsZero() {
			one["at"] = l.seen.at
		}
		if l.seen.err != "" {
			one["error"], one["failing_since"] = l.seen.err, l.seen.failing
			if !l.seen.read.IsZero() {
				one["last_read"] = l.seen.read
			}
		}
		if sw := l.seen.sw; sw != nil {
			one["model"] = sw.Model
			ms, err := s.conds.SwitchMinutes(l.addr, "", now.Add(-time.Duration(hours)*time.Hour), switchMinutesMost)
			if err != nil {
				return err
			}
			one["ports"] = switchPortsSaid(sw, l.matter, ms, byName)
		}
		out = append(out, one)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hours": hours, "switches": out})
	return nil
}

// switchPortsSaid is a switch's ports over their minutes ms, by port and
// time: those with a link now or a minute, those that matter first, in the
// order AP, way out, link to a switch, then the rest, each in the switch's
// own order. aps are the APs the caller may view, by name.
func switchPortsSaid(sw *eapi.Switch, matter map[string]alerts.SwitchPort, ms []conditions.SwitchMinute, aps map[string]hierarchy.NodeID) []switchPortSaid {
	by := map[string]*switchPortSaid{}
	changes := map[string]int64{}
	for _, m := range ms {
		p := by[m.Port]
		if p == nil {
			p = &switchPortSaid{Port: m.Port}
			by[m.Port] = p
		}
		p.Minutes++
		p.Rx, p.Tx = m.Rx, m.Tx
		for _, w := range []struct{ v, most **float64 }{{&m.Rx, &p.RxMost}, {&m.Tx, &p.TxMost}} {
			if *w.v != nil && (*w.most == nil || **w.v > **w.most) {
				v := **w.v
				*w.most = &v
			}
		}
		p.Errors += m.Errors
		p.RxDrops += m.RxDrops
		p.TxDrops += m.TxDrops
		changes[m.Port] += m.Changes
	}
	out := []switchPortSaid{}
	for _, q := range sw.Ports {
		p := by[q.Name]
		if p == nil {
			if !q.Up {
				continue
			}
			p = &switchPortSaid{Port: q.Name}
		}
		p.Description, p.Up, p.Speed, p.Full, p.Lost = q.Description, q.Up, q.Speed, q.Full, changes[q.Name]/2
		if m, ok := matter[q.Name]; ok {
			p.Role, p.Peer = m.Role, m.Peer
			if m.Role == alerts.PortAP {
				p.AP = aps[m.Peer]
			}
		} else if n, ok := sw.On(q.Name); ok {
			p.Peer = n.Device
		}
		out = append(out, *p)
	}
	rank := map[string]int{alerts.PortAP: 0, alerts.PortGateway: 1, alerts.PortSwitch: 2, "": 3}
	sort.SliceStable(out, func(a, b int) bool { return rank[out[a].Role] < rank[out[b].Role] })
	return out
}

// switchPoint is one point of a switch port's chart: the minute it starts
// at, and over the minutes it stands for, its link as last read, its
// average Mbit/s each way and its busiest minute's, its errors, what it
// discarded each way, and its changes of link.
type switchPoint struct {
	At      time.Time `json:"at"`
	Minutes int       `json:"minutes"`
	Up      bool      `json:"up"`
	Speed   *int      `json:"speed"`
	Rx      *float64  `json:"rx"`
	Tx      *float64  `json:"tx"`
	RxMost  *float64  `json:"rx_most"`
	TxMost  *float64  `json:"tx_most"`
	Errors  int64     `json:"errors"`
	RxDrops int64     `json:"rx_drops"`
	TxDrops int64     `json:"tx_drops"`
	Changes int64     `json:"changes"`
}

// switchPointsOf is a port's minutes, the oldest first, as at most most
// points, each of as many minutes, in order.
func switchPointsOf(ms []conditions.SwitchMinute, most int) []switchPoint {
	step := max((len(ms)+most-1)/max(most, 1), 1)
	out := []switchPoint{}
	for i := 0; i < len(ms); i += step {
		group := ms[i:min(i+step, len(ms))]
		last := group[len(group)-1]
		p := switchPoint{At: group[0].At, Minutes: len(group), Up: last.Up, Speed: last.Speed}
		var secs int
		var rx, tx float64
		for _, m := range group {
			if m.Rx != nil && m.Tx != nil && m.Secs > 0 {
				rx += *m.Rx * float64(m.Secs)
				tx += *m.Tx * float64(m.Secs)
				secs += m.Secs
				for _, w := range []struct{ v, most **float64 }{{&m.Rx, &p.RxMost}, {&m.Tx, &p.TxMost}} {
					if *w.most == nil || **w.v > **w.most {
						v := **w.v
						*w.most = &v
					}
				}
			}
			p.Errors += m.Errors
			p.RxDrops += m.RxDrops
			p.TxDrops += m.TxDrops
			p.Changes += m.Changes
		}
		if secs > 0 {
			r, t := math.Round(rx/float64(secs)*10)/10, math.Round(tx/float64(secs)*10)/10
			p.Rx, p.Tx = &r, &t
		}
		out = append(out, p)
	}
	return out
}

// switchPort is one switch port's chart (0357): GET /v1/switches/port, of
// ?switch=, its address as the list gives it, and ?port=, over the last
// ?hours= (24 unless set, at most 168): {switch, port, hours, points}, at
// most 720 points. For whoever may view an AP the switch is read for.
func (s *Server) switchPort(w http.ResponseWriter, r *http.Request, c call) error {
	q := r.URL.Query()
	addr, port := q.Get("switch"), q.Get("port")
	hours, err := hoursOf(r, 24, switchChartHours)
	if err != nil {
		return err
	}
	if port == "" || len(port) > 64 || addr == "" || len(addr) > 255 {
		return badRequest("switch and port: a switch's address and one of its ports, as GET /v1/switches gives them")
	}
	may := mayView(c, "")
	found := false
	for _, site := range s.switchSites(c.state) {
		if slices.Contains(site.addrs, addr) && slices.ContainsFunc(site.aps, func(ap hierarchy.NodeID) bool { return slices.Contains(may, ap) }) {
			found = true
		}
	}
	if !found {
		return errNotFound
	}
	ms, err := s.conds.SwitchMinutes(addr, port, time.Now().Add(-time.Duration(hours)*time.Hour), hours*60+64)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"switch": addr, "port": port, "hours": hours, "points": switchPointsOf(ms, switchPoints)})
	return nil
}
