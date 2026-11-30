package api

import (
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// An AP's last report speaks for it only while it is heard from (0392).
func TestStaleOf(t *testing.T) {
	now := time.Date(2026, 11, 16, 5, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	seen := func(d time.Duration) *conditions.Seen { return &conditions.Seen{At: ago(d)} }
	state := func(d time.Duration) *conditions.State { return &conditions.State{At: ago(d)} }
	for name, c := range map[string]struct {
		l      conditions.Latest
		poll   time.Duration
		downAt time.Time
		down   bool
		why    string
		since  time.Time
	}{
		"calls and reports":                  {l: conditions.Latest{Seen: seen(20 * time.Second), State: state(2 * time.Minute)}, poll: time.Minute},
		"never heard from":                   {l: conditions.Latest{}, poll: time.Minute},
		"calls, no report yet":               {l: conditions.Latest{Seen: seen(20 * time.Second)}, poll: time.Minute},
		"quiet four minutes":                 {l: conditions.Latest{Seen: seen(4 * time.Minute), State: state(4 * time.Minute)}, poll: time.Minute},
		"quiet seven minutes":                {l: conditions.Latest{Seen: seen(7 * time.Minute), State: state(8 * time.Minute)}, poll: time.Minute, why: "offline", since: ago(7 * time.Minute)},
		"quiet for hours":                    {l: conditions.Latest{Seen: seen(5 * time.Hour), State: state(5 * time.Hour)}, poll: time.Minute, why: "offline", since: ago(5 * time.Hour)},
		"a slow poll, quiet seven minutes":   {l: conditions.Latest{Seen: seen(7 * time.Minute), State: state(8 * time.Minute)}, poll: 5 * time.Minute},
		"a slow poll, quiet twenty":          {l: conditions.Latest{Seen: seen(20 * time.Minute), State: state(21 * time.Minute)}, poll: 5 * time.Minute, why: "offline", since: ago(20 * time.Minute)},
		"its line went, nothing since":       {l: conditions.Latest{Seen: seen(50 * time.Second), State: state(2 * time.Minute)}, poll: time.Minute, downAt: ago(30 * time.Second), down: true, why: "offline", since: ago(30 * time.Second)},
		"its line went, and it called since": {l: conditions.Latest{Seen: seen(10 * time.Second), State: state(2 * time.Minute)}, poll: time.Minute, downAt: ago(30 * time.Second), down: true},
		"calls, reports stopped":             {l: conditions.Latest{Seen: seen(20 * time.Second), State: state(40 * time.Minute)}, poll: time.Minute, why: "reports", since: ago(40 * time.Minute)},
		"calls, a report twelve minutes old": {l: conditions.Latest{Seen: seen(20 * time.Second), State: state(12 * time.Minute)}, poll: time.Minute},
	} {
		got := staleOf(c.l, c.poll, c.downAt, c.down, now)
		switch {
		case c.why == "" && got != nil:
			t.Errorf("%s: %+v, want it to speak for the AP", name, *got)
		case c.why != "" && (got == nil || got.Why != c.why || !got.Since.Equal(c.since)):
			t.Errorf("%s: %+v, want %s since %s", name, got, c.why, c.since)
		}
	}
}

// Through the API: an AP that has just reported is not said to be stale.
func TestConditionOfAnAPHeardNow(t *testing.T) {
	f := newFixture(t)
	f.change("griff", map[string]any{"kind": "add-builtins"})
	ap, token, _ := strings.Cut(f.enrollAt("hall", "02:00:00:00:57:ff", "sandbox", []any{map[string]any{"band": "5g"}}, map[string]int{"5g": 104}), "|")
	_, _, cfg := f.apDo("GET", "/v1/ap/config", token, nil, nil)
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": cfg["version"], "uptime": 60,
		"clients": []any{map[string]any{"mac": "02:00:00:00:00:21", "network": "sweet", "ssid": "Home Wi-Fi", "band": "5g", "connected": 200, "inactive_ms": 10}}}, nil); code != 200 {
		t.Fatalf("state: %d %v", code, b)
	}
	_, got := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
	cond, _ := got["condition"].(map[string]any)
	if cond == nil || cond["state"] == nil {
		t.Fatalf("no condition: %v", got)
	}
	if s, ok := cond["stale"]; ok {
		t.Fatalf("an AP that just reported, said to be stale: %v", s)
	}
}
