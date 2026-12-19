// The map of clients (0436): one band at a time, the band picker's, every
// client on it drawn as a picture of what it is (a phone, a TV, a chip, a
// plug), by the AP it is on. Under it are only the bands it is known to
// use, from what it said as it joined and where it was seen, the one it
// is on lit: an ESP chip shows 2.4 alone, a phone that said all three
// shows 2.4 5 6 with its band lit. A beam joins
// it to its AP, as wide and coloured as the AP hears it, with how it hears
// the AP where it says (802.11k); thinner beams go to the other APs that
// hear it: dashed where it was heard asking (a probe), dotted where the
// scan radio heard it, dash-dot where it said it hears that AP (11k).
//
// The APs sit where the neighbour map has them, as moved there in this
// browser (0346); each client is pulled to its AP by how strongly the AP
// hears it, a strong one close, and less so to the others that hear it,
// so a client heard by two sits between them, nearer the louder. Pointing
// at a client lights its beams with their numbers and dims the rest; it
// opens its page. An AP or a client may be dragged where it reads best
// (Griff: "we need to be able to move some of these around"): an AP takes
// its clients with it and is kept where the neighbour map keeps it, so it
// is there on that map too; a client is kept beside its AP, where it was
// put, while it stays on that AP.

import { h, svg } from '../dom.js';
import { get } from '../api.js';
import { bandName, plural } from '../format.js';
import { called } from '../names.js';
import { apPlaces, kept, keep } from './map.js';
import { configs } from './sections.js';

// A client's circle, and an AP's.
const CR = 13, R = 16;

// The signal classes, strongest first, with the weakest signal in each:
// −70 to −72 is good, −80 and weaker weak (Griff).
const CLASSES = [['strong', -60, '−60 dBm or better'], ['good', -72, 'to −72'], ['fair', -79, 'to −79'], ['weak', -Infinity, '−80 or weaker']];
const classOf = (s) => (s == null ? 'unknown' : CLASSES.find(([, min]) => s >= min)[0]);

// How a client and another AP hear each other, as its beam is drawn.
const BY = { probe: ['heard asking', 'probe'], scan: ['heard by the scan radio', 'scan'], '11k': ['it says it hears this AP (802.11k)', 'said'] };

// The pictures a client is drawn as, in a 16 unit box, stroked.
const PICTURES = {
	phone: 'M5 1.5h6a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-11a1 1 0 0 1 1-1zM7 12.5h2',
	tablet: 'M3 2.5h10a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1zM7.5 11.5h1',
	laptop: 'M3 3.5h10v7H3zM1 12.5h14',
	desktop: 'M1.5 2h13v9h-13zM8 11v2.5M5 14h6',
	// A phone, tablet or computer, its private MAC saying no more: a laptop
	// and a phone.
	personal: 'M1.5 3.5h9v6h-9zM.5 11.5h9M11 6h4v8.5h-4zM12.5 13h1',
	tv: 'M1.5 5h13v8.5h-13zM5.5 1.5L8 5l2.5-3.5',
	speaker: 'M4 1.5h8v13H4zM8 8.5a2 2 0 1 0 0 4a2 2 0 1 0 0-4M8 4.5h.01',
	camera: 'M1.5 5h9v7h-9zM10.5 7.5l4-2v6l-4-2',
	console: 'M4 5h8a3 3 0 0 1 3 3v1a3 3 0 0 1-5 2H6a3 3 0 0 1-5-2V8a3 3 0 0 1 3-3zM4.5 7.5v2M3.5 8.5h2M11 8h.01M12 9.5h.01',
	printer: 'M4 6V1.5h8V6M3 12H1.5V6h13v6H13M4 9.5h8v5H4z',
	watch: 'M5.5 1.5h5l.5 3h-6zM5 4.5h6v7H5zM5.5 11.5l.5 3h4l.5-3',
	chip: 'M4.5 4.5h7v7h-7zM6.5 1.5v3M9.5 1.5v3M6.5 11.5v3M9.5 11.5v3M1.5 6.5h3M1.5 9.5h3M11.5 6.5h3M11.5 9.5h3M6.5 6.5h.01',
	plug: 'M3 2.5h10A1.5 1.5 0 0 1 14.5 4v8a1.5 1.5 0 0 1-1.5 1.5H3A1.5 1.5 0 0 1 1.5 12V4A1.5 1.5 0 0 1 3 2.5zM6 5.5v3M10 5.5v3M8 10.5v1',
	bulb: 'M8 1.5a4.5 4.5 0 0 1 2.7 8.1c-.5.4-.7.9-.7 1.4v.5H6V11c0-.5-.2-1-.7-1.4A4.5 4.5 0 0 1 8 1.5zM6.3 13.5h3.4M7 15h2',
	thermostat: 'M8 1.5a6.5 6.5 0 1 1 0 13a6.5 6.5 0 1 1 0-13zM8 4.5a3.5 3.5 0 1 1 0 7a3.5 3.5 0 1 1 0-7zM8 8l1.5-1.5',
	fridge: 'M4 1.5h8v13H4zM4 6.5h8M6 3.5V5M6 8.5V11',
	washer: 'M3 1.5h10v13H3zM3 4.5h10M8 6.5a3 3 0 1 1 0 6a3 3 0 1 1 0-6zM5 3h.01',
	robot: 'M8 2a6 6 0 1 1 0 12a6 6 0 1 1 0-12zM3.5 6h9M8 9.5h.01',
	car: 'M2 10.5V8l1.5-3.5h9L14 8v2.5zM2.5 10.5v2h2v-2M11.5 10.5v2h2v-2M4.5 8h.01M11.5 8h.01',
	board: 'M1.5 3.5h13v9h-13zM3.5 5.5h.01M5.5 5.5h.01M7.5 5.5h.01M9.5 5.5h.01M11.5 5.5h.01M6 8h4v3H6z',
	router: 'M1.5 9h13v4.5h-13zM4 9V3.5M12 9V3.5M4.5 11.25h.01M7 11.25h.01',
	unknown: 'M6 6a2 2 0 1 1 3 1.7c-.6.4-1 .8-1 1.6M8 12h.01',
};

