package rendercheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// What the check of an internet gateway's config refuses (0470): each is
// the agent's own output with one thing of it wrong.
func TestGatewayCheck(t *testing.T) {
	cases := filepath.Join(agentDir, "test", "cases", "gateway")
	raw, err := os.ReadFile(cases + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Intent map[string]any }
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile(cases + ".uci")
	if err != nil {
		t.Fatal(err)
	}
	check := func(text string) string {
		t.Helper()
		cfg, err := uci.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(CheckAP(c.Intent, cfg, ""), "\n")
	}
	if got := check(string(golden)); got != "" {
		t.Fatalf("the agent's own: %s", got)
	}
	zone := "config zone 'aeolus_zone_wan'\n\toption name 'aeolus_wan'\n"
	for _, w := range []struct{ name, old, new, want string }{
		{"no zone", "config zone 'aeolus_zone_wan'", "config zone 'other'", "nothing would keep the internet out"},
		{"the internet let in", zone + "\toption input 'REJECT'", zone + "\toption input 'ACCEPT'", "aeolus_zone_wan: input is \"ACCEPT\""},
		{"let through", "\toption forward 'REJECT'\n\toption masq", "\toption forward 'ACCEPT'\n\toption masq", "aeolus_zone_wan: forward is \"ACCEPT\""},
		{"no masquerade", "\toption masq '1'\n\toption mtu_fix '1'\n\tlist network 'aeolus_wan_starlink'", "\toption mtu_fix '1'\n\tlist network 'aeolus_wan_starlink'", "masq is missing"},
		{"a port out of the zone", "\tlist device 'lan2'\n", "", "aeolus_zone_wan: device is"},
		{"a connection out of the zone", "\tlist network 'aeolus_wan_fiber'\n", "", "aeolus_zone_wan: network is"},
		{"a way in", "config forwarding 'aeolus_fwd_wan'\n\toption src 'lan'\n\toption dest 'aeolus_wan'", "config forwarding 'aeolus_fwd_wan'\n\toption src 'aeolus_wan'\n\toption dest 'lan'", "it lets the internet into lan"},
		{"a port opened", "config rule 'aeolus_rule_wan_dhcp'", "config rule 'mine'\n\toption src 'aeolus_wan'\n\toption proto 'tcp'\n\toption dest_port '22'\n\toption target 'ACCEPT'\n\nconfig rule 'aeolus_rule_wan_dhcp'", "firewall.mine: it lets something in from the internet"},
		{"the DHCP rule wider", "\toption dest_port '68'\n", "", "aeolus_rule_wan_dhcp: dest_port is missing"},
		{"still in the bridge", "\tlist ports 'lan1'\n", "\tlist ports 'lan1'\n\tlist ports 'lan4'\n", "its port, lan4, is still in the bridge br-lan"},
		{"still in a VLAN", "\tlist ports 'lan1:u*'\n", "\tlist ports 'lan1:u*'\n\tlist ports 'lan3:u*'\n", "its port, lan3, still carries VLAN 1"},
		{"the AP's own on the port", "config interface 'wwan'\n\toption proto 'dhcp'\n\toption device 'lan4'\n\toption disabled '1'", "config interface 'wwan'\n\toption proto 'dhcp'\n\toption device 'lan4'", "the AP's own interface wwan is on its port, lan4"},
		{"the network's router the way out", "\toption defaultroute '0'\n", "", "network.lan: defaultroute is missing"},
		{"another order", "\toption metric '10'", "\toption metric '25'", "aeolus_wan_starlink: metric is \"25\", want \"10\""},
		{"the provider's DNS", "\toption metric '10'\n\toption peerdns '0'", "\toption metric '10'", "aeolus_wan_starlink: peerdns is missing"},
		{"another password", "made-up-password", "another", "aeolus_wan_fiber: the password is not the one set"},
		{"private addresses to a provider", "config route 'aeolus_inside_10'\n\toption interface 'lan'", "config route 'aeolus_inside_10'\n\toption interface 'aeolus_wan_fiber'", "aeolus_inside_10: interface is"},
		{"by another router", "\toption target '10.0.0.0/8'\n\toption gateway '192.168.1.1'", "\toption target '10.0.0.0/8'\n\toption gateway '192.168.1.2'", "3 ways by 2 routers"},
		{"nothing to go by", "config gateway 'aeolus_gateway'", "config gateway 'aeolus_other'", "this AP's agent made no internet gateway"},
	} {
		if !strings.Contains(string(golden), w.old) {
			t.Errorf("%s: %q is not in the agent's output", w.name, w.old)
			continue
		}
		got := check(strings.Replace(string(golden), w.old, w.new, 1))
		if !strings.Contains(got, w.want) {
			t.Errorf("%s: %q, want %q", w.name, got, w.want)
		}
		if strings.Contains(got, "made-up-password") {
			t.Errorf("%s: a password is said: %s", w.name, got)
		}
	}
	// What is left of a gateway on an AP that is none.
	c.Intent["gateway"].(map[string]any)["enabled"] = false
	got := check(string(golden))
	for _, want := range []string{"aeolus.aeolus_gateway: the AP is no internet gateway", "firewall.aeolus_zone_wan: the AP is no", "network.aeolus_wan_fiber: an internet connection the config does not have", "network.aeolus_inside_10: the AP is no"} {
		if !strings.Contains(got, want) {
			t.Errorf("left over: %q, want %q", got, want)
		}
	}
}

