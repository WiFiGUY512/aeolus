package api

import (
	"encoding/json"
	"testing"
	"time"
)

// GET /v1/airspace (0106): the networks the APs hear, once each by BSSID,
// the most pressing first. One of Aeolus's SSIDs from a BSSID not the APs'
// is a suspect, as it is to Threats and the alerts (0362); a BSSID the
// folders' rogues.known name is known, raises no alert, and re-versions no
// AP.
func TestAirspace(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	report := map[string]any{"version": version, "uptime": 60, "bssids": []any{"02:00:00:00:00:01"},
		"rrm": map[string]any{"address": "192.168.1.38", "advertised": []any{}, "neighbours": []any{}, "ratings": []any{}, "moves": []any{},
			"others": []any{
				map[string]any{"bssid": "02:00:00:00:00:01", "ssid": "Home Wi-Fi", "band": "5g", "channel": 36, "signal": -50, "ago": 10},
				map[string]any{"bssid": "e4:d1:24:08:6d:11", "ssid": "Home Wi-Fi", "band": "2g", "channel": 11, "signal": -61, "ago": 20},
				map[string]any{"bssid": "e4:d1:24:08:6d:12", "ssid": "Home Wi-Fi", "band": "2g", "channel": 6, "signal": -70, "ago": 20},
				map[string]any{"bssid": "5c:83:6c:d6:df:c0", "ssid": "Neighbour", "band": "2g", "channel": 6, "signal": -79, "ago": 20},
			}}}
	post := func() {
		t.Helper()
		if code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
			t.Fatalf("state: %d %v", code, body)
		}
	}
	post()
	heard := func(who string) (string, map[string]any) {
		t.Helper()
		code, body := f.do("GET", "/v1/airspace?under=office", who, nil)
		if code != 200 {
			t.Fatalf("%d %v", code, body)
		}
		kinds := ""
		for _, n := range body["networks"].([]any) {
			m := n.(map[string]any)
			kinds += m["bssid"].(string)[12:] + "=" + m["kind"].(string) + " "
		}
		return kinds, body
	}
	// The alert of a suspect keeps its kind, "rogue", and its words, "evil
	// twin of".
	rogues := func() int {
		t.Helper()
		_, body := f.do("GET", "/v1/alerts", "griff", nil)
		n := 0
		for _, a := range body["alerts"].([]any) {
			if a.(map[string]any)["kind"] == "rogue" {
				n++
			}
		}
		return n
	}
	if kinds, body := heard("griff"); kinds != "6d:11=suspect 6d:12=suspect 00:01=aeolus df:c0=other " {
		t.Fatalf("kinds = %s", kinds)
	} else if first := body["networks"].([]any)[0].(map[string]any)["heard_by"].([]any)[0].(map[string]any); first["ap"] != ap || first["signal"] != -61.0 {
		t.Fatalf("heard by = %v", first)
	} else if c := body["counts"].(map[string]any); c["rogue"] != 0.0 || c["suspect"] != 2.0 || c["known"] != 0.0 || c["aeolus"] != 1.0 || c["other"] != 1.0 {
		t.Fatalf("counts = %v", c)
	}
	if n := rogues(); n != 2 {
		t.Fatalf("%d rogue alerts", n)
	}
	// Known on its folder, in capitals: known, and no alert.
	if code, body := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": "rogues.known", "value": []any{"E4:D1:24:08:6D:12"}}); code != 200 {
		t.Fatalf("known: %d %v", code, body)
	}
	if kinds, _ := heard("griff"); kinds != "6d:11=suspect 6d:12=known 00:01=aeolus df:c0=other " {
		t.Fatalf("kinds = %s", kinds)
	}
	if n := rogues(); n != 1 {
		t.Fatalf("%d rogue alerts", n)
	}
	// The manager's own: not in the AP's config, and its version stands.
	_, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
	if doc, _ := cfg["document"].(map[string]any); doc["rogues"] != nil || cfg["version"] != version {
		t.Fatalf("config = version %v, rogues %v", cfg["version"], doc["rogues"])
	}
	// office has no role in Locations, so it hears nothing.
	if kinds, _ := heard("office"); kinds != "" {
		t.Fatalf("office hears %s", kinds)
	}
}

