// An AP's Thread and Zigbee radio (0379). Some APs carry a radio for the
// low-power networks of things beside their Wi-Fi: an 802.15.4 chip that
// runs Thread and Zigbee, and Bluetooth with them. Where the AP's firmware
// offers it, it says how the radio is on ubus, as `iot-radio status`. That
// reply is the firmware's to shape, and will grow. This makes of it what
// the agent reports: the fields the manager knows, each of the kind the
// manager expects, and nothing else, so that a reply shaped otherwise loses
// a field and never the AP's whole report.

'use strict';

// How long what is said may be, and how many of a list.
const TEXT = 128, NAME = 64, ALLOWED = 16, NEIGHBOURS = 64;

const MODES = { multiprotocol: true, ble: true, unknown: true };
const STATES = { disabled: true, detached: true, child: true, router: true, leader: true };
const ROLES = { child: true, router: true };
const SERVICES = ['cpcd', 'hci_bridge', 'otbr', 'zigbeed'];

// text is a string as it is reported: printable, of at most most
// characters. Null where v is no string, or an empty one.
function text(v, most) {
	if (type(v) != 'string')
		return null;
	v = trim(replace(v, /[^ -~]/g, ''));
	return length(v) ? substr(v, 0, most) : null;
}

// whole is an integer of lo to hi, or null.
function whole(v, lo, hi) {
	return type(v) == 'int' && v >= lo && v <= hi ? v : null;
}

// Who reset the radio last (0394): the radio by itself, or its daemon,
// restarted, as by an update or by hand.
const RESET_BY = { radio: true, daemon: true };

// worded is a short name as the firmware gives one, as a reset's reason:
// letters, digits, spaces, dashes and underscores, of at most most
// characters, each byte looked at. Null for anything else, a second line
// among it.
function worded(v, most) {
	if (type(v) != 'string' || !length(v) || length(v) > most)
		return null;
	for (let i = 0; i < length(v); i++) {
		let c = ord(v, i);
		if (!((c >= 97 && c <= 122) || (c >= 65 && c <= 90) || (c >= 48 && c <= 57) || c == 32 || c == 45 || c == 95))
			return null;
	}
	return ord(v, 0) == 32 || ord(v, length(v) - 1) == 32 ? null : v;
}

// hexes is v as n hex digits in lower case, without the 0x some of them
// are printed with: OpenThread prints a neighbour's RLOC16 with it and the
// AP's own without. Null where it is not that.
function hexes(v, n) {
	if (type(v) != 'string')
		return null;
	v = lc(replace(v, /^0[xX]/, ''));
	return length(v) == n && match(v, /^[0-9a-f]+$/) ? v : null;
}

// device is a network device's name as it is reported, or null where v is
// not one: letters, digits, a dot, a hyphen or an underscore, 15 at most.
// By its bytes: a pattern anchored at a line's ends takes a second line
// with it on a newer ucode.
function device(v) {
	if (type(v) != 'string' || !length(v) || length(v) > 15)
		return null;
	for (let i = 0; i < length(v); i++) {
		let c = ord(v, i);
		if (!(c >= 48 && c <= 57) && !(c >= 65 && c <= 90) && !(c >= 97 && c <= 122) && c != 45 && c != 46 && c != 95)
			return null;
	}
	return v;
}

// put sets a field where there is something to say.
function put(o, k, v) {
	if (v != null)
		o[k] = v;
}

// allowed is the addresses a listener lets in, as said.
function allowed(v) {
	let out = [];
	for (let a in (type(v) == 'array' ? v : [])) {
		let s = text(a, NAME);
		if (s != null && length(out) < ALLOWED)
			push(out, s);
	}
	return out;
}

