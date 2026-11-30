// The switches' ports, a minute at a time (0357): what the manager reads of
// each switch set for the APs here, its ports that matter to Wi-Fi first
// (where an AP is plugged in, the way out, a link to another switch), each
// with what it carries against its link, its errors, what it discarded and
// how often it lost its link. A port opens its chart, drawn with Plotly
// (0294).

import { h, link } from '../dom.js';
import { get } from '../api.js';
import { chart as plot, at, token, spanPicker, HOW } from '../chart.js';
import { ago, rate } from '../format.js';

// What the part shows: the hours its numbers are over, the port whose chart
// is open, and the switches whose every port is listed. Kept while the page
// is redrawn.
const view = { hours: 1, open: null, all: new Set() };

const SPANS = [[24, 'A day']];
// The hours a port's chart is over.
const CHART_HOURS = 24;

// A port's part in the APs' way out, in a word, and the whole of it on hover.
const ROLE = {
	ap: ['AP', 'An AP is plugged in here'],
	gateway: ['Way out', "The switch's default route leaves by this port: everything bound for the internet crosses it"],
	switch: ['Switch link', 'A link to another switch the manager reads'],
};

// The share of its link a port's average is called full at, as the
// switch-port-full alert counts a minute (0357); and what it discarded of
// what it was to send that the switch-port-drops alert is raised at.
const FULL_PCT = 70;
const DROPS = 100;

// share is a rate as a share of the link, warned of from FULL_PCT.
function share(m, speed) {
	if (m == null) return h('span', { class: 'sub' }, '—');
	if (!speed) return h('span', { class: 'mono' }, rate(m));
	const pct = Math.round((100 * m) / speed);
	return h('span', { class: `mono${pct >= FULL_PCT ? ' warn' : ''}`, title: `${pct}% of its ${rate(speed)} link` }, rate(m), pct >= 1 ? h('span', { class: 'sub' }, ` (${pct}%)`) : null);
}

const count = (n, bad) => h('span', { class: `mono${bad ? ' warn' : ''}` }, String(n));

// troubled says a port has something a person should see: full, or with
// errors, discards or a link lost.
function troubled(p) {
	const most = Math.max(p.rx_most ?? 0, p.tx_most ?? 0);
	return p.errors > 0 || p.tx_drops > 0 || p.lost > 0 || (p.speed && most * 100 >= p.speed * FULL_PCT);
}

// who is what is on a port: its part as a chip, and the AP, by its page, or
// what LLDP names.
function who(p) {
	const role = ROLE[p.role];
	const peer = p.ap ? link(`/aps/${encodeURIComponent(p.ap)}/wired/uplink`, p.peer) : (p.peer || null);
	if (!role && !peer) return h('span', { class: 'sub' }, '—');
	return [role ? h('span', { class: 'chip', title: role[1] }, role[0]) : null, role && peer ? ' ' : null, peer];
}

// portChart is a port's chart: in and out, its busiest minutes dotted where
// a point is of several, and the link's speed dashed.
function portChart(sw, r) {
	const pts = r.points;
	if (pts.length < 2) return h('p', { class: 'sub pad' }, 'A chart needs two minutes of it; one comes each minute.');
	const x = pts.map((p) => at(p.at));
	const into = token('accent'), out = token('accent-faint');
	const line = (name, key, colour, dash, width) => ({
		type: 'scatter', mode: 'lines', name, x, y: pts.map((p) => p[key] ?? null),
		line: { color: colour, width: width ?? 2, dash: dash ?? 'solid' }, hovertemplate: '%{y:,.1f} Mbit/s',
	});
	const several = pts.some((p) => p.minutes > 1);
	const drops = pts.reduce((n, p) => n + (p.tx_drops || 0), 0), errors = pts.reduce((n, p) => n + (p.errors || 0), 0);
	return [
		plot({
			key: `switch:${sw.address}:${r.port}`, span: r.hours, name: `switch-${sw.name}-${r.port}`, height: 240,
			label: `What ${sw.name}'s ${r.port} carried each way over the last ${r.hours} hours, against its link's speed`,
			traces: [
				line('in, to the switch', 'rx', into),
				several && line('in, busiest minute', 'rx_most', into, 'dot', 1),
				line('out, from the switch', 'tx', out),
				several && line('out, busiest minute', 'tx_most', out, 'dot', 1),
				{ ...line('link speed', 'speed', token('muted'), 'dash', 1), line: { color: token('muted'), width: 1, dash: 'dash', shape: 'hv' } },
			].filter(Boolean),
			layout: { yaxis: { rangemode: 'tozero', ticksuffix: ' Mbit/s', separatethousands: true } },
		}),
		h('div', { class: 'sub pad' }, `Over the last ${r.hours} hours: ${errors} errors, ${drops} frames discarded of what it was to send.`),
	];
}

