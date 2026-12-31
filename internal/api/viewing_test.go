package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/access"
)

// seen asks the viewing listener's handler for a path, as a caller at an
// address, with any headers, and gives the status and the answer.
func (f *fixture) seen(method, path, from string, header map[string]string) (int, map[string]any, http.Header) {
	f.t.Helper()
	answers, err := ParseViewingFrom("172.30.32.2, 2001:db8::/64")
	must(f.t, err)
	h := f.api.Viewing(f.api.Handler(), answers)
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.RemoteAddr = from
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Header()
}

const supervisor = "172.30.32.2:41234"

// The viewing listener (0464): whoever calls it from where it answers is
// a viewer of the whole Org, with no sign-in, and nothing else whatever
// they send.
func TestTheViewingListenerIsAViewerAndNoMore(t *testing.T) {
	f := newFixture(t)
	code, who, _ := f.seen("GET", "/v1/whoami", supervisor, nil)
	if code != 200 || who["account"] != string(Viewer) || who["owner"] != false || who["has_password"] != false {
		t.Fatalf("whoami = %d %v", code, who)
	}
	if _, ok := who["viewing"].(map[string]any); !ok {
		t.Fatalf("whoami does not say the page is for viewing: %v", who)
	}
	grants, _ := who["grants"].([]any)
	if len(grants) != 2 {
		t.Fatalf("grants = %v", grants)
	}
	for _, g := range grants {
		if g.(map[string]any)["role"] != "viewer" || g.(map[string]any)["node"] != "example" {
			t.Fatalf("grant = %v", g)
		}
	}
	if any, _ := who["anywhere"].([]any); len(any) != 1 || any[0] != string(access.View) {
		t.Fatalf("rights anywhere = %v", who["anywhere"])
	}
	// The manager's own pages say no such thing of their callers.
	if _, own := f.do("GET", "/v1/whoami", "griff", nil); own["viewing"] != nil {
		t.Fatalf("the manager's own listener says viewing: %v", own["viewing"])
	}

	// An admin's token, or a session's cookie, gets it nothing more.
	for name, header := range map[string]map[string]string{
		"an owner's token": {"Authorization": "Bearer " + f.tokens["griff"]},
		"a cookie":         {"Cookie": SessionCookie + "=anything", SessionHeader: "1"},
	} {
		if _, who, _ := f.seen("GET", "/v1/whoami", supervisor, header); who["account"] != string(Viewer) {
			t.Fatalf("with %s it is %v", name, who["account"])
		}
		// Of the Org's people it sees none, and may add none.
		code, people, _ := f.seen("GET", "/v1/accounts", supervisor, header)
		if list, _ := people["accounts"].([]any); code != 200 || len(list) != 1 || list[0].(map[string]any)["account"] != string(Viewer) || people["may_add"] != false {
			t.Fatalf("with %s the accounts are %d %v", name, code, people)
		}
		for _, p := range []string{"/v1/accounts/griff", "/v1/system/certificate", "/v1/backups"} {
			if code, _, _ := f.seen("GET", p, supervisor, header); code != 403 && code != 404 {
				t.Fatalf("with %s, GET %s = %d", name, p, code)
			}
		}
	}
	// It reads what a viewer of the whole Org reads, a network's passphrase
	// not among it.
	code, tree, _ := f.seen("GET", "/v1/trees/locations", supervisor, nil)
	if nodes, _ := tree["nodes"].([]any); code != 200 || len(nodes) < 4 {
		t.Fatalf("locations = %d %v", code, tree)
	}
	code, node, _ := f.seen("GET", "/v1/trees/services/nodes/household", supervisor, nil)
	if raw, _ := json.Marshal(node); code != 200 || strings.Contains(string(raw), passphrase) {
		t.Fatalf("a profile = %d, passphrase shown: %v", code, strings.Contains(string(raw), passphrase))
	}

	// Nothing is changed through it, by any method, with any token.
	owner := map[string]string{"Authorization": "Bearer " + f.tokens["griff"], "Content-Type": "application/json"}
	before := f.log.Seq()
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, p := range []string{"/v1/changes", "/v1/session", "/v1/accounts", "/v1/clients/aa:bb:cc:00:00:01/name", "/v1/tokens"} {
			code, _, hd := f.seen(m, p, supervisor, owner)
			if code != http.StatusMethodNotAllowed || hd.Get("Allow") != "GET, HEAD" || hd.Get("Set-Cookie") != "" {
				t.Fatalf("%s %s = %d, Allow %q, cookie %q", m, p, code, hd.Get("Allow"), hd.Get("Set-Cookie"))
			}
		}
	}
	if f.log.Seq() != before {
		t.Fatalf("the change log moved: %d to %d", before, f.log.Seq())
	}

	// What APs ask, a terminal, an invite, signing in and the installer are
	// not there at all.
	for _, p := range []string{"/install", "/install/manager.crt", "/v1/ap/config", "/v1/ap/agent", "/v1/ap", "/v1/terminal/x", "/v1/register/abc",
		"/v1/session", "/mcp", "/feeds/x", "/ui/terminal.html", "/v1/../install", "//v1/ap/config"} {
		if code, _, _ := f.seen("GET", p, supervisor, owner); code != 404 {
			t.Fatalf("GET %s = %d", p, code)
		}
	}

	// Only the addresses it was told of are answered: not another app on
	// the same network, not the LAN, whatever they send.
	for _, from := range []string{"172.30.33.5:5000", "172.30.32.1:5000", "192.168.20.9:5000", "127.0.0.1:5000", "[2001:db9::1]:5000", "nonsense"} {
		if code, _, _ := f.seen("GET", "/v1/whoami", from, owner); code != 403 {
			t.Fatalf("from %s = %d", from, code)
		}
		if code, _, _ := f.seen("GET", "/healthz", from, nil); code != 403 {
			t.Fatalf("health from %s = %d", from, code)
		}
	}
	for _, from := range []string{"[2001:db8::7]:5000", "[::ffff:172.30.32.2]:5000"} {
		if code, _, _ := f.seen("GET", "/v1/whoami", from, nil); code != 200 {
			t.Fatalf("from %s = %d", from, code)
		}
	}

	// The Viewer is no account: the Org does not hold it, nobody is told of
	// it, and none can be made by its ID.
	if _, ok := f.log.Snapshot().Access.Account(Viewer); ok {
		t.Fatal("the Org holds the Viewer as an account")
	}
	for _, g := range f.log.Snapshot().Access.Grants() {
		if g.Account == Viewer {
			t.Fatalf("the Org holds a grant of the Viewer's: %v", g)
		}
	}
	_, list := f.do("GET", "/v1/accounts", "griff", nil)
	if raw, _ := json.Marshal(list); strings.Contains(string(raw), string(Viewer)) {
		t.Fatalf("the accounts list the Viewer: %s", raw)
	}
	if code, body := f.do("POST", "/v1/accounts", "griff", map[string]any{"account": string(Viewer), "name": "x"}); code != 400 {
		t.Fatalf("an account made with the Viewer's ID: %d %v", code, body)
	}

	// What changes in the Org is seen at the next read.
	if code, body := f.change("griff", map[string]any{"kind": "add-folder", "tree": "locations", "node": "barn", "parent": "house", "name": "Barn"}); code != 200 {
		t.Fatalf("add a folder: %d %v", code, body)
	}
	if code, _, _ := f.seen("GET", "/v1/trees/locations/nodes/barn", supervisor, nil); code != 200 {
		t.Fatalf("the new folder is not seen: %d", code)
	}
}

