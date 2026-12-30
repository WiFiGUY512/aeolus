package api

import (
	"context"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

// offers is a source that has what it is given.
type offers []firmware.Offer

func (offers) Name() string { return "a source" }
func (o offers) Offers(context.Context, firmware.Getter, string, string) ([]firmware.Offer, error) {
	return o, nil
}

// An AP on a build with no packages is brought to the newest published
// build of the same port, and one whose site names no release and has its
// packages is left as it is.
func TestUpdateFor(t *testing.T) {
	f := newFixture(t)
	st := f.log.Snapshot()
	ap := onboard.AP{Board: "arista,c-260", Release: "SNAPSHOT", Revision: "r1-abc", Build: "v2026.10.17.1-112-gaaaaaaa", Target: "ath79/generic"}
	if u, err := f.api.updateFor(t.Context(), st, "house", ap, packagesHere); u != nil || err != nil {
		t.Errorf("needs none: %+v %v", u, err)
	}
	if _, err := f.api.updateFor(t.Context(), st, "house", ap, packagesNone); err == nil {
		t.Error("no source to ask, and it can be adopted")
	}
	store, err := firmware.Open(t.TempDir())
	must(t, err)
	f.api.WithFirmware(store)
	newest := firmware.NameOf("SNAPSHOT", "r2-def", "v2026.10.17.1-274-gbbbbbbb")
	from := offers{
		{Release: "25.12.6-r33311-981c978eff", SHA256: "1"},
		{Release: firmware.NameOf("SNAPSHOT", "r3-fff", "v2026.10.17.1-287-gccccccc"), Build: "v2026.10.17.1-287-gccccccc", Testing: true, SHA256: "2"},
		{Release: newest, Build: "v2026.10.17.1-274-gbbbbbbb", SHA256: "3"},
	}
	f.api.WithFirmwareCatalog(firmware.NewCatalog([]firmware.Source{from}, nil, "aeolus-test"))
	if u, err := f.api.updateFor(t.Context(), st, "house", ap, packagesNone); err != nil || u == nil || u.release != newest || u.sum != "3" || u.offer == nil {
		t.Errorf("%+v %v", u, err)
	}
	f.api.WithFirmwareCatalog(firmware.NewCatalog([]firmware.Source{offers{}}, nil, "aeolus-test"))
	if _, err := f.api.updateFor(t.Context(), st, "house", ap, packagesNone); err == nil || !strings.Contains(err.Error(), "no other is published") {
		t.Errorf("nothing published: %v", err)
	}
}
