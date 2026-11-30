// An AP's Thread and Zigbee radio (0379): what the agent reports of it,
// from the firmware's reply to `iot-radio status`. TestAgentIoTRadio runs
// this with the real ucode and compares what it prints with iotradio.out.
// The replies are a C-460's of 2026-11-14, its addresses and its Thread
// network's names made up: with no Thread network, with one just made, and
// with it attached; then the radio off, a service still starting, and
// replies shaped as no firmware should shape them.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/iotradio.uc

'use strict';

import { state, mesh } from 'aeolus.iotradio';

let reply = (thread, more) => ({
	chip: 'EFR32MG24',
	enabled: true,
	firmware: { mode: 'multiprotocol', version: 'SL-OPENTHREAD/2.4.6.0_GitHub-bdb394eb3; EFR32; Nov 14 2026 11:08:34' },
	services: {
		cpcd: { up: true, since: 1794710468, link: true, version: '4.4.6.0' },
		hci_bridge: { up: true, since: 1794710468 },
		otbr: { up: true, since: 1794710468, version: 'OPENTHREAD/gsdk-4.4.6; POSIX; Nov 10 2026 23:31:52' },
		zigbeed: { up: true, since: 1794710468 },
	},
	bluetooth: { hci: 'hci0', address: '02:00:00:00:0C:60' },
	thread,
	zigbee: { enabled: true, coordinator: true, tcp: { enabled: false, port: 6638, allowed: [], client: null } },
	...(more ?? {}),
});

// As the image boots: OpenThread's own values for nothing set.
let none = {
	enabled: true, backbone: 'br-lan.1', rest: { enabled: false, port: 8081, allowed: [] }, state: 'disabled', channel: 11, network_name: 'OpenThread',
	panid: '0xffff', extpanid: 'dead00beef00cafe', provisioned: false, rloc16: 'fffe', border_router: false, neighbor_list: [], neighbors: 0,
};
printf('no Thread network:\n%.J\n', state(reply(none)));

// A network just made, and then attached, alone: only what differs.
let made = { ...none, state: 'detached', channel: 22, network_name: 'example-net', panid: '0x1A2B', extpanid: '1122334455667788', provisioned: true };
printf('just made: %J\n', state(reply(made)).thread);
let leader = { ...made, state: 'leader', rloc16: '7000', partition_id: 255826337, border_router: true };
printf('attached: %J\n', state(reply(leader)).thread);

// With neighbours, as the plugin's code writes them: their RLOC16 with 0x,
// the AP's own without. One that says neither who nor where is left out,
// and what is no neighbour at all.
let two = {
	...leader, neighbors: 2, neighbor_list: [
		{ role: 'child', rloc16: '0x7001', age: 12, rssi: -61, extaddr: 'AABBCCDDEEFF0011' },
		{ role: 'router', rloc16: '0x2C00', age: 3, rssi: -74, extaddr: '0011223344556677' },
		{ role: 'child', age: 1 },
		'a neighbour',
		{ role: 'leader', rloc16: '0x4400', age: -1, rssi: 400, extaddr: 'short' },
	],
};
printf('neighbours: %J\n', state(reply(two)).thread.neighbor_list);

// Lent to Home Assistant: its doors open, with who is allowed and who is on.
let lent = reply({ ...leader, rest: { enabled: true, port: 8081, allowed: ['192.0.2.10', '2001:db8::10'] } });
lent.zigbee.tcp = { enabled: true, port: 6638, allowed: ['192.0.2.10', '2001:db8::10'], client: '192.0.2.10' };
printf('lent: %J %J\n', state(lent).thread.rest, state(lent).zigbee);

// The radio switched off: the reply stops after bluetooth.
let off = reply(null, { enabled: false, firmware: { mode: 'ble' } });
delete off.thread;
delete off.zigbee;
printf('off: %J\n', state(off));

// A service just started, one not running, Thread on before its border
// router answers, Zigbee off, and no Bluetooth device.
let starting = reply({ enabled: true, rest: { enabled: false, port: 8081, allowed: [] } });
starting.services = { cpcd: { up: true, since: 1794710468, link: false }, hci_bridge: { up: false }, otbr: { up: false, waiting: true }, zigbeed: { up: false, waiting: true } };
starting.firmware = { mode: 'unknown' };
starting.zigbee = { enabled: false };
delete starting.bluetooth;
printf('starting: %J\n', state(starting));

