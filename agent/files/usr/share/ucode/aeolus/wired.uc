// The hosts on an AP's own Ethernet ports (0378). A device plugged into an
// AP's spare port is as much the AP's client as one on its radio, and until
// now nothing said it was there. The bridge a port is in learns each host
// from the frames it sends, and forgets it five minutes after its last. So
// the agent looks at what the bridges have learned every poll, and
// remembers each host a while past the bridge's forgetting, so that one
// that is quiet does not come and go. This is what makes the list from
// what the kernel says; the agent asks the kernel and reports.

'use strict';

// HOLD is how long a host is listed after it was last heard, in seconds: a
// printer asleep is still plugged in. A port whose link goes down loses its
// hosts at once, whatever they were.
const HOLD = 900;

// MOST is how many hosts of one port are listed, the latest heard first: a
// port with a switch behind it has as many as the switch has.
const MOST = 64;

// The kernel's states of a neighbour that was not learned: one set by
// hand, and the bridge's own addresses.
const NUD_NOARP = 0x40, NUD_PERMANENT = 0x80;

const MAC = /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/;

// NOT_PORTS are the kinds of device, as the kernel's uevent names them,
// that a bridge may hold and that are no Ethernet port: what a tunnel has
// learned is at its far end, and a Wi-Fi interface's clients are reported
// as they are.
const NOT_PORTS = {
	vxlan: true, geneve: true, gre: true, gretap: true, ip6gre: true, ip6gretap: true, erspan: true, ip6erspan: true,
	wireguard: true, wlan: true, bridge: true,
};

// port says whether a device a bridge holds is an Ethernet port to look
// for hosts on, by its name and its uevent file: not one Aeolus made, as a
// tunnel carried into the bridge is (0335), and none of NOT_PORTS, as a
// tunnel the AP's own config put there. A device that says no kind is a
// plain Ethernet one.
function port(name, uevent) {
	if (type(name) != 'string' || match(name, /^aeolus_/))
		return false;
	let kind = match(uevent ?? '', /(^|\n)DEVTYPE=([A-Za-z0-9_-]+)/)?.[2];
	return !NOT_PORTS[kind ?? ''];
}

// id is what one host is known by: a host is the same on another port, and
// another on another VLAN.
function id(mac, vlan) {
	return mac + ' ' + vlan;
}

// take is what is remembered after one look: seen, what was remembered
// before, by id, each { port, mac, vlan, at }; entries, the bridges'
// forwarding entries as rtnl lists them; devs, the port each device is, or
// is on, for the ports that are looked at and whose link is up; now, the
// time by the clock at is kept by, in seconds.
//
// A host the bridge has is heard as lately as the bridge says. One it has
// forgotten stays HOLD from when it was last heard, while its port's link
// is up. One whose port is not in devs is gone.
function take(seen, entries, devs, now) {
	let ports = {};
	for (let d, p in devs)
		ports[p] = true;
	let out = {};
	for (let k, h in seen ?? {})
		if (ports[h.port] && now - h.at < HOLD)
			out[k] = h;
	for (let e in entries ?? []) {
		let port = devs[e?.dev ?? ''];
		if (port == null || type(e.lladdr) != 'string' || ((e.state ?? 0) & (NUD_NOARP | NUD_PERMANENT)))
			continue;
		let mac = lc(e.lladdr);
		// A group address is learned from no one.
		if (!match(mac, MAC) || (hex(substr(mac, 0, 2)) & 1))
			continue;
		let vlan = type(e.vlan) == 'int' && e.vlan > 0 && e.vlan < 4095 ? e.vlan : 0;
		// The kernel counts in hundredths of a second since the host's
		// last frame. Where the ports are a switch's, the switch learns,
		// and its entries say no time: a host it has is heard now, for as
		// long as it has it.
		let since = type(e.cacheinfo?.updated) == 'int' && e.cacheinfo.updated > 0 ? int(e.cacheinfo.updated / 100) : 0;
		let at = now - since, k = id(mac, vlan), had = out[k];
		if (had && had.port == port && had.at >= at)
			continue;
		// On two ports at once, as while it moves, it is where it was
		// heard last.
		if (had && had.port != port && had.at > at)
			continue;
		out[k] = { port, mac, vlan, at };
	}
	return out;
}

// hosts is what is reported: each host's port, MAC and VLAN (0 where its
// bridge has none), and how many seconds ago it was last heard; by port,
// the latest heard first, MOST of a port.
function hosts(seen, now) {
	let by = {};
	for (let k, h in seen ?? {})
		push(by[h.port] ??= [], h);
	let out = [];
	for (let port in sort(keys(by))) {
		let list = sort(by[port], (a, b) => (b.at - a.at) || (a.mac < b.mac ? -1 : a.mac > b.mac ? 1 : a.vlan - b.vlan));
		for (let h in slice(list, 0, MOST))
			push(out, { port: h.port, mac: h.mac, vlan: h.vlan, ago: max(0, now - h.at) });
	}
	return out;
}

// NEWS_MOST is how many hosts a port may have for their coming and going
// to be told at once: a device or two on a port, and not the comings and
// goings behind a switch, which would have the AP report every minute.
const NEWS_MOST = 8;

// key says which hosts are on which ports, as one line: it changes when a
// host comes, goes or moves, and not when one is merely heard again. A port
// with more than NEWS_MOST hosts is "many", however many and whoever.
function key(seen) {
	let by = {};
	for (let k, h in seen ?? {})
		push(by[h.port] ??= [], h.mac + '/' + h.vlan);
	return join(' ', map(sort(keys(by)), p => p + '=' + (length(by[p]) > NEWS_MOST ? 'many' : join(',', sort(by[p])))));
}

export { HOLD, MOST, NEWS_MOST, port, take, hosts, key };
