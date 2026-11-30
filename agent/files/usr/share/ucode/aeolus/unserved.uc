// aeolus.unserved: the clients an AP hears asking, that are on none of its
// networks: for one of its own networks by name (0410), for another name,
// or for any network at all (0413). A client that keeps to one channel, and
// finds nothing there that answers it well, asks for its network again and
// again, and never tries to join: a device that remembers the channel it
// was set up on, whose AP moved off it. One set up with a name no AP here
// has, or one that only looks around, never comes to an attempt either.
// Nothing else an AP keeps says any of it.
//
// aeolus-journey hands this each probe request hostapd's rings hold
// (probe_of, take), lets go of the clients that are on (keep), and writes
// what is kept for the agent's report: those asking for a network of this
// AP's (said), and every one heard (heard). The manager puts what the APs
// say together: which client is stuck (0410), and the Heard page (0413).
//
// No I/O here, and no clock: every time is handed in, in ms by the
// calendar's clock.

'use strict';

import { mac_text } from 'aeolus.frames';

const GAP = 120000;     // ms without a probe after which a client's asking is a new one
const KEPT = 600000;    // ms an asking is kept after its last probe
const ONCE = 50;        // ms within which a probe handed up again, once for each network of a radio, is the same one
const MOST = 256;       // clients kept at once; past that, the one heard last the longest ago goes
const SAID = 32;        // said at most, those asking the longest first
const HEARD = 64;       // heard said at most: those asking by name first, then the strongest heard (0413)
const NAMES = 4;        // names other than this AP's a client is said to ask for, at most

// channel is the channel of a frequency in MHz, and band its band; null
// for one Wi-Fi does not use. 6 GHz's channel 2 is below its others.
function channel(f) {
	if (type(f) != 'int')
		return null;
	if (f == 2484)
		return 14;
	if (f >= 2412 && f <= 2472 && (f - 2407) % 5 == 0)
		return int((f - 2407) / 5);
	if (f == 5935)
		return 2;
	if (f >= 5955 && f <= 7115 && (f - 5950) % 5 == 0)
		return int((f - 5950) / 5);
	if (f >= 5160 && f <= 5885 && (f - 5000) % 5 == 0)
		return int((f - 5000) / 5);
	return null;
}

function band(f) {
	if (type(f) != 'int')
		return null;
	if (f >= 2412 && f <= 2484)
		return '2g';
	if (f == 5935 || (f >= 5955 && f <= 7115))
		return '6g';
	if (f >= 5160 && f <= 5885)
		return '5g';
	return null;
}

// probe_of is a probe request a radio heard, from an entry of hostapd's
// rings as aeolus.capture reads it (said): { mac, the client's; ssid, the
// network it asks for, its bytes as they are, '' where it asks for any
// network, as every client does as it looks around; freq; signal, in dBm
// or null }. Null for any other frame.
function probe_of(e) {
	if (e?.what != 'heard' || e.key || type(e.frame) != 'string')
		return null;
	let f = e.frame;
	// A management frame (type 0), a probe request (subtype 4), from a
	// station: its own address, not a group's, at 10.
	if (length(f) < 26 || ord(f, 0) != 0x40 || (ord(f, 10) & 1))
		return null;
	// The SSID's element comes first: 0, its length, the name; none long
	// asks for any network.
	if (ord(f, 24) != 0)
		return null;
	let n = ord(f, 25);
	if (n > 32 || length(f) < 26 + n)
		return null;
	let s = type(e.signal) == 'int' && e.signal < 0 && e.signal >= -127 ? e.signal : null;
	return { mac: mac_text(f, 10), ssid: substr(f, 26, n), freq: e.freq, signal: s };
}

// keeper is what is kept: each client asking, by MAC, and when each was
// last taken from each radio, for the same probe handed up again.
function keeper() {
	return { clients: {}, last: {} };
}

