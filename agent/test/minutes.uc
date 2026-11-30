// What a minute came to (0207): TestAgentMinutes runs this with the real
// ucode and compares what it prints with minutes.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/minutes.uc

'use strict';

import * as minutes from 'aeolus.minutes';

// A radio's survey, every 5 s: its channel busy a fifth of the time, then
// half of it for one stretch; its counts going back once, as when it moved.
let at = 1000000, sv = (time, busy, rx, tx, noise) => ({ time: time, busy: busy, rx: rx, tx: tx, noise: noise, power: 17, channel: 36, width: 80, clients: 2 });
let base = sv(at, 200000, 100000, 50000, -95);
let samples = [];
for (let i = 1; i <= 12; i++)
	push(samples, sv(at + i * 5000, 200000 + i * 1000 + (i == 6 ? 1500 : 0), 100000 + i * 500, 50000 + i * 200, i == 3 ? 0 : -95));
printf('radio %J\n', minutes.radio(base, samples));
let moved = [...slice(samples, 0, 6), sv(10, 2, 1, 0, -90), sv(5010, 1002, 501, 200, -90)];
printf('radio, its counts gone back %J\n', minutes.radio(base, moved));
printf('radio, its first minute %J\n', minutes.radio(null, slice(samples, 0, 2)));
printf('radio, no survey %J\n', minutes.radio(null, [{ power: 20, channel: 6, width: 20, clients: 0 }]));
printf('radio, nothing %J\n', minutes.radio(null, []));

// A station as nl80211 says it, and on an ath11k radio.
let sta = { signal: -61, signal_avg: -60, tx_bitrate: { bitrate32: 8667 }, rx_bitrate: { bitrate: 1300 }, tx_packets: 100, tx_retries: 0,
	tx_failed: 1, rx_packets: 90, tx_bytes64: 50000, rx_bytes: 20000, connected_time: 300 };
printf('station %J\n', minutes.station(sta));
printf('station on ath11k %J\n', minutes.station(sta, true, 7));
printf('station on ath11k, not read %J\n', minutes.station(sta, true, null));

// A client over a minute: it grew its counts, joined again halfway, and
// the radio counted its retries only at the minute's ends.
let st = (sig, conn, tx, retries, failed, bytes) => ({ signal: sig, tx_rate: 86.7, rx_rate: 130, tx_packets: tx, tx_retries: retries, tx_failed: failed,
	rx_packets: tx, tx_bytes: bytes, rx_bytes: bytes / 2, connected: conn });
let cb = st(-60, 300, 1000, 10, 1, 100000);
let cs = [st(-62, 305, 1100, null, 1, 110000), st(-70, 310, 1200, null, 2, 120000), st(-64, 3, 20, null, 0, 2000), st(-66, 8, 60, 4, 0, 6000)];
printf('client %J\n', minutes.client(cb, cs, 5));
printf('client, its first sample %J\n', minutes.client(null, [cs[0]], 5));
printf('client, nothing %J\n', minutes.client(null, [], 5));
// A count that went below zero in a driver's 32 bits (0272, mt76's tx
// retries, B124): passed over, it grows on from the count before it; a
// count that went back starts again; and growth, as ever.
let neg = 4294967296 - 19;
let cn = [st(-60, 305, 1100, neg, 1, 110000), st(-60, 310, 1200, 14, 1, 120000), st(-60, 315, 1300, 20, 1, 130000)];
printf('client, retries below zero %J\n', minutes.client(cb, cn, 5).tx_retries);
printf('grew by %J %J %J %J %J\n', minutes.grew_by(10, 15), minutes.grew_by(10, neg), minutes.grew_by(15, 10), minutes.grew_by(null, 5), minutes.grew_by(neg, neg + 9));

// A minute on an AP: two radios, one with two clients.
let radios = {
	radio1: { band: '5g', base: base, samples: samples, clients: {
		'aa:bb:cc:00:00:02': { ssid: 'Lab', base: cb, samples: cs },
		'aa:bb:cc:00:00:01': { ssid: 'Lab', base: null, samples: [st(-50, 1, 1, 0, 0, 10), st(-52, 6, 5, 0, 0, 900000)] },
	} },
	radio0: { band: '2g', base: null, samples: [{ power: 8, channel: 6, width: 20, clients: 0 }], clients: {} },
	radio2: { band: '6g', base: null, samples: [], clients: {} },
};
printf('minute %J\n', minutes.minute(1792627200, radios));
printf('tenth %J %J %J whole %J %J\n', minutes.tenth(12.345), minutes.tenth(-0.05), minutes.tenth(0), minutes.whole(-60.5), minutes.whole(2.4));

