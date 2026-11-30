package api

import (
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Where an AP is in Locations: the folders it is in, the outermost first,
// the Org itself left out.
func TestPlaceOfAnAP(t *testing.T) {
	tree := hierarchy.NewTree("org", "Org", true)
	must(t, tree.AddFolder("house", "Home", "org"))
	must(t, tree.AddFolder("office", "Office", "house"))
	must(t, tree.AddAP("ap-1", "OfficeAP", "office"))
	must(t, tree.AddAP("ap-2", "Loose", "org"))
	said := func(ap hierarchy.NodeID) string {
		var names []string
		for _, p := range placeOf(tree, ap) {
			names = append(names, string(p.ID)+"="+p.Name)
		}
		return strings.Join(names, " > ")
	}
	if got := said("ap-1"); got != "house=Home > office=Office" {
		t.Errorf("an AP two folders down: %q", got)
	}
	if got := said("ap-2"); got != "" {
		t.Errorf("an AP in the Org itself: %q", got)
	}
	if got := placeOf(tree, "none"); got == nil || len(got) != 0 {
		t.Errorf("no such AP: %v", got)
	}
}
