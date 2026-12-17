package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A network ID can resolve to different SSIDs below the Org. Keep them
// separate, as well as two different networks that happen to share a name.
type networkKey struct {
	Network string `json:"network"`
	SSID    string `json:"ssid"`
}
type networkRow struct {
	networkKey
	Configured int            `json:"configured"`
	Active     *int           `json:"active"`
	Clients    *int           `json:"clients"`
	Band       map[string]int `json:"band"`
}
type networkCounts struct {
	Networks int  `json:"networks"`
	Clients  *int `json:"clients"`
	Matching int  `json:"matching"`
	Stopped  int  `json:"stopped"`
	Details  int  `json:"details"`
}
type networkAnswer struct {
	AsOf     time.Time      `json:"asOf"`
	Since    time.Time      `json:"since"`
	Until    time.Time      `json:"until"`
	Coverage clientCoverage `json:"coverage"`
	Counts   *networkCounts `json:"counts"`
	Rows     []*networkRow  `json:"rows"`
	Offset   int            `json:"offset"`
	Next     int            `json:"next,omitempty"`
	DHCP     []*dhcpNetwork `json:"dhcp,omitempty"`
	// Live checks on individual APs page independently of the SSID list.
	Reports      []*networkDetail     `json:"reports"`
	DetailOffset int                  `json:"detailOffset"`
	DetailNext   int                  `json:"detailNext,omitempty"`
	Paths        map[int]*networkPath `json:"paths,omitempty"`
	Steering     map[string][]string  `json:"steering,omitempty"`
	Own          map[string]int       `json:"own,omitempty"`
	Warning      string               `json:"warning,omitempty"`
}

