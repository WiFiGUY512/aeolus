// The R4 Overview (0448): a site's or the Org's Overview laid out as the R4
// design has it, at the classic one's density, while the R4 look is on
// (look.js; the default since 0449). Its order is that of what is decided first: where one is and
// over what time; the service now, in four cards and a quieter row under
// them; what needs a decision, beside what went on over the time; and the
// APs, a sortable row each. The Org reads a summary including airtime
// (0451). Smaller folders can read an hour of minutes directly.
//
// What is not known is said so, and apart from nought: an AP that could not
// be read, one whose reports stopped, a read that failed, and a count that
// is truly none each read differently. What is as it should be is said
// quietly; only what is not is coloured. Every small chart is of a series
// measured: none stands for nothing.

import { h, link, icon } from '../dom.js';
import { get, shared } from '../api.js';
import { apStatus, gate, pageBand, noAPsYet } from '../layout.js';
import { bandName, size, ago, plural, clockTime, dateTime } from '../format.js';
import { called } from '../names.js';
import { configs, radiosOf, upFor } from './sections.js';
import { trafficPlot, clientsPlot } from './usage.js';
import { onNow, unheard } from './onnow.js';
import { CAUSES } from './clienthealth.js';
import { failedIn } from './connections.js';
import { DOWN, WEAK, cell, roamed, assured, orgOverview, overviewNotice } from './overview.js';
import { SPANS, spanName, spanPicker, spanOf, keepSpan, spark, HOW } from '../chart.js';
import { redrawNow } from '../refresh.js';

const BANDS = ['2g', '5g', '6g'];

// A radio's last minute speaks for it now while it is at most this old, in
// ms: an AP says each minute at its end, so one older than five has stopped
// saying.
const FRESH = 5 * 60e3;

// A channel at least this busy, in percent, is said in the colour of a
// warning: the flight recorder's mark for a channel too busy (0207), the
// one threshold Aeolus has for it. Below it, how busy is only a number.
const BUSY = 95;

// The most AP rows drawn before "Show all": a large Org's page stays quick.
const ROWS = 60;

// What was chosen on the page, kept over its redraws: the activity shown,
// the AP table's order, and the Orgs and sites whose every AP is shown.
let view = 'traffic';
let order = { key: 'status', up: true };
const everyRow = new Set();

// overview4Tab is the R4 Overview of the Locations folder or Org id. A
// folder with no AP below it says so, and no more.
export async function overview4Tab(ctx, id, page, fleet) {
	const below = page.hardware?.aps || [];
	if (!below.length) return [noAPsYet(ctx)];
	const ids = new Set(below.map((a) => a.id));
	const aps = (fleet?.aps || []).filter((a) => ids.has(a.id));
	const under = encodeURIComponent(id);
	const band = pageBand();
	const hours = spanOf('overview', SPANS[0][0]);
	const isOrg = page.node?.kind === 'org';
	const airRead = !isOrg && band && below.length <= AIR_MOST;
	const [data, al, use, assurance, noise, roams, health, mins] = await Promise.all([
		isOrg ? orgOverview(id, band, hours, order) : configs(below),
		get(`/v1/alerts?under=${under}`).catch(() => null),
		shared(`/v1/usage?under=${under}&hours=${hours}`).catch(() => null),
		get(`/v1/assurance?under=${under}&brief=1`).catch(() => null),
		isOrg ? null : get(`/v1/noise?under=${under}`).catch(() => null),
		get(`/v1/roaming?under=${under}&hours=24`).catch(() => null),
		get(`/v1/clients/health?under=${under}`).catch(() => null),
		// How busy each radio on the page's band was, a minute a point.
		airRead ? get(`/v1/minutes?under=${under}&band=${band}&hours=1`).catch(() => null) : null]);
	const base = `#/sites/${under}`;
	const org = isOrg ? data : null;
	const rows = isOrg ? [] : data;
	const alerts = al?.alerts || [];
	const resting = new Set(alerts.filter((a) => a.maintenance && !a.maintenance_ended).map((a) => a.ap));
	const st = aps.map((a) => ({ a, s: apStatus(a) }));
	const clients = onNow(rows).map(({ c, ap }) => ({ ...c, ap }));
	const air = org ? summaryAir(org.air) : band && !airRead ? { skipped: below.length, by: new Map() } : airtime(mins, band);
	// The row under the cards: what the current Overview's strip says
	// besides, each where there is something to say. The clients a fault
	// touches are what needs attention's, a line a fault.
	const more = [assured(assurance, base), roamed(roams, base), busiest(use, hours)].filter(Boolean);

	// The grid is laid out by the width it is given, not the window's: the
	// tree beside it takes more or less of the window.
	return [h('div', { class: 'r4wrap' }, org?.warning && overviewNotice(org), h('div', { class: 'r4' },
		contextLine(band, hours),
		h('section', { class: 'r4cards', 'aria-label': 'Service now' },
			apsCard(st, resting, base, org),
			clientsCard(clients, rows, use, hours, base, org),
			joinsCard(use, hours, ctx, id),
			airCard(air, band, mins, base)),
		more.length > 0 && h('section', { class: 'r4row', 'aria-label': 'More about the service' }, more),
		attentionPanel(al, alerts, clients, health, base, org),
		activityPanel(use, id, hours, ctx),
		apTable(id, rows, st, resting, noise, air, band, base, org)))];
}