// service is one of the radio's daemons: whether it is up, or started and
// still waiting for what it needs; since when, by the AP's clock; and, of
// those that say, its link to the chip, its version, and whether it
// answers: one that runs and gives the firmware no answer in the time it
// waits is up, and no use.
function service(v) {
	if (type(v) != 'object')
		return null;
	let o = { up: v.up === true };
	if (!o.up && v.waiting === true)
		o.waiting = true;
	if (o.up)
		put(o, 'since', whole(v.since, 1, 0x7fffffffffff));
	if (type(v.link) == 'bool')
		o.link = v.link;
	if (o.up && type(v.answering) == 'bool')
		o.answering = v.answering;
	put(o, 'version', text(v.version, TEXT));
	return o;
}

// listener is a door for another to use the radio by: whether it is open
// (asked for, someone allowed, and what serves it up), its port, and who
// is allowed.
function listener(v) {
	if (type(v) != 'object')
		return null;
	let o = { enabled: v.enabled === true, allowed: allowed(v.allowed) };
	put(o, 'port', whole(v.port, 1, 65535));
	return o;
}

// thread is the AP's Thread side: off; or on with its border router not
// answering yet, which says no more than its door; or all of it. Its
// backbone is the device its border router announces itself on and routes
// Thread to (0384), where the firmware says.
function thread(v) {
	if (type(v) != 'object')
		return null;
	let o = { enabled: v.enabled === true };
	put(o, 'backbone', device(v.backbone));
	put(o, 'rest', listener(v.rest));
	if (STATES[v.state ?? ''])
		o.state = v.state;
	put(o, 'channel', whole(v.channel, 11, 26));
	put(o, 'network_name', text(v.network_name, NAME));
	put(o, 'panid', hexes(v.panid, 4));
	put(o, 'extpanid', hexes(v.extpanid, 16));
	if (type(v.provisioned) == 'bool')
		o.provisioned = v.provisioned;
	put(o, 'rloc16', hexes(v.rloc16, 4));
	put(o, 'partition_id', whole(v.partition_id, 0, 0xffffffff));
	if (type(v.border_router) == 'bool')
		o.border_router = v.border_router;
	put(o, 'neighbors', whole(v.neighbors, 0, 65535));
	if (type(v.neighbor_list) == 'array') {
		o.neighbor_list = [];
		for (let n in v.neighbor_list) {
			if (type(n) != 'object' || length(o.neighbor_list) >= NEIGHBOURS)
				continue;
			let e = {};
			if (ROLES[n.role ?? ''])
				e.role = n.role;
			put(e, 'rloc16', hexes(n.rloc16, 4));
			put(e, 'age', whole(n.age, 0, 0x7fffffff));
			put(e, 'rssi', whole(n.rssi, -127, 20));
			put(e, 'extaddr', hexes(n.extaddr, 16));
			// One that says neither who nor where is no neighbour.
			if (e.rloc16 != null || e.extaddr != null)
				push(o.neighbor_list, e);
		}
	}
	return o;
}

// zigbee is the AP's Zigbee side: off; or whether its daemon runs, which
// is the radio's half of a coordinator and says nothing of a network, and
// the door a coordinator's software uses it by, with who is connected.
function zigbee(v) {
	if (type(v) != 'object')
		return null;
	let o = { enabled: v.enabled === true };
	if (type(v.coordinator) == 'bool')
		o.coordinator = v.coordinator;
	let t = listener(v.tcp);
	if (t != null) {
		put(t, 'client', text(v.tcp.client, NAME));
		o.tcp = t;
	}
	return o;
}