func TestViewingFromIsToldExactly(t *testing.T) {
	for _, bad := range []string{"", " , ", "supervisor", "172.30.32.2:80", "172.30.32.0/33"} {
		if _, err := ParseViewingFrom(bad); err == nil {
			t.Fatalf("%q was taken", bad)
		}
	}
	got, err := ParseViewingFrom(" 172.30.32.2 ,fd00::/8,10.1.2.3/24")
	if err != nil || len(got) != 3 || got[0].String() != "172.30.32.2/32" || got[2].String() != "10.1.2.0/24" {
		t.Fatalf("%v %v", got, err)
	}
}

// Every read the API has is answered for the Viewer as it is for an
// account that is a viewer at the top of both trees: a handler that looked
// its caller up again in the Org's own accounts would refuse the Viewer,
// and one added later is covered here by being a route.
func TestTheViewerReadsWhatAViewerAccountReads(t *testing.T) {
	f := newFixture(t)
	f.enrolled()
	for _, op := range []map[string]any{
		{"kind": "add-account", "account": "looker", "name": "Looker"},
		{"kind": "grant", "account": "looker", "tree": "locations", "node": "example", "role": "viewer"},
		{"kind": "grant", "account": "looker", "tree": "services", "node": "example", "role": "viewer"},
	} {
		if code, body := f.change("griff", op); code != 200 {
			t.Fatalf("%v: %d %v", op, code, body)
		}
	}
	code, body := f.do("POST", "/v1/tokens", "griff", map[string]any{"account": "looker", "reason": "test"})
	token, _ := body["token"].(string)
	if code != 200 || token == "" {
		t.Fatalf("a token for the viewer account: %d %v", code, body)
	}
	f.tokens["looker"] = token

	src, err := os.ReadFile("api.go")
	must(t, err)
	fill := strings.NewReplacer("{tree}", "locations", "{node}", "house", "{ap}", "office-ap", "{mac}", "aa:bb:cc:00:00:01",
		"{account}", "looker", "{id}", "1", "{name}", "x", "{sha256}", strings.Repeat("0", 64), "{code}", "x", "{kind}", "x", "{scope}", "example")
	n, answered := 0, 0
	for _, m := range regexp.MustCompile(`"GET (/v1/[^"]*)"`).FindAllStringSubmatch(string(src), -1) {
		p := fill.Replace(m[1])
		// Held open, or asked of a service outside: not a read to compare.
		if strings.HasSuffix(p, "/live") || strings.HasPrefix(p, "/v1/map/") || !viewOpen(p) {
			continue
		}
		if strings.Contains(p, "{") {
			t.Fatalf("%s: a path value this test does not fill", m[1])
		}
		req, err := http.NewRequest("GET", f.url+p, nil)
		must(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		must(t, err)
		resp.Body.Close()
		got, _, _ := f.seen("GET", p, supervisor, nil)
		if got != resp.StatusCode {
			t.Errorf("GET %s: the Viewer %d, a viewer account %d", m[1], got, resp.StatusCode)
		}
		n++
		if got == 200 {
			answered++
		}
	}
	// Most of them are answered: a comparison of refusals would show little.
	t.Logf("%d reads compared, %d of them answered with 200", n, answered)
	if n < 60 || answered < 40 {
		t.Fatalf("%d reads compared, %d answered", n, answered)
	}
}
