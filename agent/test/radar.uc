// The radar survey's rules (0490), run on any machine with ucode:
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/radar.uc
// radar.out is what it must print.

'use strict';

import * as radar from 'aeolus.radar';

let all = [52, 56, 60, 64, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 144];
// states are what Linux says of the channels: usable, but for those said.
function states(list, other) {
	let out = {};
	for (let c in list)
		out['' + c] = { radar: true, state: other?.['' + c] ?? 'usable', cac: 60 };
	return out;
}

printf('blocks %J\n', radar.blocks(states(all)));
printf('blocks, 144 not allowed %J\n', radar.blocks(states(filter(all, c => c != 144))));
printf('blocks, 116 to 128 not allowed, nor 56 %J\n', radar.blocks(states(filter(all, c => c != 56 && (c < 116 || c > 128)))));
printf('blocks, none %J %J\n', radar.blocks({}), radar.blocks(null));
// One the country shares with no radar is none of the survey's.
printf('blocks, 52 to 64 with no radar %J\n', radar.blocks({ ...states(all), '52': { radar: false }, '56': { radar: false }, '60': { radar: false }, '64': { radar: false } }));

// As iw printed them on a C-360 on 2027-01-01, its 5 GHz radio put on 100.
let dev = join('\n', [
	'phy#3', '\tInterface phy3-ap0', '\t\tchannel 37 (6135 MHz), width: 160 MHz, center1: 6185 MHz',
	'phy#2', '\tInterface as-mon0', '\t\ttype monitor', '\t\tchannel 60 (5300 MHz), width: 20 MHz (no HT), center1: 5300 MHz',
	'phy#1', '\tInterface phy1-ap0', '\t\tchannel 11 (2462 MHz), width: 20 MHz, center1: 2462 MHz',
	'phy#0', '\tInterface phy0-ap0', '\t\tssid a channel 52 (5260 MHz)', '\t\tchannel 100 (5500 MHz), width: 40 MHz, center1: 5510 MHz',
]);
let spans = radar.used(dev);
printf('used %J, nothing %J\n', spans, radar.used(null));
let whole = radar.blocks(states(all));
printf('open %J\n', map(whole, b => radar.open(b, states(all), spans)));
printf('open, radar on 120 %J\n', map(whole, b => radar.open(b, states(all, { '120': 'unavailable' }), spans)));
printf('open beside a 160 MHz radio on 36 to 64 %J\n', radar.open(whole[0], states(all), [[5170, 5330]]));
printf('open beside a radio on 36 to 48 %J\n', radar.open(whole[0], states(all), [[5170, 5250]]));

// Each in turn, the one looked at longest ago first.
printf('next, none looked at %J\n', radar.next(states(all), spans, {}));
printf('next %J\n', radar.next(states(all), spans, { '52-64': 30, '116-128': 10, '132-144': 20 }));
printf('next, all closed %J\n', radar.next(states([52, 56, 60, 64], { '52': 'unavailable' }), [], {}));

// Only where it ends before airscan's next scan and next sweep.
let st = (x) => ({ state: 'clients', loan: null, precheck: null, next: { bss: 1100, spectral: 1700 }, ...(x ?? {}) });
printf('room %J, just %J, a scan due %J, a sweep due %J, scanning %J, lent %J, checking %J, no times %J, nothing %J\n',
	radar.room(st(), 1000), radar.room(st(), 1030), radar.room(st(), 1031), radar.room(st({ next: { bss: 1300, spectral: 1040 } }), 1000),
	radar.room(st({ state: 'bss' }), 1000), radar.room(st({ loan: { to: 'a test' } }), 1000), radar.room(st({ precheck: { id: 'rrm-5g-1' } }), 1000),
	radar.room(st({ next: null }), 1000), radar.room(null, 1000));
printf('ever %J, scans each minute %J\n', radar.ever({ config: { bss_interval: 300, spectral_interval: 900 } }), radar.ever({ config: { bss_interval: 60 } }));

for (let b in [[52, 56, 60, 64], [132, 136], [140]])
	printf('ask %J\n', radar.ask(b, 7));
printf('hit %J, none %J, elsewhere %J\n', radar.hit([52, 56], states(all, { '56': 'unavailable' })), radar.hit([52, 56], states(all)),
	radar.hit([52, 56], states(all, { '60': 'unavailable' })));
printf('ours %J %J %J\n', radar.ours('survey-3'), radar.ours('rrm-5g-3'), radar.ours(null));
let kept = [];
for (let i = 1; i <= 30; i++)
	kept = radar.keep(kept, { at: i });
printf('kept %d, from %d to %d\n', length(kept), kept[0].at, kept[length(kept) - 1].at);