// Which picture a client is, the first that fits: by what it is called
// (the name someone gave it, or its own), the most telling; then by its
// maker, where a maker makes mostly one thing; then by the kind and system
// the manager made of it. Add a line to draw more things as what they are.
const BY_NAME = [
	[/\b(tv|oled|qled|bravia|roku|chromecast|fire ?tv|apple ?tv|shield|vizio|hisense)\b/i, 'tv'],
	[/soundbar|sonos|\becho\b|alexa|homepod|nest[ -]?(mini|audio|hub)|google[ -]?home|speaker/i, 'speaker'],
	[/ipad|tablet|galaxy[ -]?tab|kindle/i, 'tablet'],
	[/iphone|pixel|galaxy|\bs2\d\b|phone|android|\bmoto/i, 'phone'],
	[/watch/i, 'watch'],
	[/macbook|laptop|chromebook|thinkpad/i, 'laptop'],
	[/desktop|imac|mac[ -]?mini|workstation|\bpc\b/i, 'desktop'],
	[/printer|epson|brother|canon|laserjet|officejet|^hp[0-9a-f]{6}/i, 'printer'],
	[/xbox|playstation|\bps[345]\b|nintendo/i, 'console'],
	[/camera|\bcam\b|cam[ -]?\d|doorbell|\bring\b|wyze|arlo|blink|eufy|reolink/i, 'camera'],
	[/thermostat|ecobee/i, 'thermostat'],
	[/plug|outlet|socket|switchbot|kasa|wemo|tapo/i, 'plug'],
	[/bulb|lamp|light|\bhue\b|lifx|wled|\bwiz\b/i, 'bulb'],
	[/fridge|refrigerator|freezer/i, 'fridge'],
	[/washer|dryer|laundry/i, 'washer'],
	[/litter|vacuum|roomba|roborock|robot|mower/i, 'robot'],
	[/tesla|\bcar\b|rivian/i, 'car'],
	[/raspberry|\brpi\b|\bpi\d?\b/i, 'board'],
	[/router|\bmesh\b|eero|extender|repeater|access[ -]?point/i, 'router'],
	[/^esp[_-]|espressif|tasmota|shelly|tuya|sonoff|^lwip/i, 'chip'],
];
const BY_MAKER = [
	[/espressif|tuya|shelly|itead|gaoshengda|particle industries|lumi united|beken|bouffalo|winner ?micro/i, 'chip'],
	[/nest labs|ecobee|honeywell|resideo/i, 'thermostat'],
	[/sonos|bose|harman/i, 'speaker'],
	[/roku|vizio|hisense/i, 'tv'],
	[/raspberry pi/i, 'board'],
	[/tesla/i, 'car'],
	[/irobot|roborock|ecovacs|automated pet care|whisker/i, 'robot'],
	[/ring llc|wyze|arlo|reolink|eufy/i, 'camera'],
	[/seiko epson|brother industries/i, 'printer'],
	[/nintendo|sony interactive/i, 'console'],
	[/signify|philips lighting|lifx/i, 'bulb'],
	[/ubiquiti|eero|ruckus|arista/i, 'router'],
];
const BY_KIND = { phone: 'phone', tablet: 'tablet', computer: 'laptop', tv: 'tv', speaker: 'speaker', console: 'console', printer: 'printer', camera: 'camera', watch: 'watch', iot: 'chip', 'phone, tablet or computer': 'personal' };
const BY_OS = [[/android|ios$|^ios/i, 'phone'], [/ipados/i, 'tablet'], [/macos|windows|chromeos/i, 'laptop']];

