package api

import (
	"strings"
	"testing"
	"time"
)

// What the radar survey heard (0490) is kept once however often it is
// said, summed a block at a time, said in the AP's Activity where it found
// radar, and refused where it is none the agent writes.
func TestRadarSurvey(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	post := func(radar map[string]any) int {
		code, _, _ := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "radar": radar}, nil)
		return code
	}
	look := func(ago time.Duration, low, high, seconds int, hit bool) map[string]any {
		return map[string]any{"at": time.Now().Add(-ago).Unix(), "low": low, "high": high, "seconds": seconds, "hit": hit}
	}
	a, b := look(30*time.Minute, 52, 64, 50, false), look(20*time.Minute, 100, 112, 50, false)
	hit := look(time.Minute, 52, 64, 12, true)
	old := look(100*time.Hour, 116, 128, 50, true) // by a clock that was wrong
	for _, looks := range [][]any{{old, a, b}, {old, a, b, hit}, {old, a, b, hit}} {
		if code := post(map[string]any{"state": "waiting", "looks": looks}); code != 200 {
			t.Fatalf("the survey's report: %d", code)
		}
	}
	_, body := f.do("GET", "/v1/radar", "griff", nil)
	aps := body["aps"].([]any)
	if len(aps) != 1 || aps[0].(map[string]any)["ap"] != ap {
		t.Fatalf("aps = %v", aps)
	}
	blocks := aps[0].(map[string]any)["blocks"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("blocks = %v", blocks)
	}
	first, second := blocks[0].(map[string]any), blocks[1].(map[string]any)
	if first["low"] != 52.0 || first["high"] != 64.0 || first["looks"] != 2.0 || first["seconds"] != 62.0 || first["hits"] != 1.0 || first["last_hit"] == nil {
		t.Errorf("52 to 64: %v", first)
	}
	if second["low"] != 100.0 || second["hits"] != 0.0 || second["last_hit"] != nil {
		t.Errorf("100 to 112: %v", second)
	}
	_, act := f.do("GET", "/v1/aps/"+ap+"/activity", "griff", nil)
	said := 0
	for _, e := range act["lines"].([]any) {
		if strings.Contains(e.(map[string]any)["text"].(string), "the radar survey found radar on channels 52–64") {
			said++
		}
	}
	if said != 1 {
		t.Errorf("radar said %d times in %v", said, act["lines"])
	}
	for label, radar := range map[string]map[string]any{
		"state":      {"state": "bored"},
		"why":        {"state": "refused", "why": "no\nentry"},
		"not DFS":    {"state": "waiting", "looks": []any{look(0, 36, 48, 50, false)}},
		"too wide":   {"state": "waiting", "looks": []any{look(0, 100, 128, 50, false)}},
		"backwards":  {"state": "waiting", "looks": []any{look(0, 112, 100, 50, false)}},
		"never over": {"state": "waiting", "looks": []any{look(0, 52, 64, 5000, false)}},
	} {
		if code := post(radar); code != 400 {
			t.Errorf("%s: %d", label, code)
		}
	}
	if code, _ := f.do("GET", "/v1/radar?hours=721", "griff", nil); code != 400 {
		t.Errorf("more than 30 days: %d", code)
	}
}
