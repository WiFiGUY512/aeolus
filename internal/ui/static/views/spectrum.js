// Spectrum (0418): one band along its frequencies, in two charts that
// share the one axis, in MHz. Where each AP's radio is: the whole block it
// takes up at its width, from the manager's own tables (0416). And the air
// on the band in one picture (amended 2026-12-10): our blocks shaded; each
// radio the APs hear (0362) a hump as high as it is heard, coloured by what
// it is, one radio's several networks one hump; and how busy the APs find
// each channel they rated (0073), a strip under it shaded by how busy. A
// busy stretch, a neighbour and an AP's block line up, as the C-460's slow
// 320 MHz downlink lined up with 6745–6905 MHz (B205), and an AP's own
// 5 GHz beside its 6 GHz shows how far apart they are (0327). One band at a
// time, the page's (Griff, 2026-10-22).

import { h, link } from '../dom.js';
import { treeHref } from '../words.js';
import { get } from '../api.js';
import { bandName, plural } from '../format.js';
import { chart, series, bandColour, token, HOW } from '../chart.js';

// SPAN is each band's stretch, in MHz, the axis every chart is drawn over.
const SPAN = { '2g': [2400, 2486], '5g': [5150, 5935], '6g': [5925, 7125] };

// mhz is a 20 MHz channel's centre: 2.4 GHz's 1–13 every 5 MHz from 2412,
// and 14 at 2484; 5 GHz's from 5000; 6 GHz's from 5950, and its channel 2
// at 5935, as internal/radio's Edges has them.
function mhz(band, c) {
	if (band === '2g') return c === 14 ? 2484 : 2407 + 5 * c;
	if (band === '5g') return 5000 + 5 * c;
	return c === 2 ? 5935 : 5950 + 5 * c;
}

// pair2g is the channel a 2.4 GHz channel is joined with at 40 MHz (0117),
// as the channel map has it: four above for 1 to 6, four below from 7 up.
const pair2g = (c) => (c < 7 ? c + 4 : c - 4);

// edges are the lowest and highest MHz a radio on channel takes up at width:
// its block, the first at that width holding the channel, by the band's map
// (0416); on 2.4 GHz at 40 MHz, it and the channel it is joined with; its
// own 20 MHz where no block holds it.
function edges(map, band, channel, width) {
	let lo = channel, hi = channel;
	if (band === '2g' && width > 20) [lo, hi] = [Math.min(channel, pair2g(channel)), Math.max(channel, pair2g(channel))];
	else if (width > 20) {
		const b = (map?.blocks?.[width] || []).find((x) => channel >= x.lo && channel <= x.hi);
		if (b) [lo, hi] = [b.lo, b.hi];
	}
	return [mhz(band, lo) - 10, mhz(band, hi) + 10];
}

// The kinds of network heard (0362), the most worrying first, each with
// its name and colour: a rogue as bad, a suspect as a warning, a known one
// as fine, one of our own APs in its band's colour, the rest grey.
const KINDS = [['rogue', 'Rogue', () => token('bad')], ['suspect', 'Suspect', () => token('warn')], ['known', 'Known', () => token('ok')],
	['aeolus', 'Ours', (band) => bandColour(band)], ['other', 'Other', () => token('muted')]];
const RANK = Object.fromEntries(KINDS.map(([k], i) => [k, i]));

// alpha is a page colour, #rrggbb, at opacity a, for a fill.
function alpha(c, a) {
	const m = /^#([0-9a-f]{6})$/i.exec(c || '');
	if (!m) return c;
	const n = parseInt(m[1], 16);
	return `rgba(${n >> 16}, ${(n >> 8) & 255}, ${n & 255}, ${a})`;
}

const dbm = (s) => `${s < 0 ? '−' : ''}${Math.abs(Math.round(s))}`;

