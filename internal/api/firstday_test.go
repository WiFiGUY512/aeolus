package api

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// kindsOf is the kinds of an AP's alerts, as GET /v1/alerts gives them.
func (f *fixture) kindsOf(ap string) string {
	f.t.Helper()
	code, body := f.do("GET", "/v1/alerts", "griff", nil)
	if code != 200 {
		f.t.Fatalf("%d %v", code, body)
	}
	var out []string
	for _, a := range body["alerts"].([]any) {
		if m := a.(map[string]any); m["ap"] == ap {
			out = append(out, m["kind"].(string))
		}
	}
	return strings.Join(out, " ")
}

// The country asked for as an AP is adopted (0487) is set on its site before
// it goes there, and not where the site has one already.
func TestCountryAtAdoption(t *testing.T) {
	f := newFixture(t)
	f.agents()
	f.api.WithInstall(Install{Script: []byte("x"), CertPEM: []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n")})
	ap, _ := f.enrolled()
	for _, c := range []struct{ site, country string }{{"house", "us"}, {"house", "ZZ"}, {"", "US"}} {
		if code, b := f.do("POST", "/v1/add/join", "griff", map[string]any{"address": "10.0.0.5", "host_key": "k", "site": c.site, "country": c.country}); code != 400 {
			t.Errorf("%+v: %d %v", c, code, b)
		}
	}
	at := netip.MustParseAddrPort("10.0.0.1:22")
	must(t, f.api.adds.begin(at, "griff", "house"))
	must(t, f.api.adoptAdded(at, []string{"bc:ff:4d:02:26:7a"}, "griff", "house", "", json.RawMessage(`"US"`), ""))
	of := func(node string) string {
		r, _ := f.log.Snapshot().Org.Locations.Resolve(hierarchy.NodeID(node), countryPath)
		s, _ := r.Value.(string)
		return s + " " + string(r.From)
	}
	if of(ap) != "US house" || of("example") != " " {
		t.Errorf("the AP's %q, the Org's %q", of(ap), of("example"))
	}
	if v, _ := f.log.Version(hierarchy.NodeID(ap)); v == 0 {
		t.Error("it has no config")
	}
	entries, err := f.log.OfKind(change.Move)
	must(t, err)
	set, err := f.log.OfKind(change.Set)
	must(t, err)
	if last := set[len(set)-1]; last.Op.Path != countryPath || last.Seq > entries[len(entries)-1].Seq {
		t.Errorf("set by change %d, moved by %d", last.Seq, entries[len(entries)-1].Seq)
	}
}

// A site that has a country keeps it (0487).
func TestCountryKept(t *testing.T) {
	f := newFixture(t)
	f.enrolled()
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "example", "path": "system.country", "value": "CA"}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	at := netip.MustParseAddrPort("10.0.0.1:22")
	must(t, f.api.adds.begin(at, "griff", "house"))
	must(t, f.api.adoptAdded(at, []string{"bc:ff:4d:02:26:7a"}, "griff", "house", "", json.RawMessage(`"US"`), ""))
	if r, _ := f.log.Snapshot().Org.Locations.Resolve("house", countryPath); r.Value != "CA" || r.From != "example" {
		t.Errorf("%+v", r)
	}
}

// What a new home's first day looks like (0487): the AP asks for a country
// until one is set, is not warned of its one network, nor of the links its
// own join and apply took, and is of any more.
func TestFirstDay(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	state := func() {
		t.Helper()
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 600,
			"radios": []any{map[string]any{"radio": "radio0", "band": "5g", "channel": 36, "width": 80, "clients": 0}},
			"on_air": []any{map[string]any{"interface": "lan", "management": true, "vlan": 20, "ssids": []any{"Home Wi-Fi"}}}}, nil); code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
	}
	state()
	if got := f.kindsOf(ap); got != "no-country" {
		t.Errorf("at first: %q", got)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "example", "path": "system.country", "value": "US"}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	if got := f.kindsOf(ap); got != "" {
		t.Errorf("with a country: %q", got)
	}

	lost := func(port string, at time.Time, changes int64) {
		t.Helper()
		must(t, f.conds.RecordUplinkMinutes([]conditions.UplinkMinute{{AP: hierarchy.NodeID(ap), At: at, Port: port, Up: true, Secs: 60, Changes: changes}}))
	}
	at := time.Now().Truncate(time.Minute)
	lost("eth0", at, 4)
	if got := f.kindsOf(ap); got != "" {
		t.Errorf("the join's own losses: %q", got)
	}
	lost("eth0", at.Add(-30*time.Minute), 4)
	if got := f.kindsOf(ap); got != "uplink-flaps" {
		t.Errorf("a cable's: %q", got)
	}
}

// An open network beside the home's, on the VLAN the AP is managed on, is
// warned of still (0487).
func TestOpenNetworkOnManagement(t *testing.T) {
	f := newFixture(t)
	ap, token, _ := f.adopted()
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "services", "node": "household", "values": map[string]any{
		"network.cafe.ssid": "Cafe", "network.cafe.security": "open", "network.cafe.transport.primary.type": "vlan", "network.cafe.transport.primary.vlan": 20}}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	v, _ := f.log.Version(hierarchy.NodeID(ap))
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": v, "uptime": 600,
		"on_air": []any{map[string]any{"interface": "lan", "management": true, "vlan": 20, "ssids": []any{"Cafe", "Home Wi-Fi"}}}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	if got := f.kindsOf(ap); got != "shared-with-wifi" {
		t.Errorf("alerts: %q", got)
	}
}