// A modem's connection is held to what is set for it, and has it alone.
func TestGatewayModemCheck(t *testing.T) {
	c := agentCaseNamed(t, "gateway-modem")
	check := func(text string) string {
		t.Helper()
		cfg, err := uci.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(CheckAP(c.Intent, cfg, ""), "\n")
	}
	for _, w := range []struct{ name, old, new, want string }{
		{"another APN", "'internet.example'", "'other.example'", `apn is "other.example", want "internet.example"`},
		{"another PIN", "'0000'", "'1111'", "the PIN is not the one set"},
		{"no modem's protocol", "option proto 'qmi'\n\toption device '/dev/cdc-wdm0'\n\toption apn", "option proto 'dhcp'\n\toption device '/dev/cdc-wdm0'\n\toption apn", `proto is "dhcp", want a modem's`},
		{"the AP's own on it", "\toption disabled '1'\n", "", "wwan uses its modem, /dev/cdc-wdm0, too"},
		{"no word that it is one", "wwan0 wwan0 modem", "wwan0 wwan0", "connection is"},
	} {
		if !strings.Contains(c.golden, w.old) {
			t.Errorf("%s: %q is not in the agent's output", w.name, w.old)
			continue
		}
		got := check(strings.Replace(c.golden, w.old, w.new, 1))
		if !strings.Contains(got, w.want) {
			t.Errorf("%s: %q, want %q", w.name, got, w.want)
		}
		if strings.Contains(got, "0000") || strings.Contains(got, "1111") {
			t.Errorf("%s: a PIN is said: %s", w.name, got)
		}
	}
}

func agentCaseNamed(t *testing.T, name string) agentCase {
	t.Helper()
	for _, c := range agentCases(t) {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no agent test case %s", name)
	return agentCase{}
}

// OpenWrt is told a modem is off only where the intent has it so (0481); a
// section of the AP's own is not judged.
func TestModemsOff(t *testing.T) {
	c := agentCaseNamed(t, "modem-off")
	check := func(off []any, golden string) string {
		cfg, err := uci.Parse(golden)
		if err != nil {
			t.Fatal(err)
		}
		k := &checker{c: cfg}
		k.modemsOff(off)
		return strings.Join(k.problems, "\n")
	}
	both := []any{"rmnet_data0", "wwan0"}
	if got := check(both, c.golden); got != "" {
		t.Errorf("as rendered: %s", got)
	}
	if got := check(both[:1], c.golden); got != `modem.aeolus_wwan0: modem "wwan0" is turned off, which is not set` {
		t.Errorf("one not set off: %q", got)
	}
	on := strings.Replace(c.golden, "ifname 'wwan0'\n\toption disabled '1'", "ifname 'wwan0'\n\toption disabled '0'", 1)
	if got := check(both, on); !strings.Contains(got, "modem.aeolus_wwan0: disabled is") {
		t.Errorf("not off: %q", got)
	}
}