// The border router running and not answering, as the unit said with it
// stopped in its tracks: up, answering false, and Thread in its short form.
let frozen = reply({ enabled: true, rest: { enabled: false, port: 8081, allowed: [] } });
frozen.services.otbr = { up: true, since: 1794719278, answering: false };
frozen.firmware = { mode: 'multiprotocol' };
printf('not answering: %J %J\n', state(frozen).services.otbr, state(frozen).thread);
// Answering is said of one that is up, and is a yes or a no.
frozen.services.otbr = { up: false, answering: false };
frozen.services.cpcd = { up: true, since: 1794710468, link: true, answering: 'no' };
printf('answering of one not up, and not a yes or no: %J %J\n', state(frozen).services.otbr, state(frozen).services.cpcd);

// Shaped as it should not be: each field of the wrong kind is left out,
// what is too long is cut, what the manager does not know is not passed
// on, and the report still has the rest.
let odd = reply({
	enabled: 'yes', rest: 'open', state: 'sleeping', channel: 9, network_name: 17, panid: 65535, extpanid: 'xyz', provisioned: 'no', rloc16: '0xFFFE',
	partition_id: -1, border_router: 1, neighbors: '0', neighbor_list: 'none', dataset: 'a secret that is not to be passed on',
	backbone: "br-lan.1\nx",
}, { secrets: { network_key: 'not to be passed on' } });
let long = '';
for (let i = 0; i < 200; i++)
	long += 'v';
odd.firmware = { mode: 'zigbee-only', version: long };
odd.services = { cpcd: 'up', otbr: { up: 'true', since: 'yesterday', waiting: true, link: 1, version: [] }, extra: { up: true } };
odd.bluetooth = { hci: 5, address: 'XX:XX:XX:XX:XX:XX' };
odd.zigbee = { enabled: true, coordinator: 'yes', tcp: { enabled: true, port: 70000, allowed: [1, '', 'a\tb', '192.0.2.10'], client: 7 }, pan: 'not known here' };
let got = state(odd);
printf('odd: version %d long, mode %s; %J %J %J %J\n', length(got.firmware.version), got.firmware.mode, got.services, got.bluetooth, got.thread, got.zigbee);
printf('nothing more passed on: %s\n', join(' ', sort(keys(got))));

// The radio's own life (0391): as the firmware says it with no reset yet,
// with two, and badly said.
printf('radio: %J %J; badly said: %J %J\n', state(reply(none, { radio: { since: 1794792441, resets: 0 } })).radio,
	state(reply(none, { radio: { since: 1794792441, resets: 2, last_reset: 1794795000 } })).radio,
	state(reply(none, { radio: { since: 'then', resets: -1, last_reset: 0, more: 1 } })).radio ?? null, state(reply(none, { radio: 'ok' })).radio ?? null);

// Who reset it last, and why (0394): the radio itself, for its watchdog; its
// daemon restarted, a reason given with that left out; and badly said: no
// such resetter, a reason that is no number, a name of two lines, one too
// long, and one with a byte that is no letter.
let life = (more) => state(reply(none, { radio: { since: 1794792441, resets: 4, last_reset: 1794795000, ...more } })).radio;
printf('reset by: %J %J; badly said: %J %J %J %J %J\n',
	life({ last_reset_by: 'radio', last_reset_reason: 120, last_reset_reason_name: 'watchdog' }),
	life({ last_reset_by: 'daemon', last_reset_reason: 114, last_reset_reason_name: 'software' }),
	life({ last_reset_by: 'someone', last_reset_reason: 120, last_reset_reason_name: 'watchdog' }),
	life({ last_reset_by: 'radio', last_reset_reason: '120', last_reset_reason_name: "watchdog\nand more" }),
	life({ last_reset_by: 'radio', last_reset_reason: 256, last_reset_reason_name: 'a name that goes on for longer than any reason a radio gives for itself' }),
	life({ last_reset_by: 'radio', last_reset_reason: 112, last_reset_reason_name: 'power on' }),
	life({ last_reset_by: 'radio', last_reset_reason: 117, last_reset_reason_name: 'assert;rm' }));

// A backbone is a device's name, or it is not passed on.
printf('backbone: %J; none: %J %J %J %J\n', state(reply({ ...none, backbone: 'br-lan.20' })).thread.backbone,
	state(reply({ ...none, backbone: 'a device name too long' })).thread.backbone, state(reply({ ...none, backbone: 'br lan' })).thread.backbone,
	state(reply({ ...none, backbone: 7 })).thread.backbone, state(reply({ ...none, backbone: '' })).thread.backbone);

// No such radio: no reply, a reply that is no object, one with no chip.
printf('none: %J %J %J %J\n', state(null), state('ok'), state({}), state({ chip: '', enabled: true }));

