package api

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/eapi"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// asking stubs how the manager reads a switch, and keeps what it was asked:
// each switch's address, way, user and secret.
func (f *fixture) asking() func() []string {
	var mu sync.Mutex
	var asked []string
	f.api.switches.read = func(_ context.Context, host string, how switchHow) (*eapi.Switch, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, strings.Join([]string{host, how.login, how.way, how.user, how.password + how.community}, " "))
		if how.way != "eapi" {
			return nil, errors.New(host + " is to be read by SNMP")
		}
		return &eapi.Switch{Address: host, Hostname: host}, nil
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := asked
		asked = nil
		slices.Sort(out)
		return out
	}
}

// A switch login is made in the Library by an Org admin only, its secrets
// sealed and never shown; a switch is read with the one its site names,
// which only an Org admin names; one left without a secret keeps it; one
// in use is not taken away (0440).
func TestSwitchLogins(t *testing.T) {
	const pass, community = "Lab-Switch.Pass1", "lab-community-9"
	f := newFixture(t)
	f.adopted()
	asked := f.asking()
	login := func(as, id string, def map[string]any) (int, map[string]any) {
		op := map[string]any{"kind": "set-switch-login", "value": def}
		if id != "" {
			op["login"] = id
		}
		return f.change(as, op)
	}
	by := func(as, node, id string, addrs ...any) (int, map[string]any) {
		return f.change(as, map[string]any{"kind": "set", "tree": "locations", "node": node, "values": map[string]any{"system.switches.by." + id: addrs}})
	}
	lab := map[string]any{"name": "Lab switches", "way": "eapi", "user": "netops", "password": pass}
	if code, b := login("claude", "", lab); code != 403 {
		t.Fatalf("an operator made a login: %d %v", code, b)
	}
	code, b := login("griff", "", lab)
	if code != 200 {
		t.Fatalf("make: %d %v", code, b)
	}
	if raw, _ := json.Marshal(b); strings.Contains(string(raw), pass) {
		t.Fatalf("the password was said: %s", raw)
	}
	k, ok := f.log.Snapshot().Library.Login("lab-switches")
	if !ok || k.Name != "Lab switches" || k.User != "netops" || strings.Contains(string(k.Password), pass) || !strings.Contains(string(k.Password), "$sealed") {
		t.Fatalf("as kept: %+v %v", k, ok)
	}
	// Sent sealed, or as other than text, it is refused: a sealed value
	// is not moved from elsewhere.
	if code, b := login("griff", "lab-switches", map[string]any{"name": "x", "way": "eapi", "user": "u", "password": map[string]any{"$sealed": "AAAA"}}); code != 400 {
		t.Fatalf("sealed sent: %d %v", code, b)
	}
	code, b = f.do("GET", "/v1/library", "griff", nil)
	raw, _ := json.Marshal(b)
	if code != 200 || strings.Contains(string(raw), pass) || strings.Contains(string(raw), "$sealed") {
		t.Fatalf("library: %d %s", code, raw)
	}
	ls, _ := b["switch_logins"].([]any)
	if len(ls) != 1 {
		t.Fatalf("logins: %v", b["switch_logins"])
	}
	one := ls[0].(map[string]any)
	if u, _ := one["used"].([]any); one["id"] != "lab-switches" || one["way"] != "eapi" || one["can_edit"] != true || one["password"].(map[string]any)["sealed"] != true || u == nil || len(u) != 0 {
		t.Fatalf("login listed: %v", one)
	}

	// Naming a switch for a login is an Org admin's, not a site's admin's.
	if code, b := f.change("griff", map[string]any{"kind": "grant", "account": "tenant", "tree": "locations", "node": "office", "role": "admin"}); code != 200 {
		t.Fatalf("grant: %d %v", code, b)
	}
	if code, b := by("tenant", "office", "lab-switches", "sw9.example.com"); code != 403 {
		t.Fatalf("a site's admin named a switch: %d %v", code, b)
	}
	if code, b := by("griff", "office", "nosuch", "sw9.example.com"); code != 400 {
		t.Fatalf("named for no login: %d %v", code, b)
	}
	if code, b := by("griff", "office", "lab-switches", "sw9.example.com", "sw10.example.com:8443"); code != 200 {
		t.Fatalf("name: %d %v", code, b)
	}
	f.api.readSwitchPorts(context.Background())
	if got := asked(); !slices.Equal(got, []string{"sw10.example.com:8443 lab-switches eapi netops " + pass, "sw9.example.com lab-switches eapi netops " + pass}) {
		t.Fatalf("asked: %v", got)
	}

	// Changed with no password, it keeps its own.
	if code, b := login("griff", "lab-switches", map[string]any{"name": "Lab", "way": "eapi", "user": "aeolus"}); code != 200 {
		t.Fatalf("edit: %d %v", code, b)
	}
	f.api.readSwitchPorts(context.Background())
	if got := asked(); len(got) != 2 || !strings.HasSuffix(got[0], " aeolus "+pass) {
		t.Fatalf("asked after the edit: %v", got)
	}
	// Read by SNMP, it needs its community, and lets the password go.
	if code, b := login("griff", "lab-switches", map[string]any{"name": "Lab", "way": "snmp", "version": "2c"}); code != 400 {
		t.Fatalf("no community: %d %v", code, b)
	}
	if code, b := login("griff", "lab-switches", map[string]any{"name": "Lab", "way": "snmp", "version": "3", "user": "ro", "auth": "sha", "privacy": "aes", "auth_password": "short"}); code != 400 {
		t.Fatalf("a short auth password: %d %v", code, b)
	}
	if code, b := login("griff", "lab-switches", map[string]any{"name": "Lab", "way": "snmp", "version": "2c", "community": community}); code != 200 {
		t.Fatalf("to SNMP: %d %v", code, b)
	}
	if k, _ := f.log.Snapshot().Library.Login("lab-switches"); len(k.Password) != 0 || len(k.Community) == 0 {
		t.Fatalf("as SNMP: %+v", k)
	}
	f.api.readSwitchPorts(context.Background())
	if got := asked(); len(got) != 2 || !strings.HasSuffix(got[1], " lab-switches snmp  "+community) {
		t.Fatalf("asked by SNMP: %v", got)
	}

	// In use, it stays; let go, it goes.
	if code, b := f.change("griff", map[string]any{"kind": "remove-switch-login", "login": "lab-switches"}); code != 409 {
		t.Fatalf("removed in use: %d %v", code, b)
	}
	if code, b := f.change("griff", map[string]any{"kind": "unset", "tree": "locations", "node": "office", "path": "system.switches.by.lab-switches"}); code != 200 {
		t.Fatalf("unset: %d %v", code, b)
	}
	if code, b := f.change("griff", map[string]any{"kind": "remove-switch-login", "login": "lab-switches"}); code != 200 {
		t.Fatalf("remove: %d %v", code, b)
	}
	if code, b := f.change("griff", map[string]any{"kind": "remove-switch-login", "login": "lab-switches"}); code != 404 {
		t.Fatalf("removed twice: %d %v", code, b)
	}
}

