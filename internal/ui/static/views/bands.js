// Radios › Settings (0047, 0075, 0087): one panel a
// band. The radio's on/off and its width head it; the band's tick boxes
// (DFS channels on 5 GHz; preferred scanning channels and one channel a
// block on 6 GHz) sit under that; then the channel map; then the channel,
// automatic or manual, the power, the 802.11 generations clients may use
// and the guard intervals (0089). Everything is a draft until Save, which
// previews it as one change (Griff, 2026-10-09).
//
// Automatic, the map picks the channels an automatic channel may be, a block
// at a time. Manual, it picks the one channel, its block shown at the width.
// A width some AP's channel can't carry makes the channel automatic in the
// same change (0045). Where a value comes from is said beside it: from a
// folder above, or on an AP's page its own where nothing sets it. Set here,
// or unset on a folder, it says nothing (Griff, 2026-10-09).

import { otherRadios } from './otherradios.js';
import { h } from '../dom.js';
import { bandName, ago, tip } from '../format.js';
import { followButton } from './follow.js';
import { inheritsBar } from './inherits.js';
import { pageSave } from './pagesave.js';

// How a band's DFS setting reads where a change is confirmed (0071, 0328):
// look-first, from before 0328, is allow.
const DFS_SAYS = { avoid: 'avoided', 'look-first': 'allowed', allow: 'allowed' };

const BANDS = ['2g', '5g', '6g'];

// The 802.11 generations of each band, oldest first; the htmode family
// each takes; and the widest that family goes, as internal/radio has them
// (0089).
const GENERATIONS = { '2g': ['b', 'g', 'n', 'ax', 'be'], '5g': ['a', 'n', 'ac', 'ax', 'be'], '6g': ['ax', 'be'] };
const FAMILY_WIDTH = { b: 20, g: 20, a: 20, n: 40, ac: 160, ax: 160, be: 320 };
const HE_GI = [800, 1600, 3200];
// The minimum signals offered, in dBm, and beacon intervals, in TU (0097).
const MIN_SIGNALS = [-65, -70, -75, -80, -85, -90];
const BEACONS = [50, 100, 150, 200, 300, 500];

// run is a band's generations from the oldest to the newest of a list.
function run(band, list) {
	const order = GENERATIONS[band];
	const at = list.map((m) => order.indexOf(m)).filter((i) => i >= 0);
	return at.length ? order.slice(Math.min(...at), Math.max(...at) + 1) : [];
}

const step = (lo, hi, by) => Array.from({ length: (hi - lo) / by + 1 }, (_, i) => lo + i * by);

// MAPS are each band's channels as the manager lays them out (0416): its
// rows, its blocks at each width by lowest, highest and primary channel,
// and the channels marked: 6 GHz's preferred scanning ones, 5 GHz's shared
// with radar and its upper ones. They come with the page (hardware.bands'
// map), from the tables the renderer and the APs' agent use, so the map
// keeps no channel rules of its own and draws what the APs run.
const MAPS = {};
const marks = { psc: new Set(), radar: new Set(), upper: new Set() };

// learn takes the bands' maps a page brings.
function learn(bands) {
	for (const b of bands) if (b.map?.rows) MAPS[b.band] = b.map;
	marks.psc = new Set(MAPS['6g']?.psc || []);
	marks.radar = new Set(MAPS['5g']?.radar || []);
	marks.upper = new Set(MAPS['5g']?.upper || []);
}

// psc says whether a 6 GHz channel is a preferred scanning channel, one
// clients look for 6 GHz networks on by themselves (0087).
const psc = (c) => marks.psc.has(c);
const radar = (band, c) => band === '5g' && marks.radar.has(c);
// upper says a 5 GHz channel is one of the upper ones, 165–177, which
// channel compatibility keeps radios off (0232).
const upper = (band, c) => band === '5g' && marks.upper.has(c);

// ranges are a band's 20 MHz channels, in rows that wrap, as the manager
// lays them out: 2.4 GHz's 1–11, or 1–13 outside North America; 5 GHz's
// three stretches; 6 GHz's 1–233 in four, one to a 320 MHz block.
function ranges(band, country) {
	const rows = MAPS[band]?.rows || [];
	if (band === '2g') return rows.map((r) => r.filter((c) => c <= (country === 'US' || country === 'CA' ? 11 : 13)));
	return rows;
}

// What an unset set means: 1, 6 and 11 on 2.4 GHz; every channel elsewhere.
const allOf = (band) => (band === '2g' ? [1, 6, 11] : ranges(band).flat());

// blockOf is the block a radio on ch at width takes up, {lo, hi, primary}:
// the first that holds it, as the renderer takes it; null where none does.
const blockOf = (band, ch, width) => (MAPS[band]?.blocks?.[width] || []).find((b) => ch >= b.lo && ch <= b.hi) || null;

// block is the channels a radio at width takes up with ch among them, or
// null where no block at that width holds it.
function block(band, ch, width) {
	if (band === '2g' || width <= 20) return [ch];
	const b = blockOf(band, ch, width);
	return b ? step(b.lo, b.hi, 4) : null;
}

// pair2g is the channel a 2.4 GHz channel is joined with at 40 MHz (0117):
// four above for 1 to 6, four below from 7 up, as OpenWrt joins a set one.
const pair2g = (c) => (c < 7 ? c + 4 : c - 4);

// takes is the channels a radio on ch takes up at width: its block, or on
// 2.4 GHz at 40 MHz, the channel and the one it is joined with. Null where
// no block at that width holds it.
function takes(band, ch, width) {
	return band === '2g' && width > 20 ? [ch, pair2g(ch)].sort((a, b) => a - b) : block(band, ch, width);
}

