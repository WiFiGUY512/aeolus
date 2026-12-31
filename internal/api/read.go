package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
)

type grantView struct {
	Tree string           `json:"tree"`
	Node hierarchy.NodeID `json:"node"`
	Role string           `json:"role"`
}

// whoami is the caller as the manager knows it: the account, its grants,
// whether it is an owner and must change its password, what each role may
// do and what the caller may do somewhere: GET /v1/whoami.
func (s *Server) whoami(w http.ResponseWriter, r *http.Request, c call) error {
	acc, _ := c.state.Access.Account(c.actor)
	grants := []grantView{}
	for _, g := range c.state.Access.Grants() {
		if g.Account == c.actor {
			grants = append(grants, grantView{Tree: g.Tree, Node: g.Node, Role: g.Role.String()})
		}
	}
	// What each role may do, and what the caller may somewhere (0177), for
	// the UI to keep off the page what would be refused.
	said := map[string]any{"account": acc.ID, "name": acc.Name, "grants": grants, "owner": acc.Owner, "must_change": acc.MustChange, "has_password": acc.Password != "",
		"rights": access.Rights(), "gives": access.Gives(), "anywhere": c.state.Access.RightsAnywhere(c.actor), "version": s.version,
		// Where a suggestion goes on to, for the form to say before it is sent (0323).
		"suggest_to": s.suggestHost(),
		// Where the manager's code is kept, for the About box (0441).
		"source": Source}
	// On the viewing listener: that the page is for viewing, and where the
	// manager's own pages are (0464).
	if viewing(r) {
		said["viewing"] = s.viewingSays()
	}
	writeJSON(w, http.StatusOK, said)
	return nil
}

type nodeView struct {
	ID       hierarchy.NodeID `json:"id"`
	Name     string           `json:"name"`
	Kind     string           `json:"kind"`
	Parent   hierarchy.NodeID `json:"parent,omitempty"`
	Broken   bool             `json:"broken,omitempty"`
	Isolated bool             `json:"isolated,omitempty"`
	// Again: an AP that enrolled again and waits to be let back in (0223).
	Again bool `json:"again,omitempty"`
}

var kindNames = map[hierarchy.Kind]string{hierarchy.KindOrg: "org", hierarchy.KindFolder: "folder", hierarchy.KindAP: "ap"}

// viewNode is a node as the API gives it, its kind by name.
func viewNode(n hierarchy.Node) nodeView {
	return nodeView{ID: n.ID, Name: n.Name, Kind: kindNames[n.Kind], Parent: n.Parent, Broken: n.Broken, Isolated: n.Isolated}
}

