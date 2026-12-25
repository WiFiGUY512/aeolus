// Package compose builds the config an AP receives (0008): its resolved
// fields, with each network's transports filtered by the tunnels set where
// the AP is (0055), and checked whole (0029). The API shows it, and the AP
// poll serves it.
package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/schema"
)

// Reveal opens a sealed secret for the field it belongs to. A nil Reveal
// leaves secrets sealed.
type Reveal func(path string, v any) (any, error)

// Result is an AP's composed config.
type Result struct {
	// Unassigned: the AP is in Landing Zone and gets no config (0032).
	Unassigned bool
	// Doc is the nested config the AP receives.
	Doc map[string]any
	// Problems are the rules the config breaks; an AP whose config has
	// problems is not sent it (0029).
	Problems []string
	// Template is the AP template the AP takes, if any, and what of it
	// something else replaces (0085).
	Template *hierarchy.TemplateUse
}

var slots = []string{"primary", "fallback"}

// AP composes one AP's config:
//   - A VXLAN transport whose tunnel is not set at the AP's location is left
//     out there (0055). If that removes the primary, the fallback takes its
//     place. One with no tunnel picked, or no VNI, is a problem.
//   - A VXLAN fallback to the primary's far end is a problem.
//   - A network left with no transport is a problem.
//   - The config carries only the tunnels its transports use, so an
//     unfinished tunnel nothing uses holds no AP back. A tunnel without an
//     MTU gets the default for its far end's address family (0056).
//   - A radio width the AP's radio cannot do, by what it reported when it
//     enrolled, is a problem (0008), as is a 5 GHz channel Aeolus sets that
//     cannot carry the width Aeolus sets (0045).
func AP(s *change.State, sch *schema.Schema, ap hierarchy.NodeID, reveal Reveal) (Result, error) {
	cfg, err := s.ResolveAP(ap)
	if err != nil {
		return Result{}, err
	}
	if cfg.Unassigned {
		return Result{Unassigned: true, Problems: []string{}}, nil
	}
	fields := map[string]any{}
	for p, r := range cfg.Location {
		// What is the manager's own to use is no part of an AP's config
		// (0154, 0168): the DNS server whose log it asks and the token it
		// asks with, the switches it reads and the password it reads them
		// with, which an AP is never sent.
		if change.ManagerOnly(p) {
			continue
		}
		fields[string(p)] = r.Value
	}
	var problems []string
	used := map[string]bool{}

	ids := cfg.NetworkIDs()
	for _, id := range ids {
		net := map[string]any{}
		for f, r := range cfg.Networks[id].Fields {
			net[f] = r.Value
		}
		// A test network is sent only where it is switched on (0179), so an
		// AP whose agent does not know test networks never carries one that
		// is only set up; one that does leaves it out once its time is up.
		if test, _ := net["test"].(bool); test && fields[TestNetworkPath+".network"] != id {
			continue
		}
		kept := map[string]bool{}
		for _, slot := range slots {
			prefix := "transport." + slot + "."
			if _, has := net[prefix+"type"]; !has {
				continue
			}
			if net[prefix+"type"] != "vxlan" {
				kept[slot] = true
				continue
			}
			cid, _ := net[prefix+"concentrator"].(string)
			if _, vni := net[prefix+"vni"]; cid == "" || !vni {
				problems = append(problems, fmt.Sprintf("network.%s.transport.%s: a VXLAN transport needs a tunnel and a VNI", id, slot))
				continue
			}
			if _, set := fields["concentrators."+cid+".address"]; set {
				kept[slot] = true
				used[cid] = true
			} // else: the tunnel is not set here, so the transport is left out (0055)
		}
		hadTransport := false
		_, hadFallback := net["transport.fallback.type"]
		for _, slot := range slots {
			if _, has := net["transport."+slot+".type"]; has {
				hadTransport = true
			}
			if !kept[slot] {
				drop(net, "transport."+slot+".")
			}
		}
		if !kept["primary"] && kept["fallback"] {
			promote(net)
		}
		if hadTransport && !kept["primary"] && !kept["fallback"] {
			problems = append(problems, fmt.Sprintf("network.%s: no transport is usable at this AP", id))
		}
		// Switching needs both transports (0061). Where the network has a
		// fallback, but one of the two is not usable here, there is nothing
		// to switch between, and the settings are left out.
		if !kept["primary"] || !kept["fallback"] {
			if net["transport.switching"] == "automatic" && !hadFallback {
				problems = append(problems, switchingProblem(id))
			}
			for _, f := range switchingFields {
				delete(net, f)
			}
		}
		for f, v := range net {
			fields["network."+id+"."+f] = v
		}
	}

	// A tunnel port's tunnels are used as well (0058).
	for p, v := range fields {
		rest, ok := strings.CutPrefix(p, "ports.")
		if !ok || !strings.HasSuffix(p, ".tunnel") {
			continue
		}
		port, _, _ := strings.Cut(rest, ".")
		cid, _ := v.(string)
		if _, set := fields["concentrators."+cid+".address"]; set && fields["ports."+port+".mode"] == "tunnel" {
			used[cid] = true
		}
	}
	// A tunnel that carries VNIs into the AP's own bridge is used as well
	// (0335).
	for p := range fields {
		rest, ok := strings.CutPrefix(p, "concentrators.")
		if !ok {
			continue
		}
		if cid, field, _ := strings.Cut(rest, "."); strings.HasPrefix(field, "bridged.") {
			if _, set := fields["concentrators."+cid+".address"]; set {
				used[cid] = true
			}
		}
	}
	for p := range fields {
		if rest, ok := strings.CutPrefix(p, "concentrators."); ok {
			if cid, _, _ := strings.Cut(rest, "."); !used[cid] {
				delete(fields, p)
			}
		}
	}
	// What a tunnel leaves unset is its default, written out, so the AP and
	// the render check need not know the defaults (0056, 0059).
	for cid := range used {
		if _, set := fields["concentrators."+cid+".mtu"]; !set {
			addr, _ := fields["concentrators."+cid+".address"].(string)
			fields["concentrators."+cid+".mtu"] = float64(DefaultMTU(addr))
		}
		if _, set := fields["concentrators."+cid+".probe_interval"]; !set {
			fields["concentrators."+cid+".probe_interval"] = float64(DefaultProbeInterval)
		}
	}

	doc, err := schema.Assemble(fields, reveal)
	if err != nil {
		return Result{}, err
	}
	// The AP's name is its hostname (0076).
	if n, ok := s.Org.Locations.Node(ap); ok {
		if h := Hostname(n.Name); h != "" {
			doc["ap"] = map[string]any{"hostname": h}
		}
	}
	doc = jsonShape(doc)
	gatewayPorts(doc)
	sort.Strings(problems)
	problems = append(problems, sch.Problems(doc)...)
	problems = append(problems, radioProblems(doc, s.Facts[ap])...)
	problems = append(problems, grantProblems(doc, s.Facts[ap])...)
	problems = append(problems, modesProblems(doc, s.Facts[ap])...)
	problems = append(problems, keyVLANProblems(doc, s.Facts[ap])...)
	problems = append(problems, sixGHzProblems(doc)...)
	problems = append(problems, pmfProblems(doc)...)
	problems = append(problems, portalProblems(doc)...)
	problems = append(problems, rateProblems(doc)...)
	problems = append(problems, radiusProblems(doc)...)
	problems = append(problems, bondingProblems(doc)...)
	problems = append(problems, dfsProblems(doc)...)
	problems = append(problems, channelsProblems(doc)...)
	problems = append(problems, apcProblems(doc)...)
	problems = append(problems, snmpProblems(doc)...)
	problems = append(problems, portProblems(doc)...)
	problems = append(problems, uplinkProblems(doc)...)
	problems = append(problems, gatewayProblems(doc)...)
	problems = append(problems, enterpriseProblems(doc)...)
	problems = append(problems, tunnelProblems(doc)...)
	problems = append(problems, farEndProblems(doc)...)
	if problems == nil {
		problems = []string{}
	}
	markHomes(doc, ap)
	markHold(doc, MaintenanceOf(func(p string) any { return fields[p] }))
	return Result{Doc: doc, Problems: problems, Template: cfg.Template}, nil
}

