// The header's Find (0284, 0443): an AP, a site or a client, by its name, ID,
// MAC or address. What matches is listed as it is typed, APs, sites and
// clients apart, each with where it is and what tells it from another of
// the same name; the arrow keys go through the list and Enter opens the one
// picked. Enter with none picked opens a match only where it is the one
// exact match, its whole name, ID, MAC or address; else it shows the list,
// or says there is nothing, in the box, and the page under it stays as it
// is.
//
// What is listed is always of what is in the box now (0444): a change to it
// lets the one picked go, and any search not yet answered, at once; the
// APs and sites for the new words are listed at once, and only the
// manager's clients wait for a pause in the typing. Escape, or leaving the
// box, shuts the list, and an answer that comes after does not open it
// again.

import { h, icon } from './dom.js';
import { get } from './api.js';
import { treeHref } from './words.js';
import { called } from './names.js';
import { ago } from './format.js';

// How many of each kind the list shows.
const EACH = 8;

const MAC = /^([0-9a-f]{2}[:-]){5}[0-9a-f]{2}$/i;

// pathOf is where a Locations node is: the folders it is in, the outermost
// first, the Org left out.
function pathOf(ctx, id) {
	const t = ctx.trees.locations;
	const out = [];
	for (let n = t.nodes.get(t.nodes.get(id)?.parent); n && n.id !== t.root; n = t.nodes.get(n.parent)) out.unshift(n.name);
	return out.join(' › ');
}

// nodesLike is the APs and sites whose name or ID has q in it, the whole
// ones first, each { kind, href, name, path, id, exact }.
function nodesLike(ctx, q) {
	const low = q.toLowerCase();
	return ctx.trees.locations.list
		.filter((n) => n.kind !== 'org' && (n.name.toLowerCase().includes(low) || n.id.toLowerCase().includes(low)))
		.map((n) => ({
			kind: n.kind === 'ap' ? 'ap' : 'site',
			href: n.kind === 'ap' ? `#/aps/${encodeURIComponent(n.id)}` : '#' + treeHref('locations', n.id),
			name: n.name,
			path: pathOf(ctx, n.id),
			id: n.id,
			exact: n.name.toLowerCase() === low || n.id.toLowerCase() === low,
		}))
		.sort((a, b) => Number(b.exact) - Number(a.exact) || a.name.localeCompare(b.name));
}

// clientsLike asks the manager for the clients q finds: by part of a MAC, a
// name a person gave, the name it gives itself, a user or an address.
async function clientsLike(ctx, q) {
	const low = q.toLowerCase();
	const mac = MAC.test(q) ? low.replace(/-/g, ':') : '';
	const { clients } = await get(`/v1/clients?q=${encodeURIComponent(mac || q)}&limit=${EACH}`);
	return (clients || []).map((c) => {
		const name = c.name || called(c.mac, c.host);
		return {
			kind: 'client',
			href: `#/clients/${c.mac}`,
			name: name || c.mac,
			mac: c.mac,
			ap: c.ap_name || c.ap,
			path: c.ap ? pathOf(ctx, c.ap) : '',
			seen: c.last_seen,
			exact: c.mac === (mac || low) || [name, c.host, c.address, c.user].some((x) => x && String(x).toLowerCase() === low),
		};
	});
}

