// The AP's spare Ethernet ports (0382): the board's LAN ports that its
// network config has on nothing. TestAgentPorts runs this with the real
// ucode and compares what it prints with ports.out. The boards and configs
// are three APs' of 2026-11-15, as /etc/board.json and uci gave them.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/ports.uc

'use strict';

import { lan_ports, used, spare } from 'aeolus.ports';

let all = (p) => true;

// An Arista W-318: four LAN ports by its board, and a config, kept from an
// older image, with only the uplink in its bridge.
let w318 = { network: { lan: { ports: ['uplink', 'lan1', 'lan2', 'lan3'], protocol: 'dhcp' } } };
let w318_net = {
	loopback: { '.type': 'interface', device: 'lo' },
	cfg01: { '.type': 'device', name: 'br-lan', type: 'bridge', ports: ['uplink', 'avf8cacc069'] },
	lan: { '.type': 'interface', device: 'br-lan.1', proto: 'dhcp' },
	vlan1: { '.type': 'bridge-vlan', device: 'br-lan', vlan: '1', ports: ['uplink:u*'] },
};
printf('a W-318 with its LAN ports left out: %J\n', spare(w318, w318_net, ['uplink'], all));

// One brought into the bridge is spare no more; nor one a VLAN is made on,
// one an interface is on, or one in a bridge's VLAN entry alone.
let some = { ...w318_net, cfg01: { ...w318_net.cfg01, ports: ['uplink', 'lan2'] }, v: { '.type': 'device', type: '8021q', ifname: 'lan3', vid: '20', name: 'lan3.20' } };
printf('lan2 in the bridge, a VLAN made on lan3: %J\n', spare(w318, some, ['uplink'], all));
printf('an interface on lan1.30, lan2 in a VLAN entry: %J\n', spare(w318, { ...w318_net, i: { '.type': 'interface', device: 'lan1.30' }, vlan9: { '.type': 'bridge-vlan', device: 'br-lan', vlan: '9', ports: 'lan2:t' } }, ['uplink'], all));
// A section that turns a port off puts it to no use: it is spare, and off.
printf('lan1 turned off by a section of its own: %J\n', spare(w318, { ...w318_net, off: { '.type': 'device', name: 'lan1', enabled: '0' } }, ['uplink'], all));

// An Arista C-200: one port, its uplink. A Netgear R7800: four LAN ports
// and a WAN port, its uplink, with lan4 on a tunnel's bridge of Aeolus's.
let c200 = { network: { lan: { device: 'lan1', protocol: 'dhcp' } } };
printf('a C-200: %J\n', spare(c200, { cfg01: { '.type': 'device', name: 'br-lan', type: 'bridge', ports: ['lan1', 'avf8cacc069'] } }, ['lan1'], all));
let r7800 = { network: { lan: { ports: ['lan1', 'lan2', 'lan3', 'lan4'], protocol: 'static' }, wan: { device: 'wan', protocol: 'dhcp' } } };
let r7800_net = {
	cfg01: { '.type': 'device', name: 'br-lan', type: 'bridge', ports: ['lan1', 'lan2', 'lan3', 'wan'] },
	aeolus_50_br: { '.type': 'device', name: 'br-vx50', type: 'bridge', ports: ['aeolus_50', 'lan4'] },
};
printf('an R7800 with lan4 on a tunnel: %J\n', spare(r7800, r7800_net, ['wan'], all));

// Only a port that is there as a device; a board that names its LAN ports
// in a line; and what is no port's name, or said twice.
printf('only lan3 is there: %J\n', spare(w318, w318_net, ['uplink'], (p) => p == 'lan3'));
printf('named in a line: %J %J\n', lan_ports({ network: { lan: { device: 'eth0 eth1' } } }), spare({ network: { lan: { device: 'eth0 eth1' } } }, {}, ['eth0'], all));
printf('no name of a port, and one twice: %J\n', spare({ network: { lan: { ports: ['lan1', 'LAN 2', 7, 'lan1', '../x', 'lan2'] } } }, {}, [], all));
let many = [];
for (let i = 0; i < 40; i++)
	push(many, `lan${i}`);
printf('of forty, %d\n', length(spare({ network: { lan: { ports: many } } }, {}, [], all)));

// No board, no LAN, and a config that is none.
printf('none: %J %J %J %J\n', spare(null, w318_net, ['uplink'], all), spare({}, null, null, all), spare({ network: { lan: 'lan1' } }, {}, [], all), keys(used('x')));
