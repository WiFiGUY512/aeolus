// Usage (0108): the Wi-Fi clients and traffic of the APs below a node over
// a day, or as long as a year (0140), from their state reports. Traffic is drawn in bars, what
// the APs sent their clients and what they received stacked, and the most
// clients they had at once as a line; with the totals, the clients that
// moved the most (0110), and on a folder its busiest APs by traffic. Both
// charts are drawn with Plotly (0294).

import { failedIn } from './connections.js';
import { h, link, svg } from '../dom.js';
import { shared } from '../api.js';
import { size, clockTime, dateTime, plural } from '../format.js';
import { called } from '../names.js';
import { chart, at, token, series, bandColour, counts, SPANS, spanName, spanPicker, spanOf, keepSpan, HOW } from '../chart.js';

const day = (t) => new Date(t).toLocaleDateString([], { month: 'short', day: 'numeric' });
// when says a time of a chart: by the clock over a day or two, with its
// date over longer, and by its date alone over more than a week or so.
const when = (u, t) => {
	const hours = (new Date(u.to) - new Date(u.from)) / 3600e3;
	return hours > 200 ? day(t) : hours > 49 ? dateTime(t) : clockTime(t);
};

// The times usage is drawn over (chart.js's spans): over more than two days
// the manager reads it from what it keeps by the hour (0140). The span
// last picked is chart.js's to keep, as "usage"; the Clients panel's, apart
// from it, as "clients".

// The folders whose tables were left open, over a redraw: each its own.
const more = new Set();

// usagePanel draws the usage of the APs below node id; folder adds its
// busiest APs, and has its tables a click down: on a folder's Overview the
// chart says the day (Griff, 2026-10-12).
export async function usagePanel(id, folder) {
	// Another time chosen draws the panel again in its place. Only the
	// latest asking is drawn: an answer to an earlier choice that comes in
	// late does not replace it.
	let box = null, asked = 0;
	const pick = async (hours) => {
		keepSpan('usage', hours);
		const mine = ++asked;
		const next = await drawn(id, folder, pick);
		if (mine !== asked || !next || !box) return;
		box.replaceWith(next);
		box = next;
	};
	box = await drawn(id, folder, pick);
	return box;
}