// What the minute came to on each radio, for the AP's own daemons (0207):
// a radio that sent too little to say how much was tried again says none;
// mt76's one count said twice is counted once.
let m = minutes.minute(1792627200, radios);
m.radios[1].tx_failed = 4;
push(m.radios, { radio: 'radio9', band: '6g', channel: 5, busy: 1.5, busy_max: 2.0, clients: 1.0, tx_packets: 100, tx_retries: 140, tx_failed: 140 });
printf('load %J\n', minutes.load(m));
printf('load of nothing %J\n', minutes.load(null));

// The uplink's Ethernet ports (0351): what sysfs says of one, and what a
// minute came to on it. A 2.5 Gbit/s port that ran at 2.3 Gbit/s out for
// one five seconds; errors and a link that went and came; a count that went
// back, passed over; and a 32-bit count that went round once.
printf('port sample %J\n', minutes.port_sample({ carrier: '1', speed: '2500', duplex: 'full', carrier_changes: '3',
	rx_bytes: '80524384720', tx_bytes: '16165091524', rx_errors: '0', tx_errors: '2' }));
printf('port sample, no link %J\n', minutes.port_sample({ carrier: '0', speed: null, duplex: 'unknown', carrier_changes: '4', rx_bytes: '10', tx_bytes: 'x' }));
printf('port sample, nothing %J\n', minutes.port_sample(null));
// A count a driver took below nothing is none.
printf('port sample, a count below nothing %J\n', minutes.port_sample({ carrier: '1', speed: '1000', duplex: 'full', carrier_changes: '1', rx_bytes: '10', tx_bytes: '20',
	rx_errors: '0', tx_errors: '18446744073709551614' }));
let ps = (at, rx, tx, e, ch) => ({ at: at, rx_bytes: rx, tx_bytes: tx, rx_errors: e, tx_errors: 0, changes: ch, up: true, speed: 2500, full: true });
let ub = ps(1792627200, 1000000000, 2000000000, 5, 3);
let us = [
	ps(1792627205, 1000000000 + 62500000, 2000000000 + 1437500000, 5, 3),   // 100 Mbit/s in, 2300 out
	ps(1792627210, 1000000000 + 125000000, 2000000000 + 1500000000, 7, 3),
	ps(1792627215, 10, 20, 7, 5),   // its driver started again: passed over
	ps(1792627220, 6250010, 62500020, 8, 5),
];
printf('uplink %J\n', minutes.uplink(ub, us));
printf('uplink, no base %J\n', minutes.uplink(null, [ps(1792627205, 5, 5, 0, 1)]));
printf('uplink, nothing %J\n', minutes.uplink(ub, []));
printf('wire grew %J %J %J %J\n', minutes.wire_grew(10, 6250000010), minutes.wire_grew(4294967290, 10), minutes.wire_grew(5000000000, 10), minutes.wire_grew(null, 1));
printf('minute with its uplink %J\n', minutes.minute(1792627200, {}, { lan1: { base: ub, samples: us }, lan2: { base: null, samples: [] } }));
printf('minute without %J\n', minutes.minute(1792627200, {}).uplink);

// From one run of the daemon to the next (0395). A minute on a radio with
// one client, and on the uplink's port: the daemon's state after its first
// n samples, as it keeps it when stopped then; all 12 are the minute whole.
let T = 1792627200, M = T / 60;
let rsm = (i) => ({ at: T + i * 5, time: 1000000 + i * 5000, busy: 200000 + i * 1000, rx: 100000 + i * 500, tx: 50000 + i * 200, noise: -95, power: 17, channel: 36, width: 80, clients: 1 });
let csm = (i) => ({ at: T + i * 5, signal: -60 - i % 3, tx_rate: 86.7, rx_rate: 130, tx_packets: 1000 + i * 100, tx_retries: 10 + i, tx_failed: 1,
	rx_packets: 900 + i * 90, tx_bytes: 100000 + i * 10000, rx_bytes: 50000 + i * 5000, connected: 300 + i * 5 });