// switchPanel is one switch: how it was read, and its ports.
function switchPanel(sw, hours, redraw) {
	const head = h('h2', null, h('span', { class: 'title' }, sw.name, sw.model ? h('span', { class: 'note' }, sw.model) : null),
		h('span', { class: 'note', title: sw.address }, sw.error ? '' : sw.at ? `read ${ago(sw.at)}` : 'not read yet'));
	if (sw.error) {
		return h('section', { class: 'panel' }, head,
			h('div', { class: 'error' }, `The manager cannot read this switch: ${sw.error}.`,
				sw.failing_since ? ` It first failed ${ago(sw.failing_since)}.` : '', ' Its ports are not watched until it can.'));
	}
	const every = view.all.has(sw.address);
	const shown = sw.ports.filter((p) => every || p.role || troubled(p));
	const rest = sw.ports.length - shown.length;
	const rows = [];
	for (const p of shown) {
		const key = `${sw.address}|${p.port}`;
		const open = view.open === key;
		rows.push(h('tr', { class: open ? 'picked' : null },
			h('td', null, h('button', { type: 'button', class: 'button small mono', 'aria-expanded': String(open), title: open ? 'Close its chart' : 'Its chart over the last day',
				onclick: () => { view.open = open ? null : key; redraw(); } }, p.port), p.description ? h('div', { class: 'sub' }, p.description) : null),
			h('td', null, who(p)),
			h('td', null, p.up ? h('span', { class: 'mono' }, rate(p.speed), p.full === false ? h('span', { class: 'warn' }, ' half duplex') : null) : h('span', { class: 'warn' }, 'no link')),
			h('td', null, share(p.rx, p.speed)), h('td', null, share(p.tx, p.speed)),
			h('td', null, share(p.rx_most, p.speed)), h('td', null, share(p.tx_most, p.speed)),
			h('td', null, count(p.errors, p.errors > 0)),
			h('td', { title: 'Frames it discarded of what it was to send: it was sent more than its link carries' }, count(p.tx_drops, p.tx_drops >= DROPS)),
			h('td', null, count(p.lost, p.lost > 0))));
		if (open) {
			const slot = h('td', { colspan: 10 }, h('p', { class: 'sub pad' }, 'Loading…'));
			rows.push(h('tr', null, slot));
			get(`/v1/switches/port?switch=${encodeURIComponent(sw.address)}&port=${encodeURIComponent(p.port)}&hours=${CHART_HOURS}`)
				.then((r) => slot.replaceChildren(...[portChart(sw, r)].flat()), (e) => slot.replaceChildren(h('div', { class: 'error' }, e.message)));
		}
	}
	const more = rest > 0 || every
		? h('p', { class: 'sub pad' },
			every ? 'Every port with a link is listed. ' : `${rest} other port${rest === 1 ? '' : 's'} with a link, and nothing wrong, ${rest === 1 ? 'is' : 'are'} not listed. `,
			h('button', { type: 'button', class: 'button small', onclick: () => { if (every) view.all.delete(sw.address); else view.all.add(sw.address); redraw(); } }, every ? 'Only those that matter' : 'List them'))
		: null;
	return h('section', { class: 'panel' }, head,
		shown.length
			? h('table', { class: 'list' },
				h('tr', null, ['Port', 'On it', 'Link', 'In now', 'Out now', 'Busiest in', 'Busiest out', 'Errors', 'Discards', 'Link lost'].map((c) => h('th', null, c))), rows)
			: h('p', { class: 'sub pad' }, hours === 1 ? 'No port of it matters to an AP here, and none has anything wrong, over the last hour.' : `No port of it matters to an AP here, and none has anything wrong, over the last ${hours} hours.`),
		more);
}

// switchesSection draws the Switches part of a folder's Wired tab: the
// switches read for the APs below id.
export async function switchesSection(ctx, id) {
	const box = h('div');
	let asked = 0;
	const draw = async () => {
		const mine = ++asked;
		const r = await get(`/v1/switches?under=${encodeURIComponent(id)}&hours=${view.hours}`).catch((e) => ({ e }));
		if (mine !== asked) return;
		const picker = spanPicker(view.hours, (v) => { view.hours = v; draw(); }, SPANS);
		const title = h('section', { class: 'panel' }, h('h2', { title: HOW }, h('span', { class: 'title' }, 'Switches', picker),
			h('span', { class: 'note' }, 'each port a minute at a time, as the manager reads the switches: those an AP is on, the way out and the links between switches first')));
		if (r.e) return box.replaceChildren(title, h('div', { class: 'error' }, r.e.message));
		box.replaceChildren(title, ...(r.switches.length
			? r.switches.map((sw) => switchPanel(sw, r.hours, draw))
			: [h('section', { class: 'panel' }, h('p', { class: 'sub pad' }, 'No switch is read for the APs here. Set them under Settings: System, Switches the manager reads (Arista, by eAPI, with a read-only account).'))]));
	};
	await draw();
	return box;
}
