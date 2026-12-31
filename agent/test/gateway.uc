// An internet gateway's choice of connection (0470): what is made of the
// agent's section, when a connection is down, when the traffic moves and
// when it goes back. TestAgentGateway runs this with the real ucode and
// compares what it prints with gateway.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/gateway.uc

'use strict';

import * as fs from 'fs';
import * as g from 'aeolus.gateway';
import * as modem from 'aeolus.modem';
import { render, PACKAGES } from 'aeolus.render';
import { text } from 'aeolus.uciexport';

print('== The agent\'s section, as the renderer writes it\n');
let section = { '.type': 'gateway', inside: 'lan', go_back: '5',
	connection: ['fiber aeolus_wan_fiber lan2 lan2', 'starlink aeolus_wan_starlink lan3 lan3', 'cell aeolus_wan_cell wwan0 awan0badcafe'] };
let want = g.settings_of(section);
printf('%J\n', want);
printf('one alone: %J\n', map(g.settings_of({ ...section, connection: section.connection[0] }).connections, c => c.id));
printf('by hand: %J; no word: %J; 30: %J\n', g.settings_of({ ...section, go_back: 'manual' }).go_back, g.settings_of({ ...section, go_back: null }).go_back, g.settings_of({ ...section, go_back: '30' }).go_back);
printf('its own addresses: %J; one of them bad: %J\n', g.settings_of({ ...section, check: ['198.51.100.7', '203.0.113.77'] }).check, g.settings_of({ ...section, check: ['198.51.100.7', '$(reboot)'] }).check);
// Each goes into a command: what is no entry is none.
printf('no gateway, and what is no entry: %J %J %J %J\n', g.settings_of(null), g.settings_of({ '.type': 'gateway' }),
	g.settings_of({ ...section, connection: ['a aeolus_wan_a lan2;reboot lan2'] }), g.settings_of({ ...section, connection: ["a aeolus_wan_a lan2 lan2\nx"] }));

printf('a modem: %J\n', g.settings_of({ ...section, connection: ['cell aeolus_wan_cell wwan0 wwan0 modem', 'x aeolus_wan_x lan2 lan2 other'] }).connections);

print('\n== The AP\'s modems\n');
let usb = [{ net: 'wwan1', device: '/dev/cdc-wdm1', driver: 'qmi_wwan' }, { net: 'wwan0', device: '/dev/cdc-wdm0', driver: 'qmi_wwan' },
	{ net: 'usb0', device: '/dev/cdc-wdm2', driver: 'cdc_mbim' }, { net: 'a;reboot', device: '/dev/cdc-wdm3', driver: 'qmi_wwan' }, { net: 'wwan4', device: '/dev/../etc', driver: 'qmi_wwan' }];
printf('%J\nwithout its protocol: %J; nothing: %J\n', modem.modems({ usb, protos: ['dhcp', 'qmi'] }), modem.modems({ usb, protos: ['dhcp'] }), modem.modems(null));
printf('not one of its own interfaces: %J %J\n', modem.was('lan2', { proto: 'dhcp', device: 'lan2' }), modem.was('wwan0', null));

printf('one in the chip: %J; without its protocol: %J\n', modem.modems({ nets: ['lo', 'rmnet_ipa0'], protos: ['qrtr'] }), modem.modems({ nets: ['rmnet_ipa0'], protos: ['qmi'] }));
printf('there by: %J %J; doing: %J %J\n', modem.there('qrtr', 'rmnet_data0'), modem.there('qmi', 'wwan0'), modem.doing('qrtr'), modem.doing(null));

printf('turned off: %J; no service: %J\n', modem.radios([ { ifname: 'wwan0', state: 'off' }, { ifname: 'wwan1', state: 'failed', reason: "no\nanswer " },
	{ ifname: 'wwan2', state: 'asleep' }, { ifname: '../x', state: 'off' }, null, 'text' ]), modem.radios(null));

