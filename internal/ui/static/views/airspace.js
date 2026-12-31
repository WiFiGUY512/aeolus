// Networks heard (0106, 0362): every network the APs here hear but their
// radio neighbours, once each by BSSID, with what it is, what the scan
// radios' wire check found, and the APs that hear it, the strongest first.
// What a network is, the manager says, by one rule for this list, for
// Problems' Rogues, which is this list's rogues, suspects and known ones,
// and for the alerts. A rogue is not one of the APs' and on your wire. A
// suspect broadcasts one of Aeolus's SSIDs from a BSSID no AP names as its
// own, and was not seen on your wire: an evil twin, or a same-named AP
// Aeolus does not manage. Marked known, by rogues.known, either raises no
// alert. Only APs with AP coordination on, or a scan radio, listen.

import { h, link } from '../dom.js';
import { get } from '../api.js';
import { bandName, ago } from '../format.js';
import { ask, confirm } from './confirm.js';
import { markKnown, namedOf, forgetNamed } from './knownmark.js';
import { mayAt } from '../rights.js';

// The clients heard on a rogue or a suspect are counted over a week.
export const HOURS = 168;

// What each kind is, with its chip, the most pressing first.
export const KIND = {
	rogue: ['bad', 'rogue', 'on your wire: frames sent on your network came out of its radio'],
	suspect: ['warn', 'suspect', 'one of your SSIDs, not seen on your wire: an evil twin, a neighbour\'s AP of that name, or one of yours the scan radios cannot reach'],
	known: ['idle', 'known', 'marked known: it raises no alert'],
	aeolus: ['ok', 'Aeolus', 'one of the APs\' own, heard by an AP that is not its radio neighbour'],
	other: ['idle', 'other', 'a network of another name, not seen on your wire'],
};

// The kind the list is narrowed to, or '' for all of it, while the UI is
// open: a page drawn again keeps it.
let only = '';

// kindChips is how many networks there are of each kind in counts, of the
// kinds given, as chips.
export function kindChips(counts, kinds) {
	return kinds.filter((k) => counts[k]).map((k) => [h('span', { class: `chip ${KIND[k][0]}`, title: KIND[k][2] }, `${counts[k]} ${KIND[k][1]}`), ' ']);
}

// airspaceSection draws the networks heard below the node at ({ node,
// nodeName, page }), on band alone where it is given (Griff, 2026-10-22),
// and of one kind alone where one is picked. The counts are of every band,
// and a rogue or a suspect on another says so: one is never out of sight.
export async function airspaceSection(ctx, at, band) {
	const res = await get(`/v1/airspace?under=${encodeURIComponent(at.node)}&hours=${HOURS}`);
	const out = h('div', { class: 'edit flush' });
	const every = res.networks || [];
	const nets = every.filter((n) => !band || n.band === band);
	const elsewhere = every.filter((n) => band && n.band !== band && (n.kind === 'rogue' || n.kind === 'suspect'));
	const c = res.counts || {};
	if (!c[only]) only = '';
	const pick = h('span', { class: 'segmented', role: 'group', 'aria-label': 'Which networks' });
	const list = h('div');
	const draw = () => {
		pick.replaceChildren(...[['', `All ${every.length}`, 'Every network heard'], ...Object.keys(KIND).filter((k) => c[k]).map((k) => [k, `${c[k]} ${KIND[k][1]}`, KIND[k][2]])]
			.map(([k, name, title]) => h('button', { type: 'button', class: only === k ? 'on' : '', 'aria-pressed': String(only === k), title, onclick: () => { only = k; draw(); } }, name)));
		const shown = nets.filter((n) => !only || n.kind === only);
		// Of all of it, the other networks are folded away.
		const pressing = shown.filter((n) => only || n.kind !== 'other');
		const others = shown.filter((n) => !only && n.kind === 'other');
		list.replaceChildren(...[!shown.length
			? h('div', { class: 'sub' }, `Nothing heard${only ? ` that is ${KIND[only][1]}` : ''}${band ? ` on ${bandName(band)}` : ''}.`)
			: [
				pressing.length > 0 && networksTable(ctx, at, pressing, out, band),
				others.length > 0 && h('details', null,
					h('summary', null, `${others.length} other network${others.length === 1 ? '' : 's'}`),
					networksTable(ctx, at, others, out, band)),
			]].flat().filter(Boolean));
	};
	draw();
	return h('section', { class: 'panel' },
		h('h2', null, 'Networks heard', h('span', { class: 'note' }, 'only APs with AP coordination on, or a scan radio, listen')),
		every.length > 0 && h('div', { class: 'sub' }, pick,
			band && h('span', null, ` on every band; below, ${bandName(band)}.`),
			elsewhere.length > 0 && h('div', null, kindChips(Object.fromEntries(['rogue', 'suspect'].map((k) => [k, elsewhere.filter((n) => n.kind === k).length])), ['rogue', 'suspect']),
				`on ${[...new Set(elsewhere.map((n) => bandName(n.band)))].join(' and ')}: choose that band above.`)),
		out,
		every.length ? list
			: h('div', { class: 'sub' }, 'Nothing heard yet. Each AP with AP coordination on lists the networks it hears within a few minutes; turn it on under Radios › AP coordination.'));
}

// networksTable is networks heard, as a table, one a line; on band alone
// where it is given, it leaves the band out.
export function networksTable(ctx, at, nets, out, band) {
	return h('table', { class: 'list' },
		h('tr', null, ['Network', band ? 'Channel' : 'Band', 'Your wire', 'Heard by', 'Last heard', ''].map((x) => h('th', null, x))),
		nets.map((n) => row(ctx, at, n, out, band)));
}

