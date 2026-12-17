package api

import (
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Network panels use only this subset of a current report. Never copy
// the report itself, a network's settings, or a client's credentials.
type networkDetail struct {
	ID       hierarchy.NodeID        `json:"id"`
	Name     string                  `json:"name"`
	At       *time.Time              `json:"at"`
	Networks map[string]networkLabel `json:"networks,omitempty"`
	Stopped  bool                    `json:"stopped,omitempty"`
	networkObservations
}
type networkObservations struct {
	Transports map[string]transportState `json:"transports,omitempty"`
	Radius     []radiusState             `json:"radius,omitempty"`
	DHCP       map[string]dhcpState      `json:"dhcp,omitempty"`
	IoT        *iotRadioState            `json:"iot_radio,omitempty"`
	Others     []otherNetwork            `json:"others,omitempty"`
	Leases     map[string]*networkLease  `json:"leases,omitempty"`
}
type networkLease struct {
	Address string `json:"address"`
	Server  string `json:"server,omitempty"`
}
type networkLabel struct {
	SSID      string                `json:"ssid"`
	Transport map[string]networkLeg `json:"transport,omitempty"`
}
type networkLeg struct {
	Type string `json:"type"`
	VLAN any    `json:"vlan,omitempty"`
	VNI  any    `json:"vni,omitempty"`
}

// Fold every visible AP into the profiles' tunnel indicators and steering
// modes before choosing a page of diagnostics.
func (out *networkAnswer) observe(src clientSource, name string, raw json.RawMessage, steer *steerState) (*networkDetail, error) {
	var x struct {
		networkObservations
		VXLAN *vxlanState `json:"vxlan"`
		VLAN  []vlanProbe `json:"vlan_probes"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, err
	}
	d := &networkDetail{ID: src.AP, Name: name, At: src.At, networkObservations: x.networkObservations}
	d.Leases = nil
	leaseOf := func(kind string, id int, p *probeState) {
		if p == nil || p.Lease == nil || len(d.Transports) == 0 {
			return
		}
		if d.Leases == nil {
			d.Leases = map[string]*networkLease{}
		}
		d.Leases[kind+strconv.Itoa(id)] = &networkLease{p.Lease.Address, p.Lease.Server}
	}
	for _, v := range x.VLAN {
		leaseOf("vlan", v.VLAN, v.Probe)
	}
	if x.VXLAN != nil {
		for _, t := range x.VXLAN.Tunnels {
			leaseOf("vxlan", t.VNI, t.Probe)
			path := out.Paths[t.VNI]
			if path == nil {
				path = &networkPath{From: "idle", Reach: "idle", Start: "idle", VNI: "idle", Far: "idle", Shared: []string{}}
				out.Paths[t.VNI] = path
			}
			path.offer(t)
		}
	}
	if steer != nil {
		if !steer.Running {
			out.Counts.Stopped++
			d.Stopped = true
		} else {
			for _, n := range steer.Networks {
				modes := out.Steering[n.Network]
				for _, m := range []struct {
					name string
					on   bool
				}{{"suggest", n.Suggest}, {"hold", n.Hold}, {"sticky", n.Sticky}, {"keep", n.Keep}, {"balance", n.Balance}} {
					if m.on && !slices.Contains(modes, m.name) {
						modes = append(modes, m.name)
					}
				}
				if len(modes) > 0 {
					out.Steering[n.Network] = modes
				}
			}
		}
	}
	if i := d.IoT; i != nil {
		if !i.Enabled || (i.Thread == nil || !i.Thread.Enabled) && (i.Zigbee == nil || !i.Zigbee.Enabled) {
			d.IoT = nil
		} else {
			i.Bluetooth, i.Firmware, i.Radio = nil, nil, nil
			if i.Thread != nil {
				i.Thread.NeighborList = nil
				i.Thread.REST = nil
			}
		}
	}
	seen := map[string]bool{}
	for _, n := range d.Others {
		if !seen[n.SSID] {
			out.Own[n.SSID]++
			seen[n.SSID] = true
		}
	}
	if d.Stopped || d.IoT != nil || len(d.Transports)+len(d.Radius)+len(d.DHCP)+len(d.Others) > 0 {
		out.Reports = append(out.Reports, d)
	}
	return d, nil
}

// For reported primary and fallback transports use the manager's resolved
// pairing, including failover promotion. Only the VLAN or VNI is needed.
func (s *Server) describeNetworks(c call, d *networkDetail) error {
	if len(d.Radius)+len(d.DHCP)+len(d.Transports) == 0 {
		return nil
	}
	res, err := compose.AP(c.state, s.schema, d.ID, nil)
	if err != nil {
		return err
	}
	nets, _ := res.Doc["network"].(map[string]any)
	d.Networks = map[string]networkLabel{}
	for id, entry := range nets {
		_, trans := d.Transports[id]
		_, dhcp := d.DHCP[id]
		if !trans && !dhcp && !slices.ContainsFunc(d.Radius, func(r radiusState) bool { return r.Network == id }) {
			continue
		}
		doc, _ := entry.(map[string]any)
		ssid, _ := doc["ssid"].(string)
		label := networkLabel{SSID: ssid}
		if trans {
			label.Transport = map[string]networkLeg{}
			slots, _ := doc["transport"].(map[string]any)
			for _, slot := range []string{"primary", "fallback"} {
				part, _ := slots[slot].(map[string]any)
				if kind, ok := part["type"].(string); ok {
					label.Transport[slot] = networkLeg{kind, part["vlan"], part["vni"]}
				}
			}
		}
		d.Networks[id] = label
	}
	return nil
}

// The worst measured state per leg, as in path.js. An unmeasured
// standby leg must not overwrite a known verdict.
type networkPath struct {
	From    string   `json:"from"`
	Reach   string   `json:"reach"`
	Start   string   `json:"start"`
	VNI     string   `json:"vni"`
	Far     string   `json:"far"`
	Shared  []string `json:"shared"`
	PutBack *int64   `json:"putBack"`
}

func (p *networkPath) offer(t tunnelState) {
	worse := func(old, state string) string {
		switch {
		case old == "bad" || state == "bad":
			return "bad"
		case old == "warn" || state == "warn":
			return "warn"
		case old == "ok" || state == "ok":
			return "ok"
		}
		return "idle"
	}
	var under *bool
	if t.Probe != nil {
		under = t.Probe.Underlay
		if !t.Standby {
			p.VNI = worse(p.VNI, map[string]string{"up": "ok", "down": "bad", "unverified": "warn"}[t.Probe.Verdict])
		}
	}
	if under != nil {
		if *under {
			p.Far = worse(p.Far, "ok")
		} else {
			p.Far = "bad"
		}
	}
	switch {
	case t.FromVLAN == 0:
		p.Reach = worse(p.Reach, "ok")
	case t.FromAddress == "":
		p.Reach = "bad"
	case t.FromGatewayAnswers != nil && *t.FromGatewayAnswers || under != nil && *under:
		p.Reach = worse(p.Reach, "ok")
	case t.FromGatewayAnswers != nil:
		p.Reach = worse(p.Reach, "warn")
	}
	for _, s := range t.FromShared {
		if !slices.Contains(p.Shared, s) {
			p.Shared = append(p.Shared, s)
		}
	}
	p.From = p.Reach
	if len(p.Shared) > 0 {
		p.From = worse(p.From, "warn")
	}
	if n := t.FromPutBackAgo; n != nil && (p.PutBack == nil || *n < *p.PutBack) {
		p.PutBack = n
	}
	if t.Up {
		p.Start = worse(p.Start, "ok")
	} else if !t.Standby {
		p.Start = "bad"
	}
}