// drawn is the usage chart of a folder or an AP over the hours picked: null
// where the manager has none.
async function drawn(id, folder, pick) {
	const hours = spanOf('usage', SPANS[0][0]);
	let u;
	try {
		u = await shared(`/v1/usage?under=${encodeURIComponent(id)}&hours=${hours}`);
	} catch {
		return null; // an older manager has none
	}
	const plot = trafficPlot(u, id, hours);
	const aps = folder ? u.aps.slice(0, 10) : [];
	const me = !folder && u.aps[0];
	const top = (u.clients || []).slice(0, folder ? 10 : 5);
	// under is the tables under the chart: as they are on an AP's page, and
	// folded on a folder's.
	const under = (tables) => {
		if (!folder || !tables.length) return tables;
		const d = h('details', { class: 'fold', open: more.has(id) }, h('summary', null, 'Top clients and APs'), tables);
		d.addEventListener('toggle', () => (d.open ? more.add(id) : more.delete(id)));
		return d;
	};
	return h('section', { class: 'panel' },
		h('h2', { title: `From the APs' reports. Down is what the APs sent their clients, up what they received from them. ${HOW}` },
			h('span', { class: 'title' }, 'Usage', spanPicker(hours, pick))),
		h('div', { class: 'sub usagekey' }, `↓ ${size(u.down)} down · ↑ ${size(u.up)} up`),
		plot,
		under([top.length > 0 && h('table', { class: 'list' },
			h('tr', null, ['Top clients', '↓ Down', '↑ Up', folder ? 'AP' : null].filter(Boolean).map((t) => h('th', null, t))),
			top.map((c) => h('tr', null,
				h('td', null, called(c.mac, c.host) || h('span', { class: 'mono' }, c.mac), called(c.mac, c.host) && h('div', { class: 'sub mono' }, c.mac),
					c.tester && h('div', { class: 'sub', title: "An AP's scan radio: what it used is the speed measurements of its client tests." }, `Aeolus test client${c.tester === 'an AP' ? '' : `, ${c.tester}'s scan radio`}`)),
				h('td', null, size(c.down)), h('td', null, size(c.up)),
				folder && h('td', { class: 'sub' }, c.aps.join(', '))))),
		me && h('div', { class: 'row' }, h('div', { class: 'label' }, 'Calling in'), h('div', { class: 'value' }, strip(u, me))),
		aps.length > 0 && h('table', { class: 'list' },
			h('tr', null, ['AP', '↓ Down', '↑ Up', 'Most clients', 'Calling in'].map((t) => h('th', null, t))),
			aps.map((a) => h('tr', null,
				h('td', null, link(`/aps/${encodeURIComponent(a.ap)}`, a.name)),
				h('td', null, size(a.down)), h('td', null, size(a.up)), h('td', null, String(a.peak)),
				h('td', null, strip(u, a)))))].filter(Boolean)));
}

// trafficPlot is the traffic of usage u over hours in bars, down and up
// stacked, for the APs below node id. The clients over the same time are
// the Clients chart's (0363). height is the chart's, in px; up names the
// colour token of what was sent up, where it is not accent-faint; legend
// false leaves out the chart's own key, where the page says it (0448).
export function trafficPlot(u, id, hours, height = 220, up = 'accent-faint', legend = true) {
	const x = u.buckets.map((b) => at(b.at));
	const period = { xperiod: u.bucket * 1000, xperiodalignment: 'middle' };
	return chart({
		key: `usage:${id}`, span: hours, name: 'usage', height,
		label: `Over ${spanName(hours)}, ${size(u.down)} down and ${size(u.up)} up`,
		traces: [
			{ type: 'bar', name: '↓ down', x, y: u.buckets.map((b) => b.down), customdata: u.buckets.map((b) => size(b.down)), hovertemplate: '%{customdata}', marker: { color: token('accent') }, ...period },
			{ type: 'bar', name: '↑ up', x, y: u.buckets.map((b) => b.up), customdata: u.buckets.map((b) => size(b.up)), hovertemplate: '%{customdata}', marker: { color: token(up) }, ...period },
		],
		layout: {
			barmode: 'stack', bargap: 0.15, showlegend: legend,
			yaxis: { tickformat: '~s', ticksuffix: 'B' },
		},
	});
}

// spans names buckets of b seconds: half-hours, hours, 8-minute spans.
const spans = (b) => (b === 1800 ? 'half-hours' : b === 3600 ? 'hours' : b % 3600 === 0 ? `${b / 3600}-hour spans` : `${b / 60}-minute spans`);

// strip is an AP's connectivity over the span: a cell for each bucket, filled
// where it reported. The last, not over yet, is left pale until it does, as
// are those before the manager kept usage, which say nothing.
function strip(u, a) {
	const n = a.heard.length;
	const heard = a.heard.filter(Boolean).length;
	const from = u.recorded_from ? new Date(u.recorded_from).getTime() : Infinity;
	const ends = (i) => new Date(u.buckets[i].at).getTime() + u.bucket * 1000;
	const state = (on, i) => (on ? ['on', 'reported'] : i === n - 1 ? ['pending', 'not yet'] : ends(i) <= from ? ['pending', 'no record'] : ['off', 'did not report']);
	const cells = a.heard.map((on, i) => {
		const [cls, says] = state(on, i);
		return svg('rect', { x: i * 4, y: 0, width: 3, height: 12, class: cls }, svg('title', null, `${when(u, u.buckets[i].at)}: ${says}`));
	});
	return h('span', { class: 'strip', title: `reported in ${heard} of the last ${n} ${spans(u.bucket)}` },
		svg('svg', { viewBox: `0 0 ${n * 4} 12`, width: n * 4, height: 12, role: 'img', 'aria-label': `reported in ${heard} of ${n}` }, cells),
		h('span', { class: 'sub' }, ` ${heard} of ${n}`));
}

// The Clients overview (0166), first on a folder's Overview and an AP's
// (Griff, 2026-10-15: "a client connection overview, with a graph for 2.4
// 5 and 6ghz, Number on and number of problems, that seems more importatn
// than the total data usage"): the clients on each band now, the attempts
// to come online that failed over the span, and a line a band of the most
// clients the APs had at once, with those failures in a strip under it.
const BANDS = [['2g', '2.4 GHz'], ['5g', '5 GHz'], ['6g', '6 GHz']];

// clientsPanel draws it for the APs below node id. The clients on now and
// the failures are not said here in tiles: the page's strip says them
// already (0284).
export async function clientsPanel(id, ctx) {
	let box = null, asked = 0;
	const pick = async (hours) => {
		keepSpan('clients', hours);
		const mine = ++asked;
		const next = await clientsDrawn(id, pick, ctx);
		if (mine !== asked || !next || !box) return;
		box.replaceWith(next);
		box = next;
	};
	box = await clientsDrawn(id, pick, ctx);
	return box;
}

// clientsDrawn is the chart of clients over the hours picked, from the same usage.
async function clientsDrawn(id, pick, ctx) {
	const hours = spanOf('clients', SPANS[0][0]);
	let u;
	try {
		u = await shared(`/v1/usage?under=${encodeURIComponent(id)}&hours=${hours}`);
	} catch {
		return null; // an older manager has none
	}
	const plot = clientsPlot(u, id, hours, ctx);
	const failed = u.failed || 0;
	return h('section', { class: 'panel clientsoverview' },
		h('h2', { title: `From the APs' reports: the most clients at once on each band, and under it the attempts to come online that failed. A click on a time with failures lists them, each to be opened to how it failed. ${HOW}` },
			h('span', { class: 'title' }, 'Clients', spanPicker(hours, pick))),
		h('div', { class: 'sub usagekey' }, `at most ${plural(u.peak, 'client')} at once · ${plural(failed, 'attempt')} to get on failed`),
		plot);
}

// clientsPlot is the clients of usage u over hours, a line a band of the
// most at once, with the attempts that failed in a strip under them, for
// the APs below node id; a click on a time with failures lists them where
// ctx is given (0409). height is the chart's, in px.
export function clientsPlot(u, id, hours, ctx, height = 270) {
	const x = u.buckets.map((b) => at(b.at));
	const period = { xperiod: u.bucket * 1000, xperiodalignment: 'middle' };
	// A line a band, broken where a bucket has no count of it: before the
	// manager counted bands, or where no AP reported. A band no bucket
	// counts is left out.
	const banded = u.buckets.some((b) => b.bands);
	const lines = banded
		? BANDS.filter(([k]) => u.buckets.some((b) => b.bands?.[k] != null)).map(([k, name]) => ({ name, y: u.buckets.map((b) => b.bands?.[k] ?? null), colour: bandColour(k) }))
		: [{ name: 'clients', y: u.buckets.map((b) => b.clients || null), colour: series(1) }];
	const most = Math.max(1, ...lines.flatMap((l) => l.y.filter((v) => v != null)));
	const worst = Math.max(1, ...u.buckets.map((b) => b.failed || 0));
	const span = spanName(hours);
	// The bucket under a click or the pointer, where attempts failed in it
	// (0409): a click there lists them, each to be opened to its steps.
	const failedAt = (points) => {
		const b = u.buckets[points[0]?.pointIndex];
		return ctx && b?.failed ? b : null;
	};
	// The failures in a strip of their own under the lines: a count, on no
	// scale of the clients'.
	return chart({
		clickable: (points) => !!failedAt(points),
		onClick: (points) => {
			const b = failedAt(points);
			if (b) failedIn(ctx, { under: id, from: b.at, to: new Date(Date.parse(b.at) + u.bucket * 1000).toISOString(), count: b.failed });
		},
		key: `clients:${id}`, span: hours, name: 'clients', height,
		label: `Over ${span}, at most ${plural(u.peak, 'client')} at once; ${plural(u.failed || 0, 'attempt')} to get on failed`,
		traces: [
			...lines.map((l) => ({ type: 'scatter', mode: 'lines', name: l.name, x, y: l.y, line: { color: l.colour, width: 2 }, ...period })),
			{ type: 'bar', name: 'failed to get on', x, y: u.buckets.map((b) => b.failed || 0), yaxis: 'y2', marker: { color: token('bad') }, ...period },
		],
		layout: {
			bargap: 0.15,
			xaxis: { anchor: 'y2' },
			yaxis: { domain: [0.3, 1], ...counts(most) },
			yaxis2: { domain: [0, 0.2], ...counts(worst, 2) },
		},
	});
}