func (s *Server) networkSummary(ctx context.Context, w http.ResponseWriter, r *http.Request, c call, now time.Time) error {
	v := r.URL.Query()
	node, key := hierarchy.NodeID(v.Get("node")), v.Get("sort")
	if node == "" || !slices.Contains([]string{"", "ssid", "clients", "configured", "active"}, key) || !slices.Contains([]string{"", "asc", "desc"}, v.Get("dir")) {
		return badRequest("set a Locations node and a valid network order")
	}
	for _, param := range []string{"offset", "network", "ap", "since", "until", "band"} {
		if v.Has(param) {
			return badRequest("use cursor, q and hours for Networks")
		}
	}
	offset, limit, find, err := fleetPage(r)
	if err != nil {
		return err
	}
	detail := 0
	if v.Has("detail") {
		detail, err = strconv.Atoi(v.Get("detail"))
		if err != nil || detail < 0 {
			return badRequest("invalid detail cursor")
		}
	}
	hours, err := hoursOf(r, 24, 720)
	if err != nil {
		return err
	}
	dhcp := dhcpRead{nets: map[networkKey]*dhcpNetwork{}, servers: map[networkKey]map[string]bool{}, rows: []dhcpAP{}}
	if v.Has("dhcpNetwork") || v.Has("dhcpSSID") {
		dhcp.selected = networkKey{v.Get("dhcpNetwork"), v.Get("dhcpSSID")}
		if !networkIDRE.MatchString(dhcp.selected.Network) || !v.Has("dhcpSSID") || len(dhcp.selected.SSID) > 32 {
			return badRequest("choose a DHCP network ID and SSID")
		}
	}
	aps := mayView(c, node)
	out := networkAnswer{AsOf: now, Since: now.Add(-time.Duration(hours) * time.Hour), Until: now, Rows: []*networkRow{}, Reports: []*networkDetail{},
		Paths: map[int]*networkPath{}, Steering: map[string][]string{}, Own: map[string]int{}}
	unknown := func(why string) error {
		writeJSON(w, http.StatusOK, networkAnswer{AsOf: now, Since: out.Since, Until: now, Rows: []*networkRow{}, Reports: []*networkDetail{}, Coverage: clientCoverage{Total: len(aps), Failed: len(aps)}, Warning: why})
		return nil
	}
	if len(aps) > summaryAPs {
		return unknown("Too many APs. Choose a smaller location.")
	}
	const timed = "The network summary timed out."
	// No radio history or client book on this view.
	o := newOverviewRead(now, "")
	p, _, err := s.currentClients(ctx, c, aps, now, nil, o)
	if ctx.Err() != nil {
		return unknown(timed)
	}
	if err != nil {
		return err
	}
	out.Coverage = p.coverage
	out.Counts = &networkCounts{}
	if p.coverage.Heard > 0 || len(aps) == 0 {
		total := len(p.clients)
		out.Counts.Clients = &total
	}
	nets := map[networkKey]*networkRow{}
	add := func(k networkKey) *networkRow {
		if nets[k] == nil {
			row := &networkRow{networkKey: k}
			if out.Counts.Clients != nil {
				row.Active, row.Clients = new(int), new(int)
				row.Band = map[string]int{}
			}
			nets[k] = row
		}
		return nets[k]
	}
	type sighting struct {
		key networkKey
		ap  hierarchy.NodeID
	}
	active := map[sighting]bool{}
	for _, cl := range p.clients {
		k := networkKey{cl.Network, cl.SSID}
		row := add(k)
		(*row.Clients)++
		row.Band[cl.Band]++
		seen := sighting{k, cl.AP}
		if !active[seen] {
			active[seen] = true
			(*row.Active)++
		}
	}
	name := namer(c.state.Org.Locations)
	for _, src := range p.coverage.Sources {
		if ctx.Err() != nil {
			return unknown(timed)
		}
		cfg, err := c.state.ResolveAP(src.AP)
		if err != nil {
			return err
		}
		for id, net := range cfg.Networks {
			if ssid, ok := net.Fields["ssid"].Value.(string); ok && ssid != "" {
				add(networkKey{id, ssid}).Configured++
			}
		}
		if raw := o.raw[src.AP]; raw != nil {
			d, err := out.observe(src, name(src.AP), raw, p.reports[src.AP].Steer)
			if err != nil {
				return err
			}
			dhcp.add(d, cfg.Networks)
		}
	}
	if dhcp.selected.Network != "" {
		return writeNetworkAnswer(ctx, w, dhcp.page(offset, limit), unknown)
	}
	out.DHCP = dhcp.summary()
	out.Counts.Networks = len(nets)
	for k, row := range nets {
		if find == "" || strings.Contains(strings.ToLower(k.SSID), find) || strings.Contains(strings.ToLower(k.Network), find) {
			out.Rows = append(out.Rows, row)
		}
	}
	out.Counts.Matching = len(out.Rows)
	slices.SortFunc(out.Rows, func(a, b *networkRow) int {
		byName := cmp.Compare(strings.ToLower(a.SSID), strings.ToLower(b.SSID))
		order := byName
		switch key {
		case "clients":
			if a.Clients != nil {
				order = cmp.Compare(*a.Clients, *b.Clients)
			}
		case "configured":
			order = cmp.Compare(a.Configured, b.Configured)
		case "active":
			if a.Active != nil {
				order = cmp.Compare(*a.Active, *b.Active)
			}
		}
		if v.Get("dir") == "desc" {
			order = -order
		}
		return cmp.Or(order, byName, cmp.Compare(a.Network, b.Network), cmp.Compare(a.SSID, b.SSID))
	})
	start, end, next := fleetBounds(len(out.Rows), offset, limit)
	out.Rows, out.Offset, out.Next = out.Rows[start:end], start, next
	slices.SortFunc(out.Reports, func(a, b *networkDetail) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	out.Counts.Details = len(out.Reports)
	start, end, next = fleetBounds(len(out.Reports), detail, min(60, limit))
	out.Reports, out.DetailOffset, out.DetailNext = out.Reports[start:end], start, next
	// A partial page must never look like all the APs hosting an SSID.
	memberships := out.Own
	out.Own = map[string]int{}
	for _, d := range out.Reports {
		if ctx.Err() != nil {
			return unknown(timed)
		}
		for _, own := range d.Others {
			out.Own[own.SSID] = memberships[own.SSID]
		}
		if err := s.describeNetworks(c, d); err != nil {
			return err
		}
	}
	return writeNetworkAnswer(ctx, w, out, unknown)
}

func writeNetworkAnswer(ctx context.Context, w http.ResponseWriter, out any, unknown func(string) error) error {
	data, err := json.Marshal(out)
	if ctx.Err() != nil {
		return unknown("The network summary timed out.")
	}
	if err != nil {
		return err
	}
	if len(data) > 2<<20 {
		return unknown("The summary is too large. Choose a smaller location.")
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(data)
	return err
}
