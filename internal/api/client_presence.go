package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The on-now projection shared by the Org's Wi-Fi lists and Overview.
type clientReport struct {
	Uptime          *int64          `json:"uptime"`
	OpenWrt         string          `json:"openwrt"`
	ScanRadio       *scanRadioState `json:"scan_radio"`
	WirelessMissing bool            `json:"wireless_missing"`
	Agent           *agentState     `json:"agent"`
	Clients         []wifiClient    `json:"clients"`
	Radios          []radioState    `json:"radios"`
	Steer           *steerState     `json:"steer"`
}

type clientSource struct {
	AP    hierarchy.NodeID `json:"ap"`
	At    *time.Time       `json:"at,omitempty"`
	Why   string           `json:"why,omitempty"`
	Since *time.Time       `json:"since,omitempty"`
}

type clientCoverage struct {
	Total   int            `json:"total"`
	Heard   int            `json:"heard"`
	Unheard int            `json:"unheard"`
	Failed  int            `json:"failed"`
	Sources []clientSource `json:"sources"`
}

type presence struct {
	coverage clientCoverage
	visible  map[hierarchy.NodeID]bool
	reports  map[hierarchy.NodeID]*clientReport
	clients  map[string]*currentClient
}

type currentClient struct {
	wifiClient
	AP             hierarchy.NodeID `json:"ap"`
	At             time.Time        `json:"at"`
	Arrived        bool             `json:"arrived,omitempty"`
	active, joined time.Time
}

// A report may still name a client minutes after it roamed. Of competing
// sightings take the latest activity, then the latest join (0185).
func (p *presence) offer(c *currentClient) {
	old := p.clients[c.MAC]
	if old == nil || c.active.After(old.active) || c.active.Equal(old.active) && (c.joined.After(old.joined) || c.joined.Equal(old.joined) && c.AP < old.AP) {
		p.clients[c.MAC] = c
	}
}

// Keep identity across a roam. An address, VLAN or login does not follow
// someone onto a different network. The minute does not say a lifetime
// byte count, MCS or connection duration (0251, 0252).
func arrivalClient(w wifiClient, m *conditions.ClientMinute) wifiClient {
	if w.SSID != m.SSID {
		w.Network, w.Address, w.DHCP, w.User, w.VLAN = "", "", "", "", nil
	}
	w.MAC, w.SSID, w.Band = m.MAC, m.SSID, m.Band
	w.Signal, w.SignalAvg, w.TxRate, w.RxRate = m.Signal, m.Signal, m.TxRate, m.RxRate
	w.TxMCS, w.RxMCS, w.TxNSS, w.RxNSS = nil, nil, nil, nil
	w.TxPackets, w.RxPackets, w.TxRetries, w.TxFailed = m.TxPackets, m.RxPackets, &m.TxRetries, m.TxFailed
	w.TxBytes, w.RxBytes, w.Connected, w.InactiveMS = 0, 0, 0, 0
	return w
}

const (
	summaryAPs     = 10000
	summaryReports = 64 << 20
	summaryClients = 100000
)

