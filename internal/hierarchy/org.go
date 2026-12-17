package hierarchy

import (
	"fmt"
	"sort"
	"strings"
)

// ServicesPath is the Locations field that names the service folders an AP
// offers (0013). It inherits like any other field.
const ServicesPath Path = "services"

// networkPrefix starts every network field in the Services tree:
// "network.<id>.<field>".
const networkPrefix = "network."

// Org holds the two trees (0013).
type Org struct {
	Locations *Tree
	Services  *Tree
}

// NewOrg returns an Org with empty Locations and Services trees.
func NewOrg(id NodeID, name string) *Org {
	return &Org{
		Locations: NewTree(id, name, true),
		Services:  NewTree(id, name, false),
	}
}

// Clone returns an independent copy of the Org.
func (o *Org) Clone() *Org {
	return &Org{Locations: o.Locations.Clone(), Services: o.Services.Clone()}
}

// AssignServices sets which service folders apply at a Locations node.
func (o *Org) AssignServices(at NodeID, folders []NodeID) error {
	for _, f := range folders {
		if _, ok := o.Services.Node(f); !ok {
			return fmt.Errorf("%w: profile %s", ErrNotFound, f)
		}
	}
	return o.Locations.Set(at, ServicesPath, append([]NodeID(nil), folders...))
}

// NetworkConflictError reports two assigned service folders that both provide
// the same network to one AP.
type NetworkConflictError struct {
	Network string
	A, B    NodeID
}

// Error says which network two service folders both provide.
func (e *NetworkConflictError) Error() string {
	return fmt.Sprintf("network %s is provided by both %s and %s", e.Network, e.A, e.B)
}

// APConfig is everything an AP resolves to, with where each value came from.
// The manager keeps the origins for the UI; an AP only receives the values.
type APConfig struct {
	AP NodeID
	// Unassigned: the AP sits in an isolated folder such as Landing Zone and
	// gets no config (0032).
	Unassigned bool
	Location   map[Path]Resolved
	Services   []NodeID
	Networks   map[string]Network
	// Template is the AP template the AP takes (0085), if any. The Org
	// resolves no templates; the change package's State does.
	Template *TemplateUse
}

// TemplateUse is the AP template an AP takes (0085): the template, the node
// that picks it, and the template's fields that something else replaces at
// the AP, each with the node that sets what replaces it, and that value.
type TemplateUse struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	At       NodeID     `json:"at"`
	Replaced []Override `json:"replaced"`
}

// Network is one network's fields as resolved at the service folder that
// provides it, with what the AP's sites set of it over those (0442). Site
// says the network is a site's own, which no profile of the AP's has: From
// is then the Locations node that names its SSID.
type Network struct {
	From   NodeID
	Site   bool
	Fields map[string]Resolved
}

// ResolveAP resolves an AP's Location fields, then the networks of every
// service folder assigned to it, with what its sites set of them (0442).
func (o *Org) ResolveAP(ap NodeID) (APConfig, error) {
	n, ok := o.Locations.Node(ap)
	if !ok || n.Kind != KindAP {
		return APConfig{}, fmt.Errorf("%w: AP %s", ErrNotFound, ap)
	}
	cfg := APConfig{AP: ap, Location: o.Locations.ResolveAll(ap), Networks: map[string]Network{}}
	if o.Locations.InIsolated(ap) {
		cfg.Unassigned = true
		return cfg, nil
	}
	delete(cfg.Location, ServicesPath)
	services, networks, err := o.networksAt(ap, cfg.Location)
	if err != nil {
		return APConfig{}, err
	}
	cfg.Services, cfg.Networks = services, networks
	for p := range cfg.Location {
		if _, _, ok := splitNetworkPath(p); ok {
			delete(cfg.Location, p)
		}
	}
	return cfg, nil
}

// NetworksAt is the networks a Locations node offers, as ResolveAP has them
// for an AP there: its profiles' and its sites' (0442), and the profiles.
func (o *Org) NetworksAt(node NodeID) ([]NodeID, map[string]Network, error) {
	if _, ok := o.Locations.Node(node); !ok {
		return nil, nil, fmt.Errorf("%w: %s", ErrNotFound, node)
	}
	return o.networksAt(node, o.Locations.ResolveAll(node))
}

// networksAt gathers the networks of the profiles a Locations node takes,
// then lays what its sites set of networks over them (0442), from fields,
// the node's resolved ones. A site's value replaces a profile's, but not
// one the profile locks. A network no profile here has is a site's own
// where a site names its SSID; what a site sets of a network that is
// neither, as one a profile no longer has or that the profiles here do not
// offer, reaches no AP.
func (o *Org) networksAt(node NodeID, fields map[Path]Resolved) ([]NodeID, map[string]Network, error) {
	var services []NodeID
	networks := map[string]Network{}
	if r, ok := o.Locations.Resolve(node, ServicesPath); ok {
		folders, ok := r.Value.([]NodeID)
		if !ok {
			return nil, nil, fmt.Errorf("%s at %s is not a list of profiles", ServicesPath, r.From)
		}
		services = folders
	}
	for _, f := range services {
		if _, ok := o.Services.Node(f); !ok {
			return nil, nil, fmt.Errorf("%w: profile %s", ErrNotFound, f)
		}
		for p, r := range o.Services.ResolveAll(f) {
			id, field, ok := splitNetworkPath(p)
			if !ok {
				continue
			}
			net, seen := networks[id]
			if seen && net.From != f {
				return nil, nil, &NetworkConflictError{Network: id, A: net.From, B: f}
			}
			if !seen {
				net = Network{From: f, Fields: map[string]Resolved{}}
			}
			net.Fields[field] = r
			networks[id] = net
		}
	}
	own := map[string]map[string]Resolved{}
	for p, r := range fields {
		id, field, ok := splitNetworkPath(p)
		if !ok {
			continue
		}
		if own[id] == nil {
			own[id] = map[string]Resolved{}
		}
		own[id][field] = r
	}
	for id, set := range own {
		net, ok := networks[id]
		if !ok {
			ssid, named := set["ssid"]
			if !named {
				continue
			}
			net = Network{From: ssid.From, Site: true, Fields: map[string]Resolved{}}
		}
		for field, r := range set {
			if cur, has := net.Fields[field]; has && cur.Origin == OriginLocked {
				continue
			}
			net.Fields[field] = r
		}
		networks[id] = net
	}
	return services, networks, nil
}

// EachNetworkSet calls fn for every network field set in either tree: the
// profiles' first, then what sites and APs set (0442), in no order within
// each. A node's ID is said without its tree: one ID may be in both.
func (o *Org) EachNetworkSet(fn func(node NodeID, p Path, v Value)) {
	for _, t := range []*Tree{o.Services, o.Locations} {
		t.EachSet(func(n NodeID, p Path, v Value) {
			if strings.HasPrefix(string(p), networkPrefix) {
				fn(n, p, v)
			}
		})
	}
}

// NetworkIDs returns the networks in an APConfig, sorted.
func (c APConfig) NetworkIDs() []string {
	ids := make([]string, 0, len(c.Networks))
	for id := range c.Networks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// splitNetworkPath splits a path of a network's field, network.<id>.<field>,
// into the network and the field: not ok for any other path.
func splitNetworkPath(p Path) (id, field string, ok bool) {
	rest, ok := strings.CutPrefix(string(p), networkPrefix)
	if !ok {
		return "", "", false
	}
	id, field, ok = strings.Cut(rest, ".")
	return id, field, ok && id != "" && field != ""
}