// A site's own switch user and password move to the Library once the
// manager starts, sealed anew for the login, its switches read as before; a
// second site with the same login takes the one there; a second start moves
// nothing (0440).
func TestSwitchLoginMoved(t *testing.T) {
	const pass = "Read-Only.Pass1"
	f := newFixture(t)
	f.adopted()
	asked := f.asking()
	own := func(node string, addrs ...any) {
		t.Helper()
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": node, "values": map[string]any{
			"system.switches.addresses": addrs, "system.switches.user": "aeolus", "system.switches.password": pass}}); code != 200 {
			t.Fatalf("set: %d %v", code, b)
		}
	}
	own("office", "sw1.example.com", "sw2.example.com")
	own("house", "core.example.com")
	f.api.readSwitchPorts(context.Background())
	before := asked()
	if len(before) != 2 { // office's own hide house's, as they did
		t.Fatalf("asked before: %v", before)
	}
	f.api.MoveSwitchLogins()
	st := f.log.Snapshot()
	if ls := st.Library.Logins(); len(ls) != 1 || ls[0].ID != "aeolus" || ls[0].User != "aeolus" || ls[0].Way != "eapi" {
		t.Fatalf("logins: %+v", ls)
	}
	t1 := st.Org.Locations
	for node, want := range map[hierarchy.NodeID][]string{"office": {"sw1.example.com", "sw2.example.com"}, "house": {"core.example.com"}} {
		v, ok := t1.Own(node, "system.switches.addresses")
		if l, _ := t1.Own(node, change.SwitchesLogin); !ok || !slices.Equal(stringsOf(v), want) || l != "aeolus" {
			t.Fatalf("%s: %v %v, login %v", node, v, ok, l)
		}
		for _, p := range ownSwitchLogin[1:] {
			if _, ok := t1.Own(node, p); ok {
				t.Fatalf("%s keeps %s", node, p)
			}
		}
	}
	f.api.readSwitchPorts(context.Background())
	got := asked()
	// Office's own still hide house's, as a field set below does.
	want := []string{"sw1.example.com aeolus eapi aeolus " + pass, "sw2.example.com aeolus eapi aeolus " + pass}
	if !slices.Equal(got, want) {
		t.Fatalf("asked after: %v", got)
	}
	n := len(f.log.Snapshot().Library.Logins())
	f.api.MoveSwitchLogins()
	if len(f.log.Snapshot().Library.Logins()) != n {
		t.Fatal("moved again")
	}
	// The manager in its own name changes no login there is.
	op := change.Op{Kind: change.SetSwitchLogin, Login: "aeolus", Value: json.RawMessage(`{"name":"x","way":"eapi","user":"x"}`)}
	if _, err := f.log.Commit(change.SystemActor, "test", op); !errors.Is(err, change.ErrForbidden) {
		t.Fatalf("the manager changed a login: %v", err)
	}
}