// contextLine says what the band picker above governs here, and over what
// time the page's history is: one choice for the page (R4: one time
// selector). The way back to the classic look is in the account menu
// (0449).
function contextLine(band, hours) {
	return h('div', { class: 'r4context' },
		h('span', { class: 'r4scope' },
			band ? [h('b', null, bandName(band)), ' for airtime and the AP table\'s radio columns; clients on every band']
				: 'No radio here reports a band yet'),
		h('span', { class: 'r4span' }, h('span', { class: 'sub' }, 'History over'),
			spanPicker(hours, (t) => { keepSpan('overview', t); redrawNow(); })));
}

// card is one of the four: an icon and a label; the figure, with what it
// is of beside it; a line under it; and a small chart at the right, where
// a series measured stands behind it. tone colours the figure only where
// it is not as it should be. open is a link, or a function a click calls.
function card({ ico, label, fig, of, sub, tone, graphic, open, title }) {
	const body = [
		h('div', { class: 'khead' }, icon(ico), h('span', null, label)),
		h('div', { class: 'kmain' },
			h('span', { class: `kfig ${tone || ''}` }, fig), of && h('span', { class: 'kof' }, of),
			graphic && h('span', { class: 'kgraphic' }, graphic)),
		h('div', { class: 'ksub', title: sub }, sub),
	];
	if (typeof open === 'function') return h('button', { type: 'button', class: 'kcard', title, onclick: open }, body);
	return open ? h('a', { class: 'kcard', href: open, title }, body) : h('div', { class: 'kcard', title }, body);
}

// apsCard is the APs here: how many are up of all of them, then what of
// them is not as it should be, each said apart; and those in sync, which
// only an AP up and its own report of the version it runs shows: one not
// heard from, or held, is not counted in sync on what it said before. A
// bar of them by state is drawn only where not all are up and in sync.
function apsCard(st, resting, base, org) {
	const n = org?.coverage?.total ?? st.length;
	const down = st.filter((x) => DOWN.has(x.s.label));
	const maint = org?.counts?.maintenance ?? down.filter((x) => resting.has(x.a.id)).length;
	const upCount = org?.counts?.up ?? n - down.length;
	const off = n - upCount - maint;
	const up = st.filter((x) => !DOWN.has(x.s.label));
	const held = org?.counts?.held ?? up.filter((x) => x.a.config === 'held').length;
	const inSync = org?.counts?.sync ?? up.filter((x) => x.a.config !== 'held' && x.a.in_sync === true).length;
	const other = upCount - held - inSync;
	const parts = [off && `${off} offline`, maint && `${maint} in maintenance`, held && `${held} held`,
		other && `${other} ${org ? 'sync unconfirmed' : 'not in sync'}`].filter(Boolean);
	const sub = inSync === n ? `All ${n} in sync` : [...parts, `${inSync} in sync`].join(' · ');
	const graphic = inSync < n ? stateBar([[inSync, 'ok'], [held + other, 'warn'], [maint, 'idle'], [off, 'bad']], n) : null;
	return card({ ico: 'ap', label: 'Access points', fig: String(upCount), of: `/ ${n} up`, sub, tone: off ? 'bad' : '', graphic, open: `${base}/aps`,
		title: 'Up is heard from lately. In sync is an AP that says it runs the config it should: being up is not being in sync.' });
}

// stateBar is a bar of n things by state ([[count, class]]), each part as
// wide as its share.
function stateBar(parts, n) {
	return h('span', { class: 'statebar', role: 'img', 'aria-label': parts.filter(([c]) => c > 0).map(([c, k]) => `${c} ${k}`).join(', ') },
		parts.filter(([c]) => c > 0).map(([c, k]) => h('span', { class: k, style: { 'flex-grow': String(c) } })),
		h('span', { class: 'sr' }, `of ${n}`));
}

