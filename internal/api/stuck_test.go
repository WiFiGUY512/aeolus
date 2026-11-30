package api

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A client that asks for its network by name and never tries to join
// (0410): a device that keeps to the channel it was set up on, whose AP
// moved off it. It is an alert on the AP it was last on once it has asked
// for a quarter of an hour, saying the channel it asks on, who heard it and
// that AP's channel now. A stranger asking, a client heard only far off,
// one that began asking minutes ago, one that has been on since, and one
// that tried to join are not.
func TestStuckClients(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const (
		opener   = "02:00:00:00:00:51" // keeps to channel 1
		stranger = "02:00:00:00:00:52" // never on an Aeolus network
		far      = "02:00:00:00:00:53" // heard only weakly
		newer    = "02:00:00:00:00:54" // asking five minutes
		phone    = "02:00:00:00:00:55" // on another network all the while
		trier    = "02:00:00:00:00:56" // tries to join and fails
	)
	now := time.Now()
	attempt := func(mac, host string, ago time.Duration, outcome string) map[string]any {
		return map[string]any{"mac": mac, "bss": "phy0-ap2", "network": "sweet", "ssid": "Home Wi-Fi", "band": "2g", "host": host,
			"started": now.Add(-ago).UnixMilli(), "took_ms": 3000, "outcome": outcome, "stage": "internet", "reason": "", "events": []any{}}
	}
	// Each but the stranger was on two days and more ago; the trier failed to come
	// on ten minutes ago.
	list := []any{attempt(opener, "garage-door", 50*time.Hour, "online"), attempt(far, "", 50*time.Hour, "online"),
		attempt(newer, "", 50*time.Hour, "online"), attempt(phone, "", 50*time.Hour, "online"), attempt(trier, "", 50*time.Hour, "online"),
		map[string]any{"mac": trier, "bss": "phy0-ap2", "network": "sweet", "ssid": "Home Wi-Fi", "band": "2g", "started": now.Add(-10 * time.Minute).UnixMilli(),
			"took_ms": 3000, "outcome": "failed", "stage": "key", "reason": "the key handshake timed out", "events": []any{}}}
	if code, _, body := f.apDo("POST", "/v1/ap/connections", token, map[string]any{"connections": list}, nil); code != 200 || body["recorded"] != float64(len(list)) {
		t.Fatalf("connections: %d %v", code, body)
	}
	asking := func(mac string, began time.Duration, best int) map[string]any {
		return map[string]any{"mac": mac, "network": "sweet", "band": "2g", "channel": 1, "signal": best - 14, "best": best, "count": int(began / (1100 * time.Millisecond)),
			"first": now.Add(-began).UnixMilli(), "last": now.Add(-time.Second).UnixMilli()}
	}
	client := map[string]any{"mac": phone, "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "signal": -50, "signal_avg": -50,
		"tx_rate": 400, "rx_rate": 400, "connected": 3000, "inactive_ms": 10, "rx_bytes": 1, "tx_bytes": 1, "rx_packets": 1, "tx_packets": 1}
	report := map[string]any{"version": version, "uptime": 60,
		"radios":  []any{map[string]any{"radio": "radio0", "band": "2g", "channel": 11, "width": 20, "clients": 1, "bss": 1, "bss_want": 1, "txpower": 15}},
		"clients": []any{client},
		"unserved": []any{asking(opener, 150*time.Minute, -55), asking(stranger, 2*time.Hour, -50), asking(far, 2*time.Hour, -82),
			asking(newer, 5*time.Minute, -50), asking(phone, 2*time.Hour, -50), asking(trier, 2*time.Hour, -50),
			// Not as the agent writes it: left out, and the rest kept.
			map[string]any{"mac": "nonsense", "network": "sweet", "band": "2g", "count": 1, "first": 1, "last": 2}},
	}
	if code, _, body := f.apDo("POST", "/v1/ap/state", token, report, nil); code != 200 {
		t.Fatalf("state: %d %v", code, body)
	}

	_, body := f.do("GET", "/v1/alerts", "griff", nil)
	var said []string
	for _, a := range body["alerts"].([]any) {
		m := a.(map[string]any)
		if m["kind"] == "stuck" {
			said = append(said, fmt.Sprintf("%s|%s|%s|%s", m["ap"], m["key"], m["short"], m["message"]))
		}
	}
	if len(said) != 1 {
		t.Fatalf("stuck alerts: %q, want the opener's alone", said)
	}
	parts := strings.SplitN(said[0], "|", 4)
	if parts[0] != ap || parts[1] != "stuck:"+opener || parts[2] != "garage-door stuck: never joins" {
		t.Errorf("stuck alert on %s, key %s, short %q", parts[0], parts[1], parts[2])
	}
	for _, want := range []string{
		"garage-door (" + opener + ") has asked for \"Home Wi-Fi\" for 2 hours and never tried to join",
		"It asks on channel 1 of 2.4 GHz most, heard by ShedAP (channel 1, at best -55 dBm, 8181 times)",
		"It was last on ShedAP, 2 days ago, whose 2.4 GHz is on channel 11 now",
		"a channel kept on its rule keeps one there",
	} {
		if !strings.Contains(parts[3], want) {
			t.Errorf("the stuck alert says %q, not %q", parts[3], want)
		}
	}
}
