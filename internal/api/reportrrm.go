package api

import (
	"net"
	"regexp"
)

// What a state report says of the AP's radio resource management (0073) and
// of its power control (0077, 0206).

// rrmState is what the AP's radio resource management found (0073): its
// management address, where its neighbours reach it; the bands its beacons
// say it is an Aeolus AP on; the other Aeolus APs it hears in the air or
// keeps neighbours with over the wire; how it rates each channel; its last
// moves; the radios its power control holds (0077); and the radios that
// can't scan, whose ratings age.
type rrmState struct {
	Address    string         `json:"address"`
	Advertised []string       `json:"advertised"`
	Neighbours []rrmNeighbour `json:"neighbours"`
	Ratings    []rrmRating    `json:"ratings"`
	Moves      []rrmMove      `json:"moves"`
	APC        []rrmPower     `json:"apc,omitempty"`
	APCEvents  []apcEvent     `json:"apc_events,omitempty"`
	CannotScan []rrmDeaf      `json:"cannot_scan,omitempty"`
	Others     []rrmOther     `json:"others,omitempty"`
	// How it listens (0173): scan-radio, through the scan radio in
	// service, or serving, by the serving radios; and whether the AP has a
	// scan radio out of service. An older agent leaves them out.
	Listens string `json:"listens,omitempty"`
	ScanOut bool   `json:"scan_out,omitempty"`
	// Plans are the moves it would make, each waiting for its reason to
	// hold, and for the window (0338). An older agent leaves them out.
	Plans []rrmPlan `json:"plans,omitempty"`
	// Up is how many seconds RRM has run (0338): started afresh, it has
	// forgotten its neighbours, its deaf radios and its plans, and
	// finds them again. An older agent leaves it out.
	Up *int64 `json:"up,omitempty"`
}

// rrmPlan is a move a radio would make (0338): its band, the channel it is
// on and the one it would go to, why, whether it costs a radar check (or
// widens), and how many seconds its reason has held.
type rrmPlan struct {
	Band  string `json:"band"`
	From  int    `json:"from"`
	To    int    `json:"to"`
	Why   string `json:"why"`
	Radar bool   `json:"radar,omitempty"`
	Ago   int64  `json:"ago"`
}

// rrmOther is a network heard in a scan that carries no Aeolus advert
// (0105): its BSSID and SSID, band, channel and signal, and seconds since.
type rrmOther struct {
	BSSID   string  `json:"bssid"`
	SSID    string  `json:"ssid"`
	Band    string  `json:"band"`
	Channel int     `json:"channel"`
	Signal  float64 `json:"signal"`
	Ago     int64   `json:"ago"`
}

// rrmDeaf is a radio that can't scan (2026-10-06): its band and channel;
// why, dfs (on a channel shared with radar, Linux keeps an AP there
// listening and refuses every scan) or refused (every scan refused
// otherwise); and for how many seconds. Where the AP looks before it uses a
// DFS channel (0120), home is the channel the radio steps off to when its
// own grows worse.
type rrmDeaf struct {
	Band    string `json:"band"`
	Channel int    `json:"channel"`
	Why     string `json:"why"`
	Ago     int64  `json:"ago"`
	Home    int    `json:"home,omitempty"`
}

// rrmPower is a radio whose power the AP's power control holds (0077): the
// power it holds it at and the most it may, in dBm, none where it couldn't;
// how many neighbours it looks for, and its target; how many of them hear
// it, and the weakest of them, as of its last look; its last step, in dB;
// why: new (just taken over), looking (fewer neighbours hear it than it
// looks for), below (the weakest hears it below the target), ceiling (it
// would go up, but is at its most), target (they hear it at the target),
// above (all hear it well above), floor (it would go down, but is at its
// least) or failed (its power couldn't be read or set); and seconds since
// its power last moved.
type rrmPower struct {
	Radio   string `json:"radio"`
	Band    string `json:"band"`
	Power   *int   `json:"power"`
	Ceiling *int   `json:"ceiling"`
	Wanted  int    `json:"wanted"`
	Target  int    `json:"target"`
	Count   *int   `json:"count"`
	Weakest *int   `json:"weakest"`
	Step    int    `json:"step"`
	Why     string `json:"why"`
	Ago     *int64 `json:"ago"`
	// Its clients (0206): what power control does for them (guard, ignore
	// or ask), the threshold a lonely client should hear the AP at, the
	// floor its lonely clients set, a step back still held, its lonely
	// clients the loneliest first, and its clients' last distress.
	Clients     string       `json:"clients,omitempty"`
	ClientFloor *int         `json:"client_floor,omitempty"`
	Floor       *int         `json:"floor,omitempty"`
	Hold        *apcHold     `json:"hold,omitempty"`
	Lonely      []apcLonely  `json:"lonely,omitempty"`
	Distress    *apcDistress `json:"distress,omitempty"`
}

