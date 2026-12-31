package api

import (
	"encoding/json"
	"net/netip"
	"regexp"
	"slices"

	"github.com/WiFiGUY512/aeolus/internal/compose"
)

// An AP that is the internet gateway, as its state report has it (0470).

// gatewayState is an internet gateway's connections as its watcher,
// aeolus-gateway, last looked at them.
type gatewayState struct {
	// Running: the watcher looked within the last minute, at what the
	// config has now. Where it did not, what follows is empty.
	Running bool `json:"running"`
	// Online: the connection in use reaches the internet.
	Online bool   `json:"online"`
	Active string `json:"active,omitempty"` // the connection in use, by ID
	Since  *int64 `json:"since,omitempty"`  // and for how many seconds
	// Address is the gateway's own on the network, where the network's
	// router is to send what is for the internet; Router is that router.
	Address string `json:"address,omitempty"`
	Router  string `json:"router,omitempty"`
	// Connections, in the order they are used.
	Connections []gatewayConnection `json:"connections"`
	// Moves are the last times the traffic went to another connection, the
	// newest first.
	Moves []gatewayMove `json:"moves"`
}

// gatewayConnection is one connection: up, down (it has an address and
// nothing on the internet answers), checking, no-link, no-address, or
// overlap (its address is one of the network's own, so it was let go of);
// for how many seconds; and what it has.
type gatewayConnection struct {
	ID      string `json:"id"`
	Port    string `json:"port"`
	State   string `json:"state"`
	Ago     int64  `json:"ago"`
	Link    bool   `json:"link"`
	Address string `json:"address,omitempty"`
	Router  string `json:"router,omitempty"`
	// Why OpenWrt has no connection over it, in its own word, as
	// PIN_FAILED: said by a modem.
	Why string `json:"why,omitempty"`
	// Says is the same in words, where the modem's protocol has them, or
	// what it does just now; Again, in how many seconds one that failed is
	// tried again.
	Says  string `json:"says,omitempty"`
	Again *int64 `json:"again,omitempty"`
	// Good is for how many seconds it has worked without a miss.
	Good *int64 `json:"good,omitempty"`
}

// gatewayMove is one move of the traffic: how many seconds ago, from which
// connection to which, and why: the state the first was in, better (one
// before it worked again), asked, or removed.
type gatewayMove struct {
	Ago  int64  `json:"ago"`
	From string `json:"from"`
	To   string `json:"to"`
	Why  string `json:"why"`
}

// gatewayBrief is how the internet does through an AP that is the gateway,
// for a list of APs: working, down, or unknown where its watcher has not
// said, as before it takes the job up. Empty for an AP that is none.
func gatewayBrief(doc map[string]any, report json.RawMessage) string {
	if len(compose.Connections(doc)) == 0 {
		return ""
	}
	var r struct {
		Gateway *gatewayState `json:"gateway"`
	}
	if len(report) == 0 || json.Unmarshal(report, &r) != nil || r.Gateway == nil || !r.Gateway.Running {
		return "unknown"
	}
	if r.Gateway.Online {
		return "working"
	}
	return "down"
}

// couldGateway is what an AP has for an internet gateway, said by every AP
// whose agent can make it one: whether its firewall is on, without which it
// cannot be; whether it can use PPPoE; the modems OpenWrt can use as they
// are; and the ports a connection could be on, its cable to the network not
// among them.
type couldGateway struct {
	Firewall bool       `json:"firewall"`
	PPPoE    bool       `json:"pppoe"`
	Modems   []modem    `json:"modems,omitempty"`
	Ports    []freePort `json:"ports"`
}

// modem is one of an AP's modems, by its network device: whether OpenWrt
// can keep it off other carriers' networks; and of its radio, whether
// OpenWrt can turn it off, how it is, once it was told to, and why it could
// not (0481).
type modem struct {
	Name    string `json:"name"`
	Roaming bool   `json:"roaming"`
	CanOff  bool   `json:"can_off,omitempty"`
	Radio   string `json:"radio,omitempty"`
	Why     string `json:"why,omitempty"`
}

// modemRadios are the words for a modem's radio: absent, the modem is not
// there; none, OpenWrt was never told to turn it off.
var modemRadios = []string{"", "on", "off", "failed", "absent"}

// freePort is one of them: whether it is on, whether it has a link, and the
// link's speed in Mbit/s.
type freePort struct {
	Name  string `json:"name"`
	On    bool   `json:"on"`
	Link  bool   `json:"link"`
	Speed int    `json:"speed,omitempty"`
}

// check holds it to what the agent writes.
func (g couldGateway) check() error {
	if len(g.Ports) > 32 {
		return badRequest("could_gateway: at most 32 ports")
	}
	if len(g.Modems) > 8 || slices.ContainsFunc(g.Modems, func(m modem) bool { return !portNameRE.MatchString(m.Name) }) {
		return badRequest("could_gateway: at most 8 modems, each with its name")
	}
	if slices.ContainsFunc(g.Modems, func(m modem) bool { return !slices.Contains(modemRadios, m.Radio) || len(m.Why) > 240 }) {
		return badRequest("could_gateway: a modem's radio is on, off, failed or absent, and why has at most 240 characters")
	}
	for _, p := range g.Ports {
		if !portNameRE.MatchString(p.Name) || p.Speed < 0 || p.Speed > 1000000 {
			return badRequest("could_gateway: each port has its name, whether it is on and has a link, and the link's speed in Mbit/s")
		}
	}
	return nil
}

var connectionIDRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)

var connectionWhyRE = regexp.MustCompile(`^[A-Z0-9_]{0,40}$`)

var connectionStates = map[string]bool{"up": true, "down": true, "checking": true, "no-link": true, "no-address": true, "overlap": true}

var moveReasons = map[string]bool{"down": true, "checking": true, "no-link": true, "no-address": true, "overlap": true, "better": true, "asked": true, "removed": true}

// check holds a gateway's state to what the agent writes.
func (g gatewayState) check() error {
	bad := badRequest("gateway: not an internet gateway's state as the agent writes it")
	addr := func(s string) bool {
		a, err := netip.ParseAddr(s)
		return s == "" || err == nil && a.Is4()
	}
	prefix := func(s string) bool {
		p, err := netip.ParsePrefix(s)
		return s == "" || err == nil && p.Addr().Is4()
	}
	if len(g.Connections) > 8 || len(g.Moves) > 16 || !prefix(g.Address) || !addr(g.Router) ||
		g.Active != "" && !connectionIDRE.MatchString(g.Active) || g.Since != nil && *g.Since < 0 {
		return bad
	}
	for _, c := range g.Connections {
		if !connectionIDRE.MatchString(c.ID) || !portNameRE.MatchString(c.Port) || !connectionStates[c.State] || !connectionWhyRE.MatchString(c.Why) ||
			len(c.Says) > 240 || !printable(c.Says) || c.Again != nil && *c.Again < 0 ||
			c.Ago < 0 || c.Good != nil && *c.Good < 0 || !prefix(c.Address) || !addr(c.Router) {
			return bad
		}
	}
	for _, m := range g.Moves {
		if m.Ago < 0 || !connectionIDRE.MatchString(m.From) || !connectionIDRE.MatchString(m.To) || !moveReasons[m.Why] {
			return bad
		}
	}
	return nil
}
