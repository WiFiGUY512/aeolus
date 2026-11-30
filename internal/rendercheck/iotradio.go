package rendercheck

import (
	"strconv"
	"strings"
)

// iotBackbone is the interface a border router's backbone is, where it is
// on a VLAN of its own (0387), as the agent's renderer names it.
const iotBackbone = "aeolus_thread"

// iotRadioSwitches are what Aeolus sets of an AP's Thread and Zigbee radio
// (0384), as the agent's renderer has them: each a setting of
// system.iot_radio, the option of the radio's own config it is written to,
// and what it is while unset.
var iotRadioSwitches = []struct {
	setting, option string
	unset           bool
}{
	{"thread", "thread", true},
	{"thread_rest", "thread_rest", false},
	{"zigbee", "zigbee", true},
	{"zigbee_tcp", "zigbee_tcp", false},
}

// iotRadio checks an AP's Thread and Zigbee radio against the intent (0384),
// on an AP that has one: its firmware's own config, iot-radio, with a main
// section. Each switch is as the intent says, or as it is while unset; and
// the two doors, which ask no password, are open to the addresses the intent
// lets in and to no other. An AP without such a radio renders nothing for
// it, and nothing is asked of it.
//
// Its backbone, where the intent names no VLAN for it, is not checked: the
// agent takes it from the AP's management interface, which the manager does
// not render. Where it names one (0387), the border router's backbone is a
// device on that VLAN: the interface Aeolus makes for it, on IPv6 alone,
// with no route out and no DNS from it; or, with no such interface, the
// AP's own on that VLAN, which is then its management's. No such interface
// is there unasked, nor on an AP without the radio.
func (k *checker) iotRadio(want map[string]any) {
	const where = "iot-radio.main"
	s := k.c.Package("iot-radio").Named("main")
	bb := k.c.Package("network").Named(iotBackbone)
	vlan, asked := want["backbone_vlan"].(float64)
	if s == nil || s.Type != "iot-radio" {
		if bb != nil {
			k.add("network.%s: the AP has no Thread and Zigbee radio, but its backbone's interface is there", iotBackbone)
		}
		return
	}
	switch {
	case !asked && bb != nil:
		k.add("network.%s: no VLAN is set for the border router's backbone, but its interface is there", iotBackbone)
	case asked:
		on := "." + strconv.Itoa(int(vlan))
		if got := value(s, "backbone"); !strings.HasSuffix(got, on) {
			k.add("%s: backbone is %q, want a device on VLAN %d", where, got, int(vlan))
		}
		if bb != nil {
			at := "network." + iotBackbone
			if bb.Type != "interface" {
				k.add("%s: is a %s, want an interface", at, bb.Type)
			}
			k.option(at, bb, "device", value(s, "backbone"))
			k.option(at, bb, "proto", "dhcpv6")
			k.option(at, bb, "reqprefix", "no")
			k.option(at, bb, "defaultroute", "0")
			k.option(at, bb, "peerdns", "0")
		}
	}
	for _, sw := range iotRadioSwitches {
		on := sw.unset
		if b, ok := want[sw.setting].(bool); ok {
			on = b
		}
		k.option(where, s, sw.option, bit(on))
	}
	var allowed []string
	list, _ := want["allowed"].([]any)
	for _, a := range list {
		if v, ok := a.(string); ok {
			allowed = append(allowed, v)
		}
	}
	if got := s.List("allowed"); strings.Join(got, " ") != strings.Join(allowed, " ") {
		k.add("%s: its doors are open to [%s], want [%s]", where, strings.Join(got, " "), strings.Join(allowed, " "))
	}
}
