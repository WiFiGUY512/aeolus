package change

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// An AP has a name, for people, and a hostname, which its network knows it
// by (0476). The hostname is a setting of the AP's own. Until it has one,
// as each AP before 0476, its hostname is its name's, made one (0076); the
// first rename sets it to what it was, so a rename never changes it.

// HostnamePath is the Locations field that holds an AP's hostname.
const HostnamePath hierarchy.Path = "system.hostname"

var (
	ErrHostnameAP    = errors.New("a hostname is one AP's own: set system.hostname on the AP, not on a site")
	ErrHostnameTaken = errors.New("another AP has that hostname")
)

// hostnameRE is a hostname label (RFC 1123).
var hostnameRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// asHostname makes a name a hostname (0076): letters, digits and hyphens,
// any other character turned into a hyphen, at most 63, with no hyphen at
// either end. Empty where nothing is left.
func asHostname(name string) string {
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

// HostnameOf is the hostname an AP is to have: its own, or its name's.
// Empty where it has neither, or is no AP.
func HostnameOf(t *hierarchy.Tree, ap hierarchy.NodeID) string {
	n, ok := t.Node(ap)
	if !ok || n.Kind != hierarchy.KindAP {
		return ""
	}
	if v, ok := t.Own(ap, HostnamePath); ok {
		if h, _ := v.(string); h != "" {
			return h
		}
	}
	return asHostname(n.Name)
}

// Complete fills in what the manager adds to a change before it is checked
// and logged: a rename of an AP with no hostname of its own keeps the one it
// has (0476). The entry then says all that it did, and replays the same.
func Complete(s *State, op Op) Op {
	op.Hostname = ""
	if s == nil || op.Kind != Rename || op.Tree != Locations {
		return op
	}
	t := s.Org.Locations
	if n, ok := t.Node(op.Node); !ok || n.Kind != hierarchy.KindAP {
		return op
	}
	if _, own := t.Own(op.Node, HostnamePath); own {
		return op
	}
	if op.Hostname = HostnameOf(t, op.Node); op.Hostname == "" {
		// A name with no letter or digit in it: its ID is a hostname.
		op.Hostname = asHostname(string(op.Node))
	}
	return op
}

// newHostnames refuses a hostname another AP has: two of one name answer to
// neither. Two that enrolled so are let be, and may be told apart here.
func newHostnames(s *State, op Op) error {
	for _, sub := range op.Ops {
		if err := newHostnames(s, sub); err != nil {
			return err
		}
	}
	if op.Kind != Set || op.Tree != Locations {
		return nil
	}
	for _, f := range op.Fields() {
		if f.Path != HostnamePath {
			continue
		}
		v, err := decode(f.Value)
		if err != nil {
			return err
		}
		h, _ := v.(string)
		for _, ap := range s.Org.Locations.APs() {
			if ap != op.Node && strings.EqualFold(HostnameOf(s.Org.Locations, ap), h) {
				return fmt.Errorf("%w: %s", ErrHostnameTaken, ap)
			}
		}
	}
	return nil
}