// markHomes tells an AP which clients belong on it (0319): here, on each
// rule that names it, as no AP knows its own ID; and which clients' channels
// it keeps (0411): here in the rule's keep, where that names it. It is the
// manager's word, not a setting, so it is added after the schema's check,
// which knows no such field.
func markHomes(doc map[string]any, ap hierarchy.NodeID) {
	homes, _ := doc["homes"].(map[string]any)
	for _, h := range homes {
		rule, _ := h.(map[string]any)
		if list, _ := rule["aps"].([]any); rule != nil && slices.Contains(list, any(string(ap))) {
			rule["here"] = true
		}
		keep, _ := rule["keep"].(map[string]any)
		if list, _ := keep["aps"].([]any); keep != nil && slices.Contains(list, any(string(ap))) {
			keep["here"] = true
		}
	}
}

// Hostname makes an AP's name a hostname (0076): letters, digits and
// hyphens, any other character turned into a hyphen, at most 63, with no
// hyphen at either end. A name a rename gave is one already; one from
// before may not be.
func Hostname(name string) string {
	b := []byte(name)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			b[i] = '-'
		}
	}
	h := strings.Trim(string(b), "-")
	if len(h) > 63 {
		h = strings.TrimRight(h[:63], "-")
	}
	return h
}

// DefaultProbeInterval is the seconds between a tunnel's probes when none
// is set (0059): well inside the five minutes a concentrator keeps a quiet
// tunnel end it learned.
const DefaultProbeInterval = 30

