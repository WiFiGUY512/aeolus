// The switches' ports, a minute at a time (0357): what the manager reads of
// each switch set for the APs here, its ports that matter to Wi-Fi first
// (where an AP is plugged in, the uplink, a link to another switch), each
// with what it carries against its link, its errors, what it discarded and
// how often it lost its link. A port opens its chart, drawn with Plotly
// (0294). Each switch is read with a login of the Library, picked here
// (0440).

import { h, link } from '../dom.js';
import { get, post } from '../api.js';
import { chart as plot, at, token, spanPicker, HOW } from '../chart.js';
import { ago, rate } from '../format.js';
import { flash, redrawNow } from '../refresh.js';
import { wayOf } from './logins.js';

// What the part shows: the hours its numbers are over, the port whose chart
// is open, and the switches whose every port is listed. Kept while the page
// is redrawn.
const view = { hours: 1, open: null, all: new Set() };

const SPANS = [[24, 'A day']];

// Where a site keeps its switches (0440): system.switches.addresses, read
// with its login, system.switches.login, set there or above; and those
// picked a login of their own, system.switches.by.<login>.
const ADDRS = 'system.switches.addresses';
const LOGIN = 'system.switches.login';
const BY = 'system.switches.by.';

// own is what a site sets of its own switches: their addresses, its login,
// and those of each login picked for switches of their own.
function own(fields, id) {
	const mine = (p) => fields[p]?.from === id;
	const by = {};
	for (const [p, r] of Object.entries(fields)) if (p.startsWith(BY) && r.from === id) by[p.slice(BY.length)] = [...(r.value || [])];
	return { addrs: mine(ADDRS) ? [...(fields[ADDRS].value || [])] : [], login: mine(LOGIN) ? fields[LOGIN].value : '', by };
}

// saveSwitches sets at site id what changes from was to now, each as own
// says them, as one change: what is new set, what is no more let go.
async function saveSwitches(id, was, now) {
	const values = {}, paths = [];
	const put = (p, a, b, empty) => {
		if (JSON.stringify(a) === JSON.stringify(b)) return;
		if (empty(b)) paths.push(p);
		else values[p] = b;
	};
	put(ADDRS, was.addrs, now.addrs, (x) => !x.length);
	put(LOGIN, was.login, now.login, (x) => !x);
	for (const k of new Set([...Object.keys(was.by), ...Object.keys(now.by)])) put(BY + k, was.by[k] || [], now.by[k] || [], (x) => !x.length);
	const ops = [];
	if (Object.keys(values).length) ops.push({ kind: 'set', tree: 'locations', node: id, values });
	if (paths.length) ops.push({ kind: 'unset', tree: 'locations', node: id, paths });
	if (!ops.length) return null;
	return post('/v1/changes', { op: ops.length === 1 ? ops[0] : { kind: 'batch', ops } });
}

// siteLogin is the login a site's switches are read with, and where it is
// set: '' and null where none is.
function siteLogin(fields) {
	const r = fields[LOGIN];
	return r?.value ? [r.value, r.from] : ['', null];
}
// The hours a port's chart is over.
const CHART_HOURS = 24;