// clientsCard is the clients on now, each once (onNow), by band; where an
// AP could not be read, or its reports stopped, the count is of those
// that could be and says so; where none could be, it is not known. The
// small chart is the most at once over the page's time, a point a bucket:
// what was, beside what is.
function clientsCard(clients, rows, use, hours, base, org) {
	const failed = rows.filter((r) => r.err).length;
	const quiet = unheard(rows).length;
	const byBand = BANDS.map((b) => [b, clients.filter((c) => c.band === b).length]).filter(([, n]) => n);
	const open = `${base}/clients`;
	if (org ? org.clients == null || org.clients === '—' : failed === rows.length) return card({ ico: 'users', label: 'Clients now', fig: '—', sub: org?.note || 'Not known: no AP here could be read', open });
	const said = [byBand.map(([b, n]) => `${bandName(b)} ${n}`).join(' · ') || 'none on now',
		failed && `seen on ${rows.length - failed} of ${rows.length} APs`, quiet && `${plural(quiet, 'AP')} not reporting`].filter(Boolean).join(' · ');
	const peaks = use?.buckets?.map((b) => (b.clients ? b.clients : null)) || [];
	const graphic = use && spark({ values: peaks, label: `The most clients at once, a point a ${bucketName(use.bucket)}, over ${spanName(hours)}: at most ${use.peak ?? 0}. Not the clients on now.` });
	return card({ ico: 'users', label: 'Clients now', fig: org?.clients ?? String(clients.length), of: failed ? 'seen' : '', sub: org?.note || said, open, graphic,
		title: 'Each client once, on the AP it was last active on, from the APs\' last reports. The small chart is the most at once over the page\'s time, not the clients on now.' });
}

// bucketName names a bucket of b seconds.
const bucketName = (b) => (b === 1800 ? 'half-hour' : b === 3600 ? 'hour' : b % 86400 === 0 ? `${b / 86400 === 1 ? 'day' : `${b / 86400} days`}` : b % 3600 === 0 ? `${b / 3600} hours` : `${b / 60} minutes`);

// joinsCard is the attempts to come online that failed over the page's
// time, and by how many clients: a rate of success wants every attempt
// counted, which the manager does not do yet, so none is given. A click
// lists them, how far each got and why it stopped (0409).
function joinsCard(use, hours, ctx, id) {
	if (!use) return card({ ico: 'join', label: 'Failed joins', fig: '—', sub: 'Not known: the join records could not be read' });
	const failed = use.failed || 0;
	const span = spanName(hours);
	const since = use.recorded_from && new Date(use.recorded_from) > new Date(use.from) ? ` (kept since ${dateTime(use.recorded_from)})` : '';
	const graphic = spark({ values: use.buckets.map((b) => b.failed || 0), kind: 'bars', cls: 'bad', label: `Failed joins a ${bucketName(use.bucket)}, over ${span}` });
	return card({ ico: 'join', label: 'Failed joins', fig: String(failed), of: failed ? `by ${plural(use.failed_clients || 0, 'client')}` : '',
		sub: failed ? `over ${span}${since}` : `none failed over ${span}${since}`, tone: failed ? 'warn' : 'quiet', graphic,
		open: failed ? () => failedIn(ctx, { under: id, from: use.from, to: use.to, count: failed }) : null,
		title: failed ? 'Open the list: where each attempt stopped, and why' : 'No attempt to come online failed over this time' });
}

// AIR_MOST is the most APs the page reads its radios' minutes for. An hour
// of a band's minutes is about 15 kB an AP (0448: 11.7 MB for 803 APs, more
// than the rest of the page), so 60, the table's page of rows, keeps it
// under a megabyte. Beyond it airtime is a site's, or Radios' to read.
const AIR_MOST = 60;

// airtime is how busy each radio on the band was, from the minutes: by
// AP and radio, its last minute where it is fresh, with its hour; and the
// busiest of those, and the middle one.
function airtime(mins, band) {
	if (!band) return null;
	if (!mins) return { failed: true, by: new Map() };
	const by = new Map();
	const now = Date.now();
	for (const r of mins.radios || []) {
		if (r.band !== band) continue;
		const last = [...r.minutes].reverse().find((m) => m.busy != null);
		const at = last ? new Date(last.at).getTime() + 60e3 : null;
		by.set(`${r.ap}/${r.radio}`, { r, last, at, fresh: at != null && now - at <= FRESH });
	}
	const fresh = [...by.values()].filter((x) => x.fresh).sort((a, b) => b.last.busy - a.last.busy);
	const middle = fresh.length ? fresh[Math.floor(fresh.length / 2)].last.busy : null;
	return { by, fresh: fresh.length, busiest: fresh[0] || null, middle, radios: by.size };
}

function summaryAir(a) {
	if (!a) return { failed: true };
	const busiest = a.busiest && { last: a.busiest, at: new Date(a.busiest.at).getTime(), r: a };
	return { ...a, busiest };
}