// pictureOf is the picture a client is drawn as.
function pictureOf(c) {
	const named = [c.label !== c.mac ? c.label : '', c.host, c.name].filter(Boolean).join(' ');
	const first = (rules, text) => (text ? rules.find(([re]) => re.test(text))?.[1] : undefined);
	return first(BY_NAME, named) || first(BY_MAKER, c.maker) || BY_KIND[c.kind] || first(BY_OS, c.os) || 'unknown';
}

const GENS = { n: 'Wi-Fi 4', ac: 'Wi-Fi 5', ax: 'Wi-Fi 6', be: 'Wi-Fi 7' };

// Where each client was last put, by folder, band and MAC: the next drawing
// starts from there, so a map drawn again keeps its shape.
const lastAt = new Map();

// Where this browser keeps what was moved on a map of clients by hand, by
// folder and band: { clients: { mac: [the AP it was on, x and y from it] },
// aps: { id: [x as a fraction of the width, y] } }, the APs those the
// neighbour map does not place (it keeps the rest).
const PUT = 'aeolus.cmap.';

// Whether names are shown under the clients; none chosen, they are where
// there are few enough to read. Whether the beams to the other APs that
// hear each client are drawn for all of them, or only one pointed at.
const view = { names: null, others: false };
const NAMES_UNTIL = 40;

// The width the last map was drawn at, for a drawing made before its panel
// is on the page to be measured.
let lastWidth = 0;

// What watches each map's box for its width, held as long as the box is.
const watchers = new WeakMap();

const clamp = (x, lo, hi) => Math.max(lo, Math.min(hi, x));
const hash = (s) => [...s].reduce((x, ch) => (Math.imul(x, 31) + ch.charCodeAt(0)) | 0, 7) >>> 0;
const dbm = (s) => `${s < 0 ? '−' : ''}${Math.abs(s)}`;

// known is the bands a client is known to use, of 2.4, 5 and 6 GHz: those
// it said it can as it joined, those it was seen on lately, and the one it
// is on. Nothing is guessed: a band not known is not shown (Griff: "only
// show the spectrum we know about").
function known(c, band) {
	const k = new Set([...(c.said || []), ...(c.seen || []), band]);
	return ['2g', '5g', '6g'].filter((b) => k.has(b));
}

const SHORT = { '2g': '2.4', '5g': '5', '6g': '6' };

