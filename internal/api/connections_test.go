package api

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A client's attempts to come online (0118): an AP reports them, the
// manager keeps each once and every client for good, and a person reads a
// client's history back.
func TestClientConnections(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	now := time.Now().UnixMilli()
	const mac = "72:bb:66:9f:76:94"
	yes, ms := true, 12
	online := map[string]any{
		"mac": mac, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g",
		"started": now - 60000, "took_ms": 302, "outcome": "online", "stage": "internet", "reason": "",
		"address": "192.168.20.61", "host": "Owners-iPhone", "signal": -52,
		"probes": []any{map[string]any{"ap": "", "band": "5g", "signal": -40}, map[string]any{"ap": "192.168.1.38", "band": "", "signal": -85}},
		"events": []any{
			map[string]any{"t": 0, "stage": "auth", "what": "authenticated", "ok": yes},
			map[string]any{"t": 4, "stage": "assoc", "what": "associated", "ok": yes},
			map[string]any{"t": 31, "stage": "key", "what": "let on to the network", "ok": yes},
			map[string]any{"t": 230, "stage": "dhcp", "what": "given 192.168.20.61", "ok": yes, "server": "192.168.20.1", "router": "192.168.20.1", "dns": "192.168.20.1 9.9.9.9"},
			map[string]any{"t": 302, "stage": "gateway", "what": "192.168.20.1, its gateway, answers", "ok": yes, "holder": "d4:01:c3:00:00:01"},
			map[string]any{"t": 362, "stage": "dns", "what": "192.168.20.1 answers captive.apple.com: 2 records", "ok": yes, "ms": ms},
		},
	}
	failed := map[string]any{
		"mac": mac, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g",
		"started": now - 30000, "took_ms": 4200, "outcome": "failed", "stage": "key", "reason": "wrong passphrase",
		"events": []any{
			map[string]any{"t": 0, "stage": "auth", "what": "authenticated", "ok": yes},
			map[string]any{"t": 1100, "stage": "key", "what": "wrong passphrase", "ok": false},
			map[string]any{"t": 4200, "stage": "end", "what": "deauthenticated due to local deauth request"},
		},
	}
	bad := map[string]any{"mac": "72:BB:66:9F:76:94", "bss": "phy0-ap0", "started": now, "outcome": "online", "stage": "dns", "events": []any{}}
	post := func(list ...any) (int, map[string]any) {
		code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": list}, nil)
		return code, body
	}
	code, body := post(online, bad, failed)
	if code != 200 || body["recorded"] != float64(2) || body["refused"] != float64(1) || !strings.Contains(body["why"].(string), "MAC") {
		t.Fatalf("two good and one bad: %d %v", code, body)
	}
	// Sent again, as after an agent restarts, nothing is kept twice.
	if code, body := post(online, failed); code != 200 || body["recorded"] != float64(0) {
		t.Fatalf("sent again: %d %v", code, body)
	}

	_, got := f.do("GET", "/v1/clients/"+mac+"/connections", "griff", nil)
	list := got["connections"].([]any)
	if len(list) != 2 {
		t.Fatalf("connections = %v", got)
	}
	first, second := list[0].(map[string]any), list[1].(map[string]any)
	if first["outcome"] != "failed" || first["stage"] != "key" || first["reason"] != "wrong passphrase" || first["ap"] != ap ||
		second["outcome"] != "online" || second["took_ms"] != float64(302) {
		t.Fatalf("the latest first: %v", list)
	}
	rec := second["record"].(map[string]any)
	if len(rec["events"].([]any)) != 6 || rec["signal"] != float64(-52) || len(rec["probes"].([]any)) != 2 {
		t.Fatalf("record = %v", rec)
	}
	cl := got["client"].(map[string]any)
	if cl["attempts"] != float64(2) || cl["failed"] != float64(1) || cl["host"] != "Owners-iPhone" || cl["address"] != "192.168.20.61" ||
		cl["last_outcome"] != "failed" || cl["ap"] != ap {
		t.Fatalf("client = %v", cl)
	}
	// Paging back from the latest's start gives the one before it.
	_, older := f.do("GET", "/v1/clients/"+mac+"/connections?limit=1&before="+first["started"].(string), "griff", nil)
	if l := older["connections"].([]any); len(l) != 1 || l[0].(map[string]any)["outcome"] != "online" {
		t.Fatalf("before the latest: %v", older)
	}
	// Its failures alone (0330): of one outcome, from a time, below a node.
	_, fails := f.do("GET", "/v1/clients/"+mac+"/connections?outcome=failed", "griff", nil)
	if l := fails["connections"].([]any); len(l) != 1 || l[0].(map[string]any)["reason"] != "wrong passphrase" {
		t.Fatalf("failed alone: %v", fails)
	}
	since := url.QueryEscape(time.UnixMilli(now - 45000).UTC().Format(time.RFC3339Nano))
	if _, l := f.do("GET", "/v1/clients/"+mac+"/connections?since="+since, "griff", nil); len(l["connections"].([]any)) != 1 {
		t.Fatalf("since 45 s ago: %v", l)
	}
	if _, l := f.do("GET", "/v1/clients/"+mac+"/connections?outcome=failed&under="+string(ap), "griff", nil); len(l["connections"].([]any)) != 1 {
		t.Fatalf("under its AP: %v", l)
	}
	if code, _ := f.do("GET", "/v1/clients/"+mac+"/connections?outcome=bad", "griff", nil); code != 400 {
		t.Fatalf("outcome=bad: %d", code)
	}
	if code, _ := f.do("GET", "/v1/clients/"+mac+"/connections?since=yesterday", "griff", nil); code != 400 {
		t.Fatalf("since=yesterday: %d", code)
	}

	// A state report says who it signed in as, and sees it again; one seen
	// only there, never trying to come online, is a client too.
	client := func(m, user string) map[string]any {
		return map[string]any{"mac": m, "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -60, "signal_avg": -60,
			"tx_rate": 400, "rx_rate": 300, "connected": 60, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1, "user": user}
	}
	if code, _, _ := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60,
		"clients": []any{client(mac, "aeolus-test"), client("02:00:00:00:00:07", "")}}, nil); code != 200 {
		t.Fatalf("state: %d", code)
	}
	_, all := f.do("GET", "/v1/clients", "griff", nil)
	if all["total"] != float64(2) || len(all["clients"].([]any)) != 2 {
		t.Fatalf("clients = %v", all)
	}
	_, found := f.do("GET", "/v1/clients?q=AEOLUS-test", "griff", nil)
	hit := found["clients"].([]any)
	if len(hit) != 1 || hit[0].(map[string]any)["mac"] != mac || hit[0].(map[string]any)["user"] != "aeolus-test" ||
		hit[0].(map[string]any)["attempts"] != float64(2) || hit[0].(map[string]any)["ap_name"] == "" {
		t.Fatalf("found by user = %v", found)
	}
	// Seen again by a report, how its latest attempt went is still known.
	if hit[0].(map[string]any)["last_outcome"] != "failed" {
		t.Fatalf("its latest attempt, after a report saw it = %v", hit[0])
	}
	// Its joins over the last hours, beside its count since it was first
	// seen: an attempt three hours ago is in a day's, not in an hour's.
	old := map[string]any{"mac": mac, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g",
		"started": now - 3*3600*1000, "took_ms": 300, "outcome": "online", "stage": "internet", "reason": "", "events": []any{}}
	if code, body := post(old); code != 200 || body["recorded"] != float64(1) {
		t.Fatalf("an attempt three hours ago: %d %v", code, body)
	}
	recent := func(hours int) map[string]any {
		_, got := f.do("GET", "/v1/clients?q="+mac+"&hours="+strconv.Itoa(hours), "griff", nil)
		one := got["clients"].([]any)[0].(map[string]any)
		if got["hours"] != float64(hours) || one["attempts"] != float64(3) {
			t.Fatalf("over %d h: %v", hours, got)
		}
		return one["recent"].(map[string]any)
	}
	if r := recent(24); r["attempts"] != float64(3) || r["failed"] != float64(1) {
		t.Fatalf("the last day = %v", r)
	}
	if r := recent(1); r["attempts"] != float64(2) || r["failed"] != float64(1) {
		t.Fatalf("the last hour = %v", r)
	}
	if code, _ := f.do("GET", "/v1/clients?hours=0", "griff", nil); code != 400 {
		t.Fatalf("no hours: %d", code)
	}
	if _, none := f.do("GET", "/v1/clients?q=nobody", "griff", nil); none["total"] != float64(0) {
		t.Fatalf("found nobody = %v", none)
	}
	if _, under := f.do("GET", "/v1/clients?under=no-such-folder", "griff", nil); under["total"] != float64(0) {
		t.Fatalf("under another folder = %v", under)
	}

	// An AP whose clock is unset: its attempt is given the time it came in.
	stale := map[string]any{"mac": "02:00:00:00:00:09", "bss": "phy0-ap0", "started": 86400000, "took_ms": 10, "outcome": "left", "stage": "auth", "reason": "", "events": []any{}}
	if code, body := post(stale); code != 200 || body["recorded"] != float64(1) {
		t.Fatalf("an unset clock: %d %v", code, body)
	}
	_, got = f.do("GET", "/v1/clients/02:00:00:00:00:09/connections", "griff", nil)
	at, err := time.Parse(time.RFC3339Nano, got["connections"].([]any)[0].(map[string]any)["started"].(string))
	if err != nil || time.Since(at) > time.Minute {
		t.Fatalf("started = %v %v", at, err)
	}
	// Sent again, as when the answer to the first was lost, it is still the
	// one attempt: told apart by the start its AP gave, not the time it came.
	if code, body := post(stale); code != 200 || body["recorded"] != float64(0) {
		t.Fatalf("an unset clock, sent again: %d %v", code, body)
	}
	// Several from such an AP, in one report and in the next sent at once,
	// are each given their own time, in the order they were sent, so a page
	// that ends between two of them loses neither.
	var three []any
	for i := 0; i < 3; i++ {
		three = append(three, map[string]any{"mac": "02:00:00:00:00:0b", "bss": "phy0-ap0", "started": 86400000 + i*5000, "took_ms": 10 + i,
			"outcome": "left", "stage": "auth", "reason": "", "events": []any{}})
	}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": three[:2]}, nil); code != 200 || body["recorded"] != float64(2) {
		t.Fatalf("two with an unset clock: %d %v", code, body)
	}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": three[2:]}, nil); code != 200 || body["recorded"] != float64(1) {
		t.Fatalf("one more with an unset clock: %d %v", code, body)
	}
	took, before := []float64{}, ""
	for page := 0; page < 4; page++ {
		_, got = f.do("GET", "/v1/clients/02:00:00:00:00:0b/connections?limit=1"+before, "griff", nil)
		list := got["connections"].([]any)
		if len(list) == 0 {
			break
		}
		one := list[0].(map[string]any)
		took = append(took, one["took_ms"].(float64))
		before = "&before=" + url.QueryEscape(one["started"].(string))
	}
	if len(took) != 3 || took[0] != 12 || took[1] != 11 || took[2] != 10 {
		t.Fatalf("paged one at a time, newest first = %v", took)
	}

	// One record with a field of another kind, and one with a field this
	// manager does not know, are passed over; the good one beside them is kept.
	wrong := map[string]any{"mac": "02:00:00:00:00:0b", "bss": "phy0-ap0", "started": "yesterday", "took_ms": 10, "outcome": "left", "stage": "auth", "reason": "", "events": []any{}}
	newer := map[string]any{"mac": "02:00:00:00:00:0c", "bss": "phy0-ap0", "started": now, "took_ms": 10, "outcome": "left", "stage": "auth", "reason": "", "events": []any{}, "roamed_from": "ap-1"}
	good := map[string]any{"mac": "02:00:00:00:00:0d", "bss": "phy0-ap0", "started": now, "took_ms": 10, "outcome": "left", "stage": "auth", "reason": "", "events": []any{}}
	if code, body := post(wrong, newer, good); code != 200 || body["recorded"] != float64(1) || body["refused"] != float64(2) {
		t.Fatalf("two that cannot be read and one that can: %d %v", code, body)
	}

	for name, change := range map[string]func(map[string]any){
		"an outcome of its own": func(e map[string]any) { e["outcome"] = "won" },
		"a stage of its own":    func(e map[string]any) { e["stage"] = "probe" },
		"an hour long":          func(e map[string]any) { e["took_ms"] = 3600000 },
		"a step with no words":  func(e map[string]any) { e["events"] = []any{map[string]any{"t": 0, "stage": "auth", "what": ""}} },
		"a step's own stage":    func(e map[string]any) { e["events"] = []any{map[string]any{"t": 0, "stage": "x", "what": "y"}} },
		"an address that isn't": func(e map[string]any) { e["address"] = "next door" },
		"a signal above 0":      func(e map[string]any) { e["signal"] = 5 },
	} {
		e := map[string]any{"mac": "02:00:00:00:00:0a", "bss": "phy0-ap0", "started": now, "took_ms": 10, "outcome": "left", "stage": "auth", "reason": "", "events": []any{}}
		change(e)
		if code, body := post(e); code != 200 || body["refused"] != float64(1) || body["recorded"] != float64(0) {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	many := make([]any, 65)
	for i := range many {
		many[i] = failed
	}
	if code, _ := post(many...); code != 400 {
		t.Fatalf("65 at once: %d", code)
	}
	if code, _ := f.do("GET", "/v1/clients/not-a-mac/connections", "griff", nil); code != 400 {
		t.Fatalf("not a MAC: %d", code)
	}
}

// Times of arrival are whole milliseconds, each later than the last given
// that AP: two asked for within one millisecond do not come out the same.
func TestArrivalsAreAMillisecondApart(t *testing.T) {
	var a arrivals
	at := time.Date(2026, 10, 11, 4, 0, 0, 100_000, time.UTC) // a tenth of a millisecond past the second
	first := a.next("ap-000000000001", at)
	second := a.next("ap-000000000001", at.Add(300*time.Microsecond))
	third := a.next("ap-000000000001", at.Add(5*time.Millisecond))
	other := a.next("ap-000000000002", at)
	if first.UnixMilli() == second.UnixMilli() || !second.After(first) || second.Sub(first) != time.Millisecond {
		t.Fatalf("two in one millisecond: %v then %v", first, second)
	}
	if third.Sub(first) != 5*time.Millisecond || !other.Equal(first) {
		t.Fatalf("later, %v; another AP, %v; first %v", third, other, first)
	}
}

// GET /v1/connections (0409): every client's attempts on the APs the caller
// may view, as a client's own list says them: the failures of a span, each
// with whose it was, as a bar of the Clients chart counts them.
func TestConnectionsIn(t *testing.T) {
	f := newFixture(t)
	ap, token, _ := f.adopted()
	now := time.Now().UnixMilli()
	attempt := func(mac string, minutesAgo int64, outcome, stage, reason string) map[string]any {
		return map[string]any{"mac": mac, "bss": "phy0-ap0", "network": "sweet", "ssid": "Home Wi-Fi", "band": "2g",
			"started": now - minutesAgo*60000, "took_ms": 900, "outcome": outcome, "stage": stage, "reason": reason,
			"events": []any{map[string]any{"t": 0, "stage": "auth", "what": "authenticated", "ok": true}}}
	}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": []any{
		attempt("aa:bb:cc:00:00:01", 20, "failed", "dhcp", "no DHCP server gave it an address"),
		attempt("aa:bb:cc:00:00:02", 19, "failed", "key", "wrong passphrase"),
		attempt("aa:bb:cc:00:00:03", 18, "online", "internet", ""),
		attempt("aa:bb:cc:00:00:01", 5, "failed", "dhcp", "no DHCP server gave it an address"),
	}}, nil); code != 200 || body["recorded"] != float64(4) {
		t.Fatalf("four attempts: %d %v", code, body)
	}
	span := func(fromAgo, toAgo int64) string {
		at := func(ago int64) string {
			return url.QueryEscape(time.UnixMilli(now - ago*60000).UTC().Format(time.RFC3339Nano))
		}
		return "since=" + at(fromAgo) + "&before=" + at(toAgo)
	}
	listed := func(query string) []map[string]any {
		t.Helper()
		code, got := f.do("GET", "/v1/connections?"+query, "griff", nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", query, code, got)
		}
		var out []map[string]any
		for _, c := range got["connections"].([]any) {
			out = append(out, c.(map[string]any))
		}
		return out
	}
	// The failures of a quarter hour: two clients', the latest first; not
	// the one that came online in it, nor the failure after it.
	l := listed("outcome=failed&" + span(25, 10) + "&under=" + ap)
	if len(l) != 2 || l[0]["mac"] != "aa:bb:cc:00:00:02" || l[0]["stage"] != "key" || l[0]["reason"] != "wrong passphrase" ||
		l[1]["mac"] != "aa:bb:cc:00:00:01" || l[1]["stage"] != "dhcp" || l[1]["ap"] != ap || l[1]["ap_name"] == "" || l[1]["way"] == nil || l[1]["record"] == nil {
		t.Fatalf("the failures of the span: %v", l)
	}
	// Every attempt of the span, and every failure the manager keeps.
	if l := listed(span(25, 10)); len(l) != 3 {
		t.Fatalf("the span's attempts: %v", l)
	}
	if l := listed("outcome=failed"); len(l) != 3 || l[0]["mac"] != "aa:bb:cc:00:00:01" {
		t.Fatalf("every failure: %v", l)
	}
	if l := listed("outcome=failed&limit=1"); len(l) != 1 {
		t.Fatalf("at most one: %v", l)
	}
	// What a client's own list takes, refused the same.
	for _, bad := range []string{"outcome=bad", "since=yesterday", "before=soon", "limit=0"} {
		if code, _ := f.do("GET", "/v1/connections?"+bad, "griff", nil); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	// Signed out: nothing.
	if code, _ := f.do("GET", "/v1/connections?outcome=failed", "", nil); code != 401 {
		t.Errorf("signed out: %d", code)
	}
}