// airCard is the busiest radio on the page's band now: how busy its channel
// was over its last minute, which radio, and the middle of them all; and
// its last hour beside it.
function airCard(air, band, mins, base) {
	const open = `${base}/radios/load`;
	const label = band ? `Airtime · ${bandName(band)}` : 'Airtime';
	if (!band) return card({ ico: 'pulse', label, fig: '—', sub: 'No radio here reports a band yet', open });
	if (air.skipped) return card({ ico: 'pulse', label, fig: '—', sub: `Not read for ${air.skipped} APs at once: open a site, or Radios`, open,
		title: `The radios' minutes are read where the page covers ${AIR_MOST} APs or fewer: for more, the read would outweigh the rest of the page. A site's Overview, or Radios › Load here, reads them.` });
	if (air.failed) return card({ ico: 'pulse', label, fig: '—', sub: 'Not known: the radios\' minutes could not be read', open });
	if (!air.radios) return card({ ico: 'pulse', label, fig: '—', sub: `No ${bandName(band)} radio here has said a minute yet`, open });
	const b = air.busiest;
	if (!b) return card({ ico: 'pulse', label, fig: '—', sub: `Not measured in the last ${FRESH / 60e3} minutes`, open });
	const busy = Math.round(b.last.busy);
	const ch = b.last.channel ? `ch ${b.last.channel}` : null;
	const sub = [`${b.r.ap_name}${ch ? `, ${ch}` : ''}`, air.fresh > 1 && `middle ${Math.round(air.middle)}% of ${air.fresh}`].filter(Boolean).join(' · ');
	return card({ ico: 'pulse', label, fig: `${busy}%`, of: 'busiest', sub, tone: busy >= BUSY ? 'warn' : '', open,
		graphic: spark({ values: lastHour(b.r.minutes), most: 100, label: `${b.r.ap_name}'s channel, the last hour, a minute a point: at its busiest ${Math.round(Math.max(...b.r.minutes.map((m) => m.busy ?? 0)))}%` }),
		title: `How busy the channel of the busiest ${bandName(band)} radio was over its last minute, said ${ago(new Date(b.at))}: its own sending and receiving, and others'. ${mins?.radios?.length ?? air.radios} radios read.` });
}

// lastHour is a radio's minutes as sixty values, the last hour's, a
// minute it did not say null.
function lastHour(minutes) {
	const end = Math.floor(Date.now() / 60e3), out = new Array(60).fill(null);
	for (const m of minutes) {
		const i = 59 - (end - 1 - Math.floor(new Date(m.at).getTime() / 60e3));
		if (i >= 0 && i < 60 && m.busy != null) out[i] = m.busy;
	}
	return out;
}

// busiest is the cell of the client that moved the most over the page's
// time, not counting the APs' own test clients (0110).
function busiest(use, hours) {
	const top = (use?.clients || []).find((c) => !c.tester);
	if (!top) return null;
	return cell(`Moved the most, ${spanName(hours)}`, called(top.mac, top.host) || top.mac, `${size(top.down)} down · ${size(top.up)} up`, '', `#/clients/${top.mac}`);
}

// SEV ranks what needs attention, the most urgent first, and says how:
// an alert by its severity, and the clients a fault touches by the chip
// their fault wears (0368).
const SEV = { critical: [0, 'bad', 'stop'], warning: [1, 'warn', 'alert'], 'clients-bad': [1, 'bad', 'users'], 'clients-warn': [2, 'warn', 'users'],
	weak: [2, 'warn', 'signal'], info: [3, 'idle', 'alert'] };