// row is one network heard, as a line of the table: its name, BSSID and
// maker, its channel, what the wire check found, the APs that hear it
// best, when it was last heard, and what it is.
function row(ctx, at, n, out, band) {
	const [chip, label, means] = KIND[n.kind] || ['idle', n.kind, ''];
	const top = n.heard_by.slice(0, 3);
	return h('tr', null,
		h('td', null, h('div', null, n.ssid || h('em', null, 'hidden'), n.like && h('span', { class: 'sub' }, ` reads as “${n.like}”`)), h('div', { class: 'sub mono' }, n.bssid),
			// Who made it, by its address (Griff, 2026-10-23).
			n.maker && h('div', { class: 'sub', title: n.maker_derived ? `By its address with the locally administered bit cleared: an AP often makes its other networks' addresses so` : 'By its address' }, n.maker_derived ? `${n.maker}, by its base address` : n.maker)),
		h('td', null, band ? String(n.channel) : `${bandName(n.band)} · ${n.channel}`),
		// One of the APs' own is on the wire, as it should be.
		h('td', null, n.kind === 'aeolus' ? '' : wire(n.wire)),
		h('td', null, top.map((x) => h('div', null, link(`/aps/${encodeURIComponent(x.ap)}/radios/airspace`, x.name), h('span', { class: 'sub mono' }, ` ${Math.round(x.signal)} dBm`))),
			n.heard_by.length > 3 && h('div', { class: 'sub' }, `and ${n.heard_by.length - 3} more`)),
		h('td', null, ago(n.heard_by[0].seen)),
		h('td', null, h('span', { class: `chip ${chip}`, title: means }, label),
			// What a known one is, and until when (0417).
			n.known_as && h('div', { class: 'sub' }, n.known_as, n.known_until && ` · until ${new Date(n.known_until).toLocaleString([], { weekday: 'short', hour: '2-digit', minute: '2-digit' })}`),
			n.clients > 0 && h('div', { class: 'sub' }, `${n.clients} client${n.clients === 1 ? '' : 's'}`),
			n.kind === 'aeolus' && n.ap && h('div', { class: 'sub' }, link(`/aps/${encodeURIComponent(n.ap)}`, ctx.name('locations', n.ap))),
			n.kind !== 'aeolus' && n.kind !== 'other' && knownButton(ctx, at, n, out)));
}

// wire says what the scan radios' wire check found of a network.
function wire(w) {
	const by = (w?.by || []).map((x) => x.name).join(', ');
	if (w?.state === 'on') {
		const v = w.vlans || [];
		return [h('strong', null, 'On your wire'), h('div', { class: 'sub' }, v.length ? `VLAN${v.length > 1 ? 's' : ''} ${v.join(', ')}` : '', by && ` · ${by}`)];
	}
	if (w?.state === 'off') return [h('span', null, 'Not on your wire'), h('div', { class: 'sub' }, `${(w.looks || 0).toLocaleString()} looks`, by && ` · ${by}`)];
	return h('span', { class: 'sub' }, 'Not checked: no scan radio hears it');
}

// knownButton marks a rogue or a suspect known, or forgets a known one. A
// network is marked known by its own entry, rogues.named, here, with what
// it is and for how long (0417); a known one is forgotten from the entry
// that names it, or from rogues.known where that list names it (0106). One
// change, previewed first; it re-versions no AP.
function knownButton(ctx, at, n, out) {
	const fields = at.page.fields;
	const entry = namedOf(fields, n.bssid);
	const f = fields?.['rogues.known'];
	const now = (f?.value ?? []).map((b) => b.toLowerCase());
	// The list names a BSSID whole, or the first bytes of those it covers
	// (0377): a radio's, whose last byte changes with each network it sends.
	const covering = now.find((b) => b.length < 17 && n.bssid.startsWith(`${b}:`));
	const listed = now.includes(n.bssid) || !!covering;
	if (n.kind !== 'known') {
		// One an entry or the list here names that is still a rogue or a
		// suspect is so to an AP below whose folders leave it out, or its
		// entry's time is up: a new entry here helps.
		if (!mayAt('locations', at.node, 'configure')) return null;
		const what = [n.ssid, n.maker].filter(Boolean).join(', ');
		return h('div', null, h('button', { type: 'button', class: 'button small', onclick: () => { out.scrollIntoView({ block: 'nearest' }); markKnown(ctx, out, at.node, n.bssid, what); } }, 'Mark known…'));
	}
	// Known: forget it where it is named. Known by another folder's list,
	// neither here names it, and changing this page helps nothing.
	if (entry && mayAt('locations', entry.from, 'configure'))
		return h('div', null, h('button', { type: 'button', class: 'button small', onclick: () => { out.scrollIntoView({ block: 'nearest' }); forgetNamed(ctx, out, entry, fields); } }, 'Forget…'));
	const node = f?.from ?? at.node;
	if (!listed || !mayAt('locations', node, 'configure')) return null;
	const where = ctx.name('locations', node);
	const there = ctx.trees.locations?.nodes.get(node)?.kind === 'ap' ? 'it' : 'the APs there';
	const go = async () => {
		const value = now.filter((b) => b !== n.bssid && b !== covering);
		const op = { kind: 'set', tree: 'locations', node, path: 'rogues.known', value };
		out.scrollIntoView({ block: 'nearest' });
		const p = await ask(out, op);
		if (!p) return;
		confirm(ctx, out, op, p, [
			h('div', null, h('strong', null, `Forget: ${n.ssid || 'a hidden network'} from ${covering ? `every BSSID that begins ${covering}` : n.bssid}`)),
			h('div', { class: 'sub' }, `Set on ${where}. Heard again by ${there}, it is a rogue or a suspect, and raises an alert.`),
		], []);
	};
	return h('div', null, h('button', { type: 'button', class: 'button small', onclick: go }, 'Forget…'));
}