// A site's switches are read with its login, set there or above; a switch
// picked a login of its own is read with that. Only an Org admin sets
// either, or the switches; a login that is a site's is not taken away
// (0440).
func TestSwitchLoginSiteWide(t *testing.T) {
	const one, two = "Site-Login.Pass1", "Own-Login.Pass2"
	f := newFixture(t)
	f.adopted()
	asked := f.asking()
	ok := func(as string, op map[string]any) {
		t.Helper()
		if code, b := f.change(as, op); code != 200 {
			t.Fatalf("%v: %d %v", op, code, b)
		}
	}
	set := func(node string, values map[string]any) map[string]any {
		return map[string]any{"kind": "set", "tree": "locations", "node": node, "values": values}
	}
	ok("griff", map[string]any{"kind": "set-switch-login", "value": map[string]any{"name": "Site", "way": "eapi", "user": "netops", "password": one}})
	ok("griff", map[string]any{"kind": "set-switch-login", "value": map[string]any{"name": "Own", "way": "eapi", "user": "other", "password": two}})
	ok("griff", map[string]any{"kind": "grant", "account": "tenant", "tree": "locations", "node": "office", "role": "admin"})
	for _, v := range []map[string]any{{"system.switches.login": "site"}, {"system.switches.addresses": []any{"evil.example"}}} {
		if code, b := f.change("tenant", set("office", v)); code != 403 {
			t.Fatalf("a site's admin set %v: %d %v", v, code, b)
		}
	}
	if code, b := f.change("griff", set("example", map[string]any{"system.switches.login": "nosuch"})); code != 400 {
		t.Fatalf("a login the Library has not: %d %v", code, b)
	}
	// Set at the Org, it is every site's.
	ok("griff", set("example", map[string]any{"system.switches.login": "site"}))
	ok("griff", set("office", map[string]any{"system.switches.addresses": []any{"sw1.example.com", "sw2.example.com"}}))
	f.api.readSwitchPorts(context.Background())
	if got := asked(); !slices.Equal(got, []string{"sw1.example.com site eapi netops " + one, "sw2.example.com site eapi netops " + one}) {
		t.Fatalf("asked with the site's: %v", got)
	}
	// One switch picked a login of its own.
	ok("griff", set("office", map[string]any{"system.switches.by.own": []any{"sw2.example.com"}}))
	f.api.readSwitchPorts(context.Background())
	if got := asked(); !slices.Equal(got, []string{"sw1.example.com site eapi netops " + one, "sw2.example.com own eapi other " + two}) {
		t.Fatalf("asked with its own: %v", got)
	}
	_, b := f.do("GET", "/v1/switches?under=office", "griff", nil)
	for _, x := range b["switches"].([]any) {
		sw := x.(map[string]any)
		if want := map[string]string{"sw1.example.com": "site", "sw2.example.com": "own"}[sw["address"].(string)]; sw["login"] != want ||
			sw["login_for"] != map[string]string{"site": "site", "own": "switch"}[want] {
			t.Fatalf("listed: %v", sw)
		}
	}
	_, b = f.do("GET", "/v1/library", "griff", nil)
	for _, x := range b["switch_logins"].([]any) {
		k := x.(map[string]any)
		u, _ := json.Marshal(k["used"])
		if want := map[any]string{"site": `[{"node":"example","site":true}]`, "own": `[{"node":"office","switches":["sw2.example.com"]}]`}[k["id"]]; string(u) != want {
			t.Fatalf("%v used by %s", k["id"], u)
		}
	}
	code, b := f.change("griff", map[string]any{"kind": "remove-switch-login", "login": "site"})
	if msg, _ := b["error"].(string); code != 409 || !strings.Contains(msg, "Example (its switches' login)") {
		t.Fatalf("removed the site's: %d %v", code, b)
	}
	// None for the rest: the one of its own is still read, and the rest
	// are said not to be.
	ok("griff", map[string]any{"kind": "unset", "tree": "locations", "node": "example", "path": "system.switches.login"})
	f.api.readSwitchPorts(context.Background())
	if got := asked(); !slices.Equal(got, []string{"sw2.example.com own eapi other " + two}) {
		t.Fatalf("asked with none for the site: %v", got)
	}
	ap := f.log.Snapshot().Org.Locations.APs()[0]
	if _, why := f.api.switchesFor(f.log.Snapshot(), ap, map[string]*switchHow{}); !strings.Contains(why, "no login is picked") {
		t.Fatalf("said: %q", why)
	}
}
