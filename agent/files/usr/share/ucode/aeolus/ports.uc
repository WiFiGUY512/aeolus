// The AP's spare Ethernet ports (0382): those its board has as LAN ports
// that its network config has on nothing. Aeolus sets only a port that is
// in the uplink's bridge (0053), and never took one into it. A port the
// board itself counts among its LAN ports, which the config left out, is
// one a person may still mean to use: it is said, and a setting that gives
// it a mode brings it into that bridge.
//
// An Arista W-318's three LAN ports were in no bridge, left so by an older
// image's config, which a sysupgrade kept (2026-11-15).

'use strict';

// MOST is how many spare ports an AP says at the most.
const MOST = 16;

// PORT is a port's name as Aeolus's settings name one (ports.<name>).
const PORT = /^[a-z][a-z0-9._-]{0,15}$/;

// USES are the options of a section of the network config that put a
// device to use: a bridge's or a bond's members, an interface's device,
// what a VLAN or another device is made on.
const USES = ['device', 'ifname', 'ports', 'slaves'];

// lan_ports is the board's LAN ports, as /etc/board.json says them: a
// list, or one device's name, or several in a line.
function lan_ports(board) {
	let lan = board?.network?.lan;
	if (type(lan?.ports) == 'array')
		return filter(lan.ports, p => type(p) == 'string');
	if (type(lan?.device) == 'string')
		return filter(split(trim(lan.device), /[ \t]+/), p => length(p));
	return [];
}

// used is every device the network config puts to use, by name: each word
// of the options that do, without what follows it as a bridge's VLAN entry
// has it ("lan1:u*") and without a VLAN's number ("lan1.20" uses lan1).
function used(network) {
	let out = {};
	for (let name, s in (type(network) == 'object' ? network : {})) {
		if (type(s) != 'object')
			continue;
		for (let k in USES) {
			let v = s[k];
			for (let w in (type(v) == 'array' ? v : type(v) == 'string' ? split(trim(v), /[ \t]+/) : [])) {
				if (type(w) != 'string' || !length(w))
					continue;
				let dev = split(w, ':')[0];
				out[dev] = true;
				out[split(dev, '.')[0]] = true;
			}
		}
	}
	return out;
}

// spare is the board's LAN ports the config has on nothing, in the board's
// order: not an uplink, named as a setting can name one, and there as a
// device, which have says. network is the network config's sections, by
// name, as uci gives them.
function spare(board, network, uplinks, have) {
	let on = used(network), out = [];
	for (let p in lan_ports(board))
		if (match(p, PORT) && !on[p] && index(uplinks ?? [], p) < 0 && index(out, p) < 0 && have(p))
			push(out, p);
	return slice(out, 0, MOST);
}

export { MOST, lan_ports, used, spare };
