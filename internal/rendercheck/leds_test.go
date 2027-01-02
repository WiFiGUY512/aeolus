package rendercheck

import (
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The AP's LEDs are OpenWrt's own unless system.leds is false (0491): the
// agent's leds section is there only then. Each config is refused against
// the other's intent.
func TestLEDsOffOnlyAsAsked(t *testing.T) {
	var off, plain agentCase
	for _, c := range agentCases(t) {
		switch c.name {
		case "leds":
			off = c
		case "sandbox":
			plain = c
		}
	}
	if off.name == "" || plain.name == "" {
		t.Fatal("the leds and sandbox cases are needed")
	}
	for name, c := range map[string]struct {
		leds   any
		config string
		want   string
	}{
		"off":                {false, off.golden, ""},
		"on":                 {true, plain.golden, ""},
		"unset":              {nil, plain.golden, ""},
		"on, and turned off": {true, off.golden, "nothing turns the LEDs off, but the section is there"},
		"off, and left on":   {false, plain.golden, "the LEDs are to be off, but the section is missing"},
		"off not set":        {false, strings.Replace(off.golden, "config leds 'aeolus_leds'\n\toption off '1'", "config leds 'aeolus_leds'\n\toption off '0'", 1), "off is not set"},
	} {
		cfg, err := uci.Parse(c.config)
		if err != nil {
			t.Fatal(err)
		}
		intent, system := map[string]any{}, map[string]any{}
		for k, v := range off.Intent {
			intent[k] = v
		}
		for k, v := range obj(off.Intent, "system") {
			system[k] = v
		}
		delete(system, "leds")
		if c.leds != nil {
			system["leds"] = c.leds
		}
		intent["system"] = system
		p := strings.Join(CheckAP(intent, cfg, ""), "\n")
		if c.want == "" && strings.Contains(p, "aeolus_leds") || !strings.Contains(p, c.want) {
			t.Errorf("%s: %s", name, p)
		}
	}
}
