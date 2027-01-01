// The radar survey's rules (0490): which blocks of DFS channels the scan
// radio listens on, when it may, and what it heard there. Pure, so it is
// tested anywhere (test/radar.uc); aeolus-radar asks airscan and the kernel.

'use strict';

import { freq } from 'aeolus.rrm';

const LISTEN = 50;        // seconds a look listens: short of the 60 a radar check takes, so it never ends as one
const START = 10;         // seconds airscan may take to begin one
const SPARE = 10;         // seconds left before airscan's own next job
const EVERY = 600;        // seconds from one look to the next, at least
const KEPT = 24;          // looks kept for the manager: four hours of them
const ID = 'survey-';     // what its checks' ids begin with: whoever else needs the radio ends one named so

// The DFS channels in blocks of 80 MHz.
const WHOLE = [[52, 56, 60, 64], [100, 104, 108, 112], [116, 120, 124, 128], [132, 136, 140, 144]];

// blocks are the blocks to listen on, from what Linux says of the channels
// (dfs_states): 80 MHz wide where the country and the radio have all four
// channels, else each half that is whole, else the channels alone.
function blocks(states) {
	let out = [];
	let has = list => length(filter(list, c => states?.['' + c]?.radar)) == length(list);
	for (let w in WHOLE) {
		if (has(w)) {
			push(out, w);
			continue;
		}
		for (let half in [[w[0], w[1]], [w[2], w[3]]])
			if (has(half))
				push(out, half);
			else
				for (let c in half)
					if (has([c]))
						push(out, [c]);
	}
	return out;
}

// used are the stretches of 5 GHz the AP's serving radios are on now, in
// MHz, from `iw dev`: airscan's own interfaces, as-, are not theirs.
function used(text) {
	let out = [], ifname = null;
	for (let line in split(text ?? '', '\n')) {
		let m = match(line, /^[ \t]*Interface ([^ \t]+)/);
		if (m) {
			ifname = m[1];
			continue;
		}
		m = match(line, /channel [0-9]+ \(([0-9]+) MHz\), width: ([0-9]+) MHz.*center1: ([0-9]+) MHz/);
		if (m && ifname != null && substr(ifname, 0, 3) != 'as-' && int(m[1]) >= 5150 && int(m[1]) < 5925)
			push(out, [int(m[3]) - int(m[2]) / 2, int(m[3]) + int(m[2]) / 2]);
	}
	return out;
}

// open says whether a block may be listened on now: no serving radio is on
// any of it, as that radio listens for radar there itself and a hit would
// move it; and none of it is closed for radar already, as airscan refuses.
function open(block, states, spans) {
	let lo = freq('5g', block[0]) - 10, hi = freq('5g', block[length(block) - 1]) + 10;
	if (length(filter(spans ?? [], s => s[0] < hi && s[1] > lo)))
		return false;
	return !length(filter(block, c => states?.['' + c]?.state == 'unavailable'));
}

// key names a block, as last has them.
function key(block) {
	return block[0] + '-' + block[length(block) - 1];
}

// next is the open block looked at longest ago, by last ({ <key>: when }),
// or null with none open.
function next(states, spans, last) {
	let best = null;
	for (let b in blocks(states))
		if (open(b, states, spans) && (!best || (last?.[key(b)] ?? 0) < (last?.[key(best)] ?? 0)))
			best = b;
	return best;
}

// room says whether a look fits before airscan's next scan for networks and
// its next sweep of the spectrum, by its status st: neither is ever put off
// for one. airscan must be between jobs, its radio lent to no one.
function room(st, at) {
	if (!(st?.state in ['clients', 'idle']) || st.loan || st.precheck)
		return false;
	for (let job in ['bss', 'spectral'])
		if (type(st.next?.[job]) != 'int' || st.next[job] - at < START + LISTEN + SPARE)
			return false;
	return true;
}

// ever says whether there is room at all: an airscan set to scan more often
// than a look takes has none.
function ever(st) {
	let least = START + LISTEN + SPARE;
	return (st?.config?.bss_interval ?? 300) > least && (st?.config?.spectral_interval ?? 900) > least;
}

// ask is what airscan's precheck is asked for a block.
function ask(block, n) {
	let lo = freq('5g', block[0]), hi = freq('5g', block[length(block) - 1]);
	return { freq: lo, center_freq1: (lo + hi) / 2, width: 20 * length(block), hold: 1, id: ID + n };
}

// hit says whether radar was found on a block: Linux has closed it.
function hit(block, states) {
	return length(filter(block, c => states?.['' + c]?.state == 'unavailable')) > 0;
}

// ours says whether a check airscan names is one of the survey's.
function ours(id) {
	return type(id) == 'string' && index(id, ID) == 0;
}

// keep adds a look to those kept, the latest KEPT.
function keep(looks, look) {
	let all = [...(looks ?? []), look];
	return slice(all, max(0, length(all) - KEPT));
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { LISTEN, START, SPARE, EVERY, KEPT, ID, blocks, used, open, key, next, room, ever, ask, hit, ours, keep };
