package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Overview, APs and Networks use offsets into fresh, stably sorted
// results. Clamp a cursor past the last row before adding to it.
func fleetPage(r *http.Request) (offset, limit int, find string, err error) {
	_, _, find, err = pageOf(r)
	if err != nil {
		return
	}
	limit, err = intParam(r, "limit", 60, 200)
	if err != nil {
		return
	}
	if v := r.URL.Query(); v.Has("cursor") {
		offset, err = strconv.Atoi(v.Get("cursor"))
		if err != nil || offset < 0 {
			err = badRequest("invalid cursor")
		}
	}
	return
}

func fleetBounds(total, offset, limit int) (start, end, next int) {
	if offset >= total {
		offset = 0
	}
	end = min(offset+limit, total)
	if end < total {
		next = end
	}
	return offset, end, next
}

func matchesAP(c call, row *overviewRow, find string) bool {
	for _, word := range []string{string(row.ID), row.Name, row.Model, row.Status, row.OpenWrt} {
		if strings.Contains(strings.ToLower(word), find) {
			return true
		}
	}
	t := c.state.Org.Locations
	name := namer(t)
	for _, id := range t.Ancestry(row.ID) {
		if strings.Contains(strings.ToLower(name(id)), find) {
			return true
		}
	}
	return false
}

type floorLimits struct {
	Thermal int `json:"thermal"`
	Loud    int `json:"loud_over"`
}

// Only hydrate the requested page. Agent, firmware, template and version
// are already in the shell's fleet read. Do not copy the AP document,
// processes, port sign-ins or client identities into this list.
type apDetail struct {
	RadioClients map[string]int  `json:"radioClients,omitempty"`
	Health       *apHealth       `json:"health,omitempty"`
	Ports        []portState     `json:"ports,omitempty"`
	Neighbor     *uplinkNeighbor `json:"uplink_neighbor,omitempty"`
	Link         *uplinkPort     `json:"uplink_port,omitempty"`
	RRM          *struct {
		APC []struct {
			Radio   string `json:"radio"`
			Power   *int   `json:"power"`
			Ceiling *int   `json:"ceiling"`
			Why     string `json:"why"`
		} `json:"apc,omitempty"`
	} `json:"rrm,omitempty"`
	Scan    *scanRadioState `json:"scan_radio,omitempty"`
	Channel any             `json:"configured,omitempty"`
}

func apDetails(c call, id hierarchy.NodeID, band string, raw json.RawMessage, radios []radioState) *apDetail {
	var d apDetail
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	d.Channel = nil
	if d.Health != nil {
		d.Health.TopCPU = nil
		d.Health.TopMem = nil
		d.Health.Load = nil
	}
	uplinks := d.Ports[:0]
	for _, p := range d.Ports {
		if p.Uplink {
			p.SignIn = nil
			uplinks = append(uplinks, p)
		}
	}
	d.Ports = uplinks
	d.RadioClients = map[string]int{}
	for _, rd := range radios {
		if rd.Band == band {
			d.RadioClients[rd.Radio] = rd.Clients
		}
	}
	if band != "" {
		if cfg, err := c.state.ResolveAP(id); err == nil {
			d.Channel = cfg.Location[hierarchy.Path("radio."+band+".channel")].Value
		}
	}
	return &d
}