// apcHold is a radio held up after its clients took a step down badly
// (0206): at what power, and for how many seconds more.
type apcHold struct {
	Power int   `json:"power"`
	Left  int64 `json:"left"`
}

// apcLonely is a client no other AP hears better (0206): its signal as the
// AP hears it, what it hears of the AP at the AP's power (est), the power it
// needs to hear it at the threshold, and the best another AP hears it, if
// any does.
type apcLonely struct {
	MAC    string `json:"mac"`
	Signal int    `json:"signal"`
	Est    int    `json:"est"`
	Need   int    `json:"need"`
	Other  *int   `json:"other"`
	// Measured says est is what the client said it hears (802.11k), and
	// not reckoned from how the AP hears it.
	Measured bool `json:"measured,omitempty"`
}

// apcDistress is a radio's clients taking a step down badly (0206): when,
// why (scanning, leaving or retries), how many scanned, how many left or
// came back, the share of what was sent to them that was tried again or
// lost before and after, and whether the radio stepped back.
type apcDistress struct {
	At       int64      `json:"at"`
	Why      string     `json:"why"`
	Scanning int        `json:"scanning"`
	Left     int        `json:"left"`
	Ratio    []*float64 `json:"ratio"`
	Acted    bool       `json:"acted"`
	// After is how many seconds after the step it was seen (0207): from
	// two minutes on, every minute, to ten.
	After *int `json:"after,omitempty"`
}

// apcEvent is one of power control's steps (0206): when, the band, from
// and to in dBm, why, and what the clients did where they had a say.
type apcEvent struct {
	At       int64      `json:"at"`
	Band     string     `json:"band"`
	From     *int       `json:"from"`
	To       *int       `json:"to"`
	Why      string     `json:"why"`
	Scanning *int       `json:"scanning"`
	Left     *int       `json:"left"`
	Ratio    []*float64 `json:"ratio"`
}

// rrmMove is one of the AP's moves (0073): a radio's band, the channel it
// was on and the one it went for; why: start, shared, better,
// interference, or radar (found on its channel, so hostapd moved it, 0120);
// what came of it: announced (claimed in its hellos, not yet made),
// checking (listening for radar on a DFS channel before it sends there,
// 0120), moved, yielded (to AP's claim), withdrawn or failed; and when it
// came to that, in Unix seconds. Clients is what came of a move made for
// the clients its radio had (0265). Said is why one failed, as hostapd or the
// AP put it.
type rrmMove struct {
	Band    string       `json:"band"`
	From    int          `json:"from"`
	To      int          `json:"to"`
	Why     string       `json:"why"`
	State   string       `json:"state"`
	At      int64        `json:"at"`
	AP      string       `json:"ap,omitempty"`
	Said    string       `json:"said,omitempty"`
	Clients *moveClients `json:"clients,omitempty"`
}

// moveClients is what came of a move for the clients a radio had when it
// moved (0265), two minutes after it was made: how many it had, how many
// were on it still on their own association (followed), on it again on a
// new one, and gone.
type moveClients struct {
	Clients int `json:"clients"`
	Kept    int `json:"kept"`
	Back    int `json:"back"`
	Gone    int `json:"gone"`
}

// ok says whether the counts are well said: none negative, and adding up to
// the clients there were.
func (c *moveClients) ok() bool {
	return c == nil || (c.Kept >= 0 && c.Back >= 0 && c.Gone >= 0 && c.Clients <= 4096 && c.Kept+c.Back+c.Gone == c.Clients)
}