// tree lists the nodes of a tree the caller can view, root first, depth first.
func (s *Server) tree(w http.ResponseWriter, r *http.Request, c call) error {
	name, t, err := treeOf(c.state, r.PathValue("tree"))
	if err != nil {
		return err
	}
	nodes := []nodeView{}
	for _, id := range append([]hierarchy.NodeID{t.Root()}, t.Descendants(t.Root())...) {
		if may(c, name, t, id, access.View) {
			n, _ := t.Node(id)
			v := viewNode(n)
			_, v.Again = c.state.Again[id]
			nodes = append(nodes, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": name, "nodes": nodes})
	return nil
}

type resolvedView struct {
	Value  any              `json:"value"`
	From   hierarchy.NodeID `json:"from"`
	Origin string           `json:"origin"`
	// Network cards compare a setting with what it replaces at From (0453).
	Inherited       any  `json:"inherited,omitempty"`
	InheritedHidden bool `json:"inherited_hidden,omitempty"`
}

var originNames = map[hierarchy.Origin]string{
	hierarchy.OriginSelf:      "self",
	hierarchy.OriginInherited: "inherited",
	hierarchy.OriginLocked:    "locked",
	hierarchy.OriginBaseline:  "baseline",
	hierarchy.OriginTemplate:  "template",
}

// templateView says which AP template an AP takes (0085) and whether it
// follows it: the template's fields that something set closer to the AP,
// or locked, replaces, each with where. An AP with no template has none.
// It also says the AP's board and model, which its kind of AP's own
// settings are by (0092).
func templateView(state *change.State, ap hierarchy.NodeID, use *hierarchy.TemplateUse) map[string]any {
	out := map[string]any{"board": state.Board(ap), "model": state.Model(ap), "id": nil}
	if use == nil {
		if tm, ok := state.LeftOut(ap); ok {
			out["left_out"] = map[string]any{"id": tm.ID, "name": tm.Name}
		}
		return out
	}
	out["id"], out["name"], out["at"] = use.ID, use.Name, use.At
	out["replaced"] = viewOverrides(use.Replaced)
	out["follows"] = len(use.Replaced) == 0
	return out
}

// viewResolved is a resolved value as the API gives it: a secret masked,
// and where it comes from by name.
func viewResolved(r hierarchy.Resolved) resolvedView {
	return resolvedView{Value: mask(r.Value), From: r.From, Origin: originNames[r.Origin]}
}

// viewOverrides is overrides with each secret masked.
func viewOverrides(ovs []hierarchy.Override) []hierarchy.Override {
	out := make([]hierarchy.Override, 0, len(ovs))
	for _, o := range ovs {
		o.Value = mask(o.Value)
		out = append(out, o)
	}
	return out
}

// node is one node's page: every value with where it comes from, the
// overrides menu (0012), the locks a break would escape, and the rules its
// config breaks, so the UI can keep an admin on the page (0029).
func (s *Server) node(w http.ResponseWriter, r *http.Request, c call) error {
	name, t, err := treeOf(c.state, r.PathValue("tree"))
	if err != nil {
		return err
	}
	id := hierarchy.NodeID(r.PathValue("node"))
	if !may(c, name, t, id, access.View) {
		return errNotFound
	}
	// The roles the caller holds here, and what they let it do (0177).
	chain := t.Ancestry(id)
	roles := []string{}
	if acc, _ := c.state.Access.Account(c.actor); acc.Owner {
		roles = append(roles, "super admin")
	}
	for _, r := range c.state.Access.RolesAt(c.actor, string(name), chain) {
		roles = append(roles, r.String())
	}
	n, _ := t.Node(id)

	resolved := t.ResolveAll(id)
	fields := make(map[hierarchy.Path]resolvedView, len(resolved))
	for p, res := range resolved {
		field := viewResolved(res)
		// A profile and a location each inherit within their own tree. The
		// card also knows the selected profile when a site has no value above.
		if strings.HasPrefix(string(p), "network.") && res.Origin != hierarchy.OriginBaseline {
			if prior, ok := t.Inherited(res.From, p); ok {
				if may(c, name, t, prior.From, access.View) {
					field.Inherited = mask(prior.Value)
				} else {
					field.InheritedHidden = true
				}
			}
		}
		fields[p] = field
	}
	// An AP's page shows what its template gives it, where the template
	// wins (0085).
	if n.Kind == hierarchy.KindAP && name == change.Locations {
		if cfg, err := c.state.ResolveAP(id); err == nil && cfg.Template != nil {
			for p, res := range cfg.Location {
				if res.Origin == hierarchy.OriginTemplate {
					fields[p] = viewResolved(res)
				}
			}
		}
	}
	problems := compose.Node(c.state, s.schema, name, t, id, s.reveal)
	page := map[string]any{
		"tree":        name,
		"node":        viewNode(n),
		"ancestry":    t.Ancestry(id),
		"role":        strings.Join(roles, ", "),
		"may":         c.state.Access.RightsAt(c.actor, string(name), chain),
		"fields":      fields,
		"overrides":   map[string]any{"in_effect": viewOverrides(t.OverridesInEffect(id)), "below": viewOverrides(t.OverridesBelow(id))},
		"locks_above": viewOverrides(t.LocksAbove(id)),
		"problems":    problems,
	}
	if f, ok := c.state.Facts[id]; ok && name == change.Locations {
		page["facts"] = f // what it sent when it enrolled (0033)
	}
	// What it said when it enrolled again, waiting to be let back in (0223).
	if f, ok := c.state.Again[id]; ok && name == change.Locations {
		page["again"] = f
	}
	// The test networks offered here, for whoever may switch one on (0179),
	// who may not see the Services folders that offer them.
	if name == change.Locations && may(c, name, t, id, access.TestSSID) {
		page["test_networks"] = testNetworksAt(c.state, id)
	}
	// Where a Services folder's networks go (0320): each Locations folder
	// the caller may view, with the service folders it takes, so the page
	// can say where this one applies and add it where it does not.
	if name == change.Services {
		page["placements"] = placements(c)
	}
	if name == change.Locations && !n.Isolated {
		hw, err := s.hardware(c.state, id)
		if err != nil {
			return err
		}
		page["hardware"] = hw // what its radios can be set to (0044)
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// apProblems composes an AP's config and returns the rules it breaks (0029).
func (s *Server) apProblems(state *change.State, ap hierarchy.NodeID) []string {
	res, err := s.compose(state, ap, s.reveal)
	if err != nil {
		return []string{err.Error()}
	}
	return res.Problems
}

// compose composes an AP's config, and holds what the AP said it cannot
// run, by its last state report: a tunnel its uplink cannot carry now
// (0056), a tunnel while netifd has not loaded vxlan, and band steering or
// BSS transition while hostapd lacks 802.11v (0057). What the AP has not
// reported is left to the render check and to the apply.
func (s *Server) compose(state *change.State, ap hierarchy.NodeID, reveal compose.Reveal) (compose.Result, error) {
	res, err := compose.AP(state, s.schema, ap, reveal)
	if err != nil || res.Unassigned {
		return res, err
	}
	st, err := s.conds.LatestState(ap)
	if err != nil || st == nil {
		return res, err
	}
	return withReported(res, st.Report), nil
}

// withReported also checks an already-read report in a fleet snapshot.
func withReported(res compose.Result, raw json.RawMessage) compose.Result {
	var report struct {
		VXLAN *struct {
			UplinkMTU int   `json:"uplink_mtu"`
			Loaded    *bool `json:"loaded"`
		} `json:"vxlan"`
		Steering *struct {
			BSSTransition *bool `json:"bss_transition"`
		} `json:"steering"`
		PortAuth     *bool         `json:"port_auth"`
		CouldGateway *couldGateway `json:"could_gateway"`
	}
	if json.Unmarshal(raw, &report) != nil {
		return res
	}
	var r compose.Reported
	if v := report.VXLAN; v != nil {
		r.UplinkMTU, r.VXLANLoaded = v.UplinkMTU, v.Loaded
	}
	if g := report.Steering; g != nil {
		r.BSSTransition = g.BSSTransition
	}
	r.PortAuth = report.PortAuth
	if g := report.CouldGateway; g != nil {
		r.Gateway = &compose.GatewayMeans{Firewall: g.Firewall, PPPoE: g.PPPoE}
		for _, p := range g.Ports {
			r.Gateway.Ports = append(r.Gateway.Ports, p.Name)
		}
		for _, m := range g.Modems {
			r.Gateway.Modems = append(r.Gateway.Modems, m.Name)
		}
	}
	res.Problems = append(res.Problems, compose.ReportedProblems(res.Doc, r)...)
	return res
}

// apConfig is what an AP is set to run, and where each value comes from:
// GET /v1/aps/{ap}/config. Its location settings and its networks' fields
// as they resolve, secrets masked; the problems its composed config has;
// and what the manager knows of its agent, its keys and its own account of
// itself.
func (s *Server) apConfig(w http.ResponseWriter, r *http.Request, c call) error {
	id := hierarchy.NodeID(r.PathValue("ap"))
	if err := apNode(c, id); err != nil {
		return err
	}
	cfg, err := c.state.ResolveAP(id)
	if err != nil {
		return err
	}
	location := map[hierarchy.Path]resolvedView{}
	for p, res := range cfg.Location {
		location[p] = viewResolved(res)
	}
	networks := map[string]any{}
	for nid, net := range cfg.Networks {
		fields := map[string]resolvedView{}
		for f, res := range net.Fields {
			fields[f] = viewResolved(res)
		}
		n := map[string]any{"from": net.From, "fields": fields}
		if net.Site {
			n["site"] = true
		}
		networks[nid] = n
	}
	version, _ := s.log.Version(id)
	checked, err := s.compose(c.state, id, s.reveal)
	if err != nil {
		return err
	}
	shown, err := compose.AP(c.state, s.schema, id, nil)
	if err != nil {
		return err
	}
	problems := checked.Problems
	services := cfg.Services
	if services == nil {
		services = []hierarchy.NodeID{}
	}
	cond, err := s.condition(c.state, id, version, time.Now())
	if err != nil {
		return err
	}
	// The per-user keys it should have (0070), to compare with the version
	// its state report says it has.
	refs, keyVersion := keyRefs(c.state, id, time.Now())
	keyCount := 0
	for _, n := range refs {
		keyCount += len(n.Keys)
	}
	var report json.RawMessage
	var reported time.Time
	if l, err := s.conds.Latest(id); err == nil && l.State != nil {
		report, reported = l.State.Report, l.State.At
	}
	// How it stands in its folders' firmware rollout (0367).
	roll, _ := s.rollout(c.state, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"agent": s.agentView(c.state, id, report),
		// The image it runs, the releases the manager has one of for
		// its board, and the last flash asked of it (0361).
		"firmware":   s.firmwareView(id, report, reported, s.images(), true, roll[id]),
		"keys":       map[string]any{"version": keyVersion, "count": keyCount},
		"ap":         id,
		"version":    version,
		"services":   services,
		"template":   templateView(c.state, id, cfg.Template),
		"location":   location,
		"networks":   networks,
		"unassigned": checked.Unassigned,
		"document":   mask(anyMap(shown.Doc)),
		"check":      map[string]any{"ok": len(problems) == 0 && !checked.Unassigned, "problems": problems},
		"condition":  cond,
	})
	return nil
}

type entryView struct {
	Seq    int64         `json:"seq"`
	At     time.Time     `json:"at"`
	Actor  string        `json:"actor"`
	Reason string        `json:"reason"`
	Op     change.Op     `json:"op"`
	Effect change.Effect `json:"effect"`
}

// viewEntry masks secrets in an entry and drops token hashes.
func viewEntry(e changelog.Entry) entryView {
	return entryView{Seq: e.Seq, At: e.At, Actor: e.Actor, Reason: e.Reason, Op: viewOp(e.Op), Effect: viewEffect(e.Effect)}
}

// viewOp is a change as it is shown: no token's hash or password's, and
// every secret masked, a batch's changes' too (0203).
func viewOp(op change.Op) change.Op {
	op.TokenHash = nil
	op.PasswordHash = ""
	if len(op.Value) > 0 {
		op.Value = maskRaw(op.Value)
	}
	if len(op.Values) > 0 {
		values := make(map[hierarchy.Path]json.RawMessage, len(op.Values))
		for p, raw := range op.Values {
			values[p] = maskRaw(raw)
		}
		op.Values = values
	}
	if len(op.Ops) > 0 {
		ops := make([]change.Op, len(op.Ops))
		for i, sub := range op.Ops {
			ops[i] = viewOp(sub)
		}
		op.Ops = ops
	}
	return op
}

// viewEffect is what a change did as it is shown, secrets masked: a
// batch's effect is each of its changes', in order (0203).
func viewEffect(eff change.Effect) change.Effect {
	if effs, ok := eff.After.([]change.Effect); ok {
		out := make([]change.Effect, len(effs))
		for i, e := range effs {
			out[i] = viewEffect(e)
		}
		eff.After = out
		eff.Before = mask(eff.Before)
	} else {
		eff.Before, eff.After = mask(eff.Before), mask(eff.After)
	}
	eff.Removed = viewOverrides(eff.Removed)
	return eff
}

// maskRaw masks secrets in a JSON value. A value that is not JSON is kept.
func maskRaw(raw json.RawMessage) json.RawMessage {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	out, _ := json.Marshal(mask(v))
	return out
}

// changes reads the change log. It needs at least viewer at the Org root of
// either tree: the log spans the whole Org.
func (s *Server) changes(w http.ResponseWriter, r *http.Request, c call) error {
	root := c.state.Org.Locations.Root()
	if !may(c, change.Locations, c.state.Org.Locations, root, access.View) &&
		!may(c, change.Services, c.state.Org.Services, root, access.View) {
		return &apiError{http.StatusForbidden, "reading the change log needs viewer at the Org root"}
	}
	after, limit := int64(0), 100
	if v := r.URL.Query().Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return badRequest("after must be a sequence number")
		}
		after = n
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			return badRequest("limit must be 1 to 1000")
		}
		limit = n
	}
	entries, err := s.log.Entries(after, limit)
	if err != nil {
		return err
	}
	out := make([]entryView, 0, len(entries))
	for _, e := range entries {
		out = append(out, viewEntry(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{"changes": out})
	return nil
}

// library lists the concentrators and their VNIs. Any account may read it: it
// is what the transport pull-downs offer (0023).
// library lists the AP templates (0085). With ?at=, those offered at that
// Locations node, made there or above it, nearest first; without, those made
// where the caller may view. Each has the APs the caller may view that take
// it, and whether each follows it, or has fields of it replaced; and
// whether the caller may change it. switch_logins are the Library's switch
// logins (0440), to whoever may view the Org, each with its secrets said to
// be set and never what they are, and the switches read with it, by site.
func (s *Server) library(w http.ResponseWriter, r *http.Request, c call) error {
	st, t := c.state, c.state.Org.Locations
	var list []library.Template
	if at := hierarchy.NodeID(r.URL.Query().Get("at")); at != "" {
		if _, ok := t.Node(at); !ok || !may(c, change.Locations, t, at, access.View) {
			return errNotFound
		}
		anc := t.Ancestry(at)
		level := map[hierarchy.NodeID]int{}
		for i, n := range anc {
			level[n] = len(anc) - i // the node itself first
		}
		for _, tm := range st.Library.Templates() {
			if level[tm.At] > 0 {
				list = append(list, tm)
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return level[list[i].At] < level[list[j].At] })
	} else {
		for _, tm := range st.Library.Templates() {
			if may(c, change.Locations, t, tm.At, access.View) {
				list = append(list, tm)
			}
		}
	}
	// ?ports= names a template to say the ports and modems of, as its APs
	// have them (0481): it reads each one's report, so only where asked.
	ports := newTemplatePorts(r.URL.Query().Get("ports"))
	takes := map[string][]map[string]any{}
	for _, ap := range t.APs() {
		if !may(c, change.Locations, t, ap, access.View) {
			continue
		}
		edit := may(c, change.Locations, t, ap, access.Configure)
		if tm, ok := st.LeftOut(ap); ok {
			takes[tm.ID] = append(takes[tm.ID], map[string]any{"ap": ap, "board": st.Board(ap), "left_out": true, "follows": false, "can_edit": edit})
			continue
		}
		cfg, err := st.ResolveAP(ap)
		if err != nil || cfg.Template == nil {
			continue
		}
		if cfg.Template.ID == ports.template {
			if err := ports.add(s, ap); err != nil {
				return err
			}
		}
		takes[cfg.Template.ID] = append(takes[cfg.Template.ID], map[string]any{"ap": ap, "board": st.Board(ap), "follows": len(cfg.Template.Replaced) == 0, "can_edit": edit})
	}
	out := make([]map[string]any, 0, len(list))
	for _, tm := range list {
		values := map[hierarchy.Path]any{}
		for p, v := range tm.Values {
			values[p] = mask(v)
		}
		aps := takes[tm.ID]
		if aps == nil {
			aps = []map[string]any{}
		}
		one := map[string]any{"id": tm.ID, "name": tm.Name, "at": tm.At, "boards": tm.Boards, "values": values, "aps": aps,
			"can_edit": may(c, change.Locations, t, tm.At, access.Configure)}
		if tm.ID == ports.template {
			one["ports"], one["ports_from"] = ports.list(), ports.from
		}
		out = append(out, one)
	}
	t0 := st.Org.Locations
	writeJSON(w, http.StatusOK, map[string]any{"templates": out, "gateways": gatewayProfilesOf(c, st), "exits": exitsOf(c, st),
		"gateways_edit": may(c, change.Locations, t0, t0.Root(), access.Configure), "switch_logins": switchLoginsOf(c, st),
		"switch_logins_edit": may(c, change.Locations, t0, t0.Root(), access.Administer)})
	return nil
}

// switchLoginsOf are the Library's switch logins as the caller may see
// them (0440): none to one who may not view the Org. Each is used by the
// sites it is the login of, {node, site: true}, and by those that pick it
// for switches of their own, {node, switches}.
func switchLoginsOf(c call, st *change.State) []map[string]any {
	t := st.Org.Locations
	out := []map[string]any{}
	if !may(c, change.Locations, t, t.Root(), access.View) {
		return out
	}
	used := map[string][]map[string]any{}
	t.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		if id, ok := change.SwitchLoginOf(p); ok {
			used[id] = append(used[id], map[string]any{"node": n, "switches": stringsOf(v)})
		} else if id, ok := v.(string); ok && p == change.SwitchesLogin {
			used[id] = append(used[id], map[string]any{"node": n, "site": true})
		}
	})
	edit := may(c, change.Locations, t, t.Root(), access.Administer)
	for _, k := range st.Library.Logins() {
		one := change.LoginView(k)
		u := used[k.ID]
		if u == nil {
			u = []map[string]any{}
		}
		one["id"], one["can_edit"], one["used"] = k.ID, edit, u
		out = append(out, one)
	}
	return out
}

// anyMap turns a nil document into an empty one for display.
func anyMap(m map[string]any) any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// reversioned lists the APs whose version is seq, sorted.
func (s *Server) reversioned(state *change.State, seq int64) []hierarchy.NodeID {
	out := []hierarchy.NodeID{}
	for _, ap := range state.Org.Locations.APs() {
		if v, _ := s.log.Version(ap); v == seq {
			out = append(out, ap)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// describe tells a client the fields it can set, so it can offer them for
// editing (0048). Anyone signed in may read it: it is the same for everyone.
func (s *Server) describe(w http.ResponseWriter, r *http.Request, c call) error {
	writeJSON(w, http.StatusOK, s.schema.Describe())
	return nil
}
