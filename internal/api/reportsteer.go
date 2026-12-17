package api

import (
	"slices"
)

// What a state report says of the AP's steering: its own daemon's (0138) and
// usteer's (0050, 0051).

// steerState is what the AP's steering daemon says (0138): whether it
// runs, the networks it steers and how, the count of what it asked of
// clients and what came of it since it started, and the last of those
// askings, each followed to its end. It is what a person sees of whether
// steering works. An AP whose config has it steer, and whose daemon has
// said nothing of late, says only that it is not running: clients there
// join as on a network that is not steered.
type steerState struct {
	Running  bool           `json:"running"`
	Since    int64          `json:"since,omitempty"`
	Networks []steerNetwork `json:"networks,omitempty"`
	Events   []steerEvent   `json:"events,omitempty"`
	// Known is how many clients it remembers the bands of.
	Known int `json:"known,omitempty"`
	// Clients is what it does to each client on the AP now (0355), of
	// those it has something to say of; an older agent says none.
	Clients []steerClient `json:"clients,omitempty"`
	// For the map of clients and the radios that hear them (0436): of
	// each client on the AP, the bands it said it can use and what it said
	// it hears (802.11k); and the clients the AP heard and does not serve,
	// by probe or scan radio. An older agent says neither.
	Radios []steerRadio       `json:"radios,omitempty"`
	Heard  []steerHeardClient `json:"heard,omitempty"`
}

// steerRadio is what one client on the AP said of itself (0436): the bands
// it said, as it joined, it can use (its Supported Operating Classes),
// where it said; how strongly it said it hears the AP, in dBm, and how
// many seconds ago (802.11k); and the same of other BSSIDs, the strongest
// first.
type steerRadio struct {
	MAC      string       `json:"mac"`
	Said     []string     `json:"said,omitempty"`
	Hears    *int         `json:"hears,omitempty"`
	HearsAgo *int         `json:"hears_ago,omitempty"`
	Others   []steerHears `json:"others,omitempty"`
}

type steerHears struct {
	BSSID string `json:"bssid"`
	DBM   int    `json:"dbm"`
	Ago   int    `json:"ago"`
}

// steerHeardClient is one client the AP heard and does not serve (0436), on a
// band: how strongly, how many seconds ago, and whether by the scan radio
// rather than by its probe.
type steerHeardClient struct {
	MAC    string `json:"mac"`
	Band   string `json:"band"`
	Signal int    `json:"signal"`
	Ago    int    `json:"ago"`
	Scan   bool   `json:"scan,omitempty"`
}

// steerHeardMost and steerHearsMost are how long ago, in seconds, what
// the map of clients is told may be: the agent keeps what it heard of a
// client five minutes, and what a client said it hears fifteen.
const (
	steerHeardMost = 300
	steerHearsMost = 900
)

func (r steerRadio) ok() bool {
	if !macRE.MatchString(r.MAC) || len(r.Said) > 3 || len(r.Others) > 8 || (r.Hears == nil) != (r.HearsAgo == nil) {
		return false
	}
	for _, b := range r.Said {
		if !bands[b] {
			return false
		}
	}
	if r.Hears != nil && (*r.Hears < -127 || *r.Hears > 0 || *r.HearsAgo < 0 || *r.HearsAgo > steerHearsMost) {
		return false
	}
	for _, o := range r.Others {
		if !macRE.MatchString(o.BSSID) || o.DBM < -127 || o.DBM > 0 || o.Ago < 0 || o.Ago > steerHearsMost {
			return false
		}
	}
	return true
}

func (h steerHeardClient) ok() bool {
	return macRE.MatchString(h.MAC) && bands[h.Band] && h.Signal >= -127 && h.Signal < 0 && h.Ago >= 0 && h.Ago <= steerHeardMost
}

// steerClient is what steering does to one client on the AP now (0355),
// each in seconds: kept on 6 GHz for so long (0300); left alone, having
// come back after a move, for so long yet; not asked or held up, having
// fallen back down, for so long yet; its rule of the nearest stopped here
// so long ago (0321); and an asking under way.
type steerClient struct {
	MAC     string       `json:"mac"`
	Kept    *int         `json:"kept,omitempty"`
	Rest    *int         `json:"rest,omitempty"`
	Down    *int         `json:"down,omitempty"`
	Stopped *int         `json:"stopped,omitempty"`
	Asking  *steerAsking `json:"asking,omitempty"`
}

// steerAsking is an asking of a client under way: its way, the bands it
// was pointed to, why (sticky's), and how long ago it was asked.
type steerAsking struct {
	Method string   `json:"method"`
	To     []string `json:"to"`
	Why    string   `json:"why,omitempty"`
	Ago    int      `json:"ago"`
}

