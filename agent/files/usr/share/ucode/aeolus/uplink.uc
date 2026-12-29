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

// LINKED is what a port's operstate says of one with a link. "unknown" is
// what a device says that has no notion of a link and carries, as a tunnel;
// a port that is off, or not there, is none of these.
const LINKED = { up: true, unknown: true, dormant: true };

// linked says whether a port has a link. Its operstate says so, not its
// carrier: a kernel may answer a read of carrier, and answers one of speed or
// duplex, only with its network lock (rtnl). While something else holds that,
// one such as 6.12 tries again at once, for ever, at all the CPU there is. On 2026-12-29 the
// Gate AP's 2.4 GHz radio stopped answering its driver, which held the lock
// for nine hours, and the agent and the prober span on carrier for as long.
// operstate, flags, ifindex, carrier_changes and the counters need no lock. get reads a file, for a test.
function linked(port, get) {
	return LINKED[(get ?? read)(`/sys/class/net/${port}/operstate`) ?? ''] == true;
}

// RATE_LOOKS is how often a port that does not say its speed is asked again
// while its link stays the same: one just up may not know it yet, and one
// that never does is not asked for ever.
const RATE_LOOKS = 3;

let rates = {};   // by port: the link its speed was read of, and what it said

// rate is a port's speed in Mbit/s and its duplex, each as sysfs has it, or
// null for a port with no link. They change only with the link, and need the
// lock (linked), so they are read once a link, not at every look: a hang
// that finds them read costs nothing.
function rate(port, get) {
	get ??= read;
	if (!linked(port, get))
		return null;
	let at = `/sys/class/net/${port}`;
	let link = `${get(at + '/ifindex')} ${get(at + '/carrier_changes')}`;
	let had = rates[port];
	if (had?.link != link)
		had = rates[port] = { link: link, looks: 0 };
	if (!(+(had.speed ?? 0) > 0) && had.looks < RATE_LOOKS) {
		had.looks++;
		had.speed = get(at + '/speed');
		had.duplex = get(at + '/duplex');
	}
	return { speed: had.speed, duplex: had.duplex };
}

// path_out is the one of ports the AP's traffic takes now: the first with a
// link that its bridge forwards on, which spanning tree chose; else the first
// with a link; else the first.
function path_out(ports) {
	let wired = filter(ports, p => linked(p));
	for (let p in wired) {
		let state = read(`/sys/class/net/${p}/brport/state`);
		if (state == null || state == '3')
			return p;
	}
	return wired[0] ?? ports[0];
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

export { ports, linked, rate, path_out, physical, on_air, moved, count };