// state is what the agent reports of the radio, from the firmware's reply
// to `iot-radio status`. Null where the reply is none, or says no chip:
// such an AP has no such radio, and reports nothing of one.
function state(reply) {
	if (type(reply) != 'object')
		return null;
	let chip = text(reply.chip, NAME);
	if (chip == null)
		return null;
	let o = { chip, enabled: reply.enabled === true };
	if (type(reply.firmware) == 'object') {
		let f = { mode: MODES[reply.firmware.mode ?? ''] ? reply.firmware.mode : 'unknown' };
		put(f, 'version', text(reply.firmware.version, TEXT));
		o.firmware = f;
	}
	if (type(reply.services) == 'object') {
		o.services = {};
		for (let name in SERVICES)
			put(o.services, name, service(reply.services[name]));
	}
	if (type(reply.bluetooth) == 'object') {
		let b = {};
		put(b, 'hci', text(reply.bluetooth.hci, 16));
		let a = type(reply.bluetooth.address) == 'string' ? lc(reply.bluetooth.address) : '';
		if (match(a, /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/))
			b.address = a;
		o.bluetooth = b;
	}
	// The radio's own life (0391): since when it has run without a reset,
	// how often it has reset since its service started, and when last.
	if (type(reply.radio) == 'object') {
		let r = {};
		put(r, 'since', whole(reply.radio.since, 1, 0x7fffffffffff));
		put(r, 'resets', whole(reply.radio.resets, 0, 0x7fffffff));
		put(r, 'last_reset', whole(reply.radio.last_reset, 1, 0x7fffffffffff));
		// Who reset it last, and where it was the radio itself, the
		// reason it gave, by its number and by name (0394).
		if (RESET_BY[reply.radio.last_reset_by]) {
			r.last_reset_by = reply.radio.last_reset_by;
			if (r.last_reset_by == 'radio') {
				put(r, 'last_reset_reason', whole(reply.radio.last_reset_reason, 0, 255));
				put(r, 'last_reset_reason_name', worded(reply.radio.last_reset_reason_name, NAME));
			}
		}
		if (length(keys(r)))
			o.radio = r;
	}
	put(o, 'thread', thread(reply.thread));
	put(o, 'zigbee', zigbee(reply.zigbee));
	return o;
}

// The most of each the mesh's word may list: its routers and children, a
// host's addresses, a service's subtypes and the keys it says of itself.
const MESH = 64, ADDRESSES = 8, SUBTYPES = 8, TXT_KEYS = 16;
const SRP_STATES = { disabled: true, stopped: true, running: true };

// plain is a string as it is reported, by its bytes: what prints, and at
// most most characters of it. Null where v is no string, or nothing of it
// prints. Not by a pattern: one that names what is not wanted skips a
// newline on a newer ucode.
function plain(v, most) {
	if (type(v) != 'string')
		return null;
	let out = '';
	for (let i = 0; i < length(v) && length(out) < most; i++) {
		let c = ord(v, i);
		if (c >= 32 && c <= 126)
			out += chr(c);
	}
	out = trim(out);
	return length(out) ? out : null;
}

// hexn is v as n hex digits in lower case, without the 0x OpenThread
// prints some with, or null: by its characters.
function hexn(v, n) {
	if (type(v) != 'string')
		return null;
	if (substr(v, 0, 2) == '0x' || substr(v, 0, 2) == '0X')
		v = substr(v, 2);
	if (length(v) != n)
		return null;
	v = lc(v);
	for (let i = 0; i < n; i++) {
		let c = ord(v, i);
		if (!(c >= 48 && c <= 57) && !(c >= 97 && c <= 102))
			return null;
	}
	return v;
}

// address is an IP address or a prefix as it is written, or null: hex
// digits, colons, dots and a slash, 49 characters at most.
function address(v) {
	if (type(v) != 'string' || !length(v) || length(v) > 49)
		return null;
	for (let i = 0; i < length(v); i++) {
		let c = ord(v, i);
		if (!(c >= 48 && c <= 58) && !(c >= 65 && c <= 70) && !(c >= 97 && c <= 102) && c != 46 && c != 47)
			return null;
	}
	return v;
}

// texts is a list of strings as it is reported, at most most of them, each
// of at most size characters.
function texts(v, most, size) {
	let out = [];
	for (let x in (type(v) == 'array' ? v : [])) {
		let s = plain(x, size);
		if (s != null && length(out) < most)
			push(out, s);
	}
	return out;
}

