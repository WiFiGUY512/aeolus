package change

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// ExitsPrefix starts the Locations fields that say what each port or modem
// of an AP is as a way out (0481).
const ExitsPrefix = "exits."

// ErrExitsAP refuses them on a site: its APs have ports of other names.
var ErrExitsAP = errors.New("a way out is a port or modem of one AP or one model: set exits on the AP or in an AP template, not on a site")

// oneLines are the fields of a way out that are one line's own, a sign-in,
// a PIN or an address: no template's, as every AP of the model would have
// the same.
var oneLines = []string{".pin", ".user", ".password", ".address", ".router"}

// GatewaysPrefix starts the Locations fields of the Gateway profiles (0481).
const GatewaysPrefix = "gateways."

// movesGateway says whether a change is one the manager makes in turning a
// gateway set up under 0470 into a profile and the interfaces that have it
// (0481): a profile the Org has not, made there; the interfaces of an AP
// that is such a gateway; or that AP's own connections let go.
func movesGateway(s *State, op Op) bool {
	if op.Tree != Locations || op.Path != "" {
		return false
	}
	t := s.Org.Locations
	all := func(prefix string, paths []hierarchy.Path) bool {
		for _, p := range paths {
			if !strings.HasPrefix(string(p), prefix) {
				return false
			}
		}
		return len(paths) > 0
	}
	if op.Kind == Unset {
		on, _ := t.Own(op.Node, GatewayPath+".enabled")
		return on == true && all(GatewayPath+".", op.Paths)
	}
	paths := slices.Collect(maps.Keys(op.Values))
	if op.Node != t.Root() {
		on, _ := t.Own(op.Node, GatewayPath+".enabled")
		return on == true && all(ExitsPrefix, paths)
	}
	if !all(GatewaysPrefix, paths) {
		return false
	}
	new := true
	t.EachSet(func(_ hierarchy.NodeID, p hierarchy.Path, _ hierarchy.Value) {
		for _, q := range paths {
			if GatewayProfileOf(p) != "" && GatewayProfileOf(p) == GatewayProfileOf(q) {
				new = false
			}
		}
	})
	return new
}

// GatewayProfileOf is the ID of the Gateway profile a field is of, or "".
func GatewayProfileOf(p hierarchy.Path) string {
	rest, ok := strings.CutPrefix(string(p), GatewaysPrefix)
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, ".")
	return id
}
