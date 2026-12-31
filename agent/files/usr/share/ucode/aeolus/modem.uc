// An AP's modems, as internet connections (0470): which there are, and what
// interface each is used by. A kind of modem is a row of KINDS: OpenWrt's
// own protocol for it does the work, and Aeolus only says which SIM's
// network to ask for. A modem whose protocol is not installed is none.
//
// This asks nothing and does nothing itself: what the AP has is given it,
// so that every kind can be tried without one.

'use strict';

// A modem goes by its network device's name, as a port does. Each kind has
//   proto:    OpenWrt's protocol for it, a file in /lib/netifd/proto
//   roaming:  whether that protocol can be told to stay off other networks
//   find:     the modems of that kind in what the AP has, { name, device }
//   options:  what its interface is given besides the protocol
//   there:    the network device that says the modem is there, where that is
//             not the one its connection is by
//   doing:    a file with what its protocol is doing just now, in words
const KINDS = [
	{
		// A USB modem that speaks QMI: uqmi's.
		proto: 'qmi', roaming: false,
		find: has => map(filter(has.usb ?? [], u => u.driver == 'qmi_wwan'), u => ({ name: u.net, device: u.device })),
		// IPv4 alone, as nothing else is carried over a connection yet.
		options: (c, m) => ({ device: m.device, apn: c.apn, pincode: c.pin, pdptype: 'ipv4' }),
	},
	{
		// The modem inside a Qualcomm SDX router's own chip, as the FX4200:
		// its port's protocol, which says why in words of its own.
		proto: 'qrtr', roaming: false, there: 'rmnet_ipa0', doing: '/var/run/fx-cell/now',
		find: has => index(has.nets ?? [], 'rmnet_ipa0') >= 0 ? [{ name: 'rmnet_data0', device: 'rmnet_data0' }] : [],
		options: (c, m) => ({ device: m.device, apn: c.apn, pincode: c.pin }),
	},
];

const NAME = /^[a-z][a-z0-9._-]{0,14}$/;
const DEVICE = /^([/]dev[/][a-zA-Z0-9_-]{1,32}|[a-z][a-z0-9._-]{0,14})$/;

function kind_of(proto) {
	return filter(KINDS, k => k.proto == proto)[0];
}

// modems is the AP's, by name: { name, proto, device, roaming }. has is what
// it has: protos, the protocols that are installed; usb, its modems on USB,
// each { net, device, driver }; and nets, its network devices.
function modems(has) {
	let out = [];
	for (let k in KINDS) {
		if (index(has?.protos ?? [], k.proto) < 0)
			continue;
		for (let m in k.find(has))
			if (match(m.name ?? '', NAME) && match(m.device ?? '', DEVICE))
				push(out, { ...m, proto: k.proto, roaming: k.roaming });
	}
	return sort(out, (a, b) => a.name < b.name ? -1 : 1);
}

// options is what the interface of a connection over modem m is given.
function options(c, m) {
	let k = kind_of(m.proto);
	return k ? { proto: k.proto, ...k.options(c, m) } : null;
}

// was is the modem an interface was made for, from the interface itself: a
// modem that is starting, or has restarted, is not there for a while, and
// its connection is not given up for that.
function was(name, s) {
	return kind_of(s?.proto) && s.device ? { name, proto: s.proto, device: s.device } : null;
}

// there is the network device that says the modem of a connection by port is
// there, and doing the file with what its protocol is doing, or null.
function there(proto, port) {
	return kind_of(proto)?.there ?? port;
}

function doing(proto) {
	return kind_of(proto)?.doing;
}

// radios is what OpenWrt says of the modems it was told to turn off, by
// name: { state, why }. said is what its service keeps of each, and may be
// anything; a state it has no word for is not told.
const STATES = ['on', 'off', 'failed', 'absent'];

function radios(said) {
	let out = {};
	for (let s in said ?? []) {
		if (type(s) != 'object' || type(s.ifname) != 'string' || !match(s.ifname, NAME) || index(STATES, s.state) < 0)
			continue;
		let why = type(s.reason) == 'string' ? substr(trim(replace(s.reason, /[^ -~]+/g, ' ')), 0, 240) : '';
		out[s.ifname] = length(why) ? { state: s.state, why } : { state: s.state };
	}
	return out;
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { modems, options, was, there, doing, radios };
