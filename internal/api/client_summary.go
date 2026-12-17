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

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/dnslog"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The window measures attempts to join. Presence is always as of now.
type clientQuery struct {
	node, ap                  hierarchy.NodeID
	band, network, find, sort string
	desc                      bool
	offset, limit             int
	since, until              time.Time
}

func summaryQuery(r *http.Request, now time.Time) (clientQuery, error) {
	v := r.URL.Query()
	q := clientQuery{
		node: hierarchy.NodeID(v.Get("node")), ap: hierarchy.NodeID(v.Get("ap")),
		band: v.Get("band"), network: v.Get("network"),
		sort: v.Get("sort"), desc: v.Get("dir") == "desc",
	}
	if v.Get("of") != "clients" || q.node == "" {
		return q, badRequest("set of=clients and a Locations node")
	}
	if !slices.Contains([]string{"", "all", "2g", "5g", "6g"}, q.band) {
		return q, badRequest("unknown band")
	}
	if q.sort == "" {
		q.sort = "signal"
	}
	columns := strings.Fields("client ap ssid band channel width signal rate steering mcs streams wifi features retries address connected data dhcp joins first idle asks")
	if !slices.Contains(columns, q.sort) || !slices.Contains([]string{"", "asc", "desc"}, v.Get("dir")) {
		return q, badRequest("unknown sort or direction")
	}
	var err error
	_, q.offset, q.find, err = pageOf(r)
	if err != nil {
		return q, err
	}
	if v.Has("cursor") {
		q.offset, err = strconv.Atoi(v.Get("cursor"))
		if err != nil || q.offset < 0 || v.Has("offset") {
			return q, badRequest("invalid cursor")
		}
	}
	q.limit, err = intParam(r, "limit", 200, 200)
	if err != nil {
		return q, err
	}
	if v.Has("since") || v.Has("until") {
		q.since, err = time.Parse(time.RFC3339Nano, v.Get("since"))
		if err == nil {
			q.until, err = time.Parse(time.RFC3339Nano, v.Get("until"))
		}
		if err != nil || v.Has("hours") || !q.until.After(q.since) || q.until.Sub(q.since) > 720*time.Hour || q.until.After(now) {
			return q, badRequest("use hours or a past since and until in RFC3339, at most 720 hours apart")
		}
	} else {
		hours, err := hoursOf(r, 24, 720)
		if err != nil {
			return q, err
		}
		q.since, q.until = now.Add(-time.Duration(hours)*time.Hour), now
	}
	return q, nil
}

type clientCounts struct {
	Total    int            `json:"total"`
	Matching int            `json:"matching"`
	Band     map[string]int `json:"band"`
	Network  map[string]int `json:"network"`
	Health   map[string]int `json:"health"`
}
type clientAnswer struct {
	AsOf     time.Time      `json:"asOf"`
	Since    time.Time      `json:"since"`
	Until    time.Time      `json:"until"`
	Coverage clientCoverage `json:"coverage"`
	Counts   *clientCounts  `json:"counts"`
	Rows     []*clientRow   `json:"rows"`
	Offset   int            `json:"offset"`
	Next     int            `json:"next,omitempty"`
	Warning  string         `json:"warning,omitempty"`
}
type clientRow struct {
	*currentClient
	// Do not forward raw DHCP fingerprints from the embedded report.
	// Only the resulting identification is displayed.
	VendorClass string           `json:"vendor_class,omitempty"`
	Params      string           `json:"params,omitempty"`
	Health      string           `json:"health"`
	Channel     int              `json:"channel,omitempty"`
	Width       int              `json:"width,omitempty"`
	First       *time.Time       `json:"first_seen,omitempty"`
	Recent      joinsRecent      `json:"recent"`
	Asks        *dnslog.Asked    `json:"asks,omitempty"`
	Steering    *clientSteering  `json:"steering,omitempty"`
	BlockAt     hierarchy.NodeID `json:"block_at,omitempty"`
	Blocked     bool             `json:"blocked,omitempty"`
	Enterprise  bool             `json:"enterprise,omitempty"`
	text        string
	number      float64
}

const summaryTimeout = 4 * time.Second