print('\n== A modem OpenWrt has given up on\n');
{
	// What is said of it: while it starts, once it failed, with its settings
	// changed since, and after the daemon was started again.
	let cell = g.settings_of({ ...section, connection: 'cell aeolus_wan_cell rmnet_data0 rmnet_data0 modem' }), s = g.fresh(0);
	let at = (now, look) => {
		look = { cell: { link: true, asked: { pin: '1', rest: 'a' }, ...look } };
		g.take(s, cell, look, [], {}, now);
		let c = g.state(s, cell, look, now).connections[0];
		printf('  %d: %J\n', int(now), { why: c.why, says: c.says, again: c.again });
	};
	at(0, { says: 'waiting for a carrier to let the SIM on (up to 120 s)' });
	at(120, { why: 'NETWORK_REGISTRATION_FAILED', says: 'no carrier let the SIM on in 120 s', blocked: true });
	at(300.25, { blocked: true });
	s = g.again(g.state(s, cell, { cell: { link: true, blocked: true } }, 300), cell, 0, 0);
	at(5, { blocked: true });
	at(10, { why: 'PIN_FAILED', says: 'the SIM did not take the PIN', blocked: true });
	at(15, { address: '100.64.0.2', bits: 32 });
}
{
	let cell = g.settings_of({ ...section, connection: 'cell aeolus_wan_cell wwan0 wwan0 modem' });
	for (let try_ in [['no SIM', 'SIM_NOT_INITIALIZED'], ['a wrong PIN', 'PIN_FAILED']]) {
		let s = g.fresh(0), asked = { pin: '1', rest: 'a' }, at = [];
		for (let now = 0; now <= 1500; now += 5) {
			if (now == 1300)
				asked = { pin: '1', rest: 'b' };
			if (now == 1400)
				asked = { pin: '2', rest: 'b' };
			// Why is said until the settings change.
			for (let a in g.take(s, cell, { cell: { link: true, why: now < 1300 ? try_[1] : null, blocked: true, asked } }, [], {}, now))
				push(at, a.do + ' ' + now);
		}
		// Started again, the daemon still knows it was the PIN.
		let on = g.again(g.state(s, cell, {}, 1500), cell, 0, 0), more = [];
		for (let now = 0; now <= 700; now += 5)
			for (let a in g.take(on, cell, { cell: { link: true, blocked: true, asked } }, [], {}, now))
				push(more, a.do + ' ' + now);
		printf('started again: %J; ', more);
		printf('%s, another APN at 1300, another PIN at 1400: %J\n', try_[0], at);
	}
}

{
	// A wrong PIN set while it worked is tried once, by OpenWrt itself.
	let cell = g.settings_of({ ...section, connection: 'cell aeolus_wan_cell wwan0 wwan0 modem' }), s = g.fresh(0), at = [];
	for (let now = 0; now <= 1000; now += 5)
		for (let a in g.take(s, cell, { cell: now < 100 ? { link: true, address: '100.64.0.2', bits: 10, asked: { pin: '1', rest: 'a' } }
				: { link: true, why: 'PIN_FAILED', blocked: true, asked: { pin: '2', rest: 'a' } } }, [], { cell: now < 100 }, now))
			push(at, a.do + ' ' + now);
	printf('a wrong PIN set while it worked: %J\n', at);
}

print('\n== Addresses in common\n');
for (let t in [['192.168.1.50', 24, '192.168.1.0', 24], ['192.168.1.50', 24, '192.168.2.1', 24], ['10.0.5.1', 8, '10.200.0.1', 24], ['100.64.3.2', 10, '192.168.1.1', 24], ['203.0.113.1', 32, '203.0.113.1', 32], ['x', 24, '192.168.1.1', 24]])
	printf('%s/%d and %s/%d: %J\n', ...t, g.overlaps(...t));

// A play of looks, five seconds apart. How each connection is: 'ok',
// 'mute' (a link and an address, and nothing answers), 'unplugged',
// 'waiting' (no address yet), 'inside' (an address of the network's own).
const HOW = {
	ok: { link: true, address: '100.64.0.2', bits: 10, router: '100.64.0.1' },
	mute: { link: true, address: '100.64.0.2', bits: 10, router: '100.64.0.1' },
	waiting: { link: true },
	unplugged: { link: false },
	inside: { link: true, address: '192.168.1.77', bits: 24, router: '192.168.1.1' },
};
let inside = [{ address: '192.168.1.5', bits: 24 }];
let st, t, asked;
function play(want, how, seconds, best) {
	let end = t + seconds;
	for (; t < end; t += 5) {
		let seen = {}, answers = {};
		for (let c in want.connections)
			seen[c.id] = HOW[how[c.id]];
		for (let c in g.due(st, want, seen, inside, t)) {
			answers[c.id] = how[c.id] == 'ok';
			asked[c.id] = (asked[c.id] ?? 0) + 1;
		}
		let before = map(want.connections, c => st.conns[c.id]?.state);
		for (let a in g.take(st, want, seen, inside, answers, t, best))
			printf('  %4d s: %s %s%s\n', t, a.do, a.id, a.why ? ` (${a.why}${a.from ? ', from ' + a.from : ''})` : '');
		best = false;
		for (let i, c in want.connections)
			if (st.conns[c.id].state != before[i])
				printf('  %4d s: %s is %s\n', t, c.id, st.conns[c.id].state);
	}
	printf('  %4d s: on %s, %s\n', t, st.active, g.online(st) ? 'online' : 'not online');
}
function begin(what) {
	print('\n== ' + what + '\n');
	t = 1000;
	st = g.fresh(t);
	asked = {};
}