// attentionPanel is what needs a decision here: the alerts, those alike on
// several APs as one, the most urgent first; and the clients a fault
// touches, as client health judges them (0368), a line a fault; from a
// manager that does not judge them, the clients on now whose signal is
// weak, as one. The two that matter most are shown, and the way to all of
// them; those in hand or in maintenance are counted under them.
function attentionPanel(al, alerts, clients, health, base, org) {
	const all = `${base}/health/alerts`;
	const head = (n) => h('h2', null, h('span', { class: 'title' }, 'Needs attention', n > 0 && h('span', { class: 'r4count' }, String(n))),
		h('a', { class: 'note', href: all }, 'Health', icon('right')));
	if (!al) return h('section', { class: 'panel r4attention' }, head(0), h('p', { class: 'sub pad' }, 'Not known: the alerts could not be read.'));
	const live = alerts.filter((a) => !a.maintenance && !a.acknowledged);
	const groups = new Map();
	for (const a of live) {
		const k = `${a.severity}|${a.kind}|${a.short || a.message}`;
		const g = groups.get(k) || { sev: a.severity, short: a.short || a.message, message: a.message, aps: [], since: null, last: null, one: a };
		g.aps.push({ id: a.ap, name: a.name });
		const s = a.since && new Date(a.since), l = a.last && new Date(a.last);
		if (s && (!g.since || s < g.since)) g.since = s;
		if (l && (!g.last || l > g.last)) g.last = l;
		groups.set(k, g);
	}
	const weak = health ? [] : clients.filter((c) => c.signal != null && c.signal <= WEAK);
	const items = [...groups.values()];
	for (const c of health?.causes || []) {
		const [said, chip, means] = CAUSES[c.cause] || [c.cause, 'warn', ''];
		if (c.clients) items.push({ sev: chip === 'bad' ? 'clients-bad' : 'clients-warn', short: `${plural(c.clients, 'client')}: ${said.toLowerCase()}`,
			scope: `of ${health.clients} seen, over 2 h`, message: means, href: `${base}/clients/health`, aps: [] });
	}
	const weakCount = health ? 0 : org?.counts?.weak ?? weak.length;
	if (weakCount) {
		const by = BANDS.map((b) => [b, org ? org.counts.weakBand[b] : weak.filter((c) => c.band === b).length]).filter(([, n]) => n);
		items.push({ sev: 'weak', short: `${org?.partial ? 'At least ' : ''}${plural(weakCount, 'client')} with a weak signal`, scope: by.map(([b, n]) => `${bandName(b)} ${n}`).join(' · '),
			message: `On now, heard at ${WEAK} dBm or weaker: they may lose the AP, or get little from it.`, href: `${base}/clients/wifi`, aps: [] });
	}
	items.sort((x, y) => SEV[x.sev][0] - SEV[y.sev][0] || y.aps.length - x.aps.length || (x.since || 0) - (y.since || 0));
	const shown = items.slice(0, 2);
	const kept = [al.counts?.acknowledged && `${al.counts.acknowledged} acknowledged`, al.counts?.maintenance && `${al.counts.maintenance} in maintenance`].filter(Boolean);
	// The rest, each kind where it is listed in full: the alerts on Health,
	// the clients with a fault on client health, counted as it counts them.
	const more = items.length > shown.length;
	const faults = items.filter((i) => i.sev.startsWith('clients')).length;
	const foot = (more || kept.length > 0) ? h('div', { class: 'r4foot' },
		more && live.length > 0 && h('a', { href: all }, `All ${plural(live.length, 'alert')}`, icon('right')),
		more && faults > 0 && h('a', { href: `${base}/clients/health` }, `${plural(health.affected ?? faults, 'client')} with a fault`, icon('right')),
		kept.length > 0 && h('a', { class: 'sub', href: all }, kept.join(' · '))) : null;
	if (!items.length && !health && (org?.warning || org?.partial)) return h('section', { class: 'panel r4attention' }, head(0),
		h('p', { class: 'sub pad' }, 'No active alert. Client coverage is incomplete.'), foot);
	if (!items.length) return h('section', { class: 'panel r4attention quiet' }, head(0),
		h('div', { class: 'r4calm' }, icon('check'), h('span', null, 'Nothing needs attention', h('span', { class: 'sub' }, health ? ': no alert, and no client with a fault' : ': no alert, and no client on now with a weak signal'))), foot);
	return h('section', { class: 'panel r4attention' }, head(items.length),
		h('ul', { class: 'r4issues' }, shown.map((g) => issue(g, all))), foot);
}

// issue is one row of what needs attention: what is wrong, where, and for
// how long; the alert in full a click down where it is one AP's.
function issue(g, all) {
	const [, tone, ico] = SEV[g.sev];
	const where = g.scope || (g.aps.length === 1 ? g.aps[0].name : `${g.aps.length} APs: ${g.aps.slice(0, 3).map((a) => a.name).join(', ')}${g.aps.length > 3 ? '…' : ''}`);
	const age = g.last ? `last ${ago(g.last)}` : g.since ? `began ${ago(g.since)}` : null;
	const href = g.href || (g.aps.length === 1 ? `#/aps/${encodeURIComponent(g.aps[0].id)}/health` : all);
	return h('li', { class: tone },
		h('span', { class: 'r4ico' }, icon(ico)),
		h('div', { class: 'r4what' },
			h('a', { href, title: g.message }, g.short.charAt(0).toUpperCase() + g.short.slice(1)),
			h('div', { class: 'sub' }, [where, age].filter(Boolean).join(' · '))));
}

