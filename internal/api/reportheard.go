package api

import (
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// heardClient is a client an AP heard asking that was on none of its
// networks (0413), as aeolus-journey keeps it: its MAC; the network of the
// AP's it asked for by name, by ID, empty for none; the other names it asked
// for; whether it asked for any network; the band and channel it was last
// heard on, how strongly then and at best; how many probe requests; and
// when its asking began and when it was last heard, in ms by the AP's
// clock.
type heardClient struct {
	MAC     string   `json:"mac"`
	Network string   `json:"network"`
	SSIDs   []string `json:"ssids"`
	Any     bool     `json:"any"`
	Band    string   `json:"band"`
	Channel *int     `json:"channel"`
	Signal  *int     `json:"signal"`
	Best    *int     `json:"best"`
	Count   int      `json:"count"`
	First   int64    `json:"first"`
	Last    int64    `json:"last"`
}

// heardMost is the most such clients a report says.
const heardMost = 64

// check refuses a client that is not as the agent writes it: as an
// unserved one is (0410), with a network's ID or none, at most four other
// names, each printable and at most 32 characters.
func (c heardClient) check() error {
	bad := !macRE.MatchString(c.MAC) || (c.Network != "" && !networkIDRE.MatchString(c.Network)) || !bands[c.Band] || len(c.SSIDs) > 4 ||
		(c.Channel != nil && (*c.Channel < 1 || *c.Channel > 233)) ||
		(c.Signal != nil && (*c.Signal < -127 || *c.Signal > 0)) || (c.Best != nil && (*c.Best < -127 || *c.Best > 0)) ||
		c.Count < 1 || c.Count > 10000000 || c.First <= 0 || c.Last < c.First || c.Last-c.First > unservedLongest
	for _, s := range c.SSIDs {
		bad = bad || s == "" || !shortText(s, 32)
	}
	if bad {
		return badRequest("heard: each is a client's MAC, a network's ID or none, at most four other names of 32 printable characters, a band and channel, signals from -127 to 0 dBm, how many probes, and when its asking began and was last heard")
	}
	return nil
}

// heardSeen is the clients a report says its AP heard asking, as the store
// keeps them.
func (st *stateReport) heardSeen() []conditions.HeardSeen {
	out := make([]conditions.HeardSeen, 0, len(st.Heard))
	for _, h := range st.Heard {
		out = append(out, conditions.HeardSeen{MAC: strings.ToLower(h.MAC), Network: h.Network, SSIDs: h.SSIDs, Any: h.Any, Band: h.Band,
			Channel: h.Channel, Signal: h.Signal, Best: h.Best, Count: h.Count, First: time.UnixMilli(h.First), Last: time.UnixMilli(h.Last)})
	}
	return out
}