let psm = (i) => ps(T + i * 5, 1000000000 + i * 62500000, 2000000000 + i * 6250000, 5, 3);
let upto = (f, a, n) => {
	let out = [];
	for (let i = a; i <= n; i++)
		push(out, f(i));
	return out;
};
let state = (n) => ({
	radios: { radio1: { band: '5g', base: rsm(0), samples: upto(rsm, 1, n), clients: { 'aa:bb:cc:00:00:02': { ssid: 'Lab', base: csm(0), samples: upto(csm, 1, n) } } } },
	ports: { lan1: { base: psm(0), samples: upto(psm, 1, n) } },
});
// file is what a daemon stopped after n samples keeps, as the next reads it.
let file = (n, at, unsent) => json(sprintf('%J', minutes.kept(at, M, state(n).radios, state(n).ports, unsent ?? [])));
// brief says what was taken up: the minute, each radio's, client's and
// port's base and samples by their seconds into the minute, and the starts
// of the minutes to send.
let secs = (b, list) => [b ? b.at - T : null, ...map(list, s => s.at - T)];
let brief = (r) => {
	let out = { minute: r.minute != null ? r.minute - M : null, unsent: map(r.unsent, m => m.at - T) };
	for (let name, x in r.radios) {
		out[name] = secs(x.base, x.samples);
		for (let mac, c in x.clients)
			out[mac] = secs(c.base, c.samples);
	}
	for (let name, x in r.ports)
		out[name] = secs(x.base, x.samples);
	return out;
};
// went_on is the minute a daemon closes that took r up and then took the
// samples from the a-th to the 12th itself.
let went_on = (r, a) => {
	push(r.radios.radio1.samples, ...upto(rsm, a, 12));
	push(r.radios.radio1.clients['aa:bb:cc:00:00:02'].samples, ...upto(csm, a, 12));
	push(r.ports.lan1.samples, ...upto(psm, a, 12));
	return minutes.minute(T, r.radios, r.ports);
};
let whole_minute = sprintf('%J', minutes.minute(T, state(12).radios, state(12).ports));
printf('kept %J\n', brief(file(7, T + 36)));
let many = minutes.kept(T, M, {}, {}, upto(i => ({ at: i }), 1, 70)).unsent;
printf('kept, of 70 unsent the last %d, from the %dth\n', length(many), many[0].at);
// Stopped after the sample at 35 s and started again in time for the one
// at 40: the minute goes on, and comes to what it would have.
let r = minutes.restore(file(7, T + 36), T + 40);
printf('restore, the same minute %J\n', brief(r));
printf('  it comes to the minute whole: %J\n', sprintf('%J', went_on(r, 8)) == whole_minute);
// The sample at 40 missed: the counts are the minute's all the same, and
// the client is said there 55 s of it.
r = minutes.restore(file(7, T + 36), T + 45);
let missed = went_on(r, 9), was = json(whole_minute);
printf('restore, a sample missed: counts as whole %J, secs %d, busy %J and %J\n',
	missed.radios[0].tx_bytes == was.radios[0].tx_bytes && missed.uplink[0].rx_bytes == was.uplink[0].rx_bytes, missed.clients[0].secs, missed.radios[0].busy, was.radios[0].busy);