// rogues.named (0417): a network known by its own entry, with what it is
// and until when, is known, says what it is, and raises no alert; it stays
// known ten minutes past its until, as the scan radios hold a network for
// a while after it goes, and is a suspect again after that. Each entry is
// its own: forgetting one leaves another be. Neither re-versions an AP.
func TestAirspaceNamed(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	report := map[string]any{"version": version, "uptime": 60, "bssids": []any{"02:00:00:00:00:01"},
		"rrm": map[string]any{"address": "192.168.1.38", "advertised": []any{}, "neighbours": []any{}, "ratings": []any{}, "moves": []any{},
			"others": []any{
				map[string]any{"bssid": "e4:d1:24:08:6d:11", "ssid": "Home Wi-Fi", "band": "2g", "channel": 11, "signal": -61, "ago": 20},
				map[string]any{"bssid": "e4:d1:24:08:6d:12", "ssid": "Home Wi-Fi", "band": "2g", "channel": 6, "signal": -70, "ago": 20},
			}}}
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}
	heard := func() map[string]map[string]any {
		t.Helper()
		code, body := f.do("GET", "/v1/airspace?under=office", "griff", nil)
		if code != 200 {
			t.Fatalf("%d %v", code, body)
		}
		out := map[string]map[string]any{}
		for _, n := range body["networks"].([]any) {
			m := n.(map[string]any)
			out[m["bssid"].(string)] = m
		}
		return out
	}
	name := func(bssid, what, until string) {
		t.Helper()
		values := map[string]any{"rogues.named." + bssid + ".name": what}
		if until != "" {
			values["rogues.named."+bssid+".until"] = until
		}
		if code, body := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": values}); code != 200 {
			t.Fatalf("named %s: %d %v", bssid, code, body)
		}
	}
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format("2006-01-02T15:04Z") }

	// One for an hour, the other for good, by its radio's first five bytes.
	name("e4:d1:24:08:6d:11", "A test AP", at(time.Hour))
	name("e4:d1:24:08:6d", "The neighbour's router", "")
	n := heard()
	if a := n["e4:d1:24:08:6d:11"]; a["kind"] != "known" || a["known_as"] != "A test AP" || a["known_until"] == nil {
		t.Fatalf("for an hour: %v", a)
	}
	if b := n["e4:d1:24:08:6d:12"]; b["kind"] != "known" || b["known_as"] != "The neighbour's router" || b["known_until"] != nil {
		t.Fatalf("for good: %v", b)
	}
	// The manager's own: not in the AP's config, and its version stands.
	_, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
	if doc, _ := cfg["document"].(map[string]any); doc["rogues"] != nil || cfg["version"] != version {
		t.Fatalf("config = version %v, rogues %v", cfg["version"], doc["rogues"])
	}

	// Forget the radio's: the test AP's own entry stays, the other is a
	// suspect again.
	if code, body := f.change("griff", map[string]any{"kind": "unset", "tree": "locations", "node": "office", "paths": []any{"rogues.named.e4:d1:24:08:6d.name"}}); code != 200 {
		t.Fatalf("forget: %d %v", code, body)
	}
	n = heard()
	if n["e4:d1:24:08:6d:11"]["kind"] != "known" || n["e4:d1:24:08:6d:12"]["kind"] != "suspect" {
		t.Fatalf("after forgetting one: %v %v", n["e4:d1:24:08:6d:11"]["kind"], n["e4:d1:24:08:6d:12"]["kind"])
	}

	// Its until five minutes gone: still known, for the scan radios' sake.
	name("e4:d1:24:08:6d:11", "A test AP", at(-5*time.Minute))
	if k := heard()["e4:d1:24:08:6d:11"]["kind"]; k != "known" {
		t.Fatalf("five minutes past its until: %v", k)
	}
	// Twenty minutes gone: a suspect again.
	name("e4:d1:24:08:6d:11", "A test AP", at(-20*time.Minute))
	if k := heard()["e4:d1:24:08:6d:11"]["kind"]; k != "suspect" {
		t.Fatalf("twenty minutes past its until: %v", k)
	}
}

