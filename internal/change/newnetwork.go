package change

import (
	"errors"
	"fmt"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A new network (0443). A network is its fields, network.<id>.*, wherever
// they are set, and what is set of one ID is laid together: a site's own
// network with the ID of a profile's is no new network but the site's
// setting of the profile's one (0442), now or once the site uses that
// profile; and a profile's new network with the ID of what a site sets
// takes those fields over its own. So a set that makes a network says so,
// in Network, and the manager makes it only where nothing it would be laid
// together with sets a field of that ID:
//
//   - a site's or an AP's own: no profile anywhere, and no site or AP above
//     it, it itself or below it;
//   - a profile's: no profile above it, it itself or below it (two profiles
//     apart may each have one of an ID, as they always could), and no site
//     or AP anywhere.

// ErrNetworkTaken refuses a new network whose ID another has.
var ErrNetworkTaken = fmt.Errorf("%w: a site or a profile has a network with that ID already", ErrInUse)

// ErrNotNewNetwork refuses a set that says it makes a network and sets
// other fields too.
var ErrNotNewNetwork = errors.New("a set that makes a network sets that network's fields alone")

// newNetworks checks each set, op or one of its batch, that says it makes a
// network: it sets that network's fields alone, and no field of that ID is
// set where it would be laid together with it.
func newNetworks(s *State, op Op) error {
	for _, sub := range append([]Op{op}, op.Ops...) {
		if sub.Kind != Set || sub.Network == "" {
			continue
		}
		prefix := "network." + sub.Network + "."
		for _, f := range sub.Fields() {
			if !strings.HasPrefix(string(f.Path), prefix) {
				return fmt.Errorf("%w: network.%s.*, not %s", ErrNotNewNetwork, sub.Network, f.Path)
			}
		}
		own, other := s.Org.Locations, s.Org.Services
		if sub.Tree == Services {
			own, other = other, own
		}
		taken := false
		own.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, _ hierarchy.Value) {
			taken = taken || (strings.HasPrefix(string(p), prefix) && (above(own, n, sub.Node) || above(own, sub.Node, n)))
		})
		other.EachSet(func(_ hierarchy.NodeID, p hierarchy.Path, _ hierarchy.Value) {
			taken = taken || strings.HasPrefix(string(p), prefix)
		})
		if taken {
			return fmt.Errorf("%w: %s", ErrNetworkTaken, sub.Network)
		}
	}
	return nil
}

// above says whether a is n or a node n is in, in t.
func above(t *hierarchy.Tree, a, n hierarchy.NodeID) bool {
	for seen := 0; n != "" && seen < 1000; seen++ {
		if n == a {
			return true
		}
		node, ok := t.Node(n)
		if !ok {
			return false
		}
		n = node.Parent
	}
	return false
}
