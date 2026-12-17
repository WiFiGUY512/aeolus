package api

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Overview keeps the last busy minute and noise floor per radio. Only
// the busiest radio needs its hour for the small chart. The store visits
// one radio at a time. Never build an hour of minutes for the whole Org.
type overviewRead struct {
	window  conditions.RadioWindow
	seen    map[hierarchy.NodeID]*conditions.Seen
	down    map[hierarchy.NodeID]time.Time
	raw     map[hierarchy.NodeID]json.RawMessage
	samples map[radioKey]*overviewSample
	air     overviewAir
	busy    []float64
	current radioKey
	noise   []int
	hour    []overviewPoint
}
type radioKey struct {
	ap    hierarchy.NodeID
	radio string
}
type overviewPoint struct {
	At   time.Time `json:"at"`
	Busy float64   `json:"busy"`
}
type overviewSample struct {
	At      time.Time   `json:"at"`
	Busy    *float64    `json:"busy"`
	Max     *float64    `json:"busy_max,omitempty"`
	Channel *int        `json:"channel,omitempty"`
	Floor   *noiseFloor `json:"-"`
}
type overviewAir struct {
	Radios  int              `json:"radios"`
	Fresh   int              `json:"fresh"`
	Middle  float64          `json:"middle"`
	Busiest *overviewSample  `json:"busiest,omitempty"`
	AP      hierarchy.NodeID `json:"ap,omitempty"`
	Name    string           `json:"ap_name,omitempty"`
	Minutes []overviewPoint  `json:"minutes,omitempty"`
}

func newOverviewRead(now time.Time, band string) *overviewRead {
	o := &overviewRead{
		seen: map[hierarchy.NodeID]*conditions.Seen{}, down: map[hierarchy.NodeID]time.Time{},
		raw: map[hierarchy.NodeID]json.RawMessage{}, samples: map[radioKey]*overviewSample{},
	}
	o.window = conditions.RadioWindow{Band: band, From: now.Add(-time.Hour), Until: now, Visit: o.visit}
	return o
}
func (o *overviewRead) visit(m conditions.RadioMinute) {
	k := radioKey{m.AP, m.Radio}
	if k != o.current {
		o.finishRadio()
		o.current = k
		o.samples[k] = &overviewSample{}
		o.hour = o.hour[:0]
		o.noise = o.noise[:0]
	}
	if m.Noise != nil && !m.At.Before(o.window.Until.Add(-noiseMinutes*time.Minute)) {
		o.noise = append(o.noise, *m.Noise)
	}
	if m.Busy != nil {
		o.hour = append(o.hour, overviewPoint{m.At, *m.Busy})
		// The time in storage is the start of the minute.
		end := m.At.Add(time.Minute)
		if o.window.Until.Sub(end) <= 5*time.Minute {
			x := o.samples[k]
			x.At, x.Busy, x.Max, x.Channel = end, m.Busy, m.BusyMax, m.Channel
		}
	}
}
func (o *overviewRead) finishRadio() {
	x := o.samples[o.current]
	if x == nil {
		return
	}
	if len(o.noise) > 0 {
		f := measuredFloor(o.window.Band, o.noise)
		x.Floor = &f
	}
	if x.Busy == nil {
		return
	}
	o.busy = append(o.busy, *x.Busy)
	if o.air.Busiest == nil || *x.Busy > *o.air.Busiest.Busy {
		o.air.AP, o.air.Busiest = o.current.ap, x
		o.air.Minutes = slices.Clone(o.hour)
	}
}
func (o *overviewRead) finish(c call) {
	o.finishRadio()
	o.air.Radios, o.air.Fresh = len(o.samples), len(o.busy)
	if len(o.busy) > 0 {
		slices.Sort(o.busy)
		o.air.Middle = o.busy[(len(o.busy)-1)/2]
		n, _ := c.state.Org.Locations.Node(o.air.AP)
		o.air.Name = n.Name
	}
}

type overviewRadio struct {
	Radio   string          `json:"radio"`
	Channel int             `json:"channel"`
	Width   int             `json:"width"`
	Power   *int            `json:"txpower"`
	Floor   *noiseFloor     `json:"floor,omitempty"`
	Air     *overviewSample `json:"air,omitempty"`
}

// Match radiosOf: leave out one idle scanner only where another radio
// serves its band. Count each current client on its winning AP once.
func (o *overviewRead) radios(id hierarchy.NodeID, rep *clientReport) []overviewRadio {
	rows := []overviewRadio{}
	active := map[string]bool{}
	for _, r := range rep.Radios {
		if r.Channel != 0 {
			active[r.Band] = true
		}
	}
	skipped := false
	for _, r := range rep.Radios {
		if rep.ScanRadio != nil && !skipped && r.Channel == 0 && active[r.Band] {
			skipped = true
			continue
		}
		if r.Band != o.window.Band {
			continue
		}
		x := overviewRadio{Radio: r.Radio, Channel: r.Channel, Width: r.Width, Power: r.TxPower}
		if m := o.samples[radioKey{id, r.Radio}]; m != nil {
			x.Floor = m.Floor
			if m.Busy != nil {
				x.Air = m
			}
		}
		rows = append(rows, x)
	}
	return rows
}