// findBox is the header's Find.
export function findBox(ctx) {
	const list = h('div', { class: 'findlist', id: 'findlist', role: 'listbox', 'aria-label': 'What Find found', hidden: true });
	const input = h('input', {
		type: 'search', name: 'find', placeholder: 'Find an AP, site, client, MAC or address', 'aria-label': 'Find an AP, site or client', autocomplete: 'off',
		role: 'combobox', 'aria-autocomplete': 'list', 'aria-expanded': 'false', 'aria-controls': 'findlist',
	});
	let options = [];
	let active = -1;
	// Each search is numbered: an answer to an older one is let go. listed
	// is the words the list was drawn for.
	let asked = 0;
	let timer = null;
	let listed = null;
	// stop lets go of the search waiting and any not yet answered.
	const stop = () => {
		clearTimeout(timer);
		asked++;
	};
	const close = () => {
		stop();
		list.hidden = true;
		input.setAttribute('aria-expanded', 'false');
		input.removeAttribute('aria-activedescendant');
		active = -1;
		listed = null;
	};
	const pick = (i) => {
		options.forEach((o, n) => o.el.setAttribute('aria-selected', String(n === i)));
		active = i;
		if (i < 0) {
			input.removeAttribute('aria-activedescendant');
			return;
		}
		input.setAttribute('aria-activedescendant', options[i].el.id);
		options[i].el.scrollIntoView({ block: 'nearest' });
	};
	const go = (m) => {
		close();
		input.blur();
		location.hash = m.href;
	};
	const option = (m, i) => {
		const el = h('div', { class: 'findopt', role: 'option', id: `findopt-${i}`, 'aria-selected': 'false' },
			h('div', { class: 'findname' }, m.name, m.exact && h('span', { class: 'chip idle' }, 'exact')),
			h('div', { class: 'sub' }, m.kind === 'client'
				? [h('span', { class: 'mono' }, m.mac), m.ap && ` · last on ${m.ap}`, m.path && ` · ${m.path}`, m.seen && ` · ${ago(m.seen)}`]
				: [m.path || ctx.org, ' · ', h('span', { class: 'mono' }, m.id)]));
		// mousedown, so the box keeps the focus until the page goes.
		el.addEventListener('mousedown', (e) => {
			e.preventDefault();
			go(m);
		});
		el.addEventListener('mousemove', () => { if (active !== i) pick(i); });
		return el;
	};
	// show draws what was found, APs, sites and clients apart; says, where
	// nothing was, so; and why the clients could not be asked, where they
	// could not.
	const show = (q, found, failed, waiting) => {
		const groups = [['ap', 'APs'], ['site', 'Sites'], ['client', 'Clients']];
		// The one picked stays picked as the clients come in for the same
		// words; new words pick none.
		const was = listed === q ? options[active]?.m.href : null;
		listed = q;
		options = [];
		const out = [];
		for (const [kind, label] of groups) {
			const these = found.filter((m) => m.kind === kind).slice(0, EACH);
			if (!these.length) continue;
			out.push(h('div', { class: 'findgroup', role: 'group', 'aria-label': label }, h('h3', { 'aria-hidden': 'true' }, label),
				these.map((m) => {
					const el = option(m, options.length);
					options.push({ m, el });
					return el;
				})));
		}
		if (failed) out.push(h('div', { class: 'findnote error' }, `Clients could not be searched: ${failed}`));
		else if (waiting) out.push(h('div', { class: 'findnote' }, options.length ? 'Looking for clients…' : `Looking for “${q}”…`));
		else if (!options.length) out.push(h('div', { class: 'findnote' }, `Nothing found for “${q}”.`));
		list.replaceChildren(...out);
		list.hidden = false;
		input.setAttribute('aria-expanded', 'true');
		pick(options.findIndex((o) => o.m.href === was));
	};
	// search finds q: the APs and sites at once, the clients as the manager
	// answers. It answers what was found, or null where a newer search took
	// its place, or the list was shut.
	const search = async (q) => {
		const mine = ++asked;
		const nodes = nodesLike(ctx, q);
		show(q, nodes, null, true);
		let clients = [];
		let failed = null;
		try {
			clients = await clientsLike(ctx, q);
		} catch (e) {
			failed = e.message || String(e);
		}
		if (mine !== asked) return null;
		const found = [...nodes, ...clients];
		show(q, found, failed);
		return { found, failed };
	};
	input.addEventListener('input', () => {
		stop();
		const q = input.value.trim();
		if (q.length < 2) {
			close();
			return;
		}
		// The APs and sites for these words now, nothing picked; the
		// clients after a pause.
		show(q, nodesLike(ctx, q), null, true);
		timer = setTimeout(() => search(q), 200);
	});
	input.addEventListener('keydown', (e) => {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			if (list.hidden || !options.length) return;
			e.preventDefault();
			const n = options.length;
			pick(e.key === 'ArrowDown' ? (active + 1) % n : (active - 1 + n) % n);
		} else if (e.key === 'Escape' && !list.hidden) {
			e.preventDefault();
			close();
		}
	});
	input.addEventListener('blur', () => setTimeout(close, 0));
	// Enter: the one picked, of the list for the words in the box; else the
	// one exact match, if there is one and only one; else the list, or that
	// nothing was found.
	const form = h('form', { class: 'find', role: 'search', onsubmit: async (e) => {
		e.preventDefault();
		const q = input.value.trim();
		if (active >= 0 && !list.hidden && listed === q) {
			go(options[active].m);
			return;
		}
		if (!q) return;
		stop();
		const r = await search(q);
		if (!r) return;
		// Where the clients could not be asked, one of them may match as
		// well: the list says so, and nothing is opened.
		const exact = r.found.filter((m) => m.exact);
		if (exact.length === 1 && !r.failed) go(exact[0]);
	} }, icon('search'), input, h('kbd', { title: 'Ctrl K, or ⌘ K, goes to Find from anywhere' }, 'Ctrl K'), list);
	return form;
}