// listed is a list as people read it: a, b and c.
const listed = (xs) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`);

// describe is a client's tooltip: what it is, where it is on and how they
// hear each other, its bands, and who else hears it.
function describe(c, apName, band) {
	const what = [c.maker, c.kind, c.os].filter(Boolean).join(', ');
	const radio = [GENS[c.gen], c.nss && `${c.nss}×${c.nss}`, c.tx_rate && `${Math.round(c.tx_rate)} Mbit/s`].filter(Boolean).join(', ');
	const hearing = [c.signal != null && `${apName(c.ap)} hears it at ${dbm(c.signal)} dBm${c.signal_avg != null && c.signal_avg !== c.signal ? ` (${dbm(c.signal_avg)} on average)` : ''}`,
		c.hears != null && `it hears ${apName(c.ap)} at ${dbm(c.hears)} dBm${c.hears_ago != null ? `, ${c.hears_ago} s ago` : ''}`].filter(Boolean).join('; ');
	const can = listed(known(c, band).map((b) => SHORT[b])) + ' GHz';
	const said = c.said?.length ? `It can use ${can}, as it said joining` : `Seen on ${can}; it has not said what else it can use`;
	return [
		`${c.label}${what ? ` (${what})` : ''}`,
		`On ${apName(c.ap)}${c.ssid ? `, ${c.ssid}` : ''}${radio ? `, ${radio}` : ''}`,
		hearing,
		said,
		...(c.heard_by || []).map((x) => `${apName(x.ap)} hears it at ${dbm(x.signal)} dBm: ${BY[x.by]?.[0] || x.by}, ${x.ago} s ago`),
		...(c.hears_others || []).map((x) => `It hears ${apName(x.ap)} at ${dbm(x.signal)} dBm (802.11k), ${x.ago} s ago`),
		['k', 'v', 'r'].filter((x) => c[x]).length ? `802.11${['k', 'v', 'r'].filter((x) => c[x]).join('/')}` : '',
	].filter(Boolean).join('\n');
}

// place puts each client by the APs that hear it: pulled to its own AP to a
// distance that follows how strongly it is heard, and a little to the other
// that hears it best, so it leans its way; pushed off the APs, their
// names, and each other, so a crowd fans out round its AP; kept in the
// drawing's width. span is the distance a client heard at −90 dBm sits from
// its AP. A client first drawn starts round its AP, spaced from the others
// there; one drawn before starts where it was; one put somewhere by hand
// (pins) stays there, and the others keep off it.
function place(clients, pos, width, top, bottom, key, names, pins = new Map()) {
	const pts = [...pos.values()];
	const nearest = pts.map((a) => Math.min(...pts.filter((b) => b !== a).map((b) => Math.hypot(a.x - b.x, a.y - b.y)))).filter(Number.isFinite).sort((a, b) => a - b);
	const span = nearest.length ? clamp(nearest[nearest.length >> 1] * 0.8, 110, 320) : 200;
	const reach = (s) => Math.max(R + CR + 14, span * clamp((-30 - (s ?? -75)) / 60, 0.2, 1));
	const count = new Map(), seat = new Map();
	for (const c of clients) count.set(c.ap, (count.get(c.ap) || 0) + 1);
	const items = clients.map((c) => {
		const anchors = [];
		const add = (ap, s, w) => pos.has(ap) && anchors.push({ at: pos.get(ap), d: reach(s), w });
		add(c.ap, c.signal_avg ?? c.signal, 1);
		const best = [...(c.heard_by || []), ...(c.hears_others || [])].sort((a, b) => b.signal - a.signal)[0];
		if (best) add(best.ap, best.signal, 0.08);
		const was = lastAt.get(`${key}.${c.mac}`);
		const home = pos.get(c.ap) || { x: width / 2, y: (top + bottom) / 2 };
		const n = seat.get(c.ap) || 0;
		seat.set(c.ap, n + 1);
		const turn = ((hash(String(c.ap)) % 360) / 360 + n / count.get(c.ap)) * 2 * Math.PI, d = anchors[0]?.d ?? reach(null);
		const pin = pins.get(c.mac);
		return { c, anchors, pinned: !!pin, x: pin?.x ?? was?.x ?? home.x + Math.cos(turn) * d, y: pin?.y ?? was?.y ?? home.y + Math.sin(turn) * d };
	});
	// How near two clients may come, and an AP: closer where names are shown
	// under them; the box an AP's name and facts take under it, from its
	// middle; and a client's, with its bands and name.
	const edge = names ? 44 : CR + 4, room = names ? 2 * CR + 26 : 2 * CR + 12, off = R + CR + 8;
	const box = { half: 96, top: R + 2, bottom: R + 34 }, mine = { half: names ? 30 : CR + 9, top: CR, bottom: CR + (names ? 27 : 15) };
	// The last rounds only keep things apart: what the pulls left on an AP's
	// name, or on another client, is moved off.
	for (let it = 0, k = 0.6; it < 260; it++, k = it < 220 ? k * 0.985 : 0.5) {
		const f = items.map(() => [0, 0]);
		items.forEach((p, i) => {
			if (it < 220) for (const a of p.anchors) {
				const dx = a.at.x - p.x, dy = a.at.y - p.y, d = Math.hypot(dx, dy) || 0.01, pull = (d - a.d) * a.w * 0.2;
				f[i][0] += (dx / d) * pull; f[i][1] += (dy / d) * pull;
			}
			for (const a of pts) {
				const dx = p.x - a.x, dy = p.y - a.y, d = Math.hypot(dx, dy) || 0.01;
				if (d < off) { f[i][0] += (dx / d) * (off - d); f[i][1] += (dy / d) * (off - d); }
				// Off its name: out the nearer way, up or down.
				if (Math.abs(dx) < box.half + mine.half) {
					const up = p.y + mine.bottom - (a.y + box.top), down = a.y + box.bottom - (p.y - mine.top);
					if (up > 0 && down > 0) {
						f[i][1] += up < down ? -up : down;
						f[i][0] += (dx >= 0 ? 1 : -1) * 2;
					}
				}
			}
			for (let j = i + 1; j < items.length; j++) {
				const q = items[j], dx = p.x - q.x, dy = p.y - q.y, d = Math.hypot(dx, dy) || 0.01;
				if (d >= room) continue;
				const push = (room - d) * 0.3;
				f[i][0] += (dx / d) * push; f[i][1] += (dy / d) * push;
				f[j][0] -= (dx / d) * push; f[j][1] -= (dy / d) * push;
			}
		});
		items.forEach((p, i) => {
			if (p.pinned) return;
			p.x = clamp(p.x + clamp(f[i][0], -20, 20) * k * 2, edge, width - edge);
			p.y = clamp(p.y + clamp(f[i][1], -20, 20) * k * 2, top - span, bottom + span);
		});
	}
	for (const p of items) lastAt.set(`${key}.${p.c.mac}`, { x: p.x, y: p.y });
	return items;
}

// pills is the bands under a client, each a small pill, the one it is on
// filled.
function pills(bs, on) {
	const w = (b) => (b === '2g' ? 19 : 10), gap = 2;
	let x = -(bs.reduce((a, b) => a + w(b), 0) + gap * (bs.length - 1)) / 2;
	return svg('g', { class: 'pills' }, bs.map((b) => {
		const g = svg('g', { class: b === on ? 'on' : null },
			svg('rect', { x, y: CR + 3, width: w(b), height: 10, rx: 3 }),
			svg('text', { x: x + w(b) / 2, y: CR + 11, 'text-anchor': 'middle' }, SHORT[b]));
		x += w(b) + gap;
		return g;
	}));
}

// draw draws a band's map, width wide: rows are the folder's APs with their
// configs, for where the neighbour map has them; v is /v1/clientmap's.
function draw(ctx, rows, v, under, width, again) {
	const ours = new Map(v.aps.map((a) => [a.id, a]));
	const apName = (id) => ours.get(id)?.name || ctx.name('locations', id);
	const placed = apPlaces(ctx, rows, v.band, under, width);
	const where = `${under}.${v.band}`;
	const got = kept(PUT + where, null);
	const put = got && typeof got === 'object' ? got : {};
	const pos = new Map();
	// The APs on the band, where the neighbour map has them; any it does not
	// have, where it was moved to here, or in a row along the top.
	let spare = 0;
	for (const a of v.aps) {
		const p = placed?.pos.get(a.id), m = put.aps?.[a.id];
		pos.set(a.id, p ? { x: p.x, y: p.y } : Array.isArray(m) && m.length === 2 && m.every(Number.isFinite) ? { x: clamp(m[0] * width, R + 4, width - R - 4), y: m[1] }
			: { x: 60 + (spare++ * 140) % Math.max(140, width - 120), y: 40 });
	}
	if (!pos.size) return h('div', { class: 'sub' }, `No AP here is on ${bandName(v.band)} now.`);
	const ys = [...pos.values()].map((p) => p.y);
	const clients = v.clients.map((c) => ({ ...c, label: called(c.mac, c.host) || c.name || c.mac }));
	const names = view.names ?? clients.length <= NAMES_UNTIL;
	// A client put somewhere by hand, still on the AP it was put beside.
	const pins = new Map();
	for (const c of clients) {
		const m = put.clients?.[c.mac], at = pos.get(c.ap);
		if (at && Array.isArray(m) && m[0] === c.ap && Number.isFinite(m[1]) && Number.isFinite(m[2]))
			pins.set(c.mac, { x: clamp(at.x + m[1], CR + 4, width - CR - 4), y: at.y + m[2] });
	}
	const items = place(clients, pos, width, Math.min(...ys), Math.max(...ys), where, names, pins);

	// The beams, those to other APs under those to its own; one to each AP,
	// labelled as the AP hears the client / as it hears the AP, – where not
	// known; each with what it lights as the client is pointed at. Its
	// numbers sit nearer the client than the AP, off the AP's name.
	const lit = new Map(clients.map((c) => [c.mac, []]));
	const others = [], own = [], nums = [], beams = [];
	const pair = (heard, hears) => `${heard != null ? dbm(heard) : '–'} / ${hears != null ? dbm(hears) : '–'}`;
	// aim puts a beam between its client and its AP, where they are now.
	const aim = (b) => {
		const to = pos.get(b.ap), at = b.kind === 'on' ? 0.3 : 0.5;
		for (const [k, x] of [['x1', b.p.x], ['y1', b.p.y], ['x2', to.x], ['y2', to.y]]) b.line.setAttribute(k, x.toFixed(1));
		b.text.setAttribute('x', (to.x + (b.p.x - to.x) * (1 - at)).toFixed(1));
		b.text.setAttribute('y', (to.y + (b.p.y - to.y) * (1 - at) - 4).toFixed(1));
	};
	const beam = (p, ap, s, kind, label, tip) => {
		if (!pos.get(ap)) return;
		const w = kind === 'on' ? 1 + 3 * clamp((s + 90) / 50, 0, 1) : 1 + 1.2 * clamp((s + 90) / 50, 0, 1);
		const b = { p, ap, kind,
			line: svg('line', { class: `beam ${kind} ${classOf(s)}`, 'stroke-width': w.toFixed(1) }, svg('title', null, tip)),
			text: svg('text', { class: 'num', 'text-anchor': 'middle' }, label) };
		aim(b);
		beams.push(b);
		(kind === 'on' ? own : others).push(b.line);
		nums.push(b.text);
		lit.get(p.c.mac).push(b.line, b.text);
	};
	for (const p of items) {
		const { c } = p;
		const s = c.signal_avg ?? c.signal;
		beam(p, c.ap, s ?? -90, 'on', pair(s, c.hears),
			`${apName(c.ap)} hears ${c.label}${s != null ? ` at ${dbm(s)} dBm` : ''}${c.hears != null ? `; it hears ${apName(c.ap)} at ${dbm(c.hears)} dBm` : ''}`);
		// The others: heard by the AP (probe or scan radio), heard by the
		// client (11k), or both.
		const by = new Map();
		for (const x2 of c.heard_by || []) if (!by.get(x2.ap)?.heard) by.set(x2.ap, { ...by.get(x2.ap), heard: x2 });
		for (const x2 of c.hears_others || []) if (!by.get(x2.ap)?.said) by.set(x2.ap, { ...by.get(x2.ap), said: x2 });
		for (const [ap, { heard, said }] of by) {
			const tip = [heard && `${apName(ap)} hears ${c.label} at ${dbm(heard.signal)} dBm: ${BY[heard.by]?.[0] || heard.by}`,
				said && `${c.label} says it hears ${apName(ap)} at ${dbm(said.signal)} dBm (802.11k)`].filter(Boolean).join('; ');
			beam(p, ap, heard?.signal ?? said.signal, heard ? BY[heard.by]?.[1] || 'probe' : 'said', pair(heard?.signal, said?.signal), tip);
		}
	}

	const apG = new Map();
	const aps = v.aps.map((a) => {
		const p = pos.get(a.id);
		const facts = [a.channel && `ch ${a.channel}`, a.txpower != null && `${a.txpower} dBm`, plural(a.clients, 'client')].filter(Boolean).join(' · ');
		// Its name and facts kept in the drawing: from its side near an edge.
		const [anchor, tx] = p.x > width - 100 ? ['end', R] : p.x < 100 ? ['start', -R] : ['middle', 0];
		const g = svg('g', { class: `node${a.up === false ? ' down' : ''}`, transform: `translate(${p.x} ${p.y})`, tabindex: 0,
			'aria-label': `${a.name}: drag it, or use the arrow keys, to move it` },
			svg('title', null, `${a.name}: ${facts}${a.width ? `, ${a.width} MHz wide` : ''}${a.up === false ? ', its radio is down' : ''}`),
			svg('circle', { cx: 0, cy: 0, r: R }),
			svg('path', { d: 'M-6 1a8 8 0 0 1 12 0M-9.5 -3a13 13 0 0 1 19 0', class: 'waves' }),
			svg('circle', { cx: 0, cy: 5, r: 1.8, class: 'dot' }),
			svg('text', { x: tx, y: R + 15, 'text-anchor': anchor, class: 'name' }, a.name),
			svg('text', { x: tx, y: R + 28, 'text-anchor': anchor, class: 'facts' }, facts));
		apG.set(a.id, g);
		return g;
	});

	const el = svg('svg', { class: `cmap${view.others ? ' others' : ''}`, role: 'group', 'aria-label': `${plural(clients.length, 'client')} on ${bandName(v.band)}, by the AP each is on` });
	const light = (mac, on) => {
		el.classList.toggle('lit', on);
		for (const x of lit.get(mac) || []) x.classList.toggle('hot', on);
	};
	const dots = items.map((p) => {
		const { c, x, y } = p;
		const short = c.label.length > 16 ? `${c.label.slice(0, 15)}…` : c.label;
		const g = svg('g', { class: `client ${classOf(c.signal_avg ?? c.signal)}`, transform: `translate(${x.toFixed(1)} ${y.toFixed(1)})`, tabindex: 0, role: 'link',
			'aria-label': `${c.label}, on ${apName(c.ap)}${c.signal != null ? ` at ${dbm(c.signal)} dBm` : ''}: its page; the arrow keys move it` },
		svg('title', null, describe(c, apName, v.band)),
		svg('circle', { cx: 0, cy: 0, r: CR }),
		svg('path', { class: 'glyph', d: PICTURES[pictureOf(c)], transform: 'translate(-8 -8)' }),
		pills(known(c, v.band), v.band),
		names && svg('text', { class: 'label', x: 0, y: CR + 24, 'text-anchor': 'middle' }, short));
		lit.get(c.mac).push(g);
		p.g = g;
		// A press dragged is not a click.
		const open = () => {
			if (g.dataset.moved) return void delete g.dataset.moved;
			location.hash = `#/clients/${encodeURIComponent(c.mac)}`;
		};
		g.addEventListener('pointerenter', () => light(c.mac, true));
		g.addEventListener('pointerleave', () => light(c.mac, false));
		g.addEventListener('focus', () => light(c.mac, true));
		g.addEventListener('blur', () => light(c.mac, false));
		g.addEventListener('click', open);
		g.addEventListener('keydown', (e) => { if (e.key === 'Enter') open(); });
		return g;
	});
	el.append(...others, ...own, ...aps, ...dots, ...nums);

	// The drawing is as tall as what is on it.
	const frame = () => {
		const all = [...[...pos.values()].map((p) => [p.y - R - 8, p.y + R + 34]), ...items.map((p) => [p.y - CR - 4, p.y + CR + (names ? 29 : 16)])];
		const top = Math.floor(Math.min(...all.map((a) => a[0]))), bottom = Math.ceil(Math.max(...all.map((a) => a[1])));
		el.setAttribute('viewBox', `0 ${top} ${width} ${bottom - top}`);
	};
	frame();

	// Moving one by hand: pressed and moved past a few pixels, it goes with
	// the pointer, and once let go this browser keeps where; the arrow keys
	// move it too, ten at a time, forty with shift. The page is not drawn
	// again under someone moving one (data-editing).
	const reset = h('button', { type: 'button', class: 'button small', hidden: !(Object.keys(put.clients || {}).length || Object.keys(put.aps || {}).length || v.aps.some((a) => placed?.moved(a.id))),
		title: 'Forget where the APs and clients were moved to on this band, in this browser (the neighbour map\'s APs too), and lay it out again',
		onclick: () => {
			keep(PUT + where, null);
			placed?.forget();
			for (const k of [...lastAt.keys()]) if (k.startsWith(`${where}.`)) lastAt.delete(k);
			again();
		} }, 'Lay out again');
	const save = (k, id, x) => {
		put[k] = { ...put[k], [id]: x };
		keep(PUT + where, put);
		reset.hidden = false;
	};
	const STEP = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
	const movable = (g, start, move, done) => {
		g.addEventListener('pointerdown', (ev) => {
			if (ev.button !== 0 || !el.getScreenCTM()) return;
			ev.preventDefault();
			delete g.dataset.moved;
			const pt = (e) => new DOMPoint(e.clientX, e.clientY).matrixTransform(el.getScreenCTM().inverse());
			const from = pt(ev), was = start();
			let going = false;
			g.setPointerCapture(ev.pointerId);
			const drag = (e) => {
				const q = pt(e);
				if (!going && Math.hypot(q.x - from.x, q.y - from.y) < 4) return;
				if (!going) {
					going = true;
					g.classList.add('dragging');
					el.setAttribute('data-editing', '');
				}
				move(was, q.x - from.x, q.y - from.y);
			};
			const drop = () => {
				g.removeEventListener('pointermove', drag);
				g.removeEventListener('pointerup', drop);
				g.removeEventListener('pointercancel', drop);
				if (!going) return;
				g.classList.remove('dragging');
				el.removeAttribute('data-editing');
				g.dataset.moved = '1';
				done(true);
			};
			g.addEventListener('pointermove', drag);
			g.addEventListener('pointerup', drop);
			g.addEventListener('pointercancel', drop);
		});
		g.addEventListener('keydown', (ev) => {
			const d = STEP[ev.key];
			if (!d) return;
			ev.preventDefault();
			const s = ev.shiftKey ? 40 : 10;
			move(start(), d[0] * s, d[1] * s);
			done(false);
		});
	};
	// An AP takes its clients with it. Let go, the map is drawn again round
	// it, so its name and clients come off what it was put on.
	for (const a of v.aps) {
		const kids = items.filter((p) => p.c.ap === a.id);
		const fit = (x, y) => (placed?.pos.has(a.id) ? placed.fit(x, y) : { x: clamp(x, R + 4, width - R - 4), y });
		movable(apG.get(a.id), () => ({ at: { ...pos.get(a.id) }, kids: kids.map((p) => [p, p.x, p.y]) }), (was, dx, dy) => {
			const to = fit(was.at.x + dx, was.at.y + dy), mx = to.x - was.at.x, my = to.y - was.at.y;
			Object.assign(pos.get(a.id), to);
			apG.get(a.id).setAttribute('transform', `translate(${to.x.toFixed(1)} ${to.y.toFixed(1)})`);
			for (const [p, x, y] of was.kids) {
				p.x = x + mx;
				p.y = y + my;
				p.g.setAttribute('transform', `translate(${p.x.toFixed(1)} ${p.y.toFixed(1)})`);
			}
			for (const b of beams) if (b.ap === a.id || b.p.c.ap === a.id) aim(b);
			frame();
		}, (pointer) => {
			const q = pos.get(a.id);
			if (placed?.pos.has(a.id)) {
				placed.put(a.id, q.x, q.y);
				reset.hidden = false;
			} else save('aps', a.id, [Math.round((q.x / width) * 10000) / 10000, Math.round(q.y)]);
			for (const p of kids) lastAt.set(`${where}.${p.c.mac}`, { x: p.x, y: p.y });
			if (pointer) again();
		});
	}
	// A client is kept beside its AP, where it was put.
	for (const p of items) {
		movable(p.g, () => ({ x: p.x, y: p.y }), (was, dx, dy) => {
			p.x = clamp(was.x + dx, CR + 4, width - CR - 4);
			p.y = was.y + dy;
			p.g.setAttribute('transform', `translate(${p.x.toFixed(1)} ${p.y.toFixed(1)})`);
			for (const b of beams) if (b.p === p) aim(b);
			frame();
		}, () => {
			const at = pos.get(p.c.ap);
			if (!at) return;
			p.pinned = true;
			lastAt.set(`${where}.${p.c.mac}`, { x: p.x, y: p.y });
			save('clients', p.c.mac, [p.c.ap, Math.round(p.x - at.x), Math.round(p.y - at.y)]);
		});
	}

	const othersSwitch = h('button', { type: 'button', class: `button small${view.others ? ' on' : ''}`, 'aria-pressed': String(view.others),
		title: 'Draw, for every client, the beams to the other APs that hear it, not only for one pointed at', onclick: () => { view.others = !view.others; again(); } }, 'Others');
	const namesSwitch = h('button', { type: 'button', class: `button small${names ? ' on' : ''}`, 'aria-pressed': String(names),
		title: 'Show each client\'s name under it', onclick: () => { view.names = !names; again(); } }, 'Names');
	return [el, h('div', { class: 'nmaplegend cmaplegend' },
		CLASSES.map(([c, , text]) => h('span', { class: `key ${c}` }, text)),
		h('span', { class: 'key on', title: 'The AP it is on hears it; the numbers are how the AP hears it, and how it hears the AP where it says (802.11k)' }, 'on it'),
		h('span', { class: 'key probe', title: 'Another AP heard it asking for networks' }, 'heard asking'),
		h('span', { class: 'key scan', title: 'Another AP\'s scan radio heard it' }, 'scan radio'),
		h('span', { class: 'key said', title: 'It says it hears this AP (802.11k)' }, 'it hears (11k)'),
		h('span', { class: 'bandkey', title: 'Under each client, the bands it is known to use: those it said it can as it joined, and those it was seen on. The one it is on is filled. A band not known is not shown.' },
			h('i', { class: 'pill on' }, '5'), ' on · ', h('i', { class: 'pill' }, '6'), ' can use'),
		h('span', { class: 'nmaptools' }, h('span', { class: 'hint', title: 'A beam\'s numbers: how the AP hears the client / how the client hears the AP, in dBm; – where not known. Drag an AP or a client to move it: an AP takes its clients with it, and is moved on the neighbour map too.' }, 'point at a client: AP hears it / it hears AP · drag to move'), reset, othersSwitch, namesSwitch))];
}

