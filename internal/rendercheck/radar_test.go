package rendercheck

import (
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The radar survey runs only where the config asks for it (0490): the
// agent's radar section is there, and says so, exactly where
// system.radar_survey is on. Each config is refused against the other's
// intent.
func TestRadarSurveyOnlyWhereAsked(t *testing.T) {
	var on, plain agentCase
	for _, c := range agentCases(t) {
		switch c.name {
		case "radar-survey":
			on = c
		case "sandbox":
			plain = c
		}
	}
	if on.name == "" || plain.name == "" {
		t.Fatal("the radar-survey and sandbox cases are needed")
	}
	check := func(intent map[string]any, text string) string {
		t.Helper()
		cfg, err := uci.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(CheckAP(intent, cfg, ""), "\n")
	}
	if p := check(plain.Intent, on.golden); !strings.Contains(p, "aeolus.aeolus_radar: the radar survey is off, but the section is there") {
		t.Errorf("on unasked: %s", p)
	}
	if p := check(on.Intent, plain.golden); !strings.Contains(p, "aeolus.aeolus_radar: the radar survey is on, but the section is missing") {
		t.Errorf("not on where asked: %s", p)
	}
	if p := check(on.Intent, on.golden); strings.Contains(p, "aeolus_radar") {
		t.Errorf("on, as asked: %s", p)
	}
}