// Only the Clients list asks for the book and join history. Overview
// takes radio samples and contact information instead.
func (s *Server) currentClients(ctx context.Context, c call, aps []hierarchy.NodeID, now time.Time, query *clientQuery, overview *overviewRead) (*presence, map[string]conditions.ClientDetails, error) {
	var since, until time.Time
	var radios *conditions.RadioWindow
	if query != nil {
		since, until = query.since, query.until
	}
	if overview != nil {
		radios = &overview.window
	}
	p := &presence{
		coverage: clientCoverage{Total: len(aps), Sources: []clientSource{}},
		visible:  make(map[hierarchy.NodeID]bool, len(aps)),
		reports:  make(map[hierarchy.NodeID]*clientReport),
		clients:  make(map[string]*currentClient),
	}
	if len(aps) == 0 {
		return p, nil, nil
	}
	if len(aps) > summaryAPs {
		p.coverage.Failed = len(aps)
		return p, nil, nil
	}
	// Freeze the activity index once. Looking for arrivals in the entire
	// index for each individual AP makes this quadratic in fleet size.
	for _, ap := range aps {
		p.visible[ap] = true
	}
	last := map[string]activeOn{}
	arrivals := map[hierarchy.NodeID][]activeOn{}
	s.active.mu.Lock()
	for mac, o := range s.active.last {
		if !p.visible[o.ap] {
			continue
		}
		last[mac] = o
		if o.minute != nil && !o.left {
			arrivals[o.ap] = append(arrivals[o.ap], o)
		}
	}
	s.active.mu.Unlock()
	known := map[string]wifiClient{}
	latest := map[string]time.Time{}
	var size, count int
	visit := func(ap hierarchy.NodeID, l conditions.Latest, bad bool) []string {
		p.coverage.Sources = append(p.coverage.Sources, clientSource{AP: ap})
		src := &p.coverage.Sources[len(p.coverage.Sources)-1]
		if l.State != nil && !bad {
			src.At = &l.State.At
		}
		downAt, down := s.live.down(ap, now)
		if overview != nil {
			overview.seen[ap] = l.Seen
			if down {
				overview.down[ap] = downAt
			}
		}
		if bad {
			src.Why = "invalid timestamp"
			p.coverage.Failed++
			return nil
		}
		if st := staleOf(l, pollOf(c.state, ap), downAt, down, now); st != nil {
			src.Why, src.Since = st.Why, &st.Since
			p.coverage.Unheard++
			return nil
		}
		if l.State == nil || l.Seen == nil {
			src.Why = "no report"
			if l.Seen != nil {
				src.Since = &l.Seen.At
			}
			p.coverage.Unheard++
			return nil
		}
		size += len(l.State.Report)
		var rep *clientReport
		if size > summaryReports {
			src.Why = "report budget"
		} else if json.Unmarshal(l.State.Report, &rep) != nil || rep == nil {
			src.Why = "invalid report"
		} else if count+len(rep.Clients)+len(arrivals[ap]) > summaryClients {
			src.Why = "client budget"
		}
		if src.Why != "" {
			p.coverage.Failed++
			return nil
		}
		count += len(rep.Clients) + len(arrivals[ap])
		p.coverage.Heard++
		if query != nil || overview != nil {
			p.reports[ap] = rep
		}
		if overview != nil {
			overview.raw[ap] = l.State.Report
		}
		at := l.State.At
		listed := map[string]bool{}
		var macs []string
		for _, w := range rep.Clients {
			listed[w.MAC] = true
			if at.After(latest[w.MAC]) {
				latest[w.MAC], known[w.MAC] = at, w
			}
			active := at.Add(-time.Duration(w.InactiveMS) * time.Millisecond)
			if o, ok := last[w.MAC]; ok && (o.ap != ap || o.left) && o.at.After(active) {
				continue
			}
			p.offer(&currentClient{wifiClient: w, AP: ap, At: at, active: active, joined: at.Add(-time.Duration(w.Connected) * time.Second)})
			if query != nil {
				macs = append(macs, w.MAC)
			}
		}
		for _, o := range arrivals[ap] {
			if o.at.After(at) && !listed[o.minute.MAC] {
				p.offer(&currentClient{wifiClient: wifiClient{MAC: o.minute.MAC}, AP: ap, At: o.at, Arrived: true, active: o.at, joined: o.at})
				if query != nil {
					macs = append(macs, o.minute.MAC)
				}
			}
		}
		return macs
	}
	book, err := s.conds.ClientSnapshot(ctx, aps, since, until, visit, radios)
	if err != nil {
		return nil, nil, err
	}
	for mac, r := range p.clients {
		if r.Arrived {
			r.wifiClient = arrivalClient(known[mac], last[mac].minute)
		}
	}
	return p, book, nil
}
