// The AP's uplink as it runs (0096): its ports, which of them the AP's
// traffic takes, and the Ethernet ports under each. The renderer names the
// uplink, aeolus.agent.uplink. Where Aeolus took the uplink's bond apart,
// the bond's members are the uplink's ports, the first the primary, as
// aeolus_unbond keeps them, and the path out is whichever of them the
// bridge forwards on: a cable moved from eth0 to eth1 still reaches the
// manager.

'use strict';

import * as fs from 'fs';

// read is a file's text, trimmed, or null where it cannot be read.
function read(path) {
	let v = fs.readfile(path);
	return v == null ? null : trim(v);
}

// list is a value as a list: none for null, itself where it is one, else it alone.
function list(v) {
	return v == null ? [] : (type(v) == 'array' ? v : [v]);
}

const NAME = /^[A-Za-z0-9._-]{1,15}$/;

// ports is the uplink's ports, the primary first, as the UCI cursor c has
// them.
function ports(c) {
	let kept = filter(list(c.get('aeolus', 'aeolus_unbond', 'ports')), p => match(p, NAME));
	if (length(kept))
		return kept;
	let up = c.get('aeolus', 'agent', 'uplink');
	return up && match(up, NAME) ? [up] : [];
}

// path_out is the one of ports the AP's traffic takes now: the first with a
// link that its bridge forwards on, which spanning tree chose; else the first
// with a link; else the first.
function path_out(ports) {
	let linked = filter(ports, p => read(`/sys/class/net/${p}/carrier`) == '1');
	for (let p in linked) {
		let state = read(`/sys/class/net/${p}/brport/state`);
		if (state == null || state == '3')
			return p;
	}
	return linked[0] ?? ports[0];
}

// physical is the Ethernet ports under a port: a bond's members, else the
// port itself. Each hears its own switch port's LLDP.
function physical(port) {
	let slaves = read(`/sys/class/net/${port}/bonding/slaves`);
	if (slaves == null)
		return [port];
	return filter(split(slaves, /[ \t]+/), s => match(s, NAME));
}

// on_air is the SSIDs among a bridge's or bridge VLAN's entries, sorted,
// once each (0209): the AP's own Wi-Fi networks on a network it holds an
// address on. entries are as netifd lists a VLAN's ports ("phy0-ap1:*",
// "lan1:t") or a bridge's members; wifi is SSID by Wi-Fi interface.
function on_air(entries, wifi) {
	let ssids = {};
	for (let e in list(entries)) {
		let ifn = split(replace('' + e, /\*$/, ''), ':')[0];
		if (type(wifi?.[ifn]) == 'string')
			ssids[wifi[ifn]] = true;
	}
	return sort(keys(ssids));
}

// moved says whether the AP's management interface is another than the one
// its config was last rendered with (0210): now, as two looks running agree,
// and not none, as while the network reloads. rendered is null before the
// first render.
function moved(rendered, before, now) {
	return rendered != null && type(now) == 'string' && now != '' && now == before && now != rendered;
}

// count is a counter as the kernel says it in sysfs, as a whole number;
// null for what is no count: not digits alone, or more than a counter can
// have come to. A driver that takes a count below nothing says
// 18446744073709551614: an Arista C-460's uplink said so of its tx_errors
// (2026-11-15). As a number that is past what the manager takes, which
// refused the AP's every state report for it, so the AP looked gone.
function count(v) {
	if (type(v) != 'string' || !length(v) || length(v) > 18)
		return null;
	for (let i = 0; i < length(v); i++) {
		let c = ord(v, i);
		if (c < 48 || c > 57)
			return null;
	}
	return +v;
}

export { ports, path_out, physical, on_air, moved, count };
