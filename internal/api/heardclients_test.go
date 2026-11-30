package api

import (
	"testing"
	"time"
)

// The Heard page (0413): the devices an AP heard asking that are on none
// of its networks, kept from its reports. A device that was on before and
// asks for one of our networks now comes first, with its name and where it
// was last on; one asking for a name no AP has follows; one online now is
// left out, and so is one with a private address unless asked for; an
// element not as the agent writes it is left out and the rest kept.
func TestHeardList(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const (
		opener   = "c0:00:00:00:00:51" // was on two days ago; asks for Home Wi-Fi now
		stranger = "c0:00:00:00:00:52" // asks for a name no AP has, half an hour ago
		online   = "c0:00:00:00:00:53" // on an AP now: not listed
		phone    = "02:00:00:00:00:61" // a private address, looking around
	)
	now := time.Now()
	attempt := map[string]any{"mac": opener, "bss": "phy0-ap2", "network": "sweet", "ssid": "Home Wi-Fi", "band": "2g", "host": "garage-door",
		"started": now.Add(-50 * time.Hour).UnixMilli(), "took_ms": 3000, "outcome": "online", "stage": "internet", "reason": "", "events": []any{}}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": []any{attempt}}, nil); code != 200 {
		t.Fatalf("connections: %d %v", code, body)
	}
	heard := func(mac, network string, ssids []string, wildcard bool, best int, began, last time.Duration) map[string]any {
		return map[string]any{"mac": mac, "network": network, "ssids": ssids, "any": wildcard, "band": "2g", "channel": 1, "signal": best - 10, "best": best,
			"count": 40, "first": now.Add(-began).UnixMilli(), "last": now.Add(-last).UnixMilli()}
	}
	client := map[string]any{"mac": online, "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -50, "signal_avg": -50,
		"tx_rate": 400, "rx_rate": 400, "connected": 3000, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1}
	report := map[string]any{"version": version, "uptime": 60, "clients": []any{client},
		"heard": []any{
			heard(opener, "sweet", []string{}, false, -55, 2*time.Hour, time.Second),
			heard(stranger, "", []string{"OldName"}, true, -60, 40*time.Minute, 30*time.Minute),
			heard(online, "", []string{}, true, -45, time.Hour, time.Minute),
			heard(phone, "", []string{}, true, -40, 10*time.Minute, 2*time.Second),
			// Not as the agent writes it: left out, and the rest kept.
			map[string]any{"mac": "nonsense", "network": "", "ssids": []string{}, "band": "2g", "count": 1, "first": 1, "last": 2},
		}}
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}

	code, body := f.do("GET", "/v1/heard", "griff", nil)
	if code != 200 {
		t.Fatalf("heard: %d %v", code, body)
	}
	devices := body["devices"].([]any)
	if len(devices) != 2 || body["private_hidden"] != float64(1) || body["online_left_out"] != float64(1) {
		t.Fatalf("heard: %d devices, %v private hidden, %v online left out: %v", len(devices), body["private_hidden"], body["online_left_out"], devices)
	}
	first, second := devices[0].(map[string]any), devices[1].(map[string]any)
	if first["mac"] != opener || first["now"] != true || first["known"] != true || first["host"] != "garage-door" || first["last_ap"] != "ShedAP" {
		t.Errorf("first: %v, want the opener, heard now, known, with its host and where it was last on", first)
	}
	ours := first["asks"].(map[string]any)["ours"].([]any)
	if len(ours) != 1 || ours[0].(map[string]any)["network"] != "sweet" || ours[0].(map[string]any)["ssid"] == "" {
		t.Errorf("the opener asks for %v, want Home Wi-Fi", ours)
	}
	aps := first["aps"].([]any)
	if len(aps) != 1 || aps[0].(map[string]any)["ap"] != ap || aps[0].(map[string]any)["name"] != "ShedAP" || aps[0].(map[string]any)["best"] != float64(-55) {
		t.Errorf("the opener was heard by %v, want ShedAP at -55 dBm best", aps)
	}
	asks := second["asks"].(map[string]any)
	if second["mac"] != stranger || second["now"] != false || second["known"] != false || len(asks["others"].([]any)) != 1 || asks["others"].([]any)[0] != "OldName" || asks["any"] != true {
		t.Errorf("second: %v, want the stranger, not now, unknown, asking for OldName and for any network", second)
	}

	_, body = f.do("GET", "/v1/heard?private=1", "griff", nil)
	// Heard now, as the opener is, but asking for no network by name: after
	// it.
	if devices := body["devices"].([]any); len(devices) != 3 || devices[1].(map[string]any)["mac"] != phone || devices[1].(map[string]any)["private"] != true {
		t.Errorf("with private addresses: %v, want the phone second, after the opener, marked private", devices)
	}
	if code, _ := f.do("GET", "/v1/heard?hours=200", "griff", nil); code != 400 {
		t.Errorf("hours=200: %d, want 400", code)
	}
}