// DefaultMTU is a tunnel's MTU when none is set (0056): what a 1500-byte
// path carries once VXLAN's headers are added, 50 bytes over IPv4 and 70
// over IPv6.
func DefaultMTU(address string) int {
	if strings.Contains(address, ":") {
		return 1430
	}
	return 1450
}

// sortedKeys is a map's keys, sorted.
func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Node checks what is resolved at one node as a partial config, by the
// schema's rules. The page guard uses it (0029). What a site sets of a
// network is not checked here as a network: it is a few fields over a
// profile's, which a site's own may be too (0442). Each AP's config checks
// the network whole, as profile and site make it.
func Node(s *change.State, sch *schema.Schema, tree change.TreeName, t *hierarchy.Tree, node hierarchy.NodeID, reveal Reveal) []string {
	values := map[string]any{}
	for p, r := range t.ResolveAll(node) {
		if p == hierarchy.ServicesPath || tree == change.Locations && strings.HasPrefix(string(p), "network.") {
			continue
		}
		values[string(p)] = r.Value
	}
	var problems []string
	doc, err := schema.Assemble(values, reveal)
	if err != nil {
		return append(problems, err.Error())
	}
	problems = append(problems, sch.Problems(jsonShape(doc))...)
	problems = append(problems, switchingProblems(jsonShape(doc))...)
	if problems == nil {
		problems = []string{}
	}
	return problems
}

// jsonShape passes a document through JSON so it holds only JSON types, as the
// AP will receive it.
func jsonShape(doc map[string]any) map[string]any {
	raw, err := json.Marshal(doc)
	if err != nil {
		return doc
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return doc
	}
	return out
}

// drop takes out of a network every field whose name begins with prefix.
func drop(net map[string]any, prefix string) {
	for f := range net {
		if strings.HasPrefix(f, prefix) {
			delete(net, f)
		}
	}
}

// switchingFields are a network's settings for switching between its
// transports (0022, 0061).
var switchingFields = []string{"transport.switching", "transport.ha", "transport.failback", "transport.holddown"}

// switchingProblem is the problem of a network that is to switch transports
// by itself and has no fallback to switch to (0061).
func switchingProblem(id string) string {
	return fmt.Sprintf("network.%s.transport.switching: automatic switching needs a fallback (0061)", id)
}

// switchingProblems refuses automatic switching for a network without a
// fallback (0061), as a folder sets them.
func switchingProblems(doc map[string]any) []string {
	nets, _ := doc["network"].(map[string]any)
	var out []string
	for _, id := range sortedKeys(nets) {
		n, _ := nets[id].(map[string]any)
		tr, _ := n["transport"].(map[string]any)
		if fb, _ := tr["fallback"].(map[string]any); tr["switching"] == "automatic" && fb["type"] == nil {
			out = append(out, switchingProblem(id))
		}
	}
	return out
}

// promote moves the fallback transport into the primary's place.
func promote(net map[string]any) {
	for f, v := range net {
		if rest, ok := strings.CutPrefix(f, "transport.fallback."); ok {
			net["transport.primary."+rest] = v
			delete(net, f)
		}
	}
}