// rrmRating is one channel as the AP rates it (0073), lower being better:
// its lasting rating, earned over many visits, and its rating now; how busy
// others kept it on the last visit, in percent; its noise floor, where the
// driver says; how many other networks were heard there; how many visits it
// has had, and seconds since the last; whether one of the AP's radios is
// on it; the neighbours using it, which blot it out; and whether it is the
// AP's best on its band: the best rated no neighbour uses, or where
// neighbours use them all, the one whose nearest user is furthest away.
// Energy is the share of the scan radio's last spectral sweep that held
// energy there at or above the preamble level, in percent, where it swept
// (0245): busy is the busier of it and the survey. Floor is the channel's
// noise floor in dBm, the sweep's level set against the radio's own on its
// channel (0247), where both were read.
type rrmRating struct {
	Band      string   `json:"band"`
	Channel   int      `json:"channel"`
	Cost      int      `json:"cost"`
	Now       int      `json:"now"`
	Busy      int      `json:"busy"`
	Energy    *int     `json:"energy,omitempty"`
	Floor     *int     `json:"floor,omitempty"`
	Noise     *int     `json:"noise"`
	Networks  int      `json:"networks"`
	Visits    int      `json:"visits"`
	Ago       int64    `json:"ago"`
	Own       bool     `json:"own"`
	BlottedBy []string `json:"blotted_by"`
	Best      bool     `json:"best"`
	// Stale: not visited for half an hour, and remembered (0332): what the
	// AP last knew of the channel, which RRM does not move by.
	Stale bool `json:"stale,omitempty"`
}

// rrmNeighbour is one other Aeolus AP: its ID and management address; up
// when hellos go both ways, one-way when its hellos come but don't list this
// AP, heard when it is only heard in the air, down when its hellos stopped;
// whether it is among the three this AP hears most strongly on a band;
// seconds since its last hello; and on each band, how strongly each hears
// the other, and its channel and width there, as its hellos say; and its
// radio's BSSID there and how busy it is (0207).
type rrmNeighbour struct {
	AP       string    `json:"ap"`
	Address  string    `json:"address"`
	State    string    `json:"state"`
	Chosen   bool      `json:"chosen"`
	HelloAgo *int64    `json:"hello_ago"`
	Bands    []rrmBand `json:"bands"`
}

type rrmBand struct {
	Band        string   `json:"band"`
	Signal      *int     `json:"signal"`
	TheirSignal *int     `json:"their_signal"`
	Channel     *int     `json:"channel"`
	Width       *int     `json:"width"`
	BSSID       *string  `json:"bssid"`
	Load        *rrmLoad `json:"load"`
}

// rrmLoad is how busy a neighbour's radio is (0207), as its hellos say, of
// its last minute: its channel, in percent; its clients; and the share of
// what was sent to them that was tried again or lost.
type rrmLoad struct {
	Busy    *float64 `json:"busy"`
	Clients *float64 `json:"clients"`
	Retried *float64 `json:"retried"`
}

// ok says whether a load is well said.
func (l *rrmLoad) ok() bool {
	return l == nil || (within(l.Busy, 0, 100) && within(l.Clients, 0, 1024) && within(l.Retried, 0, 1))
}

var (
	apIDRE    = regexp.MustCompile(`^ap-[0-9a-f]{12}$`)
	rrmStates = map[string]bool{"up": true, "one-way": true, "heard": true, "down": true}
	rrmWhys   = map[string]bool{"start": true, "shared": true, "better": true, "interference": true, "radar": true, "own": true, "wide": true,
		// To a channel kept for a client (0411).
		"keep": true}
	rrmEnds   = map[string]bool{"announced": true, "checking": true, "moved": true, "yielded": true, "withdrawn": true, "failed": true}
	rrmWidths = map[int]bool{0: true, 20: true, 40: true, 80: true, 160: true, 320: true}
	apcWhys   = map[string]bool{"new": true, "looking": true, "below": true, "ceiling": true, "target": true, "above": true, "floor": true, "failed": true,
		// For its clients (0206): up to a lonely client's floor, held after
		// they took a step badly, stepped back for that, or seen to.
		"guard": true, "hold": true, "distress": true, "distress-seen": true}
	apcModes    = map[string]bool{"": true, "ask": true, "guard": true, "ignore": true}
	distressWhy = map[string]bool{"scanning": true, "leaving": true, "retries": true}
	radioRE     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
)