// radiosHeard folds the networks heard into the radios that send them. One
// of our APs' is that AP's on its channel. Another's share their channel and
// their BSSIDs but for the first byte, which OpenWrt and others vary by the
// locally administered bit, and the last byte's low four bits, which Ruckus,
// Cisco and others count networks by: two units bought together, a few
// addresses apart, stay apart. Each is its most worrying network's kind, and
// as strong as the strongest any AP hears.
function radiosHeard(nets) {
	const by = new Map();
	for (const n of nets) {
		const k = `${n.channel}|${n.ap || n.bssid.toLowerCase().slice(3, 16)}`, s = n.heard_by[0].signal;
		const r = by.get(k);
		if (!r) by.set(k, { channel: n.channel, nets: [n], kind: n.kind, signal: s, best: n });
		else {
			r.nets.push(n);
			if (RANK[n.kind] < RANK[r.kind]) r.kind = n.kind;
			if (s > r.signal) Object.assign(r, { signal: s, best: n });
		}
	}
	return [...by.values()];
}

// whose names a radio heard: one of our APs by its name, else by its
// maker's first word ("TELTONIKA" as Teltonika); never a stranger's SSID,
// which is not put in a chart's words.
function whose(ctx, r) {
	const ours = r.nets.find((n) => n.ap);
	if (ours) return ctx.name('locations', ours.ap);
	const m = (r.best.maker || '').split(/[\s,]+/)[0];
	if (!m) return 'Unknown maker';
	return m.length > 4 && m === m.toUpperCase() ? m[0] + m.slice(1).toLowerCase() : m;
}

// axis is the frequency axis of every chart here: the band's stretch, in
// MHz, the same in each.
const axis = (band) => ({ type: 'linear', range: SPAN[band], ticksuffix: ' MHz', hoverformat: '.0f', showspikes: true });

// LEFT is every chart's left margin, in px, the same in each so their
// frequencies line up one over the other: wide enough for an AP's name.
const LEFT = 130;
const yfixed = (y) => ({ automargin: false, ...y });