// usable is what the APs may go to from a set, as internal/radio's Usable
// has it and the renderer lists it (0416): the primaries of the set's whole
// blocks, outside DFS where it is not allowed and off the upper channels
// where compatibility is on; on 6 GHz, with onlyPSC, preferred scanning
// channels alone, and with spread, one block's to a block, the blocks
// apart. At 20 MHz, the set's channels. 2.4 GHz has no blocks: there
// spread keeps the channels that do not overlap at the width, from the
// lowest (0117), five apart at 20 MHz, and at 40 MHz their middles eight
// apart.
function usable(band, chosen, width, noDFS, onlyPSC, spread, noUpper) {
	if (band === '2g') {
		const list = [...chosen].sort((a, b) => a - b);
		if (!spread) return list;
		const middle = (c) => (width > 20 ? c + pair2g(c) : 2 * c), gap = width > 20 ? 16 : 10;
		const kept = [];
		for (const c of list) if (!kept.length || middle(c) - middle(kept[kept.length - 1]) >= gap) kept.push(c);
		return kept;
	}
	const off = (c) => (noDFS && radar(band, c)) || (noUpper && upper(band, c));
	const blocks = MAPS[band]?.blocks?.[width];
	if (!blocks || width <= 20) return [...chosen].filter((c) => !off(c) && (!onlyPSC || psc(c))).sort((a, b) => a - b);
	const out = new Set();
	let last = 0; // the highest channel of the blocks taken, where spread
	for (const b of [...blocks].sort((x, y) => x.lo - y.lo)) {
		const chans = step(b.lo, b.hi, 4);
		if (!chans.every((c) => chosen.has(c)) || chans.some(off) || (onlyPSC && !psc(b.primary)) || (spread && b.lo <= last)) continue;
		out.add(b.primary);
		last = b.hi;
	}
	return [...out].sort((a, b) => a - b);
}

// reported says whether the band's radio is on, as the APs last reported
// it: on or off where all agree, else each AP's.
function reported(rows, band) {
	const seen = rows.map(({ ap, cfg }) => {
		const r = (cfg?.condition?.state?.report?.radios || []).find((x) => x.band === band);
		return r?.up == null ? null : { name: ap.name, text: r.up ? 'on' : 'off' };
	}).filter(Boolean);
	if (!seen.length) return null;
	const texts = [...new Set(seen.map((s) => s.text))];
	return texts.length === 1 ? texts[0] : seen.map((s) => `${s.name} ${s.text}`).join(' · ');
}

// bandsSection is the view: where the node's band settings come from, then
// a panel a band. Below the Org, a bar names the folder directly above,
// which they are inherited from, with an arrow to its Bands, and
// Customize: a node that sets none of them here shows them greyed out until
// it is pressed (Griff, 2026-10-09). report is the AP's latest state
// report, on an AP's page; rows are the APs the node reaches, each with its
// config and condition. A folder has every band, those no AP in it has a
// radio for too, so a site is set up before its APs are there; an AP has
// the bands it has radios for.
export function bandsSection(ctx, node, page, report, rows = []) {
	const hw = page.hardware;
	if (!hw) return null;
	learn(hw.bands);
	const isAP = page.node.kind === 'ap';
	const may = !!page.may?.includes('configure');
	const parentName = page.node.parent ? ctx.name('locations', page.node.parent) : null;
	const offered = new Map(hw.bands.map((b) => [b.band, b]));

	const panels = h('div', { class: 'bandpanels' });
	// One save for the page (Griff, 2026-10-21: "a single page save, not a
	// save per radio"): every band's draft in one change, previewed together,
	// with Follow above and Inherit again (0204).
	const save = pageSave(ctx, 'locations', node);
	const bands = save.scope();
	const draw = (customizing) => {
		bands.drop();
		const at = { ctx, node, page, isAP, rows, parentName, nodeName: page.node.name, canEdit: may && customizing, inherited: !customizing,
			save: bands, register: bands.register, changed: (part) => bands.changed(part) };
		panels.replaceChildren(...BANDS.map((band) => (offered.get(band)
			? bandPanel(at, band, offered.get(band))
			: h('section', { class: 'panel band none' }, h('h2', null, bandName(band)),
				h('div', { class: 'empty' }, isAP ? 'This AP has no radio for this band.' : 'No AP here has a radio for this band.')))));
	};
	const box = h('div', { class: 'edit' });
	const { bar, open } = inheritsBar(ctx, node, page, { prefix: 'radio.', tab: 'radios/bands', box, onToggle: draw, save });
	draw(open);
	return [
		bar,
		box,
		isAP && h('div', { class: 'sub lead' }, report ? `Reported ${ago(report.at)}.` : 'No report yet.'),
		// Less is more (Griff, 2026-12-01, 0428): what suits nearly every
		// site, and what a change costs. A setting says what it is for,
		// pointed at.
		h('div', { class: 'sub lead' }, 'Automatic channel and power, and the rest as they are, suit nearly every site. Change one for a problem you have seen, one at a time: a change restarts that band’s radio, and its devices drop for a few seconds. Point at a setting to see what it is for.'),
		hw.unknown.length > 0 && h('div', { class: 'banner info' },
			`${hw.unknown.map((a) => a.name).join(', ')} never said what its radios can do, so ${hw.unknown.length === 1 ? 'it is' : 'they are'} not counted.`),
		panels,
		// The radios beside the Wi-Fi's (0386), in the same save.
		otherRadios({ ctx, node, page, isAP, rows, save: may ? save : null, edit: may ? { nodeName: page.node.name, parentName } : null }),
		save.bar,
	].flat();
}

// uncertifiedSays is what a person is told where an AP is let past its
// model's certification (0478).
function uncertifiedSays(limits) {
	const what = [limits?.channels.length > 0 && `channel ${limits.channels.join(', ')}`, limits?.widths.length > 0 && `a width of ${limits.widths.join(' or ')} MHz`].filter(Boolean).join(' or ');
	return `This model’s regulatory approval does not cover ${what || 'all it can do'}. Transmitting there may be illegal where this AP is, and you are responsible for it. Meant for shielded or licensed testing, or a country where this model is approved for it. Country, power limits and radar detection do not change.`;
}