// check holds what an AP says of its RRM to what the agent writes: its
// ratings, neighbours, moves, plans and power control, each within bounds.
func (r *rrmState) check() error {
	if r == nil {
		return nil
	}
	bad := badRequest("rrm: an address, at most 3 bands, and at most 64 neighbours, each an AP ID with its address, state, and on each band a signal from -127 to 0 dBm, a channel and a width")
	if (r.Address != "" && net.ParseIP(r.Address) == nil) || len(r.Advertised) > 3 || len(r.Neighbours) > 64 || len(r.Ratings) > 64 {
		return bad
	}
	for _, rt := range r.Ratings {
		if !bands[rt.Band] || rt.Channel < 1 || rt.Channel > 233 || rt.Cost < 0 || rt.Cost > 100000 || rt.Now < 0 || rt.Now > 100000 ||
			rt.Busy < 0 || rt.Busy > 100 || (rt.Energy != nil && (*rt.Energy < 0 || *rt.Energy > 100)) || !dbm(rt.Noise) || !dbm(rt.Floor) || rt.Networks < 0 || rt.Networks > 1000 || rt.Visits < 0 || rt.Ago < 0 ||
			len(rt.BlottedBy) > 8 {
			return badRequest("rrm: a rating is a band, a channel from 1 to 233, costs from 0, busy and energy from 0 to 100, a noise floor and a floor in dBm, counts from 0, and at most 8 APs blotting it out")
		}
		for _, ap := range rt.BlottedBy {
			if !apIDRE.MatchString(ap) {
				return bad
			}
		}
	}
	if len(r.Moves) > 16 {
		return bad
	}
	for _, m := range r.Moves {
		if !bands[m.Band] || m.From < 0 || m.From > 233 || m.To < 1 || m.To > 233 || !rrmWhys[m.Why] || !rrmEnds[m.State] || m.At < 0 ||
			(m.AP != "" && !apIDRE.MatchString(m.AP)) || !m.Clients.ok() || len(m.Said) > 200 || !printable(m.Said) {
			return badRequest("rrm: at most 16 moves, each a band, the channels from and to, why (start, shared, better, interference, radar, own, wide or keep), what came of it (announced, checking, moved, yielded, withdrawn or failed), when, the AP it yielded to, why it failed (at most 200 printable characters), and its clients: up to 4096, as many as followed, joined again and are gone")
		}
	}
	for _, b := range r.Advertised {
		if !bands[b] {
			return bad
		}
	}
	if r.Listens != "" && r.Listens != "scan-radio" && r.Listens != "serving" {
		return badRequest("rrm listens through the scan radio or the serving ones")
	}
	if len(r.APC) > 4 || len(r.CannotScan) > 4 {
		return bad
	}
	if r.Up != nil && *r.Up < 0 {
		return badRequest("rrm: up is seconds, not negative")
	}
	if len(r.Plans) > 12 {
		return badRequest("rrm: at most 12 plans")
	}
	for _, p := range r.Plans {
		if !bands[p.Band] || p.From < 1 || p.From > 233 || p.To < 1 || p.To > 233 || !rrmWhys[p.Why] || p.Ago < 0 {
			return badRequest("rrm: a plan is a band, the channels from and to, why, and seconds since, not negative")
		}
	}
	if len(r.Others) > 64 {
		return badRequest("rrm: at most 64 other networks")
	}
	for _, o := range r.Others {
		if !macRE.MatchString(o.BSSID) || o.SSID == "" || len(o.SSID) > 32 || !printable(o.SSID) || !bands[o.Band] ||
			o.Channel < 1 || o.Channel > 233 || o.Signal < -127 || o.Signal > 0 || o.Ago < 0 {
			return badRequest("rrm: another network is a BSSID, a printable SSID of at most 32 characters, a band, a channel from 1 to 233, a signal in dBm and seconds since")
		}
	}
	for _, d := range r.CannotScan {
		if !bands[d.Band] || d.Channel < 1 || d.Channel > 233 || (d.Why != "dfs" && d.Why != "refused") || d.Ago < 0 || d.Home < 0 || d.Home > 233 {
			return badRequest("rrm: a radio that can't scan is a band, a channel from 1 to 233, why (dfs or refused), seconds since, and the channel it steps off to, if any")
		}
	}
	for _, p := range r.APC {
		if !radioRE.MatchString(p.Radio) || !bands[p.Band] || !power(p.Power) || !power(p.Ceiling) || p.Wanted < 1 || p.Wanted > 6 ||
			p.Target < -85 || p.Target > -50 || (p.Count != nil && (*p.Count < 0 || *p.Count > 6)) || !dbm(p.Weakest) ||
			p.Step < -40 || p.Step > 40 || !apcWhys[p.Why] || (p.Ago != nil && *p.Ago < 0) {
			return badRequest("rrm: at most 4 radios under power control, each a radio and band, its power and ceiling from 0 to 40 dBm, 1 to 6 neighbours looked for, a target from -85 to -50 dBm, how many hear it, the weakest in dBm, its last step in dB, and why")
		}
		if err := p.checkClients(); err != nil {
			return err
		}
	}
	if len(r.APCEvents) > 40 {
		return badRequest("rrm: at most 40 of power control's steps")
	}
	for _, e := range r.APCEvents {
		if !e.ok() {
			return badRequest("rrm: a step of power control is when, a band, from and to in dBm, why, and what its clients did")
		}
	}
	for _, n := range r.Neighbours {
		if !apIDRE.MatchString(n.AP) || (n.Address != "" && net.ParseIP(n.Address) == nil) || !rrmStates[n.State] ||
			(n.HelloAgo != nil && *n.HelloAgo < 0) || len(n.Bands) > 3 {
			return bad
		}
		for _, b := range n.Bands {
			if !bands[b.Band] || !dbm(b.Signal) || !dbm(b.TheirSignal) ||
				(b.Channel != nil && (*b.Channel < 0 || *b.Channel > 233)) || (b.Width != nil && !rrmWidths[*b.Width]) ||
				(b.BSSID != nil && !macRE.MatchString(*b.BSSID)) || !b.Load.ok() {
				return bad
			}
		}
	}
	return nil
}