// steerClientMost is the longest any of a steerClient's times may be, in
// seconds: a week, as long as the daemon remembers a client's comings back.
const steerClientMost = 7 * 86400

// ok says whether a client is as the steering daemon writes one.
func (c steerClient) ok() bool {
	in := func(v *int) bool { return v == nil || (*v >= 0 && *v <= steerClientMost) }
	if !macRE.MatchString(c.MAC) || !in(c.Kept) || !in(c.Rest) || !in(c.Down) || !in(c.Stopped) {
		return false
	}
	if a := c.Asking; a != nil {
		if !steerMethods[a.Method] || !steerWhys[a.Why] || len(a.To) > 3 || a.Ago < 0 || a.Ago > 3600 {
			return false
		}
		for _, b := range a.To {
			if !bands[b] {
				return false
			}
		}
	}
	return true
}

// steerNetwork is one steered network on the AP: which ways are on, the
// bands it is on there, and for each way the count of what was asked and of
// each thing that came of it. Where sticky is on, its settings: weak
// (0138), and margin, floor and hold_down (0289), which an older agent
// leaves out.
type steerNetwork struct {
	Network  string                    `json:"network"`
	Suggest  bool                      `json:"suggest"`
	Hold     bool                      `json:"hold"`
	Sticky   bool                      `json:"sticky"`
	Weak     *int                      `json:"weak,omitempty"`
	Margin   *int                      `json:"margin,omitempty"`
	Floor    *int                      `json:"floor,omitempty"`
	HoldDown *int                      `json:"hold_down,omitempty"`
	Bands    []string                  `json:"bands,omitempty"`
	Counts   map[string]map[string]int `json:"counts,omitempty"`
	// The rest of its ways, where on (0355): keep on 6 GHz (0300),
	// community sharing (0299), sticky on the scan radios (0324).
	Keep      bool `json:"keep,omitempty"`
	Community bool `json:"community,omitempty"`
	Scan      bool `json:"scan,omitempty"`
	// Balance (0381), where on, with its settings: the clients a radio
	// must have before it asks any to a less full AP, and how many more
	// than that AP's radio.
	Balance        bool `json:"balance,omitempty"`
	BalanceClients *int `json:"balance_clients,omitempty"`
	BalanceBy      *int `json:"balance_by,omitempty"`
}

// steerEvent is one asking, at its end: of which client, on which network,
// by which way and from which band; what was asked (a transition request,
// a hold, a putting off, or nothing, where it says a client came back
// down), what the client answered, and what came of it. A sticky asking
// says why (0289): weak, or better, heard more strongly by another AP,
// which Elsewhere names with how it heard the client; or home, sent where
// a person said it belongs (0319), Elsewhere naming the AP, and how it
// heard the client only where it did. An older agent says neither. An
// asking by balance (0381) names in Elsewhere the less full AP the client
// was asked to, with how it heard the client.
type steerEvent struct {
	At        int64           `json:"at"`
	MAC       string          `json:"mac"`
	Network   string          `json:"network"`
	Method    string          `json:"method"`
	Why       string          `json:"why,omitempty"`
	From      string          `json:"from"`
	To        []string        `json:"to,omitempty"`
	Asked     string          `json:"asked"`
	Answer    string          `json:"answer,omitempty"`
	Code      *int            `json:"code,omitempty"`
	Signal    *int            `json:"signal,omitempty"`
	Elsewhere *steerElsewhere `json:"elsewhere,omitempty"`
	Outcome   string          `json:"outcome"`
	Took      float64         `json:"took"`
	// Stopped is a client back the second time after its rule of the
	// nearest put it off: the rule stops on that AP for a week, or until it
	// changes (0321). Taken, so the report is; not yet kept.
	Stopped bool `json:"stopped,omitempty"`
}

// steerElsewhere is the AP that heard a client more strongly than its own
// did (0289), and how strongly, in dBm; or the AP a client was sent to
// where it belongs (0319), with how it heard the client where it said.
type steerElsewhere struct {
	AP     string `json:"ap"`
	Signal *int   `json:"signal,omitempty"`
}

var (
	steerMethods  = map[string]bool{"suggest": true, "hold": true, "sticky": true, "keep": true, "balance": true}
	steerAsked    = map[string]bool{"btm": true, "held": true, "kick": true, "none": true}
	steerAnswers  = map[string]bool{"": true, "accepted": true, "refused": true}
	steerWhys     = map[string]bool{"": true, "weak": true, "better": true, "home": true, "nearest": true}
	steerOutcomes = map[string]bool{"moved": true, "refused": true, "stayed": true, "left": true, "joined": true, "back": true, "recovered": true}
)

