// Moving an AP or a folder to another folder (0076): an AP takes its new
// folder's settings from then on; a folder keeps everything set on it and
// inside it, and what it inherited comes from its new place. Previewed and
// logged as any change is; the preview says which settings the new place's
// locks would drop.

import { h } from '../dom.js';
import { get } from '../api.js';
import { oneOf } from '../words.js';
import { group, value } from '../format.js';
import { ask, confirm, cancelButton } from './confirm.js';
import { networksAt } from './sitenets.js';

// moveButton offers to move node ({ id, name, kind }) in tree to another
// folder, its form opening in box.
export function moveButton(ctx, tree, node, box, cls = 'rename') {
	const ap = node.kind === 'ap';
	return h('button', {
		type: 'button', class: `button small ${cls}`,
		title: ap ? 'Move this AP to another site' : `Move this ${oneOf(tree)}, with everything in it, into another ${oneOf(tree)}`,
		onclick: () => moveForm(ctx, tree, node, box),
	}, 'Move…');
}

// adoptButton is the main thing to do on the page of an AP waiting in New
// APs (0444): it is adopted into a site by a move, as any AP is moved,
// previewed the same way; its form says what the AP is to take there.
export function adoptButton(ctx, node, box) {
	return h('button', {
		type: 'button', class: 'button small primary headbtn', title: 'Put this AP in a site, where it takes the site\'s settings and networks',
		onclick: () => moveForm(ctx, 'locations', { ...node, kind: 'ap' }, box, true),
	}, 'Adopt into a site…');
}

// sitesToAdoptInto lists the sites a new AP can be put in, by their paths.
export function sitesToAdoptInto(ctx) {
	return destinations(ctx, 'locations', {});
}

// destinations lists the folders node can go to in tree, each by its path
// from the Org: not itself or anything inside it, not where it is now, and
// not an isolated folder, such as Landing Zone, or anything inside one.
function destinations(ctx, tree, node) {
	const t = ctx.trees[tree];
	const up = (n, test) => {
		for (let x = n; x; x = t.nodes.get(x.parent)) if (test(x)) return true;
		return false;
	};
	const path = (n) => {
		const names = [];
		for (let x = n; x; x = t.nodes.get(x.parent)) names.unshift(x.name);
		return names.join(' › ');
	};
	const parent = t.nodes.get(node.id)?.parent;
	return t.list
		.filter((n) => n.kind !== 'ap' && n.id !== parent && !up(n, (x) => x.isolated || x.id === node.id))
		.map((n) => ({ id: n.id, path: path(n) }))
		.sort((a, b) => a.path.localeCompare(b.path));
}

// moveForm asks where an AP or a folder is to move to (0076), among the
// folders it may go to; with adopt, an AP out of New APs into its first site
// (0444), its review saying too what it takes there.
function moveForm(ctx, tree, node, box, adopt = false) {
	const ap = node.kind === 'ap';
	const parent = ctx.trees[tree].nodes.get(node.id)?.parent;
	const choices = destinations(ctx, tree, node);
	if (!choices.length) {
		box.replaceChildren(h('div', { class: 'fieldform', 'data-editing': true },
			h('div', { class: 'sub' }, `There is no other ${oneOf(tree)} to move it to.`), h('div', { class: 'actions' }, cancelButton(box))));
		return;
	}
	const select = h('select', { 'aria-label': `New ${oneOf(tree)} for ${node.name}` },
		h('option', { value: '' }, `Choose a ${oneOf(tree)}`),
		choices.map((f) => h('option', { value: f.id }, f.path)));
	const out = h('div');
	const msg = h('div', { class: 'error' });
	// Each review asked, counted: only the last one asked is shown (0446).
	let reviews = 0;
	const review = async () => {
		const mine = ++reviews;
		msg.replaceChildren();
		const dest = choices.find((f) => f.id === select.value);
		if (!dest) {
			msg.replaceChildren(`Choose a ${oneOf(tree)}.`);
			return;
		}
		const op = { kind: 'move', tree, node: node.id, parent: dest.id };
		// Whether this review is the form's now: the last one asked, of the
		// place chosen now. Each answer is let go once it is not, and Apply
		// asks it again before the change is made (0446), so a late answer
		// for a place chosen before never stands for the one chosen now.
		const current = () => mine === reviews && select.value === dest.id && out.isConnected;
		// The site's own page, for the profiles it uses and its own networks,
		// when adopting.
		const [p, there] = await Promise.all([ask(out, op, box), adopt ? get(`/v1/trees/locations/nodes/${encodeURIComponent(dest.id)}`).catch(() => null) : null]);
		if (!p || !current()) return;
		const uses = there?.fields?.services;
		const nets = there ? await networksAt(there, null, false).catch(() => null) : null;
		if (!current()) return;
		const own = (nets?.nets || []).filter((n) => n.site).map((n) => n.fields.ssid?.value || n.id);
		const profiles = uses?.value?.length ? `from ${uses.value.map((x) => ctx.name('services', x)).join(', ')}${uses.origin !== 'self' && uses.from ? `, as ${ctx.name('locations', uses.from)} has it` : ''}` : '';
		const theirs = [profiles, own.length && `its own: ${own.join(', ')}`].filter(Boolean).join('; and ');
		const from = parent ? ctx.name(tree, parent) : '—';
		const removed = p.effect?.removed || [];
		const label = (o) => `${o.node !== node.id ? `${ctx.name(tree, o.node)}: ` : ''}${group(o.path).title} · ${group(o.path).label} (${value(o.path, o.value)})`;
		confirm(ctx, out, op, p, [
			h('div', null, h('strong', null, `${adopt ? 'Adopt' : 'Move'} ${node.name}: `), from, ' → ', dest.path),
			adopt && h('div', { class: 'sub' }, !there ? `It takes the settings ${dest.path} has, and its networks.`
				: `It takes the settings ${dest.path} has, and its networks: ${theirs || 'none yet: it uses no profile and has none of its own'}${nets?.failed?.length ? ' (a profile it uses could not be read just now)' : ''}.`),
			// Asked of the site, not here: it is every AP's there (0487).
			adopt && there && !there.fields?.['system.country'] && h('div', { class: 'sub warn' }, `No country is set for ${dest.path}. Set it in that site’s Settings, under More settings: 6 GHz does not start without it.`),
			adopt && h('div', { class: 'sub' }, 'Its page says when it calls for that config, and when it has applied it.'),
			!ap && h('div', { class: 'sub' }, `Everything set on ${node.name} and inside it stays. What it inherited from ${from} now comes from ${dest.path}.`),
			removed.length > 0 && h('div', null, h('strong', null, 'Dropped, as the new place locks them: '), removed.map(label).join(', ')),
		], [
			h('div', { class: 'sub warn' }, ap
				? 'The AP takes its new site\'s settings as it applies the config. Where its networks or radios differ, its Wi-Fi restarts and its clients drop for a few seconds.'
				: 'Each AP listed takes what it now inherits as it applies the config. Where its networks or radios differ, its Wi-Fi restarts and its clients drop for a few seconds.'),
		], undefined, current);
	};
	box.replaceChildren(h('div', { class: 'fieldform', 'data-editing': true },
		h('label', { class: 'field' }, h('span', { class: 'label' }, `${adopt ? 'Adopt' : 'Move'} ${node.name} into`), select),
		msg,
		h('div', { class: 'actions' },
			h('button', { type: 'button', class: 'button primary', onclick: review }, 'Review'),
			cancelButton(box)),
		out));
	select.focus();
}