// clientMapPanel is the Clients tab's Map, for the APs below under, on the
// band the picker shows.
export async function clientMapPanel(ctx, page, under, band) {
	let v, rows;
	try {
		[v, rows] = await Promise.all([get(`/v1/clientmap?${new URLSearchParams({ under, band: band || '5g' })}`), configs(page.hardware?.aps || [])]);
	} catch (e) {
		return h('div', { class: 'error' }, e.message);
	}
	const body = h('div', { class: 'nmapbox' });
	const width = () => {
		if (body.isConnected) {
			const cs = getComputedStyle(body);
			const w = Math.floor(body.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight));
			if (w > 160) return (lastWidth = w);
		}
		const m = document.querySelector('main');
		const guess = m ? Math.floor(m.clientWidth - parseFloat(getComputedStyle(m).paddingLeft) - parseFloat(getComputedStyle(m).paddingRight) - 26) : 0;
		return Math.max(320, lastWidth || guess || 640);
	};
	let drawnAt = 0;
	const show = () => {
		drawnAt = width();
		body.replaceChildren(...[draw(ctx, rows, v, under, drawnAt, show)].flat());
	};
	show();
	// Drawn again as its box changes width, once it is on the page.
	if (typeof ResizeObserver === 'function') {
		let on = false;
		const watch = new ResizeObserver(() => {
			if (!body.isConnected) {
				if (on) watch.disconnect();
				return;
			}
			on = true;
			if (Math.abs(width() - drawnAt) >= 8) requestAnimationFrame(show);
		});
		watch.observe(body);
		watchers.set(body, watch);
	}
	const n = v.clients.length;
	return h('section', { class: 'panel' },
		h('h2', null, 'Client map', h('span', { class: 'note' }, `${plural(n, 'client')} on ${bandName(v.band)}, each by its AP; beams to the APs that hear it`)),
		body);
}