// The Thread network the border router is in, device by device (0389).
// As an Arista C-460's firmware said it with no device on the network yet
// (2026-11-15), the addresses made up: the AP alone, its own router's row.
let alone = {
	at: 1794788281, answering: true, state: 'leader',
	routers: [{ id: 12, rloc16: '0x3000', extaddr: 'aabbccddeeff0001', next_hop: 63, path_cost: 0, lq_in: 0, lq_out: 0, age: 0, self: true }],
	children: [],
	srp: { state: 'disabled', hosts: [], services: [] },
	prefixes: { omr: 'fd00:db8:1:1::/64', onlink: 'fd00:db8:2:2::/64' },
};
printf('the mesh, alone:\n%.J\n', mesh(alone));
// With devices, as the firmware says it will write them: a second router
// heard directly and one known through it, two children, one asleep, and
// two devices registered, one of them gone.
let full = {
	...alone,
	routers: [...alone.routers,
		{ id: 5, rloc16: '0x1400', extaddr: 'aabbccddeeff0002', next_hop: 5, path_cost: 1, lq_in: 3, lq_out: 3, age: 4, avg_rssi: -58, last_rssi: -60 },
		{ id: 9, rloc16: '0x2400', extaddr: 'aabbccddeeff0003', next_hop: 5, path_cost: 2, lq_in: 0, lq_out: 0, age: 30 }],
	children: [
		{ id: 1, rloc16: '0x3001', extaddr: 'aabbccddeeff0011', age: 12, timeout: 240, lq_in: 3, rx_on_idle: false, ftd: false, version: 4, avg_rssi: -61, last_rssi: -63 },
		{ id: 2, rloc16: '0x3002', extaddr: 'aabbccddeeff0012', age: 2, timeout: 240, lq_in: 2, rx_on_idle: true, ftd: true, version: 4, avg_rssi: -74, last_rssi: -72 }],
	srp: { state: 'running',
		hosts: [{ name: 'A1B2C3D4E5F60708', addresses: ['fd00:db8:1:1:1234:5678:9abc:def0'], deleted: false }, { name: 'gone-host', addresses: [], deleted: true }],
		services: [{ instance: '0123456789ABCDEF-00000000000000A1', type: '_matter._tcp', subtypes: ['_I0123456789ABCDEF'], host: 'A1B2C3D4E5F60708', port: 5540, ttl: 7200, txt_keys: ['SII', 'SAI', 'T'], deleted: false }] },
};
let got_full = mesh(full);
printf('routers: %J\nchildren: %J\nsrp: %J\n', got_full.routers, got_full.children, got_full.srp);
// The border router gave no answer: that alone, with when.
printf('not answering: %J\n', mesh({ at: 1794788281, answering: false }));
// Shaped as it should not be: each field of the wrong kind is left out, a
// row that says neither address is no row, lists are cut at their most,
// what has a second line loses it, and nothing the manager does not know
// is passed on, a network key least of all.
let many = [];
for (let i = 0; i < 70; i++)
	push(many, { id: i, rloc16: sprintf('0x%04x', 0x4000 + i), extaddr: sprintf('aabbccddeeff%04x', i) });
let odd_mesh = mesh({
	at: 'now', answering: true, state: 'sleeping', network_key: 'not to be passed on',
	routers: [{ id: 'one', rloc16: '3000', extaddr: 'xyz', next_hop: 64, path_cost: -1, lq_in: 4, lq_out: 'good', age: -1, self: 'yes', avg_rssi: 21 }, { id: 3 }, 'a router'],
	children: many,
	srp: { state: 'asleep', hosts: [{ name: "a name\nwith a second line", addresses: ['fd00:db8::1', 'not an address', 7, "fd00::1\n"] }, { addresses: ['fd00:db8::2'] }, 'a host'],
		services: [{ instance: 'x', type: 7, host: [], port: 70000, ttl: -5, subtypes: 'one', txt_keys: ['a', 7, ''], secret: 'no' }, { type: '_matter._tcp' }] },
	prefixes: { omr: 'fd00::/64 and more', onlink: 9 },
});
printf('odd: %J; %d children kept of 70; srp %J; prefixes %J; keys %s\n', odd_mesh.routers, length(odd_mesh.children), odd_mesh.srp, odd_mesh.prefixes ?? null, join(' ', sort(keys(odd_mesh))));
// No such call: no reply, one that is no object, one that does not say
// whether the border router answers.
printf('none: %J %J %J\n', mesh(null), mesh('ok'), mesh({ at: 1 }));
