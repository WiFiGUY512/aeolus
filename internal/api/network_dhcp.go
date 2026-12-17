package api

import (
	"cmp"
	"slices"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// One row per network, across all readable current reports (0454). A
// successful AP must not conceal a neighbour that received no replies.
type dhcpNetwork struct {
	networkKey
	APs        int      `json:"aps"`
	Servers    []string `json:"servers"`
	Answered   int      `json:"answered"`
	Unanswered int      `json:"unanswered"`
	Silent     int      `json:"silent"`
	Conflicts  int      `json:"conflicts"`
}

type dhcpAP struct {
	ID   hierarchy.NodeID `json:"id"`
	Name string           `json:"name"`
	At   *time.Time       `json:"at"`
	dhcpState
}

type dhcpPage struct {
	Total  int      `json:"total"`
	Offset int      `json:"offset"`
	Next   int      `json:"next,omitempty"`
	Rows   []dhcpAP `json:"rows"`
}

type dhcpRead struct {
	nets     map[networkKey]*dhcpNetwork
	servers  map[networkKey]map[string]bool
	selected networkKey
	rows     []dhcpAP
}

// Two servers seen on different transactions can be a normal pair.
// Only competing replies to the same request are a conflict.
func competing(d dhcpState) bool {
	for _, dup := range d.Duplicates {
		for _, id := range dup.Servers {
			if id != dup.Servers[0] {
				return true
			}
		}
	}
	return false
}

func (r *dhcpRead) add(ap *networkDetail, networks map[string]hierarchy.Network) {
	for id, d := range ap.DHCP {
		ssid, _ := networks[id].Fields["ssid"].Value.(string)
		k := networkKey{id, ssid}
		if r.selected.Network != "" {
			if k == r.selected {
				r.rows = append(r.rows, dhcpAP{ap.ID, ap.Name, ap.At, d})
			}
			continue
		}
		n := r.nets[k]
		if n == nil {
			n = &dhcpNetwork{networkKey: k, Servers: []string{}}
			r.nets[k] = n
			r.servers[k] = map[string]bool{}
		}
		n.APs++
		n.Answered += d.Answered
		n.Unanswered += d.Unanswered
		if d.Unanswered > 0 && d.Answered == 0 {
			n.Silent++
		}
		if competing(d) {
			n.Conflicts++
		}
		for _, server := range d.Servers {
			if !r.servers[k][server.ID] {
				r.servers[k][server.ID] = true
				n.Servers = append(n.Servers, server.ID)
			}
		}
	}
}

func (r *dhcpRead) summary() []*dhcpNetwork {
	var out []*dhcpNetwork
	for _, n := range r.nets {
		slices.Sort(n.Servers)
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b *dhcpNetwork) int {
		return cmp.Or(cmp.Compare(a.SSID, b.SSID), cmp.Compare(a.Network, b.Network))
	})
	return out
}

func (r *dhcpRead) page(offset, limit int) dhcpPage {
	// Put affected APs on the first page even when the fleet is large.
	priority := func(d dhcpAP) int {
		if d.Unanswered > 0 && d.Answered == 0 || competing(d.dhcpState) {
			return 0
		}
		if d.Unanswered > 0 {
			return 1
		}
		return 2
	}
	slices.SortFunc(r.rows, func(a, b dhcpAP) int {
		return cmp.Or(cmp.Compare(priority(a), priority(b)), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	start, end, next := fleetBounds(len(r.rows), offset, min(60, limit))
	return dhcpPage{len(r.rows), start, next, r.rows[start:end]}
}
