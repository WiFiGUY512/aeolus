package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// MoveGateways makes each gateway set up under 0470 a Gateway profile, at
// the Org, and interfaces that have it (0481), in the manager's own name,
// once the manager starts. One whose AP would be sent anything else than
// before is left as it is, and works as it did.
func (s *Server) MoveGateways() {
	st := s.log.Snapshot()
	if st == nil {
		return
	}
	for _, ap := range st.Org.Locations.APs() {
		if on, _ := st.Org.Locations.Own(ap, change.GatewayPath+".enabled"); on != true {
			continue
		}
		if err := s.moveGateway(ap); err != nil {
			slog.Warn("gateway: its connections were not made a profile", "ap", ap, "err", err)
		}
	}
}

// moveGateway does it for one AP, as one change.
func (s *Server) moveGateway(ap hierarchy.NodeID) error {
	st := s.log.Snapshot()
	t := st.Org.Locations
	before, err := compose.AP(st, s.schema, ap, s.reveal)
	if err != nil {
		return err
	}
	conns := compose.Connections(before.Doc)
	if len(conns) == 0 {
		return errors.New("it has none")
	}
	profile, exits := map[string]any{}, map[string]any{}
	var let []hierarchy.Path
	for p := range t.ResolveAll(ap) {
		if !strings.HasPrefix(string(p), change.GatewayPath+".") {
			continue
		}
		if _, own := t.Own(ap, p); own {
			let = append(let, p)
		}
	}
	for _, f := range []string{"go_back", "check"} {
		if v, ok := t.Own(ap, hierarchy.Path(change.GatewayPath+"."+f)); ok {
			profile[f] = v
		}
	}
	for i, c := range conns {
		port, _ := c.Set["port"].(string)
		if port == "" {
			return fmt.Errorf("connection %s has no port", c.ID)
		}
		from, to := change.GatewayPath+".connections."+c.ID+".", change.ExitsPrefix+port+"."
		exits[to+"id"] = c.ID
		if i == 0 {
			exits[to+"use"] = "gateway"
		} else {
			exits[to+"use"], exits[to+"order"] = "backup", i
		}
		for f := range c.Set {
			v, ok := t.Own(ap, hierarchy.Path(from+f))
			switch {
			case !ok:
				return fmt.Errorf("%s%s is not the AP's own", from, f)
			case f == "order" || f == "port":
			case i == 0 && (f == "name" || f == "how" || f == "apn"):
				profile[f] = v
			case secret.IsSealed(v):
				// Sealed for the field it was in: sealed anew for its own.
				plain, err := s.reveal(from+f, v)
				if err != nil {
					return err
				}
				if v, err = s.box.Seal(to+f, plain); err != nil {
					return err
				}
				exits[to+f] = v
			default:
				exits[to+f] = v
			}
		}
	}
	first, _ := conns[0].Set["port"].(string)
	id, there := gatewayProfileFor(t, profile)
	exits[change.ExitsPrefix+first+".profile"] = id
	set := func(node hierarchy.NodeID, prefix string, v map[string]any) (change.Op, error) {
		op := change.Op{Kind: change.Set, Tree: change.Locations, Node: node, Values: map[hierarchy.Path]json.RawMessage{}}
		for p, x := range v {
			raw, err := json.Marshal(x)
			if err != nil {
				return op, err
			}
			op.Values[hierarchy.Path(prefix+p)] = raw
		}
		return op, nil
	}
	made, err := set(t.Root(), change.GatewaysPrefix+id+".", profile)
	if err != nil {
		return err
	}
	put, err := set(ap, "", exits)
	if err != nil {
		return err
	}
	ops := []change.Op{put, {Kind: change.Unset, Tree: change.Locations, Node: ap, Paths: let}}
	if !there {
		ops = append([]change.Op{made}, ops...)
	}
	op := change.Op{Kind: change.Batch, Ops: ops}
	next, _, err := change.Apply(st, op)
	if err != nil {
		return err
	}
	after, err := compose.AP(next, s.schema, ap, s.reveal)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before.Doc, after.Doc) || !reflect.DeepEqual(before.Problems, after.Problems) {
		return errors.New("its AP would be sent something else")
	}
	_, err = s.log.Commit(change.SystemActor, fmt.Sprintf("%s's internet connections made a Gateway profile (0481)", nameOf(t, ap)), op)
	return err
}

