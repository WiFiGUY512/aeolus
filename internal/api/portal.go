package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A network's guest portal (0371). Each AP serves the portal of its own
// networks and lets a client on by itself; the manager is where the APs of
// a network come to the same word of who is let on. An AP says whom it let
// on as it does, and asks for the network's whole list with the version it
// has; the manager holds that request until the list changes, as it holds
// an AP's request for its keys (0070). So a client let on at one AP is let
// on at the others within seconds, and one a person ends here is off them
// as soon.

const (
	// portalWaitMax is the longest an AP's request is held, inside the
	// server's write timeout.
	portalWaitMax = 50 * time.Second
	// portalLongest is the longest an AP may say a client is let on for:
	// the most a network's portal_session may be, and a little.
	portalLongest = 31 * 24 * time.Hour
	// portalSaidMost is how many clients an AP says at once, at most.
	portalSaidMost = 1024
	// portalKeep is how long the manager remembers a client whose time ran
	// out, for a person to see who was let on.
	portalKeep = 7 * 24 * time.Hour
)

var portalMAC = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

// portalKind is the portal a network's fields say it has: click, voucher
// (0372), or "" for none, and for a network that is off.
func portalKind(fields map[string]hierarchy.Resolved) string {
	if fields["enabled"].Value == false {
		return ""
	}
	if kind, _ := fields["portal"].Value.(string); kind == "click" || kind == "voucher" {
		return kind
	}
	return ""
}

// portalNet is one network of an AP that has a portal: the Services folder
// it is defined in, and the portal's kind.
type portalNet struct {
	folder hierarchy.NodeID
	kind   string
}

// portalNets is the networks of an AP that have a portal. A network is the
// same network on every AP that takes it from one folder.
func portalNets(state *change.State, ap hierarchy.NodeID) map[string]portalNet {
	out := map[string]portalNet{}
	cfg, err := state.Org.ResolveAP(ap)
	if err != nil || cfg.Unassigned {
		return out
	}
	for id, net := range cfg.Networks {
		if kind := portalKind(net.Fields); kind != "" {
			out[id] = portalNet{net.From, kind}
		}
	}
	return out
}

// portalSent is one client let on, as an AP is told it: its MAC, when its
// time ends, in seconds of the clock, and the voucher that let it on,
// where one did.
type portalSent struct {
	MAC     string `json:"mac"`
	Until   int64  `json:"until"`
	Voucher string `json:"voucher,omitempty"`
}

// portalAnswer is what an AP's portal is told: who is let on to each of
// its portal networks, the vouchers of those that take them, and the
// version of both, a hash, so anyone let on, ended or run out of time, and
// any voucher made, used or revoked, changes it.
type portalAnswer struct {
	Version  string                   `json:"version"`
	Sessions map[string][]portalSent  `json:"sessions"`
	Vouchers map[string][]voucherSent `json:"vouchers,omitempty"`
	// Refused is what the AP said it let on that the manager does not
	// take: the AP takes those clients off again.
	Refused []portalRefused `json:"refused,omitempty"`
}

type portalRefused struct {
	Network string `json:"network"`
	MAC     string `json:"mac"`
}

// portalList is what an AP's portal is to hold now.
func (s *Server) portalList(nets map[string]portalNet, now time.Time) (portalAnswer, error) {
	out := portalAnswer{Sessions: map[string][]portalSent{}}
	for id, n := range nets {
		live, err := s.conds.PortalLive(n.folder, id, now)
		if err != nil {
			return out, err
		}
		list := make([]portalSent, 0, len(live))
		for _, p := range live {
			list = append(list, portalSent{MAC: p.MAC, Until: p.Until.Unix(), Voucher: p.Voucher})
		}
		out.Sessions[id] = list
		if n.kind != "voucher" {
			continue
		}
		vs, err := s.vouchersFor(n.folder, id, now)
		if err != nil {
			return out, err
		}
		if out.Vouchers == nil {
			out.Vouchers = map[string][]voucherSent{}
		}
		out.Vouchers[id] = vs
	}
	b, _ := json.Marshal(out) // maps marshal sorted
	sum := sha256.Sum256(b)
	out.Version = hex.EncodeToString(sum[:16])
	return out, nil
}