// Started again so soon that its first sample is at the time of the last
// one kept: that one gives way to the daemon's own.
printf('restore, at the time of the last sample kept %J\n', brief(minutes.restore(file(7, T + 36), T + 35)));
printf('restore, at the time of the only sample kept %J\n', brief(minutes.restore(file(1, T + 6), T + 5)));
// Stopped after the minute's last sample, at 60 s, before the one at 65
// that closes it, which is how a minute was lost: the next daemon closes it
// whole, at its first sample.
r = minutes.restore(file(12, T + 64), T + 65);
printf('restore, the minute ended at the stop %J\n', brief(r));
printf('  it comes to the minute whole: %J\n', sprintf('%J', minutes.minute(T, r.radios, r.ports)) == whole_minute);
// Stopped before the sample at 60 and started after it, or a little
// longer: the minute goes on, to be closed with what it has.
printf('restore, stopped across the end %J\n', brief(minutes.restore(file(11, T + 58), T + 65)));
printf('restore, its last sample 15 s before the end %J\n', brief(minutes.restore(file(9, T + 46), T + 115)));
// Stopped for longer: the minute is said as far as it got, and the daemon
// begins afresh.
r = minutes.restore(file(8, T + 41), T + 70);
printf('restore, its last sample 20 s before the end %J, %d s of its client\n', brief(r), r.unsent[0].clients[0].secs);
printf('restore, stopped for ten minutes %J\n', brief(minutes.restore(file(12, T + 61), T + 665)));
printf('restore, an hour back, and beyond %J %J\n', brief(minutes.restore(file(12, T + 61), T + 60 * 60 + 60)), brief(minutes.restore(file(12, T + 61), T + 61 * 60 + 5)));
printf('restore, from a clock since set back %J\n', brief(minutes.restore(file(7, T + 36), T - 20)));
// The minutes not sent: those that can still be, each once, the oldest
// first. One that is no minute, not on a minute, the minute being sampled
// or later, said twice, or more than an hour back, is passed over.
let mn = (at) => ({ at: at, radios: [], clients: [] });
let unsent = [mn(T - 61 * 60), mn(T - 60 * 60), mn(T - 180), 'x', null, { at: 'x', radios: [], clients: [] }, mn(T - 150), { at: T - 120, radios: {}, clients: [] }, { at: T - 120, radios: [] },
	mn(T - 120), mn(T - 120), mn(T - 60), mn(T), mn(T + 60)];
printf('restore, its unsent %J\n', brief(minutes.restore(file(7, T + 36, unsent), T + 40)));
printf('restore, its unsent with no minute to go on %J\n', brief(minutes.restore({ at: T, unsent: unsent }, T + 40)));
printf('restore, of 70 unsent %d\n', length(minutes.restore({ unsent: upto(i => mn(T - i * 60), 1, 70) }, T + 40).unsent));
// A file that is not what a daemon keeps: nothing is gone on from, and
// what in one is not as it should be is passed over.
for (let k in [['nothing', null], ['a word', 'x'], ['a list', [1]], ['an empty one', {}], ['a minute that is no number', { minute: 'x', radios: state(3).radios }],
	['radios and ports that are none', { minute: M, radios: [], ports: 'x' }], ['a minute and a half', { minute: M + 0.5, radios: state(3).radios }]])
	printf('restore, %s: %J\n', k[0], brief(minutes.restore(k[1], T + 40)));
printf('restore, no time %J\n', brief(minutes.restore(file(7, T + 36), null)));
let odd = file(7, T + 36);
odd.radios.radio0 = { band: '4g', base: rsm(0), samples: upto(rsm, 1, 3) };
odd.radios.radio2 = { band: '2g', base: rsm(1), samples: [rsm(3), rsm(2), rsm(3), { time: 1 }, 'x', rsm(4), rsm(13), rsm(5)], clients: {
	"aa:bb:cc:00:00\n:0": { ssid: 'Lab', base: null, samples: upto(csm, 1, 2) }, 'AA:BB:CC:00:00:03': { ssid: 'Lab', base: null, samples: upto(csm, 1, 2) },
	'aa:bb:cc:00:00:04': 'x', 'aa:bb:cc:00:00:05': { ssid: 5, base: 'x', samples: upto(csm, 2, 3) }, 'aa:bb:cc:00:00:06': { ssid: 'Lab', base: null, samples: [] } } };
odd.radios.radio3 = 'x';
odd.radios.radio4 = { band: '6g', base: null, samples: 'x', clients: [] };
odd.ports.lan2 = { base: null, samples: [psm(2), psm(2), psm(1)] };
odd.ports['a-name-too-long-for-a-port'] = { base: psm(0), samples: upto(psm, 1, 2) };
odd.ports.lan3 = null;
r = minutes.restore(odd, T + 40);
printf('restore, odd things in it %J, ssid %J\n', brief(r), r.radios.radio2.clients['aa:bb:cc:00:00:05'].ssid);