// gatewayProfileFor is the ID for a profile of these settings: that of one
// the Org has with the very same, or one no profile has yet.
func gatewayProfileFor(t *hierarchy.Tree, set map[string]any) (id string, there bool) {
	have, taken := map[string]map[string]any{}, map[string]bool{}
	t.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		k := change.GatewayProfileOf(p)
		if k == "" {
			return
		}
		taken[k] = true
		if n == t.Root() {
			if have[k] == nil {
				have[k] = map[string]any{}
			}
			have[k][strings.TrimPrefix(string(p), change.GatewaysPrefix+k+".")] = v
		}
	})
	for k, h := range have {
		if reflect.DeepEqual(h, set) {
			return k, true
		}
	}
	name, _ := set["name"].(string)
	base := strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, strings.ToLower(name)), "-")
	base = strings.TrimRight(base[:min(len(base), 28)], "-")
	if base == "" {
		base = "gateway"
	}
	id = base
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id, false
}

// gatewayProfilesOf are the Gateway profiles the caller may see (0481), each
// where it is set: at the Org, and once more at each site or AP with
// settings of its own of it.
func gatewayProfilesOf(c call, st *change.State) []map[string]any {
	t := st.Org.Locations
	type at struct {
		id   string
		node hierarchy.NodeID
	}
	set := map[at]map[string]any{}
	t.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		id := change.GatewayProfileOf(p)
		if id == "" || !may(c, change.Locations, t, n, access.View) {
			return
		}
		k := at{id, n}
		if set[k] == nil {
			set[k] = map[string]any{}
		}
		set[k][strings.TrimPrefix(string(p), change.GatewaysPrefix+id+".")] = mask(v)
	})
	out := []map[string]any{}
	for k, values := range set {
		out = append(out, map[string]any{"id": k.id, "at": k.node, "values": values, "can_edit": may(c, change.Locations, t, k.node, access.Configure)})
	}
	slices.SortFunc(out, func(a, b map[string]any) int {
		if n := strings.Compare(a["id"].(string), b["id"].(string)); n != 0 {
			return n
		}
		x, y := a["at"].(hierarchy.NodeID), b["at"].(hierarchy.NodeID)
		if n := len(t.Ancestry(x)) - len(t.Ancestry(y)); n != 0 {
			return n
		}
		return strings.Compare(string(x), string(y))
	})
	return out
}

// exitsOf is what each interface of the APs the caller may see is as a way
// out (0481), its own or its template's: {ap, port, use, profile?}.
func exitsOf(c call, st *change.State) []map[string]any {
	t := st.Org.Locations
	out := []map[string]any{}
	for _, ap := range t.APs() {
		if !may(c, change.Locations, t, ap, access.View) {
			continue
		}
		cfg, err := st.ResolveAP(ap)
		if err != nil {
			continue
		}
		for p, r := range cfg.Location {
			port, ok := strings.CutPrefix(string(p), change.ExitsPrefix)
			if !ok || !strings.HasSuffix(port, ".use") {
				continue
			}
			port = strings.TrimSuffix(port, ".use")
			one := map[string]any{"ap": ap, "port": port, "use": r.Value}
			if v, ok := cfg.Location[hierarchy.Path(change.ExitsPrefix+port+".profile")]; ok {
				one["profile"] = v.Value
			}
			out = append(out, one)
		}
	}
	slices.SortFunc(out, func(a, b map[string]any) int {
		return strings.Compare(fmt.Sprint(a["ap"], " ", a["port"]), fmt.Sprint(b["ap"], " ", b["port"]))
	})
	return out
}

// templatePorts gathers the ports and modems the APs that take one template
// say a way out could be on (0481), for its page to offer: each AP of a
// model has the same, but for the one its cable to the network is in.
type templatePorts struct {
	template string
	from     int // how many APs have said theirs
	on       map[string]int
	modem    map[string]bool
}

func newTemplatePorts(template string) *templatePorts {
	return &templatePorts{template: template, on: map[string]int{}, modem: map[string]bool{}}
}

// add takes in what an AP last said it has.
func (p *templatePorts) add(s *Server, ap hierarchy.NodeID) error {
	st, err := s.conds.LatestState(ap)
	if err != nil || st == nil {
		return err
	}
	var report struct {
		CouldGateway *couldGateway `json:"could_gateway"`
	}
	if json.Unmarshal(st.Report, &report) != nil || report.CouldGateway == nil {
		return nil
	}
	p.from++
	for _, m := range report.CouldGateway.Modems {
		p.on[m.Name]++
		p.modem[m.Name] = true
	}
	for _, x := range report.CouldGateway.Ports {
		p.on[x.Name]++
	}
	return nil
}

// list is them, the modems first: {name, modem?, aps}, aps how many have it.
func (p *templatePorts) list() []map[string]any {
	out := []map[string]any{}
	for name, n := range p.on {
		one := map[string]any{"name": name, "aps": n}
		if p.modem[name] {
			one["modem"] = true
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b map[string]any) int {
		if (a["modem"] == nil) != (b["modem"] == nil) {
			if a["modem"] != nil {
				return -1
			}
			return 1
		}
		return strings.Compare(a["name"].(string), b["name"].(string))
	})
	return out
}