// node is what a router and a child of the mesh have alike: its addresses
// there, how long since it was heard, how well, and how strongly where it
// is heard directly. Null for one that says neither address.
function node(v) {
	if (type(v) != 'object')
		return null;
	let o = {};
	put(o, 'id', whole(v.id, 0, 511));
	put(o, 'rloc16', hexn(v.rloc16, 4));
	put(o, 'extaddr', hexn(v.extaddr, 16));
	if (o.rloc16 == null && o.extaddr == null)
		return null;
	put(o, 'age', whole(v.age, 0, 0x7fffffff));
	put(o, 'lq_in', whole(v.lq_in, 0, 3));
	put(o, 'avg_rssi', whole(v.avg_rssi, -127, 20));
	put(o, 'last_rssi', whole(v.last_rssi, -127, 20));
	return o;
}

// mesh is what the agent reports of the Thread network the AP's border
// router is in (0389), from the firmware's reply to `iot-radio thread`: its
// routers and children, what devices have registered with the border
// router, their names and what each offers, and the prefixes it announces.
// A border router that gave no answer says only that. Null where the reply
// is none, as on an AP without the call. No key and no dataset is in the
// reply, and none is passed on; nor is anything the manager does not know.
function mesh(reply) {
	if (type(reply) != 'object' || type(reply.answering) != 'bool')
		return null;
	let o = { answering: reply.answering };
	put(o, 'at', whole(reply.at, 1, 0x7fffffffffff));
	if (!o.answering)
		return o;
	if (STATES[reply.state ?? ''])
		o.state = reply.state;
	o.routers = [];
	for (let v in (type(reply.routers) == 'array' ? reply.routers : [])) {
		let r = node(v);
		if (r == null || length(o.routers) >= MESH)
			continue;
		put(r, 'next_hop', whole(v.next_hop, 0, 63));
		put(r, 'path_cost', whole(v.path_cost, 0, 255));
		put(r, 'lq_out', whole(v.lq_out, 0, 3));
		if (v.self === true)
			r.self = true;
		push(o.routers, r);
	}
	o.children = [];
	for (let v in (type(reply.children) == 'array' ? reply.children : [])) {
		let c = node(v);
		if (c == null || length(o.children) >= MESH)
			continue;
		put(c, 'timeout', whole(v.timeout, 0, 0x7fffffff));
		put(c, 'version', whole(v.version, 0, 255));
		for (let k in ['rx_on_idle', 'ftd'])
			if (type(v[k]) == 'bool')
				c[k] = v[k];
		push(o.children, c);
	}
	if (type(reply.srp) == 'object') {
		let s = { hosts: [], services: [] };
		if (SRP_STATES[reply.srp.state ?? ''])
			s.state = reply.srp.state;
		for (let v in (type(reply.srp.hosts) == 'array' ? reply.srp.hosts : [])) {
			let name = type(v) == 'object' ? plain(v.name, TEXT) : null;
			if (name == null || length(s.hosts) >= MESH)
				continue;
			let h = { name: name, addresses: slice(filter(map(type(v.addresses) == 'array' ? v.addresses : [], address), a => a != null), 0, ADDRESSES) };
			if (v.deleted === true)
				h.deleted = true;
			push(s.hosts, h);
		}
		for (let v in (type(reply.srp.services) == 'array' ? reply.srp.services : [])) {
			let instance = type(v) == 'object' ? plain(v.instance, TEXT) : null;
			if (instance == null || length(s.services) >= MESH)
				continue;
			let e = { instance: instance };
			put(e, 'type', plain(v.type, NAME));
			put(e, 'host', plain(v.host, TEXT));
			put(e, 'port', whole(v.port, 0, 65535));
			put(e, 'ttl', whole(v.ttl, 0, 0x7fffffff));
			let subs = texts(v.subtypes, SUBTYPES, NAME), keys = texts(v.txt_keys, TXT_KEYS, NAME);
			if (length(subs))
				e.subtypes = subs;
			if (length(keys))
				e.txt_keys = keys;
			if (v.deleted === true)
				e.deleted = true;
			push(s.services, e);
		}
		o.srp = s;
	}
	if (type(reply.prefixes) == 'object') {
		let p = {};
		put(p, 'omr', address(reply.prefixes.omr));
		put(p, 'onlink', address(reply.prefixes.onlink));
		if (length(keys(p)))
			o.prefixes = p;
	}
	return o;
}

export { state, mesh };