// apPortal is an AP's portal asking and telling (0371): said, whom it let
// on since it last told; have, the version of what it holds. It is
// answered with every client let on to its portal networks, whichever AP
// let each on, the vouchers of those that take them (0372), and the
// version of it all. With ?wait=N and nothing to say, the request is held
// up to N seconds (at most 50) until that is another than the AP has; then
// 304 if it is not.
func (s *Server) apPortal(w http.ResponseWriter, r *http.Request, c apCall) error {
	state := s.log.Snapshot()
	if err := unadopted(state, c.ap); err != nil {
		return err
	}
	var body struct {
		Have string `json:"have"`
		// The networks the AP's portal serves, as it has them: said for
		// the manager to read in its logs, and not what the answer is
		// made from, which is the AP's networks as the manager has them.
		Networks []string `json:"networks"`
		Said     []struct {
			Network string `json:"network"`
			MAC     string `json:"mac"`
			Until   int64  `json:"until"`
			At      int64  `json:"at"`
			Voucher string `json:"voucher"`
		} `json:"said"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if len(body.Said) > portalSaidMost || len(body.Networks) > 64 {
		return badRequest("said: at most %d clients at once, of at most 64 networks", portalSaidMost)
	}
	wait := time.Duration(0)
	if v := r.URL.Query().Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return badRequest("wait is a number of seconds")
		}
		wait = min(time.Duration(n)*time.Second, portalWaitMax)
	}
	now := time.Now()
	nets := portalNets(state, c.ap)
	// What it let on. A network that is not its own, or has no portal, is
	// passed over, as one it had when it let the client on and has no
	// longer; a time further off than any network gives is cut to that. On
	// a network that takes vouchers, a client is let on by one, which the
	// manager checks across the APs: what it does not take, it says.
	var refused []portalRefused
	for _, x := range body.Said {
		n, ok := nets[x.Network]
		if !ok || !portalMAC.MatchString(x.MAC) || x.Until <= now.Unix() {
			continue
		}
		at, until := time.Unix(x.At, 0), time.Unix(x.Until, 0)
		if at.After(now) || x.At <= 0 {
			at = now
		}
		if until.After(now.Add(portalLongest)) {
			until = now.Add(portalLongest)
		}
		p := conditions.PortalSession{Folder: n.folder, Network: x.Network, MAC: x.MAC, AP: c.ap, At: at, Until: until}
		var changed, no bool
		var err error
		if n.kind == "voucher" {
			if p.Voucher = x.Voucher; !voucherID.MatchString(p.Voucher) {
				no = true
			} else {
				changed, no, err = s.conds.LetOnByVoucher(p)
			}
		} else {
			changed, err = s.conds.LetOn(p)
		}
		if err != nil {
			return err
		}
		if no {
			refused = append(refused, portalRefused{x.Network, x.MAC})
		}
		if changed {
			s.portalGen.Add(1)
		}
	}
	if wait > 0 && len(body.Said) == 0 {
		meantToWait(w)
	}
	deadline := now.Add(wait)
	for {
		gen := s.portalGen.Load()
		out, err := s.portalList(nets, time.Now())
		if err != nil {
			return err
		}
		if out.Version != body.Have || len(body.Said) > 0 {
			out.Refused = refused
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, out)
			return nil
		}
		// Held: looked at again when someone is let on or ended anywhere,
		// and every few seconds, for those whose time ran out and for a
		// network that became the AP's meanwhile.
		for held := 0; ; held++ {
			if !time.Now().Before(deadline) {
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			select {
			case <-r.Context().Done():
				w.WriteHeader(http.StatusNotModified)
				return nil
			case <-time.After(500 * time.Millisecond):
			}
			if s.portalGen.Load() != gen || held%20 == 19 {
				break
			}
		}
		nets = portalNets(s.log.Snapshot(), c.ap)
	}
}

// portalFolder is the Services folder and network a person asks of, where
// they may see it there.
func portalFolder(c call, folder, network string) (hierarchy.NodeID, error) {
	node := hierarchy.NodeID(folder)
	t := c.state.Org.Services
	if n, ok := t.Node(node); !ok || n.Kind == hierarchy.KindAP || network == "" || len(network) > 64 || !may(c, change.Services, t, node, access.View) {
		return "", errNotFound
	}
	return node, nil
}

// portalSessions lists who a network's portal let on (0371), as the
// Services folder it is defined in has it: those let on now, and those of
// the last day whose time ran out or a person ended, each with the AP that
// let it on and the client's name where it has one. A viewer there may
// read it.
func (s *Server) portalSessions(w http.ResponseWriter, r *http.Request, c call) error {
	network := r.URL.Query().Get("network")
	folder, err := portalFolder(c, r.URL.Query().Get("folder"), network)
	if err != nil {
		return err
	}
	now := time.Now()
	list, err := s.conds.PortalSessions(folder, network, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	type item struct {
		conditions.PortalSession
		Name string `json:"name,omitempty"`
		Live bool   `json:"live"`
	}
	out := make([]item, 0, len(list))
	live := 0
	for _, p := range list {
		it := item{PortalSession: p, Live: p.EndedAt == nil && p.Until.After(now)}
		if n, ok, err := s.conds.ClientNamed(p.MAC); err == nil && ok && n.Name != "" {
			it.Name = n.Name
		} else if cl, ok, err := s.conds.ClientOf(p.MAC); err == nil && ok {
			it.Name = cl.Host
		}
		if it.Live {
			live++
		}
		out = append(out, it)
	}
	// Those let on first, the latest let on at the top.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Live != out[j].Live {
			return out[i].Live
		}
		return out[i].At.After(out[j].At)
	})
	writeJSON(w, http.StatusOK, map[string]any{"folder": folder, "network": network, "live": live, "sessions": out,
		"can_end": may(c, change.Services, c.state.Org.Services, folder, access.Clients)})
	return nil
}

// portalEnd ends a client's time on a network now (0371): its APs take it
// off within seconds, and it is shown the portal again. It needs the
// clients right at the network's folder.
func (s *Server) portalEnd(w http.ResponseWriter, r *http.Request, c call) error {
	var body struct {
		Folder  string `json:"folder"`
		Network string `json:"network"`
		MAC     string `json:"mac"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	folder, err := portalFolder(c, body.Folder, body.Network)
	if err != nil {
		return err
	}
	if !may(c, change.Services, c.state.Org.Services, folder, access.Clients) {
		return &apiError{http.StatusForbidden, "ending a guest's time needs the clients right at the network's profile (0177)"}
	}
	mac := strings.ToLower(strings.TrimSpace(body.MAC))
	if !portalMAC.MatchString(mac) {
		return badRequest("mac: a client's MAC, as aa:bb:cc:dd:ee:ff")
	}
	ended, err := s.conds.EndPortalSession(folder, body.Network, mac, string(c.actor), time.Now())
	if err != nil {
		return err
	}
	if !ended {
		return errNotFound
	}
	s.portalGen.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"ended": mac})
	return nil
}
