// Spectrum (0418): one band along its frequencies, in three charts that
// share the one axis, in MHz. Where each AP's radio is: the whole block it
// takes up at its width, from the manager's own tables (0416). How busy the
// APs find each channel they rated (0073): the busiest AP's reading and the
// middle one. And the networks the APs hear, by how strongly, each by what
// it is (0362). A busy stretch, a neighbour and an AP's block line up, as
// the C-460's slow 320 MHz downlink lined up with 6745–6905 MHz (B205),
// and an AP's own 5 GHz beside its 6 GHz shows how far apart they are
// (0327). One band at a time, the page's (Griff, 2026-10-22).

import { h } from '../dom.js';
import { get } from '../api.js';
import { bandName } from '../format.js';
import { chart, series, bandColour, HOW } from '../chart.js';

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

// The kinds of network heard, in the order their series are drawn, each
// its own colour from the fourth series on: the first three are the bands'.
const KINDS = [['rogue', 'Rogue'], ['suspect', 'Suspect'], ['known', 'Known'], ['aeolus', 'Aeolus (other APs)'], ['other', 'Other']];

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

	// How busy each channel is, as the APs rated it: of every 20 MHz channel
	// of the band, the busiest AP's reading and the middle one, where any AP
	// rated it, a mark each: no line joins two, as the channels between
	// went unrated.
	const chans = (map?.rows || []).flat();
	const by = new Map();
	for (const { ap, cfg } of rows)
		for (const x of cfg?.condition?.state?.report?.rrm?.ratings || []) {
			if (x.band !== band || x.busy == null || x.stale) continue;
			if (!by.has(x.channel)) by.set(x.channel, []);
			by.get(x.channel).push({ ap: ap.name, busy: x.busy });
		}
	if (by.size) {
		const top = (c) => by.get(c)?.reduce((a, b) => (b.busy > a.busy ? b : a));
		const mid = (c) => {
			const l = (by.get(c) || []).map((x) => x.busy).sort((a, b) => a - b);
			return l.length ? (l.length % 2 ? l[(l.length - 1) / 2] : (l[l.length / 2 - 1] + l[l.length / 2]) / 2) : null;
		};
		const xs = chans.map((c) => mhz(band, c));
		panels.push(h('section', { class: 'panel', title: HOW },
			h('h2', null, 'How busy each channel is', h('span', { class: 'note' }, 'as the APs rated it: the busiest AP’s reading, and the middle one')),
			chart({
				key: `spectrum-busy-${band}`, span: band, name: `spectrum-busy-${band}`, label: `How busy each ${bandName(band)} channel is`,
				height: 200,
				traces: [
					{ type: 'scatter', mode: 'markers', name: 'Busiest AP', x: xs, y: chans.map((c) => top(c)?.busy ?? null),
						marker: { color: series(4), size: 9, line: { color: 'rgba(0,0,0,0)', width: 2 } },
						hovertext: chans.map((c) => (by.has(c) ? `channel ${c}: ${top(c).busy}% busy at ${top(c).ap}` : '')), hoverinfo: 'text' },
					{ type: 'scatter', mode: 'markers', name: 'Middle AP', x: xs, y: chans.map(mid),
						marker: { color: series(5), size: 9, line: { color: 'rgba(0,0,0,0)', width: 2 } },
						hovertext: chans.map((c) => (by.has(c) ? `channel ${c}: ${mid(c)}% busy, the middle of ${by.get(c).length} AP${by.get(c).length === 1 ? '' : 's'}` : '')), hoverinfo: 'text' },
				],
				layout: { hovermode: 'x unified', xaxis: axis(band), yaxis: yfixed({ range: [0, 100], ticksuffix: '%', rangemode: 'normal' }), margin: { l: LEFT, b: 28 } },
			})));
	}

	// The networks heard on the band, by how strongly the AP that hears each
	// best does, a series a kind. Strangers' SSIDs are not put in a chart's
	// words (chart.js): each says its kind, BSSID, channel and who hears it.
	const nets = (heard?.networks || []).filter((n) => n.band === band && n.heard_by?.length);
	if (nets.length) {
		panels.push(h('section', { class: 'panel', title: HOW },
			h('h2', null, 'Networks heard', h('span', { class: 'note' }, `${nets.length} on ${bandName(band)}, by how strongly the AP that hears each best does; Networks heard lists them`)),
			chart({
				key: `spectrum-heard-${band}`, span: band, name: `spectrum-heard-${band}`, label: `The networks heard on ${bandName(band)}`,
				height: 240,
				traces: KINDS.map(([kind, name], i) => {
					const of = nets.filter((n) => n.kind === kind);
					return { type: 'scatter', mode: 'markers', name, x: of.map((n) => mhz(band, n.channel)), y: of.map((n) => n.heard_by[0].signal),
						marker: { color: series(4 + i), size: 9, line: { color: 'rgba(0,0,0,0)', width: 2 } },
						hovertext: of.map((n) => `${name}: ${n.bssid}, channel ${n.channel}, ${Math.round(n.heard_by[0].signal)} dBm at ${n.heard_by[0].name}`), hoverinfo: 'text' };
				}).filter((t) => t.x.length),
				layout: { hovermode: 'closest', xaxis: axis(band), yaxis: yfixed({ range: [-95, -20], ticksuffix: ' dBm', rangemode: 'normal' }), margin: { l: LEFT, b: 28 } },
			})));
	}
	return panels;
}
