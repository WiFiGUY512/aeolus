package rendercheck

import (
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The AP answers for its hostname under .local unless told not to (0488):
// the agent's mdns section is there, and says so, exactly where system.mdns
// is off. Each config is refused against the other's intent.
func TestOwnNameIsAnsweredUnlessSetOff(t *testing.T) {
	var off, plain agentCase
	for _, c := range agentCases(t) {
		switch c.name {
		case "mdns-off":
			off = c
		case "sandbox":
			plain = c
		}
	}
	if off.name == "" || plain.name == "" {
		t.Fatal("the mdns-off and sandbox cases are needed")
	}
	check := func(intent map[string]any, text string) string {
		t.Helper()
		cfg, err := uci.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(CheckAP(intent, cfg, ""), "\n")
	}
	if p := check(plain.Intent, off.golden); !strings.Contains(p, "aeolus.aeolus_mdns: mDNS is not set off, but the section is there") {
		t.Errorf("off unasked: %s", p)
	}
	if p := check(off.Intent, plain.golden); !strings.Contains(p, "aeolus.aeolus_mdns: mDNS is set off, but the section is missing") {
		t.Errorf("not off where asked: %s", p)
	}
	on := map[string]any{}
	for k, v := range plain.Intent {
		on[k] = v
	}
	system := map[string]any{"mdns": true}
	for k, v := range obj(plain.Intent, "system") {
		system[k] = v
	}
	on["system"] = system
	if p := check(on, plain.golden); strings.Contains(p, "aeolus_mdns") {
		t.Errorf("on, said outright: %s", p)
	}
}