// take keeps one probe request (probe_of), heard on a radio (phy) at ms:
// own is each SSID's bytes -> its network's ID, '' for one of the AP's own
// that is not Aeolus's. What it asks for is kept with it: the network of
// this AP's it named, the other names it asked for, and whether it asked
// for any network. It says whether it was kept. A client heard again after
// GAP begins a new asking.
function take(st, p, own, phy, ms) {
	if (!p || type(ms) != 'int')
		return false;
	let b = band(p.freq);
	if (b == null)
		return false;
	let key = p.mac + ' ' + phy;
	if (st.last[key] != null && ms >= st.last[key] && ms - st.last[key] < ONCE)
		return false;
	st.last[key] = ms;
	let c = st.clients[p.mac];
	if (!c || ms - c.last > GAP)
		c = st.clients[p.mac] = { network: null, names: {}, any: false, first: ms, last: ms, count: 0, band: b, channel: null, signal: null, best: null };
	let network = p.ssid == '' ? null : own?.[p.ssid];
	if (p.ssid == '')
		c.any = true;
	else if (network != null && network != '')
		c.network = network;
	else if (c.names[p.ssid] || length(c.names) < NAMES)
		c.names[p.ssid] = true;
	c.count++;
	if (ms > c.last)
		c.last = ms;
	c.band = b;
	c.channel = channel(p.freq);
	if (p.signal != null) {
		c.signal = p.signal;
		if (c.best == null || p.signal > c.best)
			c.best = p.signal;
	}
	return true;
}

// keep lets go of the clients that are on one of this AP's networks now
// (on: MAC -> anything), of those heard last more than KEPT ago, and of the
// most long ago heard past MOST.
function keep(st, on, ms) {
	for (let mac in keys(st.clients))
		if (on?.[mac] != null || ms - st.clients[mac].last > KEPT)
			delete st.clients[mac];
	for (let k in keys(st.last))
		if (ms - st.last[k] >= ONCE || ms < st.last[k])
			delete st.last[k];
	let macs = keys(st.clients);
	if (length(macs) > MOST) {
		macs = sort(macs, (a, b) => st.clients[a].last - st.clients[b].last);
		for (let i = 0; i < length(macs) - MOST; i++)
			delete st.clients[macs[i]];
	}
}

// said is what the agent reports of those asking for one of this AP's
// networks by name (0410): each client, the one asking the longest first,
// with its network, the band and channel it was last heard on, how strongly
// then and at best, how many probes, and when its asking began and was last
// heard.
function said(st) {
	let list = [];
	for (let mac, c in st.clients)
		if (c.network != null)
			push(list, { mac: mac, network: c.network, band: c.band, channel: c.channel, signal: c.signal, best: c.best, count: c.count, first: c.first, last: c.last });
	list = sort(list, (a, b) => (b.last - b.first) - (a.last - a.first) || b.count - a.count || (a.mac < b.mac ? -1 : a.mac > b.mac ? 1 : 0));
	return slice(list, 0, SAID);
}

// heard is what the agent reports of every client heard asking (0413):
// those that asked for a network by name first, then the strongest heard,
// then the latest. Each as said has it, with the network of this AP's it
// asked for ('' for none), the other names it asked for, made printable, and
// whether it asked for any network.
function heard(st) {
	let list = [];
	for (let mac, c in st.clients)
		push(list, { mac: mac, network: c.network ?? '', ssids: map(sort(keys(c.names)), x => substr(replace(x, /[^ -~]/g, '?'), 0, 32)), any: c.any,
			band: c.band, channel: c.channel, signal: c.signal, best: c.best, count: c.count, first: c.first, last: c.last });
	let named = x => x.network != '' || length(x.ssids) > 0 ? 1 : 0;
	list = sort(list, (a, b) => named(b) - named(a) || (b.best ?? -128) - (a.best ?? -128) || b.last - a.last || (a.mac < b.mac ? -1 : a.mac > b.mac ? 1 : 0));
	return slice(list, 0, HEARD);
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { GAP, KEPT, ONCE, MOST, SAID, HEARD, NAMES, channel, band, probe_of, keeper, take, keep, said, heard };
