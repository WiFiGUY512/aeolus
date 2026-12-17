package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

type overviewAnswer struct {
	Matching *int            `json:"matching,omitempty"`
	Noise    *floorLimits    `json:"noise,omitempty"`
	AsOf     time.Time       `json:"asOf"`
	Since    time.Time       `json:"since"`
	Until    time.Time       `json:"until"`
	Coverage clientCoverage  `json:"coverage"`
	Counts   *overviewCounts `json:"counts"`
	Air      *overviewAir    `json:"air,omitempty"`
	Rows     []*overviewRow  `json:"rows"`
	Offset   int             `json:"offset"`
	Next     int             `json:"next,omitempty"`
	Warning  string          `json:"warning,omitempty"`
}
type overviewCounts struct {
	Up          int            `json:"up"`
	Maintenance int            `json:"maintenance"`
	Held        int            `json:"held"`
	Sync        int            `json:"sync"`
	Clients     *int           `json:"clients"`
	Band        map[string]int `json:"band"`
	Weak        int            `json:"weak"`
	WeakBand    map[string]int `json:"weakBand"`
	Weakest     []weakClient   `json:"weakest"`
}
type weakClient struct {
	MAC    string           `json:"mac"`
	Host   string           `json:"host,omitempty"`
	AP     hierarchy.NodeID `json:"ap"`
	Band   string           `json:"band"`
	Signal int              `json:"signal"`
}
type overviewRow struct {
	Detail  *apDetail        `json:"detail,omitempty"`
	ID      hierarchy.NodeID `json:"id"`
	Name    string           `json:"name"`
	Model   string           `json:"model,omitempty"`
	OpenWrt string           `json:"openwrt,omitempty"`
	At      *time.Time       `json:"at,omitempty"`
	Status  string           `json:"status"`
	Tone    string           `json:"tone"`
	Clients *int             `json:"clients"`
	Uptime  *int64           `json:"uptime"`
	Radios  []overviewRadio  `json:"radios"`
	rank    int
}