// bandPanel is one band: its draft, drawn, and saved as one change.
function bandPanel(at, band, b) {
	const { ctx, node, page, isAP, rows, nodeName, canEdit, parentName } = at;
	// What a pulldown shows where nothing sets the value: the AP's own, on
	// its page; on a folder, a dash.
	const unset = isAP ? 'Its own' : '—';
	const f = (k) => page.fields?.[`radio.${band}.${k}`];
	const editable = (k) => canEdit && !(f(k)?.origin === 'locked' && f(k).from !== node);
	// says is what a setting is for, in plain words, pointed at (0428).
	const says = (k) => tip(`radio.${band}.${k}`);
	// whence marks a locked value on its row, as the reason it cannot be
	// changed below. Where an inherited value comes from is not on each
	// row: the top of the panel names the folder above (Griff: "get rid of
	// the from Example at every entry", "thats redundant from the top").
	const whence = (k) => {
		const r = f(k);
		if (r?.origin !== 'locked') return '';
		return r.from === node ? 'locked here' : `locked by ${ctx.name('locations', r.from)}`;
	};
	const reports = rows.flatMap(({ ap, cfg }) => (cfg?.condition?.state?.report?.radios || [])
		.filter((r) => r.band === band).map((r) => ({ ap, r })));
	const country = page.fields?.['system.country']?.value;

	// The width the map is drawn at, where none is set: what most APs report.
	let apsWidth = 20;
	{
		const count = {};
		for (const { r } of reports) if (r.width) count[r.width] = (count[r.width] || 0) + 1;
		apsWidth = Number(Object.entries(count).sort((x, y) => y[1] - x[1])[0]?.[0] || 20);
	}
	const chan = f('channel')?.value;
	const saved = {
		enabled: f('enabled')?.value,
		width: f('width')?.value,
		mode: chan === undefined ? 'unset' : chan === 'auto' ? 'auto' : 'manual',
		channel: typeof chan === 'number' ? chan : null,
		channels: new Set(f('channels')?.value ?? allOf(band)),
		dfs: f('dfs')?.value,
		compatible: f('compatible')?.value,
		certified: f('certified')?.value,
		psc: f('psc')?.value,
		non_overlapping: f('non_overlapping')?.value,
		power: f('power')?.value,
		modes: f('modes')?.value,
		short_gi: f('short_gi')?.value,
		he_gi: f('he_gi')?.value,
		min_signal: f('min_signal')?.value,
		beacon_interval: f('beacon_interval')?.value,
		twt: f('twt')?.value,
		bss_color: f('bss_color')?.value,
		beamformer: f('beamformer')?.value,
		beamformee: f('beamformee')?.value,
		mu_mimo: f('mu_mimo')?.value,
	};
	let d = { ...saved, channels: new Set(saved.channels) };
	const width = () => d.width ?? apsWidth;
	const noDFS = () => band === '5g' && d.dfs === 'avoid';
	// Channel compatibility, on unless turned off, keeps 5 GHz radios off
	// the upper channels (0232).
	const noUpper = () => band === '5g' && d.compatible !== false;
	const onlyPSC = () => band === '6g' && d.psc === true;
	const spread = () => (band === '6g' || band === '2g') && d.non_overlapping === true;
	// On 6 GHz at 80 or 160 MHz the two say one thing (0366): every block's
	// channel is a preferred scanning channel, and no two blocks share air,
	// so either keeps a radio to the same list. One tick box says it there.
	const oneList = () => band === '6g' && (width() === 80 || width() === 160);

	// The APs on each channel now.
	const on = new Map();
	for (const { ap, r } of reports)
		for (const c of (r.channel && takes(band, r.channel, r.width || 20)) || []) {
			if (!on.has(c)) on.set(c, []);
			on.get(c).push(ap.name);
		}

	const box = h('div', { class: 'edit' });
	const panel = h('section', { class: `panel bandpanel${at.inherited ? ' inherited' : ''}` });
	const count = h('span', { class: 'chip' });
	const map = h('div', { class: 'chmap' });
	// The channels a model here is not certified for: an automatic channel
	// leaves them out on those APs, whatever is picked (0477).
	// On its own page, unless the AP is let past its certification (0478).
	const certified = () => d.certified !== false;
	const limits = b.limits;
	const skips = isAP ? new Map((limits?.channels || []).map((c) => [c, nodeName])) : new Map((b.skipped || []).map((x) => [x.channel, x.aps.length > 3 ? `${x.aps.slice(0, 2).join(', ')} and ${x.aps.length - 2} more` : x.aps.join(', ')]));
	const skipNote = h('div', { class: 'sub skipnote' });
	const uncertNote = h('div', { class: 'banner problems uncert' }, h('strong', null, 'Certified channels only is off'), ' ', uncertifiedSays(limits));

	// The radio's on/off, top left.
	const radioOn = h('input', { type: 'checkbox', class: 'switch', disabled: !editable('enabled'),
		title: `${says('enabled')}${f('enabled') ? ` · ${whence('enabled') || 'set here'}` : ''}` });
	radioOn.checked = d.enabled ?? (reported(rows, band) !== 'off');
	radioOn.addEventListener('change', () => { d.enabled = radioOn.checked; draw(); });

	// The width, top right.
	const widthSel = h('select', { 'aria-label': `${bandName(band)} width`, disabled: !editable('width'),
		title: `${says('width')}${f('width') ? ` · ${whence('width') || 'set here'}` : ''}` },
		saved.width === undefined && h('option', { value: '' }, isAP ? `${apsWidth} MHz, its own` : '—'),
		b.widths.map((w) => h('option', { value: String(w.width), disabled: !w.ok, selected: w.width === saved.width, title: w.ok ? '' : w.why },
			`${w.width} MHz`)));
	const widthOpts = [...widthSel.options].filter((o) => o.value !== '');
	widthSel.addEventListener('change', () => {
		d.width = widthSel.value === '' ? undefined : Number(widthSel.value);
		// A width some AP's channel can't carry makes it automatic (0045).
		const w = b.widths.find((x) => x.width === d.width);
		if (w?.auto && d.mode !== 'auto') d.mode = 'auto';
		if (d.mode === 'manual' && d.channel != null && !block(band, d.channel, width())) d.channel = null;
		draw();
	});

	// The band's tick boxes: each with how it reads the draft, to draw it
	// again on Undo.
	const tick = (k, label, about, isOn, set) => {
		const el = h('input', { type: 'checkbox', class: 'switch', role: 'switch', disabled: !editable(k) });
		el.checked = isOn();
		el.addEventListener('change', () => { set(el.checked); draw(); });
		const row = h('label', { class: 'tick', title: says(k) || about }, el, ' ', label, whence(k) && h('span', { class: 'whence' }, whence(k)));
		return { row, reset: () => { el.checked = isOn(); } };
	};
	// One of several, where a tick box would not do: a segmented choice,
	// drawn again on Undo as a tick box is.
	const choice = (k, label, about, options, now, set) => {
		const seg = h('span', { class: 'segmented', role: 'group', 'aria-label': label });
		const paint = () => seg.replaceChildren(...options.map(([v, name, tip]) => h('button', {
			type: 'button', class: now() === v ? 'on' : '', 'aria-pressed': now() === v, disabled: !editable(k), title: tip,
			onclick: () => { set(v); paint(); draw(); },
		}, name)));
		paint();
		const row = h('span', { class: 'tick choice', title: says(k) || about }, label, ' ', seg, whence(k) && h('span', { class: 'whence' }, whence(k)));
		return { row, reset: paint };
	};
	const ticks = [
		band === '5g' && choice('dfs', 'DFS channels', 'Channels 52–144, shared with radar: a radio there listens for radar for about a minute before it transmits, and moves off if it hears any (0071).', [
			['avoid', 'Avoid', 'A radio that picks its own channel keeps off them.'],
			['allow', 'Allow', 'A radio starts off them, and radio resource management moves it to one only where it is clearly the best (0120). At 160 MHz it starts at 80 MHz and is widened in the window for moves (0329). Where RRM moves no radios, it may start on one (0328).'],
		], () => (d.dfs === 'avoid' ? 'avoid' : 'allow'), (v) => { d.dfs = v; }),
		band === '5g' && tick('compatible', 'Channel compatibility', 'Keeps every radio off the upper channels, 165–177: 165, which some clients mishandle, and U-NII-4, 169–177, which is passive-scan only, where many clients send at reduced power and some cannot go at all. Few use them, so a radio that picks its own channel finds them the quietest. On unless turned off; a channel set to one by hand is refused while it is on (0232).',
			() => d.compatible !== false, (v) => { d.compatible = v; }),
		limits && tick('certified', 'Certified channels only', '',
			() => certified(), (v) => {
				d.certified = v;
				if (v && limits.widths.includes(d.width)) d.width = Math.max(...b.widths.map((w) => w.width).filter((w) => !limits.widths.includes(w)));
			}),
		band === '6g' && tick('psc', 'Preferred scanning channels only', 'Clients look for 6 GHz networks on 5, 21, 37 and every 16th to 229 by themselves; elsewhere only where another band’s beacons send them (0087). At 80 and 160 MHz each block has one channel, a preferred one, so this is one channel a block too.',
			() => d.psc === true || (oneList() && d.non_overlapping === true), (v) => { d.psc = v; if (oneList() && !v) d.non_overlapping = false; }),
		band === '6g' && { ...tick('non_overlapping', 'One channel a block', 'Each block of the width offers one channel, so radios that pick different channels never share a block (0087).',
			() => d.non_overlapping === true, (v) => { d.non_overlapping = v; }), unless: oneList },
		band === '2g' && tick('non_overlapping', 'Only channels that do not overlap', 'Of the channels picked, the APs go only to ones far enough apart not to overlap: five apart at 20 MHz, as 1, 6 and 11 are. At 40 MHz 2.4 GHz has room for one, or two where channels 12 and 13 may be used (0117).',
			() => d.non_overlapping === true, (v) => { d.non_overlapping = v; }),
	].filter(Boolean);

	// The channel: automatic or manual, below the map.
	const modeSel = h('select', { 'aria-label': `${bandName(band)} channel`, disabled: !editable('channel') },
		saved.mode === 'unset' && h('option', { value: 'unset' }, unset),
		h('option', { value: 'auto' }, 'Automatic'),
		h('option', { value: 'manual' }, 'Manual'));
	modeSel.value = d.mode;
	modeSel.addEventListener('change', () => { d.mode = modeSel.value; draw(); });

	// The power: automatic or a figure, below the map too.
	const powerSel = h('select', { 'aria-label': `${bandName(band)} power`, disabled: !editable('power') },
		saved.power === undefined && h('option', { value: '' }, unset),
		h('option', { value: 'auto' }, 'Automatic'),
		h('option', { value: 'manual' }, 'Manual'));
	const dbm = h('select', { 'aria-label': `${bandName(band)} power in dBm`, disabled: !editable('power') },
		step(1, 30, 1).map((x) => h('option', { value: String(x) }, `${x} dBm`)));
	powerSel.value = saved.power === undefined ? '' : saved.power === 'auto' ? 'auto' : 'manual';
	dbm.value = String(typeof saved.power === 'number' ? saved.power : 20);
	const setPower = () => {
		d.power = powerSel.value === '' ? undefined : powerSel.value === 'auto' ? 'auto' : Number(dbm.value);
		draw();
	};
	powerSel.addEventListener('change', setPower);
	dbm.addEventListener('change', setPower);

	// The 802.11 generations clients may use (0089): tick boxes, one
	// unbroken run, oldest to newest. Unset, they show what the APs serve,
	// any of them, but 802.11b, which OpenWrt leaves off. 802.11be shows
	// only where an AP serves it, or it is set.
	const gens = new Map((b.modes || []).map((m) => [m.mode, m]));
	const served = GENERATIONS[band].filter((m) => gens.get(m)?.any);
	const shownModes = () => d.modes ?? served.filter((m) => m !== 'b');
	const offered = GENERATIONS[band].filter((m) => m !== 'be' || gens.get('be')?.any || (saved.modes || []).includes('be'));
	const modeBoxes = h('span', { class: 'ticks inline' });
	const modesNote = h('div', { class: 'sub warn' });
	const drawModes = () => {
		const now = shownModes();
		modeBoxes.replaceChildren(...offered.map((m) => {
			const el = h('input', { type: 'checkbox', disabled: !editable('modes') });
			el.checked = now.includes(m);
			el.addEventListener('change', () => {
				const order = GENERATIONS[band];
				let next;
				if (el.checked) next = run(band, [...now, m]);
				else if (m === now[now.length - 1]) next = now.slice(0, -1);
				else next = now.filter((x) => order.indexOf(x) > order.indexOf(m));  // raises the oldest
				if (!next.length) { el.checked = true; return; }
				d.modes = next;
				// A width the newest can't carry narrows to its widest.
				const cap = FAMILY_WIDTH[next[next.length - 1]];
				if (d.width !== undefined && d.width > cap) d.width = cap;
				if (d.mode === 'manual' && d.channel != null && !block(band, d.channel, width())) d.channel = null;
				draw();
			});
			const g = gens.get(m);
			return h('label', { class: 'tick', title: g && !g.ok ? g.why : '' }, el, ' ', `802.11${m}`);
		}));
	};
	// The guard intervals, one for each kind (0089): 802.11n and 802.11ac
	// short or long; 802.11ax automatic or held to one.
	const htKind = band === '2g' ? '802.11n' : '802.11n/ac';
	const sgiSel = band !== '6g' && h('select', { 'aria-label': `${bandName(band)} ${htKind} guard interval`, disabled: !editable('short_gi') },
		saved.short_gi === undefined && h('option', { value: '' }, unset),
		h('option', { value: 'short' }, 'Short, 400 ns (default)'),
		h('option', { value: 'long' }, 'Long, 800 ns'));
	const setSGI = () => { sgiSel.value = d.short_gi === undefined ? '' : d.short_gi ? 'short' : 'long'; };
	if (sgiSel) {
		setSGI();
		sgiSel.addEventListener('change', () => { d.short_gi = sgiSel.value === '' ? undefined : sgiSel.value === 'short'; draw(); });
	}
	const heSel = h('select', { 'aria-label': `${bandName(band)} 802.11ax guard interval`, disabled: !editable('he_gi') },
		saved.he_gi === undefined && h('option', { value: '' }, unset),
		h('option', { value: 'auto' }, 'Automatic'),
		HE_GI.map((ns) => h('option', { value: String(ns) }, `${ns / 1000} µs${ns === 800 ? ' (default)' : ''}`)));
	const setHE = () => { heSel.value = d.he_gi === undefined ? '' : String(d.he_gi); };
	setHE();
	heSel.addEventListener('change', () => { d.he_gi = heSel.value === '' ? undefined : heSel.value === 'auto' ? 'auto' : Number(heSel.value); draw(); });
	// Who may join, by signal, and how often the radio beacons (0097).
	const withOwn = (list, v) => (typeof v === 'number' && !list.includes(v) ? [...list, v].sort((x, y) => x - y) : list);
	const minSel = h('select', { 'aria-label': `${bandName(band)} minimum signal`, disabled: !editable('min_signal') },
		saved.min_signal === undefined && h('option', { value: '' }, unset),
		h('option', { value: 'off' }, 'Off: any client may join'),
		withOwn(MIN_SIGNALS, saved.min_signal).sort((x, y) => y - x).map((v) => h('option', { value: String(v) }, `${v} dBm`)));
	const setMin = () => { minSel.value = d.min_signal === undefined ? '' : String(d.min_signal); };
	minSel.addEventListener('change', () => { d.min_signal = minSel.value === '' ? undefined : minSel.value === 'off' ? 'off' : Number(minSel.value); draw(); });
	const beaconSel = h('select', { 'aria-label': `${bandName(band)} beacon interval`, disabled: !editable('beacon_interval') },
		saved.beacon_interval === undefined && h('option', { value: '' }, unset),
		withOwn(BEACONS, saved.beacon_interval).map((v) => h('option', { value: String(v) }, `${v} TU${v === 100 ? ' (default)' : ''}`)));
	const setBeacon = () => { beaconSel.value = d.beacon_interval === undefined ? '' : String(d.beacon_interval); };
	beaconSel.addEventListener('change', () => { d.beacon_interval = beaconSel.value === '' ? undefined : Number(beaconSel.value); draw(); });
	// Target wake time (0191), the radio's, for every network on it: on or
	// off. Unset, OpenWrt's default, on where the radio can.
	const twtSw = h('input', { type: 'checkbox', class: 'switch', role: 'switch', 'aria-label': `${bandName(band)} target wake time`, disabled: !editable('twt') });
	const setTwt = () => { twtSw.checked = d.twt ?? true; };
	twtSw.addEventListener('change', () => { d.twt = twtSw.checked; draw(); });
	// BSS color (0192), the radio's too: on or off; on, random at each start
	// or one chosen, 1 to 63. Unset, OpenWrt's default: on, and random.
	const colorSw = h('input', { type: 'checkbox', class: 'switch', role: 'switch', 'aria-label': `${bandName(band)} BSS color`, disabled: !editable('bss_color') });
	const randomSw = h('input', { type: 'checkbox', class: 'switch', role: 'switch', 'aria-label': `${bandName(band)} BSS color at random`, disabled: !editable('bss_color') });
	const colorPick = h('select', { class: 'small', 'aria-label': `${bandName(band)} BSS color, 1 to 63`, disabled: !editable('bss_color') },
		Array.from({ length: 63 }, (_, i) => h('option', { value: String(i + 1) }, String(i + 1))));
	const randomPart = h('label', { class: 'gi' }, randomSw, h('span', { class: 'switchsays' }, 'Random'));
	const pickPart = h('label', { class: 'gi' }, h('span', { class: 'sub' }, 'Color '), colorPick);
	const setColor = () => {
		const c = d.bss_color ?? 'auto';
		colorSw.checked = c !== 'off';
		randomSw.checked = c === 'auto';
		randomPart.hidden = c === 'off';
		pickPart.hidden = c === 'off' || c === 'auto';
		if (typeof c === 'number') colorPick.value = String(c);
	};
	colorSw.addEventListener('change', () => { d.bss_color = colorSw.checked ? 'auto' : 'off'; draw(); });
	randomSw.addEventListener('change', () => { d.bss_color = randomSw.checked ? 'auto' : Number(colorPick.value) || 1; draw(); });
	colorPick.addEventListener('change', () => { d.bss_color = Number(colorPick.value); draw(); });
	// Beamforming (0195), the radio's, for every network on it: the radio
	// steering to a client, a client steering to it, and downlink MU-MIMO,
	// which rides on the first. Unset, OpenWrt's default: on where it can.
	const bfSw = (k, what) => h('input', { type: 'checkbox', class: 'switch', role: 'switch', 'aria-label': `${bandName(band)} ${what}`, disabled: !editable(k) });
	const formerSw = bfSw('beamformer', 'beamforming to clients');
	const formeeSw = bfSw('beamformee', 'beamforming from clients');
	const muSw = bfSw('mu_mimo', 'MU-MIMO');
	const setBF = () => {
		formerSw.checked = d.beamformer ?? true;
		formeeSw.checked = d.beamformee ?? true;
		muSw.checked = formerSw.checked && (d.mu_mimo ?? true);
		muSw.disabled = !editable('mu_mimo') || !formerSw.checked;
	};
	formerSw.addEventListener('change', () => { d.beamformer = formerSw.checked; draw(); });
	formeeSw.addEventListener('change', () => { d.beamformee = formeeSw.checked; draw(); });
	muSw.addEventListener('change', () => { d.mu_mimo = muSw.checked; draw(); });
	const sgiPart = sgiSel && h('span', { class: 'gi' }, h('span', { class: 'sub' }, `${htKind} `), sgiSel);
	const hePart = h('span', { class: 'gi' }, h('span', { class: 'sub' }, '802.11ax '), heSel);

	// Whether the draft cannot be saved as it is: a channel not picked, no
	// channel left to go to, or protocols no client could join by.
	let blocked = false;
	// This band's part of the page's save, once it is made.
	let part = null;

	// changes are the fields the draft changes, as one set's values.
	const changes = () => {
		const out = {};
		const p = (k) => `radio.${band}.${k}`;
		if (d.enabled !== saved.enabled && d.enabled !== undefined) out[p('enabled')] = d.enabled;
		if (d.width !== saved.width && d.width !== undefined) out[p('width')] = d.width;
		if (d.mode === 'auto' && saved.mode !== 'auto') out[p('channel')] = 'auto';
		if (d.mode === 'manual' && d.channel != null && d.channel !== saved.channel) out[p('channel')] = d.channel;
		const same = (x, y) => x.size === y.size && [...x].every((c) => y.has(c));
		if (d.mode === 'auto' && !same(d.channels, saved.channels)) out[p('channels')] = [...d.channels].sort((x, y) => x - y);
		if (d.dfs !== saved.dfs && d.dfs !== undefined) out[p('dfs')] = d.dfs;
		if (d.compatible !== saved.compatible && d.compatible !== undefined) out[p('compatible')] = d.compatible;
		if (d.certified !== saved.certified && d.certified !== undefined) out[p('certified')] = d.certified;
		if (d.psc !== saved.psc && d.psc !== undefined) out[p('psc')] = d.psc;
		if (d.non_overlapping !== saved.non_overlapping && d.non_overlapping !== undefined) out[p('non_overlapping')] = d.non_overlapping;
		if (d.power !== saved.power && d.power !== undefined) out[p('power')] = d.power;
		if (d.modes !== undefined && (d.modes || []).join() !== (saved.modes || []).join()) out[p('modes')] = d.modes;
		if (d.short_gi !== saved.short_gi && d.short_gi !== undefined) out[p('short_gi')] = d.short_gi;
		if (d.he_gi !== saved.he_gi && d.he_gi !== undefined) out[p('he_gi')] = d.he_gi;
		if (d.min_signal !== saved.min_signal && d.min_signal !== undefined) out[p('min_signal')] = d.min_signal;
		if (d.beacon_interval !== saved.beacon_interval && d.beacon_interval !== undefined) out[p('beacon_interval')] = d.beacon_interval;
		if (d.twt !== saved.twt && d.twt !== undefined) out[p('twt')] = d.twt;
		if (d.bss_color !== saved.bss_color && d.bss_color !== undefined) out[p('bss_color')] = d.bss_color;
		for (const k of ['beamformer', 'beamformee', 'mu_mimo'])
			if (d[k] !== saved[k] && d[k] !== undefined) out[p(k)] = d[k];
		return out;
	};

	// allowed says whether a channel may be the one, manual: in a block of
	// the width, outside DFS where it is not allowed, off the upper channels
	// where compatibility is on, and a preferred scanning channel where only
	// those are.
	const allowed = (c) => {
		const blk = block(band, c, width());
		return Boolean(blk) && !(noDFS() && blk.some((x) => radar(band, x))) && !(noUpper() && blk.some((x) => upper(band, x))) && !(onlyPSC() && !psc(c));
	};

	const draw = () => {
		const manual = d.mode === 'manual';
		// A tick box that says nothing more at this width is left out, and
		// the one that stands for both reads the draft again (0366).
		for (const t of ticks) {
			if (t.unless) t.row.hidden = t.unless();
			t.reset();
		}
		const goes = new Set(manual ? [] : usable(band, d.channels, width(), noDFS(), onlyPSC(), spread(), noUpper()));
		const marked = !manual && (onlyPSC() || spread());
		const picked = manual && d.channel != null ? new Set(takes(band, d.channel, width()) || []) : new Set();
		// On 2.4 GHz at 40 MHz each channel is joined with another (0117).
		// A channel the APs go to and the one it is joined with are filled
		// in one colour, pair after pair in turn, as the blocks of the
		// other bands are (Griff, 2026-10-10); the joined one a little
		// lighter, as it is taken, not picked.
		const forty = band === '2g' && width() > 20;
		const colour = new Map();   // channel -> 'a' or 'b', its pair's
		const takenBy = new Map();  // a channel taken -> the channels it is joined with
		const shared = new Set();   // taken by two, of different colours: 7, with 3 and 11 picked
		if (forty) {
			const ones = manual ? (d.channel != null ? [d.channel] : []) : [...(marked ? goes : d.channels)].sort((x, y) => x - y);
			ones.forEach((c, i) => colour.set(c, i % 2 ? 'b' : 'a'));
			ones.forEach((c, i) => {
				const q = pair2g(c), mine = i % 2 ? 'b' : 'a';
				if (ones.includes(q)) return;   // picked itself: its own pair's colour
				if (takenBy.has(q)) {
					takenBy.get(q).push(c);
					if (colour.get(q) !== mine) shared.add(q);
					return;
				}
				takenBy.set(q, [c]);
				colour.set(q, mine);
			});
		}
		map.replaceChildren(...ranges(band, country).map((list) => {
			const groups = [];
			for (const c of list) {
				const blk = block(band, c, width());
				const key = blk ? blk[0] : `x${c}`;
				const last = groups[groups.length - 1];
				if (last && last.key === key) last.chans.push(c);
				else groups.push({ key, chans: [c], whole: blk });
			}
			return h('div', { class: 'chrange' }, groups.map((g, i) => {
				const all = !manual && g.whole && g.whole.every((c) => d.channels.has(c));
				const some = !manual && g.whole && !all && g.whole.some((c) => d.channels.has(c));
				const off = !g.whole || (noDFS() && g.whole.some((c) => radar(band, c))) || (noUpper() && g.whole.some((c) => upper(band, c))) || (onlyPSC() && !g.whole.some(psc));
				const tint = forty ? colour.get(g.chans[0]) || 'a' : width() > 20 && band !== '2g' && i % 2 ? 'b' : 'a';
				return h('div', { class: `chblock ${tint}` }, g.chans.map((c) => {
					const aps = on.get(c) || [];
					const can = manual ? allowed(c) : !off;
					const why = !g.whole ? `No ${width()} MHz block includes ${c}`
						: noDFS() && radar(band, c) ? 'DFS channels are not allowed here'
							: noUpper() && g.whole.some((x) => upper(band, x)) ? 'Channel compatibility keeps radios off the upper channels, 165–177'
							: onlyPSC() && !psc(c) && manual ? 'Not a preferred scanning channel'
								: onlyPSC() && !g.whole.some(psc) ? 'No preferred scanning channel in this block'
									: radar(band, c) ? 'Shared with radar (DFS)' : '';
					const skip = skips.has(c) && (certified() || !isAP) && `Not certified on ${isAP ? 'this model' : skips.get(c)}`;
					const taken = forty && takenBy.has(c) && !(!manual && all);
					const isOn = manual ? (forty ? c === d.channel : picked.has(c)) : all;
					// A dot marks the AP's own channel on its page; a folder's map
					// has none (Griff, 2026-10-09).
					return h('button', {
						type: 'button',
						class: `ch${isOn ? ' on' : ''}${taken ? ' on taken' : ''}${taken && shared.has(c) ? ' shared' : ''}${some ? ' part' : ''}${can ? '' : ' off'}${radar(band, c) ? ' dfs' : ''}${band === '6g' && psc(c) ? ' psc' : ''}${(marked && goes.has(c)) || (manual && d.channel === c) ? ' goes' : ''}`,
						disabled: d.mode === 'unset' || !editable(manual ? 'channel' : 'channels') || !can,
						title: [why, skip, band === '6g' && psc(c) && 'Preferred scanning channel', manual && d.channel === c && 'The channel',
							forty && `At 40 MHz, with channel ${pair2g(c)}`, taken && `Taken with channel${takenBy.get(c).length > 1 ? 's' : ''} ${takenBy.get(c).join(' and ')}`,
							marked && goes.has(c) && 'The APs go to this channel', aps.length && `Now: ${aps.join(', ')}`].filter(Boolean).join(' · '),
						onclick: () => {
							if (manual) d.channel = c;
							else {
								const next = new Set(d.channels);
								for (const x of g.whole) (all ? next.delete(x) : next.add(x));
								d.channels = next;
							}
							draw();
						},
					}, h('span', null, String(c)), isAP && h('span', { class: aps.length ? 'ap' : 'ap none' }));
				}));
			}));
		}));
		// Said only where an automatic channel could otherwise be one: at the
		// width, its whole block is left out with it.
		const left = d.mode !== 'auto' || !(certified() || !isAP) ? [] : [...skips].map(([c, who]) => ({ c, who, blk: block(band, c, width()) || [c] }))
			.filter((x) => x.blk.every((c) => d.channels.has(c) && !(noDFS() && radar(band, c))));
		skipNote.textContent = left.map(({ c, who, blk }) => {
			const which = blk.length > 1 ? `Channels ${blk[0]}–${blk[blk.length - 1]} are` : `Channel ${c} is`;
			return `${which} skipped${isAP ? '' : ` on ${who}`}: not certified for ${blk.length > 1 ? c : 'it'}.`;
		}).join(' ');
		skipNote.hidden = left.length === 0;
		uncertNote.hidden = !limits || certified();
		count.textContent = manual
			? (d.channel != null ? `Channel ${d.channel}` : 'Pick a channel')
			: d.mode === 'unset' ? 'Not set' : `${goes.size} Channel${goes.size === 1 ? '' : 's'} Available`;
		const bad = (manual && d.channel == null) || (d.mode === 'auto' && goes.size === 0);
		count.className = bad ? 'chip bad' : d.mode === 'unset' ? 'chip' : 'chip ok';
		count.title = d.mode === 'auto' && goes.size === 0
			? `No whole ${width()} MHz block${onlyPSC() ? ' with a preferred scanning channel' : ''} is picked: the APs would have nowhere to go.` : '';
		modeSel.value = d.mode;
		dbm.hidden = powerSel.value !== 'manual';
		drawModes();
		const now = shownModes();
		const cap = FAMILY_WIDTH[now[now.length - 1]] ?? 320;
		// A width the APs or the protocols allowed cannot use is greyed out,
		// its reason on the option's mouseover, not in its words (Griff:
		// "get rid of the extra info in the drop down, leave the option
		// greyed out").
		for (const o of widthOpts) {
			const w = b.widths.find((x) => x.width === Number(o.value));
			// A width past the model's certification goes by its switch, as
			// it is drafted (0478).
			const past = limits?.widths.includes(Number(o.value));
			const ok = past && saved.certified !== false ? !certified() : w?.ok && !(past && certified());
			o.disabled = !ok || Number(o.value) > cap;
			o.title = past && certified() ? 'This model is not certified for it' : !ok ? w?.why || '' : Number(o.value) > cap ? `needs newer than 802.11${now[now.length - 1]}` : '';
		}
		widthSel.value = d.width === undefined ? '' : String(d.width);
		// The oldest is the least a client must support: every AP must serve it.
		const oldest = gens.get(now[0]);
		const cannot = d.modes !== undefined && oldest && !oldest.ok;
		modesNote.textContent = cannot ? `${oldest.why.replace(/it$/, `802.11${now[0]}`)}: as the oldest allowed, no client could join.` : '';
		modesNote.hidden = !cannot;
		if (sgiSel) sgiPart.hidden = !now.some((m) => m === 'n' || m === 'ac');
		hePart.hidden = !now.includes('ax') && !now.includes('be');
		twtRow.hidden = hePart.hidden;
		colorRow.hidden = hePart.hidden;
		bfRow.hidden = !now.some((m) => m === 'ac' || m === 'ax' || m === 'be');
		setHE();
		setTwt();
		setColor();
		setBF();
		if (sgiSel) setSGI();
		setMin();
		setBeacon();
		blocked = bad || cannot;
		if (part) at.changed?.(part);
	};

	const undo = () => {
		d = { ...saved, channels: new Set(saved.channels) };
		radioOn.checked = d.enabled ?? (reported(rows, band) !== 'off');
		widthSel.value = saved.width === undefined ? '' : String(saved.width);
		powerSel.value = saved.power === undefined ? '' : saved.power === 'auto' ? 'auto' : 'manual';
		for (const t of ticks) t.reset();
		draw();
	};
	// This band's part of the page's one save (Griff, 2026-10-21: "a single
	// page save"): its changes, as lines of the preview and its notes.
	const summary = (values) => {
		const paths = Object.keys(values);
		const show = (k, v) => (k === 'channels' ? v.join(', ') : k === 'width' ? `${v} MHz` : k === 'dfs' ? (DFS_SAYS[v] || String(v)) : k === 'power' ? (v === 'auto' ? 'automatic' : `${v} dBm`)
			: k === 'channel' ? (v === 'auto' ? 'automatic' : String(v)) : k === 'modes' ? v.map((m) => `802.11${m}`).join(', ')
				: k === 'short_gi' ? (v ? 'short, 400 ns' : 'long, 800 ns') : k === 'he_gi' ? (v === 'auto' ? 'automatic' : `${v / 1000} µs`)
					: k === 'min_signal' ? (v === 'off' ? 'off: any client may join' : `${v} dBm`) : k === 'beacon_interval' ? `${v} TU`
					: typeof v === 'boolean' ? (v ? 'on' : 'off') : String(v));
		const names = { enabled: 'Radio', width: 'Width', channel: 'Channel', channels: 'Channels it may be', dfs: 'DFS channels', compatible: 'Channel compatibility', certified: 'Certified channels only', psc: 'Preferred scanning channels only', non_overlapping: band === '2g' ? 'Only channels that do not overlap' : 'One channel a block', power: 'Power', modes: 'Protocols', short_gi: `Guard interval, ${htKind}`, he_gi: 'Guard interval, 802.11ax', min_signal: 'Minimum signal to join', beacon_interval: 'Beacon interval', twt: 'Target wake time', bss_color: 'BSS color', beamformer: 'Beamforming to clients', beamformee: 'Beamforming from clients', mu_mimo: 'MU-MIMO' };
		return [
			h('div', null, h('strong', null, `${bandName(band)} on ${nodeName}`)),
			h('ul', { class: 'becomes' }, paths.map((path) => {
				const k = path.split('.').pop();
				return h('li', null, `${names[k] || k}: `, show(k, values[path]));
			})),
			b.widths.find((w) => w.width === values[`radio.${band}.width`])?.auto && values[`radio.${band}.channel`] === 'auto'
				&& h('div', { class: 'sub' }, 'The channel becomes automatic: some AP’s channel cannot carry the new width.'),
		];
	};
	const notes = (values) => {
		const paths = Object.keys(values);
		const dfsNow = paths.some((x) => x.endsWith('.dfs')) && values[`radio.${band}.dfs`];
		return [
			values[`radio.${band}.certified`] === false && h('div', { class: 'banner problems' }, h('strong', null, 'Past this model’s certification'), ' ', uncertifiedSays(limits)),
			dfsNow === 'allow' && h('div', { class: 'sub warn' }, 'A radio moving to a DFS channel is off the air for about a minute while it listens for radar.'),
			paths.some((x) => !x.endsWith('.he_gi'))
				? h('div', { class: 'sub warn' }, `Applying restarts the ${bandName(band)} radio on each AP listed: its clients drop for a few seconds and reconnect.`)
				: h('div', { class: 'sub' }, `The ${bandName(band)} 802.11ax guard interval changes at once, without restarting the radio.`),
		];
	};
	part = { changes, summary, notes, undo, dirty: () => Object.keys(changes()).length > 0, blocked: () => blocked, open: () => canEdit };
	at.register?.(part);

	const own = ['enabled', 'width', 'channel', 'channels', 'dfs', 'compatible', 'certified', 'psc', 'non_overlapping', 'power', 'modes', 'short_gi', 'he_gi', 'min_signal', 'beacon_interval', 'twt', 'bss_color', 'beamformer', 'beamformee', 'mu_mimo']
		.filter((k) => f(k)?.from === node && f(k)?.origin === 'self').map((k) => `radio.${band}.${k}`);
	const label = (text, k) => h('div', { class: says(k) ? 'label described' : 'label', title: says(k) }, text, whence(k) && h('span', { class: 'whence' }, whence(k)));
	const twtRow = h('div', { class: 'row' }, label('Target wake time', 'twt'),
		h('div', { class: 'value gis' }, twtSw));
	const colorRow = h('div', { class: 'row' }, label('BSS color', 'bss_color'),
		h('div', { class: 'value gis' }, colorSw, randomPart, pickPart));
	const bfRow = h('div', { class: 'row' }, h('div', { class: 'label described', title: 'Aims what is sent at each device, for a stronger signal: from the radio to devices, from devices to the radio, and to several devices at once (MU-MIMO). Leave all three on; point at each for more.' }, 'Beamforming', whence('beamformer') && h('span', { class: 'whence' }, whence('beamformer'))),
		h('div', { class: 'value gis' },
			h('label', { class: 'gi', title: says('beamformer') }, formerSw, h('span', { class: 'switchsays' }, 'To clients')),
			h('label', { class: 'gi', title: says('beamformee') }, formeeSw, h('span', { class: 'switchsays' }, 'From clients')),
			h('label', { class: 'gi', title: says('mu_mimo') }, muSw, h('span', { class: 'switchsays' }, 'MU-MIMO'))));

	draw();
	panel.append(...[
		h('h2', { class: 'bandhead' },
			h('label', { class: 'radio-on', title: 'Radio on' }, radioOn, h('span', { class: 'title' }, bandName(band))),
			count,
			h('span', { class: 'width' }, widthSel)),
		// A band set ahead of its APs, as on a site not yet built.
		b.ahead && h('div', { class: 'sub ahead' }, `No AP here has a ${bandName(band)} radio yet: what is set here waits for the first that does.`),
		ticks.length > 0 && h('div', { class: 'ticks' }, ticks.map((t) => t.row)),
		map,
		skipNote,
		uncertNote,
		h('div', { class: 'row' }, label('Channel', 'channel'), h('div', { class: 'value' }, modeSel)),
		h('div', { class: 'row' }, label('Power', 'power'),
			h('div', { class: 'value' }, powerSel, ' ', dbm)),
		h('div', { class: 'row' }, label('Protocols', 'modes'), h('div', { class: 'value' }, modeBoxes, modesNote)),
		h('div', { class: 'row' }, label('Guard interval', band === '6g' ? 'he_gi' : 'short_gi'),
			h('div', { class: 'value gis' }, sgiPart, hePart)),
		h('div', { class: 'row' }, label('Minimum signal', 'min_signal'),
			h('div', { class: 'value' }, minSel)),
		h('div', { class: 'row' }, label('Beacon interval', 'beacon_interval'), h('div', { class: 'value' }, beaconSel)),
		twtRow,
		colorRow,
		bfRow,
		canEdit && own.length > 0 && h('div', { class: 'row actions' },
			followButton(ctx, 'locations', node, nodeName, parentName, own, box,
				`Follow ${parentName ?? 'above'} (${own.length} set here)`, undefined, at.save)),
		box,
	].filter(Boolean));
	return panel;
}