// spectrumSection draws a band's spectrum for the APs in rows ({ap, cfg}),
// those the page reaches, at.node's.
export async function spectrumSection(ctx, at, rows, band) {
	if (!band) return h('section', { class: 'panel' }, h('p', { class: 'sub' }, 'No AP here has a radio.'));
	const base = at.page.node.kind === 'ap' ? `/aps/${encodeURIComponent(at.node)}` : treeHref('locations', at.node);
	const map = (at.page.hardware?.bands || []).find((b) => b.band === band)?.map;
	const heard = await get(`/v1/airspace?under=${encodeURIComponent(at.node)}&hours=24`).catch(() => null);

	// Each AP's radio on the band, as it last reported it.
	const radios = rows.flatMap(({ ap, cfg }) => (cfg?.condition?.state?.report?.radios || [])
		.filter((r) => r.band === band && r.channel).map((r) => ({ ap, r, at: edges(map, band, r.channel, r.width || 20) })))
		.sort((x, y) => x.at[0] - y.at[0] || x.ap.name.localeCompare(y.ap.name));
	if (!radios.length) return h('section', { class: 'panel' }, h('p', { class: 'sub' }, `No AP here reports a ${bandName(band)} radio on the air.`));

	const panels = [];

	// Where each radio is: a bar from its block's lowest MHz to its highest.
	panels.push(h('section', { class: 'panel', title: HOW },
		h('h2', null, 'Where each radio is', h('span', { class: 'note' }, `${bandName(band)}: the block each takes up at its width`)),
		chart({
			key: `spectrum-radios-${band}`, span: band, name: `spectrum-radios-${band}`, label: `Where each ${bandName(band)} radio is`,
			height: 48 + 26 * radios.length,
			traces: [{
				type: 'bar', orientation: 'h', name: bandName(band), showlegend: false,
				y: radios.map((x) => x.ap.name), base: radios.map((x) => x.at[0]), x: radios.map((x) => x.at[1] - x.at[0]),
				marker: { color: bandColour(band), line: { color: 'rgba(0,0,0,0)', width: 2 } },
				hovertext: radios.map((x) => `${x.ap.name}: channel ${x.r.channel} at ${x.r.width || 20} MHz, ${x.at[0]}–${x.at[1]} MHz`), hoverinfo: 'text',
			}],
			layout: { hovermode: 'closest', barmode: 'overlay', xaxis: axis(band), yaxis: yfixed({ type: 'category', autorange: 'reversed', rangemode: 'normal' }), margin: { l: LEFT, b: 28 } },
		})));

	// The air on the band, in one picture (Griff's B, 2026-12-10): our
	// APs' blocks shaded, each radio heard a hump as high as the AP that
	// hears it best hears it, and under each 20 MHz channel any AP rated,
	// how busy it is, as a strip shaded by it.
	const by = new Map();
	for (const { ap, cfg } of rows)
		for (const x of cfg?.condition?.state?.report?.rrm?.ratings || []) {
			if (x.band !== band || x.busy == null || x.stale) continue;
			if (!by.has(x.channel)) by.set(x.channel, []);
			by.get(x.channel).push({ ap: ap.name, busy: x.busy });
		}
	const rated = [...by.keys()].sort((a, b) => a - b);
	const nets = (heard?.networks || []).filter((n) => n.band === band && n.heard_by?.length);
	const heardRadios = radiosHeard(nets).sort((a, b) => b.signal - a.signal);
	const strip = rated.length > 0;
	const low = strip ? 0.2 : 0;

	// Our blocks: one shade a block, however many APs share it, named
	// above it where there is room, else how many, and each by name on
	// pointing at it.
	const zones = new Map();
	for (const x of radios) {
		const k = x.at.join('-');
		if (!zones.has(k)) zones.set(k, { at: x.at, aps: [] });
		zones.get(k).aps.push(x.ap.name);
	}
	const span = SPAN[band][1] - SPAN[band][0];
	const room = (at, text) => ((at[1] - at[0]) / span) * 640 >= 7 * text.length;
	const ink2 = token('ink-2'), muted = token('muted');
	const shapes = [...zones.values()].map((z) => ({ type: 'rect', layer: 'below', xref: 'x', yref: 'paper', x0: z.at[0], x1: z.at[1], y0: low, y1: 1,
		fillcolor: alpha(bandColour(band), 0.13), line: { width: 0 } }));
	const annotations = [...zones.values()].map((z) => {
		const text = z.aps.length === 1 ? z.aps[0] : `${z.aps.length} APs`;
		return { xref: 'x', yref: 'paper', x: (z.at[0] + z.at[1]) / 2, y: 1, yanchor: 'bottom', showarrow: false,
			text: room(z.at, text) ? text : String(z.aps.length), font: { size: 11, color: muted }, hovertext: z.aps.join(', ') };
	});

	// The radios heard, the strongest drawn first so a weaker one shows
	// over it; labelled at its peak where the label keeps off another's. One
	// of our own APs is a dotted outline, named on pointing at it: its block
	// is shaded already, and how our APs hear each other is Neighbours'.
	const half = band === '2g' ? 11 : 10, FLOOR = -100;
	const top = Math.min(0, Math.max(-20, ...heardRadios.map((r) => r.signal + 8)));
	const labelled = [];
	const shown = new Set();
	const humps = heardRadios.map((r) => {
		const [, kindName, colour] = KINDS[RANK[r.kind]];
		const c = colour(band), centre = mhz(band, r.channel);
		const xs = [], ys = [];
		for (let i = 0; i <= 20; i++) {
			const t = -1 + i / 10;
			xs.push(centre + t * half);
			ys.push(FLOOR + (r.signal - FLOOR) * Math.max(0, Math.cos((t * Math.PI) / 2)) ** 0.6);
		}
		const who = whose(ctx, r), like = r.nets.find((n) => n.like)?.like, ours = r.kind === 'aeolus';
		if (!ours && !labelled.some((l) => Math.abs(l.x - centre) < span * 0.18 && Math.abs(l.y - r.signal) < 10)) {
			labelled.push({ x: centre, y: r.signal });
			annotations.push({ xref: 'x', yref: 'y', x: centre, y: r.signal, yanchor: 'bottom', yshift: 1, showarrow: false,
				text: `${who}${r.nets.length > 1 ? ` ×${r.nets.length}` : ''} · ${dbm(r.signal)}`, font: { size: 11, color: ink2 } });
		}
		const tip = [`${who}: ${kindName.toLowerCase()}${r.nets.length > 1 ? `, ${r.nets.length} networks` : ''}`,
			`channel ${r.channel}, ${dbm(r.signal)} dBm at ${r.best.heard_by[0].name}`,
			r.best.known_as, like && `reads as our ${like}`, r.nets.map((n) => n.bssid).join(', ')].filter(Boolean).join('<br>');
		const first = !shown.has(r.kind);
		shown.add(r.kind);
		return { type: 'scatter', mode: 'lines', x: xs, y: ys, ...(ours ? { line: { color: c, width: 1.5, dash: 'dot' } } : { fill: 'toself', fillcolor: alpha(c, 0.22), line: { color: c, width: 1.5 } }),
			name: kindName, legendgroup: r.kind, legendrank: RANK[r.kind] + 1, showlegend: first, hoveron: 'points', hovertext: xs.map(() => tip), hoverinfo: 'text' };
	});

	// Busy: the middle AP's reading on each channel, the busiest's on
	// pointing at it. The numbers are a trace of their own, all upright and
	// one size, for the room a channel has at the chart's width, or none
	// where that is too little to read: a bar's own text turns on its side
	// where it does not fit, and leaves the rest.
	const traces = [...humps];
	let fit;
	if (strip) {
		const mid = (c) => {
			const l = by.get(c).map((x) => x.busy).sort((a, b) => a - b);
			return l.length % 2 ? l[(l.length - 1) / 2] : (l[l.length / 2 - 1] + l[l.length / 2]) / 2;
		};
		const most = (c) => by.get(c).reduce((a, b) => (b.busy > a.busy ? b : a));
		const mids = rated.map(mid), busyC = series(7), ink = token('ink');
		traces.push({ type: 'bar', name: 'Busy', showlegend: false, yaxis: 'y2', x: rated.map((c) => mhz(band, c)), y: rated.map(() => 1), base: 0, width: rated.map(() => 18),
			marker: { color: mids, cmin: 0, cmax: 60, colorscale: [[0, alpha(busyC, 0.1)], [1, alpha(busyC, 0.95)]], line: { width: 0 } },
			hovertext: rated.map((c, i) => {
				const n = by.get(c).length, b = most(c);
				return `channel ${c}: ${Math.round(mids[i])}% busy${n > 1 ? `, the middle of ${n} APs; ${b.busy}% at ${b.ap}, the busiest` : ` at ${b.ap}`}`;
			}), hoverinfo: 'text' });
		const said = mids.map((m) => String(Math.round(m)));
		const numbers = { type: 'scatter', mode: 'text', name: 'Busy', showlegend: false, yaxis: 'y2', x: rated.map((c) => mhz(band, c)), y: rated.map(() => 0.5),
			text: said, textfont: { size: 11, color: mids.map((m) => (m > 35 ? '#fff' : ink)) }, hoverinfo: 'skip' };
		traces.push(numbers);
		fit = (width) => {
			const size = Math.min(11, Math.floor(((width - LEFT - 20) * 20 / span) * 0.8));
			numbers.textfont.size = Math.max(8, size);
			numbers.text = size >= 8 ? said : [];
		};
	}
	if (humps.length || strip)
		panels.push(h('section', { class: 'panel', title: HOW },
			h('h2', null, 'On the air', h('span', { class: 'note' },
				`${bandName(band)}: our blocks shaded; ${plural(heardRadios.length, 'radio')} heard${nets.length > heardRadios.length ? ` (${nets.length} networks)` : ''}, by how strongly; how busy each channel is, under it. `, link(`${base}/radios/scan`, 'Scan radio'), ' · ', link(`${base}/radios/airspace`, 'Networks heard'))),
			chart({
				key: `spectrum-air-${band}`, span: band, name: `spectrum-air-${band}`, label: `What is on the air on ${bandName(band)}`,
				height: strip ? 330 : 280, traces, fit,
				layout: {
					hovermode: 'closest', shapes, annotations,
					xaxis: { ...axis(band), ...(strip && { anchor: 'y2' }) },
					yaxis: yfixed({ domain: [low, 1], range: [FLOOR, top], dtick: 20, ticksuffix: ' dBm', rangemode: 'normal' }),
					...(strip && { yaxis2: yfixed({ domain: [0, 0.13], range: [0, 1], tickvals: [0.5], ticktext: ['busy %'], showgrid: false, fixedrange: true, rangemode: 'normal' }) }),
					legend: { y: -0.13, yanchor: 'top' },
					margin: { l: LEFT, b: 56, t: 24 },
				},
			})));
	return panels;
}