func (s *Server) overviewSummary(ctx context.Context, w http.ResponseWriter, r *http.Request, c call, now time.Time) error {
	v := r.URL.Query()
	list := v.Get("of") == "aps"
	node, band, key := hierarchy.NodeID(v.Get("node")), v.Get("band"), v.Get("sort")
	if node == "" || !slices.Contains([]string{"", "2g", "5g", "6g"}, band) {
		return badRequest("set a Locations node and a valid radio band")
	}
	if key == "" {
		key = "status"
	}
	columns := "name status clients channel width power noise airtime up"
	if list {
		columns += " reported"
	}
	if !slices.Contains(strings.Fields(columns), key) || !slices.Contains([]string{"", "asc", "desc"}, v.Get("dir")) {
		return badRequest("unknown sort or direction")
	}
	if !list && v.Has("q") {
		return badRequest("use search on the AP list")
	}
	for _, param := range []string{"offset", "network", "ap", "since", "until"} {
		if v.Has(param) {
			return badRequest("use cursor, band and hours for AP summaries")
		}
	}
	offset, limit, find, err := fleetPage(r)
	if err != nil {
		return err
	}
	hours, err := hoursOf(r, 24, 8760)
	if err != nil {
		return err
	}
	aps := mayView(c, node)
	out := overviewAnswer{AsOf: now, Since: now.Add(-time.Duration(hours) * time.Hour), Until: now, Rows: []*overviewRow{}}
	unknown := func(why string) error {
		writeJSON(w, http.StatusOK, overviewAnswer{AsOf: now, Since: out.Since, Until: now, Rows: []*overviewRow{}, Coverage: clientCoverage{Total: len(aps), Failed: len(aps)}, Warning: why})
		return nil
	}
	if len(aps) > summaryAPs {
		return unknown("Too many APs. Choose a smaller location.")
	}
	o := newOverviewRead(now, band)
	if list && key != "airtime" {
		o.window.From = now.Add(-noiseMinutes * time.Minute)
	}
	p, _, err := s.currentClients(ctx, c, aps, now, nil, o)
	if ctx.Err() != nil {
		return unknown("The AP summary timed out.")
	}
	if err != nil {
		return err
	}
	o.finish(c)
	out.Coverage = p.coverage
	if list {
		out.Noise = &floorLimits{noiseThermal, noiseLoud}
	} else {
		out.Air = &o.air
	}
	counts, byAP := overviewTotals(p, band)
	var clients map[hierarchy.NodeID]int
	if list {
		counts.Weakest = nil
		clients = map[hierarchy.NodeID]int{}
		for _, cl := range p.clients {
			clients[cl.AP]++
		}
	}
	out.Counts = counts
	for _, src := range p.coverage.Sources {
		if ctx.Err() != nil {
			return unknown("The AP summary timed out.")
		}
		row, err := s.overviewAP(c, o, src, p.reports[src.AP], counts, byAP[src.AP])
		if err != nil {
			return err
		}
		if list {
			if find != "" && !matchesAP(c, row, find) {
				continue
			}
			if rep := p.reports[src.AP]; rep != nil && (len(rep.Radios) > 0 || len(rep.Clients) > 0 || clients[src.AP] > 0) {
				total := clients[src.AP]
				row.Clients = &total
			}
		}
		out.Rows = append(out.Rows, row)
	}
	slices.SortFunc(out.Rows, overviewOrder(key, v.Get("dir") == "desc"))
	matching := len(out.Rows)
	offset, end, next := fleetBounds(matching, offset, limit)
	out.Next = next
	out.Offset, out.Rows = offset, out.Rows[offset:end]
	if list {
		out.Matching = &matching
		for _, row := range out.Rows {
			if ctx.Err() != nil {
				return unknown("The AP summary timed out.")
			}
			if raw := o.raw[row.ID]; raw != nil {
				row.Detail = apDetails(c, row.ID, band, raw, p.reports[row.ID].Radios)
			}
		}
	}
	data, err := json.Marshal(out)
	if ctx.Err() != nil {
		return unknown("The AP summary timed out.")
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

// The band belongs to the table and airtime. The service card always
// counts every band. Classic needs only the four weakest clients.
func overviewTotals(p *presence, band string) (*overviewCounts, map[hierarchy.NodeID]int) {
	n := &overviewCounts{Band: map[string]int{}, WeakBand: map[string]int{}, Weakest: []weakClient{}}
	byAP := map[hierarchy.NodeID]int{}
	if p.coverage.Heard > 0 || p.coverage.Total == 0 {
		total := len(p.clients)
		n.Clients = &total
	}
	for mac, cl := range p.clients {
		n.Band[cl.Band]++
		if cl.Band == band {
			byAP[cl.AP]++
		}
		if cl.Signal == nil || *cl.Signal > -80 {
			continue
		}
		n.Weak++
		n.WeakBand[cl.Band]++
		n.Weakest = append(n.Weakest, weakClient{mac, cl.Host, cl.AP, cl.Band, *cl.Signal})
		slices.SortFunc(n.Weakest, func(a, b weakClient) int { return cmp.Or(cmp.Compare(a.Signal, b.Signal), cmp.Compare(a.MAC, b.MAC)) })
		if len(n.Weakest) > 4 {
			n.Weakest = n.Weakest[:4]
		}
	}
	return n, byAP
}

// Rank matches the Overview table. Check held status against the
// report we already read, without calling LatestState for every AP.
// No config, rule text, or agent document goes into the answer.
func (s *Server) overviewAP(c call, o *overviewRead, src clientSource, rep *clientReport, n *overviewCounts, clients int) (*overviewRow, error) {
	id := src.AP
	node, _ := c.state.Org.Locations.Node(id)
	row := &overviewRow{ID: id, Name: node.Name, At: src.At, Model: cmp.Or(c.state.Model(id), c.state.Board(id))}
	now, seen := o.window.Until, o.seen[id]
	_, down := o.down[id]
	set := func(rank int, word, tone string) { row.rank, row.Status, row.Tone = rank, word, tone }
	if src.Why == "offline" || seen == nil || down && !seen.At.After(o.down[id]) {
		if _, rest := maintenanceOf(c.state, id, now); rest {
			n.Maintenance++
			set(3, "Maintenance", "idle")
		} else if seen == nil {
			set(0, "Never seen", "idle")
		} else if down {
			set(0, "Down", "bad")
		} else {
			set(0, "Not heard from", "bad")
		}
		return row, nil
	}
	n.Up++
	if rep == nil {
		switch src.Why {
		case "reports":
			set(2, "Reports stopped", "warn")
		case "no report":
			set(4, "No report yet", "idle")
		default:
			set(4, "Not read", "idle")
		}
		return row, nil
	}
	row.OpenWrt, row.Uptime, row.Radios = rep.OpenWrt, rep.Uptime, o.radios(id, rep)
	if len(row.Radios) > 0 {
		row.Clients = &clients
	}
	res, err := compose.AP(c.state, s.schema, id, s.reveal)
	if err != nil {
		return nil, err
	}
	if res.Unassigned {
		set(4, "New", "idle")
		return row, nil
	}
	if len(withReported(res, o.raw[id]).Problems) > 0 {
		n.Held++
		set(1, "Held", "bad")
		return row, nil
	}
	version, _ := s.log.Version(id)
	sync := seen.Running != nil && *seen.Running == version
	if sync {
		n.Sync++
	}
	switch {
	case rep.WirelessMissing:
		set(2, "Radios unseen", "warn")
	case seen.Running == nil:
		set(2, "No config yet", "warn")
	case !sync:
		set(2, "Out of sync", "warn")
	default:
		set(5, "In sync", "ok")
		if a := rep.Agent; a != nil {
			if want, _, ok := s.agentFor(c.state, id); ok && a.Hash != want.Hash {
				set(2, "Agent updating", "warn")
				if u := a.Update; u != nil && u.Hash == want.Hash {
					switch u.State {
					case "failed":
						set(2, "Agent update failed", "warn")
					case "rolled-back":
						set(2, "Agent rolled back", "warn")
					}
				}
			}
		}
	}
	return row, nil
}

func (r *overviewRow) number(key string) (float64, bool) {
	if key == "reported" && r.At != nil {
		return float64(r.At.UnixMilli()), true
	}
	if key == "clients" && r.Clients != nil {
		return float64(*r.Clients), true
	}
	if key == "up" && r.Uptime != nil {
		return float64(*r.Uptime), true
	}
	if len(r.Radios) > 0 {
		x := r.Radios[0]
		switch key {
		case "channel":
			return float64(x.Channel), x.Channel != 0
		case "width":
			return float64(x.Width), x.Width != 0
		case "power":
			if x.Power != nil {
				return float64(*x.Power), true
			}
		case "noise":
			if x.Floor != nil && !x.Floor.Unmeasured {
				return float64(x.Floor.DBm), true
			}
		case "airtime":
			if x.Air != nil {
				return *x.Air.Busy, true
			}
		}
	}
	return 0, false
}

// Unknown sorts last in either direction. Name and then AP id break
// ties independently of the order reports arrived.
func overviewOrder(key string, desc bool) func(a, b *overviewRow) int {
	return func(a, b *overviewRow) int {
		name := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		var order int
		switch key {
		case "name":
			order = name
		case "status":
			order = cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.Status, b.Status))
		default:
			x, ok := a.number(key)
			y, other := b.number(key)
			if ok != other {
				if ok {
					return -1
				}
				return 1
			}
			order = cmp.Compare(x, y)
		}
		if desc {
			order = -order
		}
		if order != 0 {
			return order
		}
		x, y := -1, -1
		if a.Clients != nil {
			x = *a.Clients
		}
		if b.Clients != nil {
			y = *b.Clients
		}
		return cmp.Or(cmp.Compare(y, x), name, cmp.Compare(a.ID, b.ID))
	}
}
