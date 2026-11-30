package rendercheck

import (
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// An AP's Thread and Zigbee radio, set (0384): the agent writes the radio's
// own config only where the AP has one, and the check holds it to the
// intent, a door open to someone the intent does not let in above all.
func TestThreadAndZigbeeRadioIsAsTheIntentSays(t *testing.T) {
	cases := map[string]agentCase{}
	for _, c := range agentCases(t) {
		cases[c.name] = c
	}
	lent, shut, none := cases["iot-radio"], cases["iot-radio-shut"], cases["iot-radio-none"]
	if lent.name == "" || shut.name == "" || none.name == "" {
		t.Fatal("the iot-radio, iot-radio-shut and iot-radio-none cases are needed")
	}
	parse := func(text string) *uci.Config {
		t.Helper()
		cfg, err := uci.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	main := func(c agentCase) *uci.Section { return parse(c.golden).Package("iot-radio").Named("main") }

	// Lent: both doors open, to the two addresses; what is unset as from new;
	// the backbone the management interface's; the firmware's own untouched.
	s := main(lent)
	if s == nil {
		t.Fatal("the agent rendered no radio config where the AP has one")
	}
	for o, want := range map[string]string{"thread": "1", "thread_rest": "1", "zigbee": "1", "zigbee_tcp": "1", "backbone": "br-lan.1",
		"enabled": "1", "bluetooth": "1", "thread_rest_port": "8081", "zigbee_tcp_port": "6638"} {
		if got := value(s, o); got != want {
			t.Errorf("lent: %s is %q, want %q", o, got, want)
		}
	}
	if got := strings.Join(s.List("allowed"), " "); got != "192.0.2.75 2001:db8::75" {
		t.Errorf("lent: open to %q", got)
	}
	// Set by hand, and an intent that says only Thread is off: Aeolus owns
	// what it sets, so the doors are shut and open to no one.
	s = main(shut)
	for o, want := range map[string]string{"thread": "0", "thread_rest": "0", "zigbee": "1", "zigbee_tcp": "0", "backbone": "br-lan.1"} {
		if got := value(s, o); got != want {
			t.Errorf("shut: %s is %q, want %q", o, got, want)
		}
	}
	if got := s.List("allowed"); len(got) != 0 {
		t.Errorf("shut: still open to %v", got)
	}
	// An AP without the radio renders nothing for it, and passes.
	if p := parse(none.golden).Package("iot-radio"); p == nil || len(p.Sections) != 0 {
		t.Errorf("an AP without the radio: %v", p)
	}

	// Each one's config held to the other's intent.
	p := strings.Join(CheckAP(shut.Intent, parse(lent.golden), ""), "\n")
	for _, want := range []string{
		`iot-radio.main: thread is "1", want "0"`,
		`iot-radio.main: thread_rest is "1", want "0"`,
		`iot-radio.main: zigbee_tcp is "1", want "0"`,
		`iot-radio.main: its doors are open to [192.0.2.75 2001:db8::75], want []`,
	} {
		if !strings.Contains(p, want) {
			t.Errorf("doors open unasked: no %q in:\n%s", want, p)
		}
	}
	p = strings.Join(CheckAP(lent.Intent, parse(shut.golden), ""), "\n")
	for _, want := range []string{
		`iot-radio.main: thread is "0", want "1"`,
		`iot-radio.main: zigbee_tcp is "0", want "1"`,
		`iot-radio.main: its doors are open to [], want [192.0.2.75 2001:db8::75]`,
	} {
		if !strings.Contains(p, want) {
			t.Errorf("doors shut where lent: no %q in:\n%s", want, p)
		}
	}
	// A door open to one address more than the intent lets in.
	more := strings.Replace(lent.golden, "\tlist allowed '192.0.2.75'\n", "\tlist allowed '192.0.2.75'\n\tlist allowed '198.51.100.9'\n", 1)
	if more == lent.golden {
		t.Fatal("the lent case has not the address")
	}
	if p := strings.Join(CheckAP(lent.Intent, parse(more), ""), "\n"); !strings.Contains(p, "its doors are open to [192.0.2.75 198.51.100.9 2001:db8::75]") {
		t.Errorf("one address more: %s", p)
	}
	// The backbone on a VLAN of its own (0387): the interface, on IPv6 alone
	// with no route out; the radio's config names its device; the VLAN is
	// tagged on the uplink and watched.
	onVLAN, own := cases["iot-radio-backbone"], cases["iot-radio-backbone-own"]
	if onVLAN.name == "" || own.name == "" {
		t.Fatal("the iot-radio-backbone and iot-radio-backbone-own cases are needed")
	}
	cfg := parse(onVLAN.golden)
	bb := cfg.Package("network").Named("aeolus_thread")
	if bb == nil {
		t.Fatal("the agent made no interface for the backbone")
	}
	for o, want := range map[string]string{"proto": "dhcpv6", "device": "br-lan.30", "reqaddress": "try", "reqprefix": "no", "defaultroute": "0", "peerdns": "0"} {
		if got := value(bb, o); got != want {
			t.Errorf("the backbone's interface: %s is %q, want %q", o, got, want)
		}
	}
	if got := value(main(onVLAN), "backbone"); got != "br-lan.30" {
		t.Errorf("the radio's backbone is %q", got)
	}
	if v := cfg.Package("network").Named("aeolus_vlan30"); v == nil || strings.Join(v.List("ports"), " ") != "eth0:t" {
		t.Errorf("VLAN 30 on the uplink: %v", v)
	}
	if w := cfg.Package("aeolus").Named("aeolus_watch30"); w == nil {
		t.Error("VLAN 30 is not watched on the uplink")
	}
	for _, z := range cfg.Package("firewall").OfType("zone") {
		if strings.Contains(strings.Join(z.List("network"), " "), "aeolus_thread") {
			t.Errorf("the backbone's interface is in zone %s", value(z, "name"))
		}
	}
	// The VLAN the AP is managed on: nothing is made, and what was goes.
	cfg = parse(own.golden)
	if cfg.Package("network").Named("aeolus_thread") != nil || cfg.Package("network").Named("aeolus_vlan30") != nil {
		t.Error("the management's own VLAN: the interface made earlier, or its VLAN, is still there")
	}
	if got := value(main(own), "backbone"); got != "br-lan.1" {
		t.Errorf("the management's own VLAN: the radio's backbone is %q", got)
	}
	// Each held to another's intent.
	p = strings.Join(CheckAP(lent.Intent, parse(onVLAN.golden), ""), "\n")
	if !strings.Contains(p, "network.aeolus_thread: no VLAN is set for the border router's backbone, but its interface is there") {
		t.Errorf("a backbone unasked: %s", p)
	}
	p = strings.Join(CheckAP(onVLAN.Intent, parse(lent.golden), ""), "\n")
	if !strings.Contains(p, `iot-radio.main: backbone is "br-lan.1", want a device on VLAN 30`) {
		t.Errorf("no backbone where asked: %s", p)
	}
	// An address by IPv4 there, or a route out, is refused.
	for change, want := range map[string]string{
		"\toption proto 'dhcpv6'\n\toption device 'br-lan.30'": `network.aeolus_thread: proto is "dhcp", want "dhcpv6"`,
		"\toption defaultroute '0'":                            `network.aeolus_thread: defaultroute is missing, want "0"`,
	} {
		text := onVLAN.golden
		if strings.Contains(change, "proto") {
			text = strings.Replace(text, change, "\toption proto 'dhcp'\n\toption device 'br-lan.30'", 1)
		} else {
			text = strings.Replace(text, change+"\n", "", 1)
		}
		if text == onVLAN.golden {
			t.Fatalf("the backbone case has not %q", change)
		}
		if p := strings.Join(CheckAP(onVLAN.Intent, parse(text), ""), "\n"); !strings.Contains(p, want) {
			t.Errorf("no %q in:\n%s", want, p)
		}
	}
	// On an AP without the radio the interface is refused.
	if p := strings.Join(CheckAP(none.Intent, parse(none.golden+"\npackage zz\n"), ""), "\n"); strings.Contains(p, "aeolus_thread") {
		t.Errorf("an AP without the radio: %s", p)
	}

	// A package named with a hyphen is read as any other.
	if _, err := uci.Parse("package iot-radio\n\nconfig iot-radio 'main'\n\toption thread '1'\n"); err != nil {
		t.Errorf("a package named with a hyphen: %v", err)
	}
}
