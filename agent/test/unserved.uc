// The clients an AP hears asking that are on none of its networks: for one
// of its own networks by name (0410), for another name, or for any network
// (0413). TestAgentUnserved runs this with the real ucode and compares what
// it prints with unserved.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/unserved.uc

'use strict';

import * as unserved from 'aeolus.unserved';

const A = '02:00:00:00:00:0a', B = '02:00:00:00:00:0b', C = '02:00:00:00:00:0c', D = '02:00:00:00:00:0d', E = '02:00:00:00:00:0e';
const ALL = 'ff:ff:ff:ff:ff:ff';
const T = 1795600000000;   // ms by the calendar's clock

function bytes(mac) {
	return join('', map(split(mac, ':'), x => chr(hex(x))));
}

// probe is a probe request as a radio hands it up: to every station, from
// a client, for a network by name or for any.
function probe(from, ssid, fc) {
	let f = chr(fc ?? 0x40, 0) + chr(0, 0) + bytes(ALL) + bytes(from) + bytes(ALL) + chr(0, 0);
	return f + chr(0, length(ssid)) + ssid + chr(1, 4, 0x82, 0x84, 0x8b, 0x96);
}

function heard(frame, freq, signal) {
	return { what: 'heard', key: false, frame: frame, freq: freq, signal: signal };
}

print('== A probe request, read\n');
printf('  for a network by name: %J\n', unserved.probe_of(heard(probe(A, 'Home_Wi-Fi_IoT'), 2412, -55)));
printf('  a name of other bytes, kept as they are: %J\n', length(unserved.probe_of(heard(probe(A, 'caf\xc3\xa9'), 2412, -55)).ssid));
printf('  for any network: %J\n', unserved.probe_of(heard(probe(A, ''), 2412, -55)));
printf('  from a group address: %J\n', unserved.probe_of(heard(probe('03:00:00:00:00:0a', 'Home_Wi-Fi_IoT'), 2412, -55)));
printf('  another frame (an authentication): %J\n', unserved.probe_of(heard(probe(A, 'Home_Wi-Fi_IoT', 0xb0), 2412, -55)));
printf('  one the AP sent: %J\n', unserved.probe_of({ ...heard(probe(A, 'Home_Wi-Fi_IoT'), 2412, -55), what: 'sent' }));
printf('  cut short: %J\n', unserved.probe_of(heard(substr(probe(A, 'Home_Wi-Fi_IoT'), 0, 30), 2412, -55)));
printf('  a signal no radio says: %J\n', unserved.probe_of(heard(probe(A, 'Home_Wi-Fi_IoT'), 2412, 3)).signal);

print('\n== Channels and bands\n');
for (let f in [2412, 2437, 2462, 2484, 5180, 5745, 5935, 5955, 6115, 7115, 2413, 4900, null])
	printf('  %J: channel %J, %J\n', f, unserved.channel(f), unserved.band(f));

print('\n== Kept, whatever it asks for\n');
let own = { 'Home_Wi-Fi_IoT': 'home-wi-fi-iot', 'Sweet': 'sweet', 'Theirs': '' };
let st = unserved.keeper();
let p = unserved.probe_of(heard(probe(A, 'Home_Wi-Fi_IoT'), 2412, -56));
printf('  the first: %J\n', unserved.take(st, p, own, 'phy0', T));
printf('  handed up again for the radio\'s next network, 2 ms on: %J\n', unserved.take(st, p, own, 'phy0', T + 2));
printf('  the same, heard by another radio: %J\n', unserved.take(st, p, own, 'phy1', T + 2));
printf('  a network not of this AP: %J\n', unserved.take(st, unserved.probe_of(heard(probe(B, 'Neighbours'), 2412, -60)), own, 'phy0', T));
printf('  a network of the AP\'s not of Aeolus: %J\n', unserved.take(st, unserved.probe_of(heard(probe(B, 'Theirs'), 2412, -60)), own, 'phy0', T + 100));
printf('  any network: %J\n', unserved.take(st, unserved.probe_of(heard(probe(D, ''), 2437, -40)), own, 'phy0', T + 200));
printf('  a frequency of no band: %J\n', unserved.take(st, unserved.probe_of(heard(probe(E, 'Sweet'), 4900, -60)), own, 'phy0', T));
// A device that keeps to its channel: once a second and a bit, for twenty minutes.
for (let i = 1; i <= 1090; i++)
	unserved.take(st, unserved.probe_of(heard(probe(A, 'Home_Wi-Fi_IoT'), 2412, i % 2 ? -71 : -55)), own, 'phy0', T + i * 1100);