// checkClients checks what a radio under power control says of its
// clients (0206).
func (p rrmPower) checkClients() error {
	bad := badRequest("rrm: what power control says of a radio's clients is guard, ignore or ask, a threshold from -95 to -60 dBm, a floor and a power held from 0 to 40 dBm, at most 8 lonely clients, and its clients' last distress")
	if !apcModes[p.Clients] || (p.ClientFloor != nil && (*p.ClientFloor < -95 || *p.ClientFloor > -60)) || !power(p.Floor) ||
		(p.Hold != nil && (p.Hold.Power < 0 || p.Hold.Power > 40 || p.Hold.Left < 0)) || len(p.Lonely) > 8 {
		return bad
	}
	for _, c := range p.Lonely {
		if !macRE.MatchString(c.MAC) || c.Signal < -127 || c.Signal > 0 || c.Est < -200 || c.Est > 40 || c.Need < -100 || c.Need > 200 || !dbm(c.Other) {
			return bad
		}
	}
	if d := p.Distress; d != nil && (d.At <= 0 || !distressWhy[d.Why] || d.Scanning < 0 || d.Scanning > 256 || d.Left < 0 || d.Left > 4096 || !ratios(d.Ratio) ||
		(d.After != nil && (*d.After < 0 || *d.After > 3600))) {
		return bad
	}
	return nil
}

// ratios is a share before and after, each from 0 to 1, or none.
func ratios(r []*float64) bool {
	if len(r) > 2 {
		return false
	}
	for _, v := range r {
		if v != nil && (*v < 0 || *v > 1) {
			return false
		}
	}
	return true
}

// dbm says whether a signal or a noise floor is one in dBm, -127 to 0, or not said.
func dbm(v *int) bool {
	return v == nil || (*v >= -127 && *v <= 0)
}

// power says whether a transmit power is one in dBm, 0 to 40, or not said.
func power(v *int) bool {
	return v == nil || (*v >= 0 && *v <= 40)
}