// ok says whether an asking is as the steering daemon writes one.
func (e steerEvent) ok() bool {
	for _, b := range e.To {
		if !bands[b] {
			return false
		}
	}
	return e.At > 0 && macRE.MatchString(e.MAC) && networkIDRE.MatchString(e.Network) && steerMethods[e.Method] && bands[e.From] && len(e.To) <= 3 &&
		steerAsked[e.Asked] && steerAnswers[e.Answer] && steerOutcomes[e.Outcome] && e.Took >= 0 && e.Took <= 86400 &&
		(e.Code == nil || (*e.Code >= 0 && *e.Code <= 255)) && (e.Signal == nil || (*e.Signal >= -127 && *e.Signal <= 0)) &&
		steerWhys[e.Why] && (e.Why == "" || e.Method == "sticky") &&
		(e.Elsewhere == nil || ((e.Why == "better" || e.Why == "home" || e.Why == "nearest" || e.Method == "suggest" || e.Method == "balance") && apIDRE.MatchString(e.Elsewhere.AP) &&
			(e.Elsewhere.Signal != nil || e.Why == "home") && (e.Elsewhere.Signal == nil || (*e.Elsewhere.Signal >= -127 && *e.Elsewhere.Signal < 0))))
}

// ok says whether a network's steering is as the daemon writes it.
func (n steerNetwork) ok() bool {
	for _, b := range n.Bands {
		if !bands[b] {
			return false
		}
	}
	for method, counts := range n.Counts {
		if !steerMethods[method] || len(counts) > 16 {
			return false
		}
		for what, c := range counts {
			if (what != "asked" && !steerOutcomes[what]) || c < 0 || c > 1_000_000_000 {
				return false
			}
		}
	}
	within := func(v *int, least, most int) bool { return v == nil || (*v >= least && *v <= most) }
	return networkIDRE.MatchString(n.Network) && len(n.Bands) <= 3 && len(n.Counts) <= len(steerMethods) && within(n.Weak, -127, 0) &&
		within(n.Margin, 1, 20) && within(n.Floor, -90, -40) && within(n.HoldDown, 1, 60) &&
		within(n.BalanceClients, 2, 500) && within(n.BalanceBy, 2, 100)
}

// clean keeps of an AP's word on its steering what is well said, and no
// more than a report may hold: 32 networks, 50 askings, and 128 clients
// each for the map. The rest is left
// out, as with its own networks (0137), and the report taken.
func (s *steerState) clean() *steerState {
	if s == nil {
		return nil
	}
	s.Networks = slices.DeleteFunc(s.Networks, func(n steerNetwork) bool { return !n.ok() })
	if len(s.Networks) > 32 {
		s.Networks = s.Networks[:32]
	}
	s.Events = slices.DeleteFunc(s.Events, func(e steerEvent) bool { return !e.ok() })
	if len(s.Events) > 50 {
		s.Events = s.Events[len(s.Events)-50:]
	}
	if s.Since < 0 {
		s.Since = 0
	}
	if s.Known < 0 || s.Known > 1_000_000 {
		s.Known = 0
	}
	s.Clients = slices.DeleteFunc(s.Clients, func(c steerClient) bool { return !c.ok() })
	if len(s.Clients) > 64 {
		s.Clients = s.Clients[:64]
	}
	s.Radios = slices.DeleteFunc(s.Radios, func(r steerRadio) bool { return !r.ok() })
	if len(s.Radios) > 128 {
		s.Radios = s.Radios[:128]
	}
	s.Heard = slices.DeleteFunc(s.Heard, func(h steerHeardClient) bool { return !h.ok() })
	if len(s.Heard) > 128 {
		s.Heard = s.Heard[:128]
	}
	return s
}

// steeringState is what usteer is doing on the AP (0050, 0051). It steers
// nothing now (0138), and is still said: whether hostapd has 802.11v is
// here, and what usteer hears of clients' probes is where a client's
// probes are read from.
type steeringState struct {
	Installed bool       `json:"installed"`
	Running   bool       `json:"running"`
	Interval  int        `json:"interval"`        // band_steering_interval, ms; 0 is off
	SSIDs     []string   `json:"ssids,omitempty"` // the SSIDs it steers
	BSS       []bssState `json:"bss,omitempty"`
	// BSSTransition says whether hostapd has 802.11v, which band steering
	// and BSS transition need (0057); absent when not known.
	BSSTransition *bool `json:"bss_transition,omitempty"`
}

// bssState is one SSID on one band: its clients now, and the clients usteer
// has moved off it and onto it since usteer started.
type bssState struct {
	SSID        string `json:"ssid"`
	Band        string `json:"band"`
	Clients     int    `json:"clients"`
	SteeredAway int    `json:"steered_away"`
	SteeredIn   int    `json:"steered_in"`
}