printf('  after twenty minutes: %J\n', st.clients[A]);
printf('  the one that asked for two other names: %J\n', st.clients[B]);

print('\n== At most so many other names a client asks for\n');
let n = unserved.keeper();
let names = ['one', 'two', 'three', 'four', 'five', 'two'];
for (let i = 0; i < length(names); i++)
	unserved.take(n, unserved.probe_of(heard(probe(E, names[i]), 2412, -60)), own, 'phy0', T + i * 100);
printf('  %J\n', sort(keys(n.clients[E].names)));

print('\n== A client heard again after a gap begins a new asking\n');
let g = unserved.keeper();
unserved.take(g, unserved.probe_of(heard(probe(B, 'Sweet'), 2437, -48)), own, 'phy0', T);
unserved.take(g, unserved.probe_of(heard(probe(B, 'Sweet'), 2437, -50)), own, 'phy0', T + unserved.GAP + 1);
printf('  %J\n', g.clients[B]);

print('\n== What is said: of a network of this AP\'s (0410), and every one heard (0413)\n');
unserved.take(st, unserved.probe_of(heard(probe(C, 'Sweet'), 5180, -62)), own, 'phy1', T + 1000);
unserved.take(st, unserved.probe_of(heard(probe(E, 'caf\xc3\xa9'), 5180, -80)), own, 'phy1', T + 1100);
let w = T + 1090 * 1100;
printf('  of this AP\'s, the longest asking first: %J\n', map(unserved.said(st), x => [x.mac, x.network, x.band, x.channel, x.count, x.last - x.first]));
printf('  heard, by name first, then the strongest:\n');
for (let x in unserved.heard(st))
	printf('    %s network %J names %J any %J best %J\n', x.mac, x.network, x.ssids, x.any, x.best);

print('\n== Let go: the clients that are on, and those heard too long ago\n');
unserved.keep(st, { [B]: true }, w);
printf('  B on, the rest but A last heard twenty minutes ago: %J\n', map(unserved.heard(st), x => x.mac));
unserved.keep(st, {}, w + unserved.KEPT + 1);
printf('  ten minutes after the last: %J %J\n', unserved.said(st), unserved.heard(st));
printf('  the same probe again is a new one then: %J\n', unserved.take(st, p, own, 'phy0', w + unserved.KEPT + 2));

print('\n== At most so many kept, those heard last the longest ago let go\n');
let many = unserved.keeper();
for (let i = 0; i < unserved.MOST + 10; i++)
	unserved.take(many, unserved.probe_of(heard(probe(sprintf('02:00:00:00:%02x:%02x', i >> 8, i & 255), 'Sweet'), 2412, -60)), own, 'phy0', T + i * 100);
unserved.keep(many, {}, T + (unserved.MOST + 10) * 100);
let left = sort(keys(many.clients));
printf('  %d kept, from %s; %d said, %d heard\n', length(left), left[0], length(unserved.said(many)), length(unserved.heard(many)));

// What the manager takes without a longest (0466): a neighbour's device
// that asks every six seconds and never stops, heard for eight days.
print('\n== One that never stops asking has one asking, however long; a clock set forward begins another\n');
let ever = unserved.keeper();
let q = unserved.probe_of(heard(probe(B, 'Neighbours'), 2412, -70));
const DAY = 86400000;
for (let ms = 0; ms <= 8 * DAY; ms += 6000) {
	unserved.take(ever, q, own, 'phy0', T + ms);
	if (ms % 600000 == 0)
		unserved.keep(ever, {}, T + ms);
}
let e = unserved.heard(ever)[0];
printf('  after eight days: began %d ms after the first probe, %d days long, %d probes\n', e.first - T, (e.last - e.first) / DAY, e.count);
// The AP's clock set right, a day on: not the same asking stretched by it.
unserved.take(ever, q, own, 'phy0', T + 9 * DAY);
e = unserved.heard(ever)[0];
printf('  with the clock set forward a day: began %d days after the first probe, %d ms long, %d probes\n', (e.first - T) / DAY, e.last - e.first, e.count);
