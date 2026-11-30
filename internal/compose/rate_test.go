package compose

import "testing"

// A slowest rate above 6 Mbit/s is refused on a 2.4 GHz radio that still
// allows 802.11b, and nowhere else (0373).
func TestSlowestRateWith80211b(t *testing.T) {
	radio := func(band string, set map[string]any) map[string]any {
		return map[string]any{"radio": map[string]any{band: set}}
	}
	for name, c := range map[string]struct {
		doc  map[string]any
		want int
	}{
		"12 with b":       {radio("2g", map[string]any{"min_rate": 12.0, "modes": []any{"b", "g", "n"}}), 1},
		"12 without b":    {radio("2g", map[string]any{"min_rate": 12.0, "modes": []any{"g", "n"}}), 0},
		"12, modes unset": {radio("2g", map[string]any{"min_rate": 12.0}), 0},
		"6 with b":        {radio("2g", map[string]any{"min_rate": 6.0, "modes": []any{"b", "g"}}), 0},
		"24 on 5 GHz":     {radio("5g", map[string]any{"min_rate": 24.0}), 0},
		"nothing set":     {map[string]any{}, 0},
	} {
		if got := rateProblems(c.doc); len(got) != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