// activityPanel is what went on over the page's time, one chart at a
// time: the traffic, down and up, or the clients a band and the joins that
// failed; each with its totals in words, and its numbers as a table a
// click down. Busiest clients and APs are under the traffic.
function activityPanel(use, id, hours, ctx) {
	const pick = (v) => { view = v; redrawNow(); };
	const tabs = h('span', { class: 'segmented', role: 'group', 'aria-label': 'Activity shown' },
		[['traffic', 'Traffic'], ['clients', 'Clients']].map(([v, name]) => h('button', { type: 'button', class: v === view ? 'on' : null, 'aria-pressed': String(v === view), onclick: () => pick(v) }, name)));
	const head = h('h2', { title: `From the APs' reports, over ${spanName(hours)}. ${HOW}` }, h('span', { class: 'title' }, 'Activity', h('span', { class: 'note' }, spanName(hours))), tabs);
	if (!use) return h('section', { class: 'panel r4activity' }, head, h('p', { class: 'sub pad' }, 'Not known: the usage could not be read.'));
	const key = view === 'traffic'
		? [h('span', { class: 'kdot down' }), `Down ${size(use.down)}`, h('span', { class: 'kdot up' }), `Up ${size(use.up)}`]
		: [`At most ${plural(use.peak, 'client')} at once`, h('span', { class: 'kdot bad' }), `${plural(use.failed || 0, 'join')} failed`];
	const plot = view === 'traffic' ? trafficPlot(use, id, hours, 210, 'up', false) : clientsPlot(use, id, hours, ctx, 230);
	return h('section', { class: 'panel r4activity' }, head,
		h('div', { class: 'r4key sub' }, key),
		plot,
		dataTable(use, hours),
		view === 'traffic' && topTables(use));
}

// dataTable is the chart's numbers as a table, a click down: a row a
// bucket; a bucket no AP reported in is said so, not nought.
function dataTable(use, hours) {
	const traffic = view === 'traffic';
	const heads = traffic ? ['From', 'Down', 'Up'] : ['From', ...BANDS.filter((b) => use.buckets.some((x) => x.bands?.[b] != null)).map(bandName), 'Most at once', 'Failed'];
	const bands = BANDS.filter((b) => use.buckets.some((x) => x.bands?.[b] != null));
	const when = (t) => (hours > 48 ? dateTime(t) : clockTime(t));
	const rows = use.buckets.map((b) => {
		const none = traffic ? b.down == null && b.up == null : b.clients == null && !b.bands;
		return h('tr', null, h('td', null, when(b.at)),
			traffic ? [h('td', { class: 'num' }, none ? '—' : size(b.down)), h('td', { class: 'num' }, none ? '—' : size(b.up))]
				: [...bands.map((k) => h('td', { class: 'num' }, b.bands?.[k] ?? '—')), h('td', { class: 'num' }, b.clients ?? '—'), h('td', { class: 'num' }, String(b.failed || 0))]);
	});
	return h('details', { class: 'fold r4data' }, h('summary', null, `As a table, a row a ${bucketName(use.bucket)}`),
		h('div', { class: 'r4scroll' }, h('table', { class: 'list' }, h('tr', null, heads.map((t, i) => h('th', { class: i ? 'num' : null }, t))), rows)));
}

// topTables is the clients and the APs that moved the most over the time.
function topTables(use) {
	const top = (use.clients || []).slice(0, 5);
	const aps = (use.aps || []).slice(0, 5);
	if (!top.length && !aps.length) return null;
	return h('details', { class: 'fold r4data' }, h('summary', null, 'Busiest clients and APs'),
		h('div', { class: 'r4tops' },
			top.length > 0 && h('table', { class: 'list' }, h('tr', null, h('th', null, 'Client'), h('th', { class: 'num' }, 'Down'), h('th', { class: 'num' }, 'Up')),
				top.map((c) => h('tr', null, h('td', null, link(`/clients/${c.mac}`, called(c.mac, c.host) || c.mac), c.tester && h('div', { class: 'sub' }, 'Aeolus test client')),
					h('td', { class: 'num' }, size(c.down)), h('td', { class: 'num' }, size(c.up))))),
			aps.length > 0 && h('table', { class: 'list' }, h('tr', null, h('th', null, 'AP'), h('th', { class: 'num' }, 'Down'), h('th', { class: 'num' }, 'Up'), h('th', { class: 'num' }, 'Most')),
				aps.map((a) => h('tr', null, h('td', null, link(`/aps/${encodeURIComponent(a.ap)}`, a.name)),
					h('td', { class: 'num' }, size(a.down)), h('td', { class: 'num' }, size(a.up)), h('td', { class: 'num' }, String(a.peak)))))));
}