// Airspace and Threats are one list (0362): Threats' rogues are Airspace's
// networks that are a rogue, a suspect or known, each the same in both,
// with what the scan radio alone hears among them. One of the APs' own
// that only a scan radio hears is in neither. An AP that has stopped
// reporting hears nothing in either.
func TestAirspaceAndThreatsAreOneList(t *testing.T) {
	f := newFixture(t)
	_, token, version := f.adopted()
	wired, off := true, false
	report := map[string]any{"version": version, "uptime": 60, "bssids": []any{"02:00:00:00:00:01"},
		"rrm": map[string]any{"address": "192.168.1.38", "advertised": []any{}, "neighbours": []any{}, "ratings": []any{}, "moves": []any{},
			"others": []any{
				map[string]any{"bssid": "e4:d1:24:08:6d:12", "ssid": "Home Wi-Fi", "band": "2g", "channel": 6, "signal": -80, "ago": 20},
				map[string]any{"bssid": "5c:83:6c:d6:df:c0", "ssid": "Neighbour", "band": "2g", "channel": 6, "signal": -79, "ago": 20},
			}},
		"airscan": map[string]any{"bss": []any{
			// Only the scan radio hears it, on our wire: a rogue.
			map[string]any{"bssid": "a8:42:a1:00:00:07", "ssid": "Free WiFi", "band": "2g", "channel": 1, "signal": -55, "wired": wired, "vlans": []int{10}, "looks": 40, "ago": 5},
			// Only the scan radio hears it, off our wire, of another name.
			map[string]any{"bssid": "70:4f:57:13:4e:f4", "ssid": "TP-LINK_Smart Plug_03F4", "band": "2g", "channel": 6, "signal": -84, "wired": off, "looks": 9, "ago": 3},
			// The AP's own, renumbered, that only the scan radio hears.
			map[string]any{"bssid": "3e:ff:4d:02:26:c0", "ssid": "Home Wi-Fi", "band": "5g", "channel": 36, "signal": -15, "wired": wired, "vlans": []int{20}, "looks": 9, "ago": 3},
		}}}
	post := func() {
		t.Helper()
		if code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
			t.Fatalf("state: %d %v", code, body)
		}
	}
	lists := func() (air, threats []any) {
		t.Helper()
		code, a := f.do("GET", "/v1/airspace", "griff", nil)
		if code != 200 {
			t.Fatalf("airspace: %d %v", code, a)
		}
		code, b := f.do("GET", "/v1/threats", "griff", nil)
		if code != 200 {
			t.Fatalf("threats: %d %v", code, b)
		}
		return a["networks"].([]any), b["rogues"].([]any)
	}
	post()
	air, threats := lists()
	kinds := ""
	var pressing []any
	for _, n := range air {
		m := n.(map[string]any)
		kinds += m["bssid"].(string)[12:] + "=" + m["kind"].(string) + " "
		if m["kind"] == "rogue" || m["kind"] == "suspect" || m["kind"] == "known" {
			pressing = append(pressing, n)
		}
	}
	if kinds != "00:07=rogue 6d:12=suspect df:c0=other 4e:f4=other " {
		t.Fatalf("airspace = %s", kinds)
	}
	a, _ := json.Marshal(pressing)
	b, _ := json.Marshal(threats)
	if string(a) != string(b) {
		t.Fatalf("airspace's pressing networks are %s and threats' rogues %s", a, b)
	}
	if w := air[0].(map[string]any)["wire"].(map[string]any); w["state"] != "on" {
		t.Fatalf("the rogue's wire in airspace = %v", w)
	}
	// Silent 20 minutes: neither lists what it last heard.
	*f.skew = -20 * time.Minute
	post()
	if air, threats := lists(); len(air) != 0 || len(threats) != 0 {
		t.Fatalf("an AP silent 20 minutes: airspace lists %d, threats %d", len(air), len(threats))
	}
}
