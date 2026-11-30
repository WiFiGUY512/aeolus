package api

// unservedClient is a client an AP heard asking for one of its own networks
// by name, that was on none of its networks (0410), as aeolus-journey keeps
// it: its MAC; the network, by ID; the band and channel it was last heard
// on, and how strongly then and at best; how many probe requests it sent;
// and when its asking began and when it was last heard, in ms by the AP's
// clock. A client heard again after two minutes without a word begins a new
// asking.
type unservedClient struct {
	MAC     string `json:"mac"`
	Network string `json:"network"`
	Band    string `json:"band"`
	Channel *int   `json:"channel"`
	Signal  *int   `json:"signal"`
	Best    *int   `json:"best"`
	Count   int    `json:"count"`
	First   int64  `json:"first"`
	Last    int64  `json:"last"`
}

// unservedMost is the most such clients a report says.
const unservedMost = 32

// unservedLongest is the longest an asking is believed to have gone on: a
// week, past which the AP's clock was wrong at one end of it.
const unservedLongest = 7 * 24 * 3600 * 1000

// check refuses a client that is not as the agent writes it: a MAC, a
// network's ID, a band, a channel a band has, signals a radio says, at
// least one probe, and an asking that began before it was last heard.
func (c unservedClient) check() error {
	bad := !macRE.MatchString(c.MAC) || !networkIDRE.MatchString(c.Network) || !bands[c.Band] ||
		(c.Channel != nil && (*c.Channel < 1 || *c.Channel > 233)) ||
		(c.Signal != nil && (*c.Signal < -127 || *c.Signal > 0)) || (c.Best != nil && (*c.Best < -127 || *c.Best > 0)) ||
		c.Count < 1 || c.Count > 10000000 || c.First <= 0 || c.Last < c.First || c.Last-c.First > unservedLongest
	if bad {
		return badRequest("unserved: each is a client's MAC, a network's ID, a band and channel, signals from -127 to 0 dBm, how many probes, and when its asking began and was last heard")
	}
	return nil
}