// The AP table's columns: each its heading, how a row is ordered by it
// (null where not known: those go last, either way), and its cell. A row
// is an AP's: its radios on the page's band, as it last reported them.
const COLS = [
	{ key: 'name', head: 'AP', val: (r) => r.ap.name.toLowerCase(), cell: (r) => h('td', { class: 'r4name' }, link(`/aps/${encodeURIComponent(r.ap.id)}`, h('strong', { title: r.ap.name }, r.ap.name)), gate(r.a), r.kind && h('div', { class: 'sub', title: r.kind }, r.kind)) },
	{ key: 'status', head: 'Status', val: (r) => `${r.rank}${r.word}`, cell: (r) => h('td', { class: 'nowrap', title: r.s?.detail }, r.usual ? h('span', { class: 'sub' }, r.word) : h('span', { class: `chip ${r.tone}` }, r.word)) },
	{ key: 'clients', head: 'Clients', num: true, val: (r) => r.clients, cell: (r) => h('td', { class: 'num' }, r.clients ?? '—') },
	{ key: 'channel', head: 'Channel', num: true, val: (r) => r.rs?.[0]?.channel ?? null, cell: (r) => each(r, (x) => (x.channel ? String(x.channel) : 'starting'), 'num mono') },
	{ key: 'width', head: 'Width', num: true, val: (r) => r.rs?.[0]?.width ?? null, cell: (r) => each(r, (x) => (x.width ? `${x.width} MHz` : '—'), 'num') },
	{ key: 'power', head: 'Power', num: true, val: (r) => r.rs?.[0]?.txpower ?? null, cell: (r) => each(r, (x) => (x.txpower != null ? `${x.txpower} dBm` : '—'), 'num') },
	{ key: 'noise', head: 'Noise', num: true, val: (r) => r.floor?.[0]?.dbm ?? null, cell: (r) => each(r, (x, i) => {
		const f = r.floor[i];
		return !f || f.unmeasured ? '—' : h('span', { class: f.loud ? 'warn' : '', title: f.loud ? 'Loud with something that is no Wi-Fi' : null }, `${f.dbm} dBm`);
	}, 'num') },
	{ key: 'airtime', head: 'Airtime', num: true, val: (r) => r.air?.[0]?.busy ?? null, cell: (r) => each(r, (x, i) => meter(r.air[i]), 'num r4air') },
	{ key: 'up', head: 'Up for', num: true, val: (r) => r.uptime ?? null, cell: (r) => h('td', { class: 'num nowrap' }, upFor(r.uptime) || '—') },
];

// each is a cell with a line for each of a row's radios on the band, f's
// of it; a row with none has a dash, in the table's own type.
function each(r, f, cls) {
	if (!r.rs?.length) return h('td', { class: cls.replace(/\bmono\b/, '').trim() }, '—');
	return h('td', { class: cls }, r.rs.map((x, i) => [i > 0 && h('br'), f(x, i)]));
}

// meter is how busy a radio's channel was over its last minute, a bar and
// its figure; not known where its minutes are not fresh, and not read
// where the page covers more APs than AIR_MOST.
function meter(a) {
	if (a?.skipped) return h('span', { class: 'sub', title: `Not read here: the radios' minutes are read where the page covers ${AIR_MOST} APs or fewer` }, '—');
	if (!a) return h('span', { class: 'sub', title: `No minute said in the last ${FRESH / 60e3} minutes` }, '—');
	const v = Math.round(a.busy);
	return h('span', { class: `meter ${v >= BUSY ? 'warn' : ''}`, title: `${v}% busy over its last minute, said ${ago(new Date(a.at))}${a.busy_max != null ? `; at its busiest 5 s ${Math.round(a.busy_max)}%` : ''}` },
		h('span', { class: 'bar' }, h('span', { style: { width: `${Math.min(100, Math.max(0, v))}%` } })), h('span', { class: 'num' }, `${v}%`));
}

// RANK orders the states of an AP, what needs a look first.
// An AP not heard from comes before one that is only held; the same
// words then sit together.
const RANK = { down: 0, bad: 1, warn: 2, maintenance: 3, idle: 4, ok: 5 };