begin('All work: the first is used, and the spares are asked seldom');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 300);
printf('  asked: %J\n', asked);
print('The first stops answering, its link still up: three misses, and the next is used\n');
play(want, { fiber: 'mute', starlink: 'ok', cell: 'ok' }, 60);
print('It comes back: used again once it has worked five minutes, not before\n');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 400);

begin('One that comes and goes does not take the network with it');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 90);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 30);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 200);
play(want, { fiber: 'mute', starlink: 'ok', cell: 'ok' }, 60);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 200);

begin('Two down: the third; all down: it stays where it is; the first back is taken');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 30);
play(want, { fiber: 'unplugged', starlink: 'mute', cell: 'ok' }, 60);
play(want, { fiber: 'unplugged', starlink: 'mute', cell: 'mute' }, 60);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'mute' }, 30);

begin('A single unanswered look moves nothing');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 30);
play(want, { fiber: 'mute', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 30);

begin('A start with the first slow to get an address: it is waited for, not for ever');
play(want, { fiber: 'waiting', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 20);
begin('A start with the first slow in earnest: the next meanwhile, and back to the first at once within a minute');
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 40);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 10);
begin('A start with the first having a link and no internet');
play(want, { fiber: 'mute', starlink: 'ok', cell: 'ok' }, 40);

begin('Its cable goes back into the network: let go of at once, and tried again ten minutes on, or when it is moved');
play(want, { fiber: 'inside', starlink: 'ok', cell: 'ok' }, 20);
play(want, { fiber: 'waiting', starlink: 'ok', cell: 'ok' }, 60);
printf('  %J\n', g.state(st, want, {}, t).connections[0]);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 20);
begin('The same, and nobody moves it');
play(want, { fiber: 'inside', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'waiting', starlink: 'ok', cell: 'ok' }, 600);
begin('The same, its port off and on again as it is let go of: that is no cable moved');
play(want, { fiber: 'inside', starlink: 'ok', cell: 'ok' }, 5);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'waiting', starlink: 'ok', cell: 'ok' }, 60);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 20);
begin('The same, and the daemon started again: it is tried again at once');
play(want, { fiber: 'inside', starlink: 'ok', cell: 'ok' }, 10);
st = g.again(json(sprintf('%J', g.state(st, want, {}, t))), want, 10, t);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 5);
play(want, { fiber: 'waiting', starlink: 'ok', cell: 'ok' }, 10);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 20);

begin('Going back by hand alone: it is not gone back to until a person says so');
let hand = g.settings_of({ ...section, go_back: 'manual' });
play(hand, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 90);
play(hand, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 20);
play(hand, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 1200);
play(hand, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 10, true);

begin('A person puts another first: it is used at once');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 30);
let other = g.settings_of({ ...section, connection: [section.connection[1], section.connection[0], section.connection[2]] });
play(other, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 20);
print('And the one in use is taken away\n');
let less = g.settings_of({ ...section, connection: [section.connection[0], section.connection[2]] });
play(less, { fiber: 'ok', cell: 'ok' }, 10);

begin('The daemon started again: nothing moves, and the time a connection has worked still counts');
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 90);
play(want, { fiber: 'unplugged', starlink: 'ok', cell: 'ok' }, 20);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 200);
let was = json(sprintf('%J', g.state(st, want, { fiber: HOW.ok, starlink: HOW.ok, cell: HOW.ok }, t)));
printf('  %J\n', was);
t += 10;
st = g.again(was, want, 10, t);
play(want, { fiber: 'ok', starlink: 'ok', cell: 'ok' }, 150);
printf('  of another order, or nothing kept, a fresh start: %J %J\n', g.again(was, other, 10, t).active, g.again(null, want, 0, t).active);

// An AP made a gateway, rendered again, and made one no more.
print('\n== Made a gateway and unmade, by the renderer\n');
let dir = match(SCRIPT_NAME, /^(.*)\/[^\/]*$/)?.[1] ?? '.';
let c = json(fs.readfile(dir + '/cases/gateway.json')), current = json(fs.readfile(dir + '/' + c.current));
for (let pkg in c.extra)
	for (let name in c.extra[pkg])
		current[pkg][name] = c.extra[pkg][name];
let plain = render({ ...c.intent, gateway: null }, current, c.facts).config;
let made = render(c.intent, plain, c.facts);
let again = render(c.intent, made.config, { ...c.facts, router: null });
let off = render({ ...c.intent, gateway: null }, made.config, c.facts);
printf('made: %J; rendered again, its router not said: %J; unmade: %J\n', made.changed, again.changed, off.changed);
for (let p in PACKAGES) {
	let had = split(text(p, plain[p]), "\n"), has = split(text(p, off.config[p]), "\n");
	for (let l in filter(had, l => index(has, l) < 0))
		printf('  not as before in %s: %s\n', p, trim(l));
	for (let l in filter(has, l => index(had, l) < 0))
		printf('  new in %s: %s\n', p, trim(l));
}