// A port's part in the APs' way out, in a word, and the whole of it on hover.
const ROLE = {
	ap: ['AP', 'An AP is plugged in here'],
	gateway: ['Uplink', "The switch's uplink: its default route leaves by this port, so everything bound for the internet crosses it"],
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

// switchPanel is one switch: how it was read, with which login, and its
// ports. login, where the caller may pick them, opens the switches' picker;
// pick, where the switch is named at this site, is its login's pulldown.
function switchPanel(sw, hours, redraw, login, logins, pick) {
	const k = logins.get(sw.login);
	const control = pick && pick(sw);
	// One named above is changed where it is named.
	const above = pick && !control && sw.node
		? [', named at ', link(`/sites/${encodeURIComponent(sw.node)}/wired/switches`, pick.site(sw.node))] : '';
	const with_ = sw.login
		? ['with ', link('/library', k ? k.name : sw.login), ` (${sw.login_for === 'switch' ? 'its own' : "the site's"}`, above, ')']
		: [h('span', { title: "Its site's own user and password, moved to a login of the Library when the manager next starts" }, "with its site's own login")];
	const head = h('h2', { class: 'withcontrols' }, h('span', { class: 'title' }, sw.name, sw.model ? h('span', { class: 'note' }, sw.model) : null),
		h('span', { class: 'note', title: sw.address }, sw.error ? '' : sw.at ? `read ${ago(sw.at)}` : 'not read yet', control ? '' : [' ', with_]),
		control && h('span', { class: 'controls' }, control));
	if (sw.error) {
		return h('section', { class: 'panel' }, head,
			h('div', { class: 'error' }, 'The manager cannot read this switch, ', with_, `: ${sw.error}.`,
				sw.last_read ? ` It was last read ${ago(sw.last_read)}.` : ' It has not been read in the last week.', ' Its ports are not watched until it can.',
				login && [' ', h('button', { type: 'button', class: 'button small', onclick: login }, 'Pick another login…')]));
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

// loginOptions are a pulldown's logins, each by its name and how it reads,
// after first, the choice of none of them.
const loginOptions = (logins, first, picked) => [h('option', { value: '' }, first),
	...[...logins.values()].map((k) => h('option', { value: k.id, selected: k.id === picked }, `${k.name}: ${wayOf(k)}`))];

// picker is the form that names the switches read for the APs below a
// site (0440): the login they are read with, site-wide; and its switches,
// each with the site's login or one of its own. Add switch adds one.
function picker(ctx, id, fields, logins, close) {
	const was = own(fields, id);
	const [above, from] = siteLogin(fields);
	const name = (l) => logins.get(l)?.name || l;
	const site = h('select', { 'aria-label': "The site's login" },
		loginOptions(logins, from && from !== id ? `As above: ${name(above)}, from ${ctx.name('locations', from)}` : 'None picked', was.login));
	const rows = h('tbody');
	const add = (addr, l) => {
		const address = h('input', { type: 'text', value: addr, placeholder: 'switch.example.com or 192.0.2.10', 'aria-label': 'The switch', maxlength: 253 });
		const pick = h('select', { 'aria-label': 'Its login' }, loginOptions(logins, "The site's login", l));
		const row = h('tr', null, h('td', null, address), h('td', null, pick),
			h('td', null, h('button', { type: 'button', class: 'button small', title: 'Read this switch no more', onclick: () => row.remove() }, 'Remove')));
		rows.append(row);
		return address;
	};
	for (const a of was.addrs) add(a, '');
	for (const [l, addrs] of Object.entries(was.by)) for (const a of addrs) add(a, l);
	// What is set above and read here too, which is changed where it is set.
	const inherited = Object.entries(fields).filter(([p, r]) => (p === ADDRS || p.startsWith(BY)) && r.from && r.from !== id);
	const msg = h('div', { class: 'error' });
	const save = h('button', { type: 'submit', class: 'button primary' }, 'Save');
	const form = h('form', { class: 'fieldform', onsubmit: async (e) => {
		e.preventDefault();
		const now = { addrs: [], login: site.value, by: {} };
		for (const tr of rows.children) {
			const a = tr.querySelector('input').value.trim();
			const l = tr.querySelector('select').value;
			const list = l ? (now.by[l] ||= []) : now.addrs;
			if (a && !list.includes(a)) list.push(a);
		}
		if (now.addrs.length && !now.login && !above) {
			msg.textContent = "Pick the site's login, or a login of its own for each switch.";
			return;
		}
		save.disabled = true;
		msg.textContent = '';
		try {
			const res = await saveSwitches(id, was, now);
			if (res) flash(`Saved as change #${res.change.seq}. The switches are read as picked from the next minute.`);
			close();
			redrawNow();
		} catch (err) {
			msg.textContent = err.message;
			save.disabled = false;
		}
	} },
	h('div', { class: 'fields' }, h('label', { class: 'field' },
		h('span', { class: 'label', title: 'The login every switch here is read with, unless it has one of its own. Set at the Org, it is every site\'s.' }, "Site's login"), site)),
	h('table', { class: 'picks' }, h('thead', null, h('tr', null,
		h('th', { title: "The switch's name or address, with :port where it does not answer on its usual one" }, 'Switch'),
		h('th', { title: "How the manager signs in to it: the site's login, or one of the Library's of its own" }, 'Login'), h('th'))), rows),
	inherited.length > 0 && h('p', { class: 'sub' }, 'Also read here, named above: ',
		inherited.map(([p, r], i) => [i > 0 && '; ', (r.value || []).join(', '), ' at ', link(`/sites/${encodeURIComponent(r.from)}/wired/switches`, ctx.name('locations', r.from)),
			p.startsWith(BY) ? ` with ${name(p.slice(BY.length))}` : ''])),
	h('div', { class: 'actions' },
		h('button', { type: 'button', class: 'button small', onclick: () => add('', '').focus() }, 'Add switch'), save,
		h('button', { type: 'button', class: 'button', onclick: close }, 'Cancel'),
		h('span', { class: 'sub' }, 'Logins are made in the ', link('/library', 'Library'), '.')),
	msg);
	return form;
}

// switchPick is a switch's login pulldown on its own panel, for one who may
// pick it: its site's login, or one of its own, saved as soon as it is
// picked. Only where the switch is named at site id; one named above says
// where, which is where it is changed.
function switchPick(ctx, id, fields, logins) {
	const was = own(fields, id);
	const [above] = siteLogin(fields);
	const siteName = logins.get(above)?.name;
	const pick = (sw) => {
		if (sw.node !== id) return null;
		const cur = sw.login_for === 'switch' ? sw.login : '';
		const sel = h('select', { 'aria-label': `The login ${sw.name} is read with`, title: 'The login this switch is read with: the site\'s, or one of its own' },
			loginOptions(logins, siteName ? `Site's login: ${siteName}` : "Site's login: none picked", cur));
		sel.addEventListener('change', async () => {
			const now = { addrs: was.addrs.filter((a) => a !== sw.address), login: was.login, by: {} };
			for (const [l, addrs] of Object.entries(was.by)) now.by[l] = addrs.filter((a) => a !== sw.address);
			if (sel.value) (now.by[sel.value] ||= []).push(sw.address);
			else now.addrs.push(sw.address);
			sel.disabled = true;
			try {
				const res = await saveSwitches(id, was, now);
				if (res) flash(`Saved as change #${res.change.seq}. ${sw.name} is read with ${sel.value ? logins.get(sel.value)?.name : "the site's login"} from the next minute.`);
			} catch (err) {
				flash(err.message);
			}
			redrawNow();
		});
		return h('label', { class: 'loginpick' }, h('span', { class: 'sub' }, 'Login'), ' ', sel);
	};
	// A switch named above is changed where it is named.
	pick.site = (node) => ctx.name('locations', node);
	return pick;
}

// switchesSection draws the Switches part of a site's Wired tab: the
// switches read for the APs below id, the site on page, each with its
// login. An admin at the Org picks them, the site's login and each one's
// own, here (0440).
export async function switchesSection(ctx, id, page, edit) {
	const box = h('div');
	const form = h('div', { class: 'edit flush' });
	const fields = page?.fields || {};
	const lib = await get('/v1/library').catch(() => ({}));
	const logins = new Map((lib.switch_logins || []).map((k) => [k.id, k]));
	const canPick = edit && lib.switch_logins_edit;
	const close = () => form.replaceChildren();
	const login = canPick && (() => {
		if (form.firstChild) return;
		form.replaceChildren(logins.size
			? picker(ctx, id, fields, logins, close)
			: h('p', { class: 'sub pad' }, 'No switch login yet: make one in the ', link('/library', 'Library'), ' first, then pick it here for the site, or for a switch.'));
	});
	const pick = canPick && logins.size > 0 ? switchPick(ctx, id, fields, logins) : null;
	let asked = 0;
	const draw = async () => {
		const mine = ++asked;
		const r = await get(`/v1/switches?under=${encodeURIComponent(id)}&hours=${view.hours}`).catch((e) => ({ e }));
		if (mine !== asked) return;
		const span = spanPicker(view.hours, (v) => { view.hours = v; draw(); }, SPANS);
		const title = h('section', { class: 'panel' }, h('h2', { class: 'withcontrols', title: HOW }, h('span', { class: 'title' }, 'Switches', span),
			h('span', { class: 'note' }, 'each port a minute at a time, as the manager reads the switches: those an AP is on, the uplinks and the links between switches first'),
			login && h('span', { class: 'controls' }, h('button', { type: 'button', class: 'button small', title: "Which switches are read for the APs here, the site's login, and a login of its own for any of them", onclick: login }, 'Switches…'))),
			form);
		if (r.e) return box.replaceChildren(title, h('div', { class: 'error' }, r.e.message));
		box.replaceChildren(title, ...(r.switches.length
			? r.switches.map((sw) => switchPanel(sw, r.hours, draw, login, logins, pick))
			: [h('section', { class: 'panel' }, h('p', { class: 'sub pad' }, login
				? "No switch is read for the APs here. Add them with Switches… above, with the site's login from the Library."
				: 'No switch is read for the APs here. An admin at the Org names them here, with a login from the Library.'))]));
	};
	await draw();
	return box;
}
