package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/eapi"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
)

// switchHow is how the manager signs in to a switch (0168, 0440), its
// secrets opened: by eAPI with a user and password, or by SNMP. login is the
// Library's login it is, or "" for a site's own user and password; picked,
// whether the switch has it of its own, in place of its site's.
type switchHow struct {
	login           string
	picked          bool // the login is the switch's own, not its site's
	way             string
	user            string
	password        string
	version         string
	community       string
	auth            string
	authPassword    string
	privacy         string
	privacyPassword string
	port            int
}

// key is a fingerprint of how, for what is kept of a switch: two ways in
// to one switch are kept apart, and no secret is kept in the clear.
func (h switchHow) key() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{h.way, h.user, h.password, h.version, h.community,
		h.auth, h.authPassword, h.privacy, h.privacyPassword, strconv.Itoa(h.port)}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// switchAsk is one switch as set for an AP: the node its address is set at,
// the address, and how it is read.
type switchAsk struct {
	node hierarchy.NodeID
	addr string
	how  switchHow
}

// loginHow is how a Library login reads (0440), its secrets opened; false
// where there is no such login, or a secret does not open.
func (s *Server) loginHow(state *change.State, id string) (switchHow, bool) {
	k, ok := state.Library.Login(id)
	if !ok {
		return switchHow{}, false
	}
	h := switchHow{login: id, way: k.Way, user: k.User, version: k.Version, auth: k.Auth, privacy: k.Privacy, port: k.Port}
	for _, f := range k.Needs() {
		var sealed any
		if err := json.Unmarshal(k.Secret(f), &sealed); err != nil {
			return switchHow{}, false
		}
		plain, err := s.reveal(library.LoginSealPath(id, f), sealed)
		text, _ := plain.(string)
		if err != nil || text == "" {
			return switchHow{}, false
		}
		switch f {
		case "password":
			h.password = text
		case "community":
			h.community = text
		case "auth_password":
			h.authPassword = text
		case "privacy_password":
			h.privacyPassword = text
		}
	}
	return h, true
}

// switchesFor are the switches set for one AP (0168, 0440), each with how
// it is read: first those its sites pick a login of their own for
// (system.switches.by.<login>); then the rest of the site's switches
// (system.switches.addresses), with the site's login, or, until the
// manager moves them, the site's own user and password, used only where
// they are set with the addresses, so that a password set above never goes
// to an address set below. An address named twice is read the first way.
// hows keeps each login opened once over many APs. problem says why some
// of the site's switches are not read, where none of those ways is set.
func (s *Server) switchesFor(state *change.State, ap hierarchy.NodeID, hows map[string]*switchHow) (asks []switchAsk, problem string) {
	t := state.Org.Locations
	seen := map[string]bool{}
	add := func(node hierarchy.NodeID, addrs []string, h switchHow) {
		for _, a := range addrs {
			if !seen[a] {
				seen[a] = true
				asks = append(asks, switchAsk{node: node, addr: a, how: h})
			}
		}
	}
	login := func(id string) *switchHow {
		h, ok := hows[id]
		if !ok {
			if one, opened := s.loginHow(state, id); opened {
				h = &one
			}
			hows[id] = h
		}
		return h
	}
	var by []hierarchy.Path
	for _, p := range t.EffectivePaths(ap) {
		if _, ok := change.SwitchLoginOf(p); ok {
			by = append(by, p)
		}
	}
	slices.Sort(by)
	for _, p := range by {
		id, _ := change.SwitchLoginOf(p)
		r, ok := t.Resolve(ap, p)
		if h := login(id); ok && h != nil {
			one := *h
			one.picked = true
			add(r.From, stringsOf(r.Value), one)
		}
	}
	ra, okA := t.Resolve(ap, hierarchy.Path("system.switches.addresses"))
	rl, okL := t.Resolve(ap, change.SwitchesLogin)
	ru, okU := t.Resolve(ap, hierarchy.Path("system.switches.user"))
	rp, okP := t.Resolve(ap, hierarchy.Path("system.switches.password"))
	var rest []string
	for _, a := range stringsOf(ra.Value) {
		if !seen[a] {
			rest = append(rest, a)
		}
	}
	switch {
	case !okA:
		if okU || okP {
			problem = "the switches need their addresses, a user and its password: pick a login of the Library for the site, or for each switch, under Wired, Switches"
		}
	case len(rest) == 0:
	case okL:
		id, _ := rl.Value.(string)
		if h := login(id); h != nil {
			add(ra.From, rest, *h)
		} else {
			problem = "the site's switch login " + id + " does not open: make it again in the Library"
		}
	case okU && okP && together(ra, ru, rp):
		user, _ := ru.Value.(string)
		var password string
		if plain, err := s.reveal("system.switches.password", rp.Value); err == nil {
			password, _ = plain.(string)
		}
		if user != "" && password != "" {
			add(ra.From, rest, switchHow{way: library.WayEAPI, user: user, password: password})
		}
	case okU && okP:
		problem = "the switches' addresses, user and password are set in different places: pick a login of the Library for the site, or for each switch, under Wired, Switches"
	default:
		problem = "no login is picked for the switches here: pick one for the site, or for each switch, under Wired, Switches"
	}
	return asks, problem
}

// readSwitch reads one switch the way how says: by eAPI, with its ports
// where ports, else only what a client's way out takes (0168, 0357).
func readSwitch(ctx context.Context, host string, how switchHow, ports bool) (*eapi.Switch, error) {
	switch how.way {
	case library.WayEAPI:
		if ports {
			return eapi.ReadAll(ctx, switchHTTP, host, how.user, how.password)
		}
		return eapi.Read(ctx, switchHTTP, host, how.user, how.password)
	case library.WaySNMP:
		return nil, fmt.Errorf("%s is to be read by SNMP, which this manager does not do yet", host)
	}
	return nil, fmt.Errorf("%s: no way to read it", host)
}