// apTable is the APs here, a row each, in the order chosen, those not as
// they should be first unless another is: each with its clients on the
// page's band, and its radios there as it last reported them. A large
// one shows its first rows and a way to all.
function apTable(id, rows, st, resting, noise, air, band, base, org) {
	const state = new Map(st.map((x) => [x.a.id, x.s]));
	const fleet = new Map(st.map((x) => [x.a.id, x.a]));
	const lines = org ? org.rows.map((ap) => ({
		ap, s: state.get(ap.id), kind: [ap.model, ap.openwrt].filter(Boolean).join(' · '),
		word: ap.status, tone: ap.tone, usual: ap.tone === 'ok', clients: ap.clients, uptime: ap.uptime,
		rs: ap.radios, floor: ap.radios?.map((r) => r.floor), air: ap.radios?.map((r) => r.air),
	})) : rows.map(({ ap, cfg, err }) => {
		const s = state.get(ap.id);
		const report = cfg?.condition?.state?.report;
		const t = cfg?.template;
		const kind = [t?.model || t?.board, report?.openwrt].filter(Boolean).join(' · ');
		const rest = resting.has(ap.id) && s && DOWN.has(s.label);
		const stale = cfg?.condition?.stale;
		const word = err ? 'Not read' : rest ? 'Maintenance' : stale && !DOWN.has(s?.label) ? 'Reports stopped' : s?.label || 'Unknown';
		// Reports stopped from an AP that still calls (0392); one not heard
		// from at all is said so by its state.
		const quiet = stale && !DOWN.has(s?.label);
		const tone = err || rest ? 'idle' : quiet ? 'warn' : s?.chip || 'idle';
		const row = { ap, s, kind, word, tone, usual: !err && !rest && !stale && s?.cls === 'ok', rank: err ? RANK.idle : rest ? RANK.maintenance : quiet ? RANK.warn : DOWN.has(s?.label) ? RANK.down : RANK[s?.cls] ?? RANK.idle };
		if (err || (s && DOWN.has(s.label)) || stale) return { ...row, clients: null, rs: null, uptime: null };
		const { serving, clientsOf } = radiosOf(cfg);
		const rs = serving.filter((r) => r.band === band);
		const floors = noise?.aps?.[ap.id] || {};
		return { ...row, rs, clients: rs.length ? rs.reduce((x, r) => x + clientsOf(r), 0) : null, uptime: report?.uptime ?? null,
			floor: rs.map((r) => floors[r.radio]), air: rs.map((r) => { const a = air?.by?.get(`${ap.id}/${r.radio}`); return a?.fresh ? { ...a.last, at: a.at } : air?.skipped ? { skipped: true } : null; }) };
	});
	const col = COLS.find((c) => c.key === order.key) || COLS[1];
	const dir = order.up ? 1 : -1;
	const cmp = (x, y) => {
		const a = col.val(x), b = col.val(y);
		if (a == null || b == null) return a == null && b == null ? 0 : a == null ? 1 : -1;
		return (a < b ? -1 : a > b ? 1 : 0) * dir;
	};
	if (!org) lines.sort((x, y) => cmp(x, y) || (y.clients ?? -1) - (x.clients ?? -1) || x.ap.name.localeCompare(y.ap.name));
	const all = everyRow.has(id) || lines.length <= ROWS;
	const shown = all ? lines : lines.slice(0, ROWS);
	const none = lines.filter((r) => r.rs && !r.rs.length).map((r) => r.ap.name);
	const heads = h('tr', null, COLS.map((c) => {
		const on = c.key === order.key;
		return h('th', {
			class: [c.num && 'num', 'sortable', on && 'on'].filter(Boolean).join(' '),
			'aria-sort': on ? (order.up ? 'ascending' : 'descending') : 'none', tabindex: '0',
			title: `Order by ${c.head.toLowerCase()}; what is not known goes last`,
			onclick: () => { order = { key: c.key, up: on ? !order.up : c.key === 'name' || c.key === 'status' }; redrawNow(); },
			onkeydown: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.currentTarget.click(); } },
		}, c.key === 'clients' && band ? `Clients, ${bandName(band)}` : c.head, on && h('span', { class: 'sortmark', 'aria-hidden': 'true' }, order.up ? ' ↑' : ' ↓'));
	}));
	return h('section', { class: 'panel r4aps' },
		h('h2', null, h('span', { class: 'title' }, 'Access points', h('span', { class: 'r4count' }, org?.warning ? '—' : String(org?.coverage.total ?? lines.length)), band && h('span', { class: 'note' }, `radios on ${bandName(band)}`)),
			h('a', { class: 'note', href: `${base}/aps` }, 'APs tab', icon('right'))),
		h('div', { class: 'r4scroll' }, h('table', { class: 'list r4table' }, heads, shown.map((r) => h('tr', { 'data-ap': r.ap.id }, COLS.map((c) => c.cell({ ...r, a: fleet.get(r.ap.id) })))))),
		org?.pager,
		!org && !all && h('div', { class: 'r4foot' }, h('button', { type: 'button', class: 'linkish', onclick: () => { everyRow.add(id); redrawNow(); } }, `Show all ${lines.length}`),
			h('span', { class: 'sub' }, `the first ${ROWS}, in this order`)),
		none.length > 0 && h('p', { class: 'sub r4none' }, `No ${bandName(band)} radio: ${none.join(', ')}`));
}
