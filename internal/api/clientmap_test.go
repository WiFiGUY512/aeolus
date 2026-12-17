package api

import (
	"strings"
	"testing"
)

// The map of a band's clients (0436): each client on the band where its AP
// has it, with what it said it can use and the bands it was seen on; how
// its AP hears it and it the AP; and the other APs that heard it on the
// band, by probe or scan radio, and those it said it hears (802.11k).
func TestClientMap(t *testing.T) {
	f := newFixture(t)
	if code, b := f.change("griff", map[string]any{"kind": "add-builtins"}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	radios := []any{map[string]any{"radio": "radio0", "band": "5g", "htmodes": []string{"HE80"}}}
	office, ot, _ := strings.Cut(f.enrollAt("Office", "02:00:00:00:00:91", "office", radios, map[string]int{"5g": 36}), "|")
	garage, gt, _ := strings.Cut(f.enrollAt("Garage", "02:00:00:00:00:92", "office", radios, map[string]int{"5g": 149}), "|")
	const phone, plug, passer = "aa:bb:cc:00:00:01", "aa:bb:cc:00:00:02", "aa:bb:cc:00:00:09"
	state := func(token string, body map[string]any) {
		t.Helper()
		_, _, cfg := f.apDo("GET", "/v1/ap/config", token, nil, nil)
		body["version"] = cfg["version"]
		if code, _, b := f.apDo("POST", "/v1/ap/state", token, body, nil); code != 200 {
			t.Fatalf("state: %d %v", code, b)
		}
	}
	state(ot, map[string]any{
		"radios": []any{map[string]any{"radio": "r5g", "band": "5g", "channel": 36, "width": 80, "clients": 1}},
		"bssids": []string{"02:00:00:00:91:01"},
		"clients": []any{
			map[string]any{"mac": phone, "band": "5g", "ssid": "Home", "signal": -60, "signal_avg": -61, "tx_rate": 864.8, "rx_nss": 2, "gen": "ax", "k": true},
			map[string]any{"mac": plug, "band": "2g", "ssid": "Home IoT", "signal": -64},
		},
		"steer": map[string]any{"running": true,
			"radios": []any{
				map[string]any{"mac": phone, "said": []string{"2g", "5g", "6g"}, "hears": -62, "hears_ago": 30,
					"others": []any{map[string]any{"bssid": "02:00:00:00:92:01", "dbm": -75, "ago": 30}, map[string]any{"bssid": "02:00:00:00:99:01", "dbm": -70, "ago": 30}}},
				map[string]any{"mac": plug, "said": []string{"2g"}},
				// Not well said: a band there is none of.
				map[string]any{"mac": "aa:bb:cc:00:00:03", "said": []string{"60g"}},
			},
			"heard": []any{},
		},
	})
	state(gt, map[string]any{
		"radios": []any{map[string]any{"radio": "r5g", "band": "5g", "channel": 149, "width": 80, "clients": 0}},
		"bssids": []string{"02:00:00:00:92:01"},
		"steer": map[string]any{"running": true,
			"heard": []any{
				map[string]any{"mac": phone, "band": "5g", "signal": -78, "ago": 20},
				map[string]any{"mac": phone, "band": "5g", "signal": -74, "ago": 40, "scan": true},
				map[string]any{"mac": plug, "band": "2g", "signal": -70, "ago": 10},
				map[string]any{"mac": passer, "band": "5g", "signal": -50, "ago": 5},
				// Not well said: older than the agent keeps.
				map[string]any{"mac": phone, "band": "5g", "signal": -40, "ago": 301},
			},
		},
	})
	code, body := f.do("GET", "/v1/clientmap?band=5g", "griff", nil)
	if code != 200 {
		t.Fatalf("%d %v", code, body)
	}
	aps := body["aps"].([]any)
	if len(aps) != 2 || aps[0].(map[string]any)["name"] != "Garage" || aps[1].(map[string]any)["channel"] != 36.0 || aps[1].(map[string]any)["clients"] != 1.0 {
		t.Fatalf("aps = %v", aps)
	}
	clients := body["clients"].([]any)
	if len(clients) != 1 {
		t.Fatalf("clients = %v", clients)
	}
	c := clients[0].(map[string]any)
	if c["mac"] != phone || c["ap"] != office || c["signal"] != -60.0 || c["hears"] != -62.0 || c["gen"] != "ax" || c["nss"] != 2.0 ||
		join(c["said"]) != "2g,5g,6g" || join(c["seen"]) != "5g" {
		t.Errorf("the phone = %v", c)
	}
	by := c["heard_by"].([]any)
	if len(by) != 2 || by[0].(map[string]any)["by"] != "scan" || by[0].(map[string]any)["signal"] != -74.0 || by[1].(map[string]any)["by"] != "probe" || by[1].(map[string]any)["ap"] != garage {
		t.Errorf("heard by = %v", by)
	}
	// What it said it hears of the garage, by its BSSID; not of a BSSID no
	// AP here has.
	if o, _ := c["hears_others"].([]any); len(o) != 1 || o[0].(map[string]any)["ap"] != garage || o[0].(map[string]any)["signal"] != -75.0 || o[0].(map[string]any)["by"] != "11k" {
		t.Errorf("hears others = %v", c["hears_others"])
	}

	// 2.4 GHz: no AP has a radio on it, and the plug that said 2.4 GHz
	// alone is drawn, seen there; heard there by the garage too.
	code, body = f.do("GET", "/v1/clientmap?band=2g", "griff", nil)
	if code != 200 {
		t.Fatalf("%d %v", code, body)
	}
	clients = body["clients"].([]any)
	if len(body["aps"].([]any)) != 0 || len(clients) != 1 {
		t.Fatalf("2.4 GHz = %v", body)
	}
	if p := clients[0].(map[string]any); p["mac"] != plug || join(p["said"]) != "2g" || join(p["seen"]) != "2g" || len(p["heard_by"].([]any)) != 1 {
		t.Errorf("the plug = %v", p)
	}
	if code, _ := f.do("GET", "/v1/clientmap?band=60g", "griff", nil); code != 400 {
		t.Errorf("60g: %d", code)
	}
}

// join is a JSON list of strings as one, comma between.
func join(v any) string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	return strings.Join(out, ",")
}