func (s *Server) summary(w http.ResponseWriter, r *http.Request, c call) error {
	ctx, cancel := context.WithTimeout(r.Context(), summaryTimeout)
	defer cancel()
	now := time.Now().UTC()
	switch r.URL.Query().Get("of") {
	case "overview", "aps":
		return s.overviewSummary(ctx, w, r, c, now)
	case "networks":
		return s.networkSummary(ctx, w, r, c, now)
	}
	q, err := summaryQuery(r, now)
	if err != nil {
		return err
	}
	aps := mayView(c, q.node)
	// No visible descendants and an inaccessible or unknown node give the
	// same empty scope. Never count first and redact later.
	out := clientAnswer{AsOf: now, Since: q.since, Until: q.until, Rows: []*clientRow{}}
	unknown := func(reason string) error {
		writeJSON(w, http.StatusOK, clientAnswer{AsOf: now, Since: q.since, Until: q.until, Rows: []*clientRow{}, Coverage: clientCoverage{Total: len(aps), Failed: len(aps)}, Warning: reason})
		return nil
	}
	if len(aps) > summaryAPs {
		return unknown("Too many APs. Choose a smaller location.")
	}
	p, book, err := s.currentClients(ctx, c, aps, now, &q, nil)
	if ctx.Err() != nil {
		return unknown("The client read timed out.")
	}
	if err != nil {
		return err
	}
	out.Coverage = p.coverage
	if p.coverage.Heard > 0 || len(aps) == 0 {
		out.Counts = &clientCounts{Total: len(p.clients), Band: map[string]int{}, Network: map[string]int{}, Health: map[string]int{}}
		s.pageClients(ctx, c, q, p, book, &out)
	}
	if ctx.Err() != nil {
		return unknown("The client read timed out.")
	}
	data, err := json.Marshal(out)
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

func (s *Server) pageClients(ctx context.Context, c call, q clientQuery, p *presence, book map[string]conditions.ClientDetails, out *clientAnswer) {
	names := namer(c.state.Org.Locations)
	bars := barsBy(c.state)
	asks, missing := s.summaryLookups(ctx, c, p)
	if missing {
		out.Warning = "Some DNS lookups are unavailable. Domain search and sorting may be incomplete."
	}
	var matched []*clientRow
	for mac, cl := range p.clients {
		if ctx.Err() != nil {
			return
		}
		// Current observations only. A signal sample is not a minutes-based
		// diagnosis from the separate Client Health page (0368).
		health := "reported"
		switch {
		case cl.DHCP == "none":
			health = "no-address"
		case cl.Signal == nil:
			health = "unknown"
		case *cl.Signal <= bars(cl.AP).Weak:
			health = "weak"
		}
		out.Counts.Band[cl.Band]++
		out.Counts.Network[cl.SSID]++
		out.Counts.Health[health]++
		if (q.band != "" && q.band != "all" && q.band != cl.Band) ||
			(q.network != "" && q.network != cl.SSID) || (q.ap != "" && q.ap != cl.AP) {
			continue
		}
		d := book[mac]
		if out.AsOf.Sub(d.LastSeen) > clientHostsFor {
			d.Host = ""
		}
		if cl.Host == "" {
			cl.Host = d.Host
		}
		row := &clientRow{
			currentClient: cl, Health: health,
			Recent: joinsRecent{Attempts: d.Attempts, Failed: d.Failed}, Asks: asks[mac],
		}
		if !d.FirstSeen.IsZero() {
			row.First = &d.FirstSeen
		}
		if q.find != "" && !row.matches(q.find, d.Name) {
			continue
		}
		rep := p.reports[cl.AP]
		for _, radio := range rep.Radios {
			if radio.Band == cl.Band && radio.Channel != 0 && (radio.Up == nil || *radio.Up) {
				if row.Channel != 0 {
					row.Channel, row.Width = 0, 0
					break
				}
				row.Channel, row.Width = radio.Channel, radio.Width
			}
		}
		if q.sort == "steering" {
			row.Steering = clientSteer(c, cl, rep, out.AsOf, p)
		}
		row.key(q.sort, cmp.Or(d.Name, cl.Host, cl.MAC), names(cl.AP), out.AsOf)
		matched = append(matched, row)
	}
	slices.SortFunc(matched, func(a, b *clientRow) int {
		n := cmp.Or(cmp.Compare(a.text, b.text), cmp.Compare(a.number, b.number))
		if q.desc {
			n = -n
		}
		return cmp.Or(n, cmp.Compare(a.MAC, b.MAC))
	})
	out.Counts.Matching = len(matched)
	out.Offset = min(q.offset, len(matched))
	end := min(out.Offset+q.limit, len(matched))
	if end < len(matched) {
		out.Next = end
	}
	// Only the page needs a network's origin for the Block action. Never
	// return its key, blocked list or the rest of an AP's configuration.
	configs := map[hierarchy.NodeID]hierarchy.APConfig{}
	for _, row := range matched[out.Offset:end] {
		if ctx.Err() != nil {
			return
		}
		if q.sort != "steering" {
			row.Steering = clientSteer(c, row.currentClient, p.reports[row.AP], out.AsOf, p)
		}
		if row.Network != "" {
			cfg, ok := configs[row.AP]
			if !ok {
				var err error
				cfg, err = c.state.ResolveAP(row.AP)
				if err != nil {
					out.Warning = "Some network actions are unavailable."
				}
				configs[row.AP] = cfg
			}
			if net, ok := cfg.Networks[row.Network]; ok {
				f := net.Fields["blocked"]
				node := cmp.Or(f.From, net.From)
				if may(c, change.Services, c.state.Org.Services, node, access.Clients) {
					row.BlockAt = node
					row.Blocked = slices.ContainsFunc(asList(f.Value), func(m string) bool { return strings.EqualFold(m, row.MAC) })
				}
				security, _ := net.Fields["security"].Value.(string)
				row.Enterprise = strings.HasSuffix(security, "-enterprise")
			}
		}
		out.Rows = append(out.Rows, row)
	}
}

func (r *clientRow) matches(q, name string) bool {
	for _, v := range []string{name, r.Host, r.MAC, r.Address, r.SSID, r.Maker, r.Kind, r.OS, r.User} {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	if r.Asks != nil {
		for _, v := range r.Asks.Places {
			if strings.Contains(strings.ToLower(v.Domain), q) {
				return true
			}
		}
	}
	return false
}

// Match the list's 22 columns. Compute keys once before the sort, with
// MAC ascending as the tie breaker even when a column is reversed.
func (r *clientRow) key(column, name, ap string, now time.Time) {
	switch column {
	case "client":
		r.text = strings.ToLower(name)
	case "ap":
		r.text = strings.ToLower(ap)
	case "ssid":
		r.text = r.SSID
	case "band":
		r.text = r.Band
	case "channel":
		r.number = float64(r.Channel)
	case "width":
		r.number = float64(r.Width)
	case "signal":
		r.number = 1
		if r.Signal != nil {
			r.number = float64(*r.Signal)
		}
	case "rate":
		if r.TxRate != nil {
			r.number = *r.TxRate
		}
	case "steering":
		if s := r.Steering; s != nil {
			if s.Rule != nil {
				r.number += 4
			}
			if s.Now != nil {
				r.number += 2
			}
			if s.Last != nil {
				r.number++
			}
		}
	case "mcs":
		r.number = -1
		if r.TxMCS != nil {
			r.number = float64(*r.TxMCS)
		}
	case "streams":
		if r.TxNSS != nil {
			r.number = float64(*r.TxNSS)
		}
	case "wifi":
		r.number = float64(slices.Index([]string{"", "n", "ac", "ax", "be"}, r.Gen))
	case "features":
		for _, v := range []*bool{r.K, r.V, r.W, r.R} {
			r.number *= 2
			if v != nil && *v {
				r.number++
			}
		}
	case "retries":
		r.number = -1
		if r.TxRetries != nil {
			r.number = float64(*r.TxRetries) / max(1, float64(r.TxPackets)+float64(r.TxFailed))
		}
	case "address":
		for _, v := range strings.Split(r.Address, ".") {
			n, _ := strconv.Atoi(v)
			r.number = r.number*256 + float64(n)
		}
	case "connected":
		r.number = -1
		if !r.Arrived {
			r.number = float64(r.Connected) + max(0, now.Sub(r.At).Seconds())
		}
	case "data":
		r.number = float64(r.TxBytes) + float64(r.RxBytes)
	case "dhcp":
		r.text = r.DHCP
	case "joins":
		r.number = float64(r.Recent.Attempts)
	case "first":
		if r.First != nil {
			r.number = float64(r.First.UnixMilli())
		}
	case "idle":
		r.number = float64(r.InactiveMS)
		if r.Arrived {
			r.number = -1
		}
	case "asks":
		r.text = "\uffff"
		if r.Asks != nil && len(r.Asks.Places) > 0 {
			r.text = r.Asks.Places[0].Domain
		}
	}
}

type clientSteering struct {
	Rule map[string]any `json:"rule,omitempty"`
	Now  *steerClient   `json:"now,omitempty"`
	Last *steerEvent    `json:"last,omitempty"`
	Net  *steerNetwork  `json:"net,omitempty"`
}

func clientSteer(c call, r *currentClient, rep *clientReport, now time.Time, p *presence) *clientSteering {
	var s clientSteering
	for _, field := range []string{"alone", "nearest", "bands", "aps"} {
		v, ok := c.state.Org.Locations.Resolve(r.AP, hierarchy.Path("homes."+r.MAC+"."+field))
		if !ok {
			continue
		}
		if field == "aps" {
			ids := slices.DeleteFunc(asList(v.Value), func(id string) bool { return !p.visible[hierarchy.NodeID(id)] })
			if len(ids) == 0 {
				continue
			}
			if s.Rule == nil {
				s.Rule = map[string]any{}
			}
			s.Rule["here"] = slices.Contains(ids, string(r.AP))
			s.Rule[field] = ids
		} else {
			if s.Rule == nil {
				s.Rule = map[string]any{}
			}
			s.Rule[field] = v.Value
		}
	}
	if st := rep.Steer; st != nil {
		for _, cl := range st.Clients {
			if cl.MAC == r.MAC {
				s.Now = &cl
				break
			}
		}
		for _, e := range st.Events {
			if e.MAC == r.MAC && e.At >= now.Unix()-1800 {
				e.Elsewhere = nil
				s.Last = &e
			}
		}
		for _, n := range st.Networks {
			if n.Network == r.Network {
				n.Counts = nil
				s.Net = &n
				break
			}
		}
	}
	if s.Rule == nil && s.Now == nil && s.Last == nil && s.Net == nil {
		return nil
	}
	return &s
}

// Keep the original 24-hour DNS column and domain search (0154). Share
// one log per source, with one deadline for all optional enrichment.
func (s *Server) summaryLookups(ctx context.Context, c call, p *presence) (map[string]*dnslog.Asked, bool) {
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	t := c.state.Org.Locations
	byAP := map[hierarchy.NodeID]*topKept{}
	logs := map[[2]string]*topKept{}
	missing := false
	for ap := range p.reports {
		base, ok := t.Resolve(ap, "system.dns_log.url")
		if !ok {
			continue
		}
		sealed, ok := t.Resolve(ap, "system.dns_log.token")
		if !ok || !together(base, sealed) {
			continue
		}
		u, _ := base.Value.(string)
		plain, err := s.reveal("system.dns_log.token", sealed.Value)
		token, _ := plain.(string)
		if err != nil || u == "" || token == "" {
			missing = true
			continue
		}
		key := [2]string{u, token}
		if logs[key] == nil {
			if ctx.Err() != nil {
				missing = true
				break
			}
			logs[key] = topOf(ctx, u, token, 24)
		}
		if logs[key].err != "" {
			missing = true
			continue
		}
		byAP[ap] = logs[key]
	}
	asks := map[string]*dnslog.Asked{}
	for mac, cl := range p.clients {
		if k := byAP[cl.AP]; k != nil && cl.Address != "" {
			if a, ok := k.by[cl.Address]; ok {
				asks[mac] = &a
			}
		}
	}
	return asks, missing
}
