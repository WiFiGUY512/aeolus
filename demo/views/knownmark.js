// Marking a network known by its own entry (0417): rogues.named.<bssid>,
// with what it is and, for a test AP and the like, until when. Each entry
// is its own, so marking one or forgetting it leaves the others be, and one
// for a while ends by itself: the manager stops taking it as known ten
// minutes past its until. From Networks heard and from a rogue's alert.

import { h } from '../dom.js';
import { ask, confirm, cancelButton } from './confirm.js';

// FOR is how long a network may be marked known for, in minutes; 0 for good.
const FOR = [[0, 'For good'], [60, '1 hour'], [240, '4 hours'], [1440, '1 day'], [10080, '1 week']];

// untilSaid is a time as rogues.named's until takes it: UTC, to the minute.
const untilSaid = (t) => t.toISOString().slice(0, 16) + 'Z';

// markKnown asks, in box, what a network is and for how long it is known,
// then previews and applies the change on node. bssid is the network's;
// what, what to suggest it is called. Its radio, ticked, marks every
// network its radio sends, by the BSSID's first five bytes.
export function markKnown(ctx, box, node, bssid, what) {
	const name = h('input', { type: 'text', maxlength: 64, value: what || '', placeholder: 'What it is: a test AP, the neighbour’s router', 'aria-label': 'What it is', size: 36 });
	const long = h('select', { 'aria-label': 'Known for' }, FOR.map(([m, label]) => h('option', { value: String(m) }, label)));
	const radio = h('input', { type: 'checkbox' });
	const msg = h('span', { class: 'error' });
	const go = async () => {
		const said = name.value.trim();
		if (!said) {
			msg.replaceChildren('Say what it is.');
			name.focus();
			return;
		}
		const key = radio.checked ? bssid.slice(0, 14) : bssid;
		const mins = Number(long.value);
		const values = { [`rogues.named.${key}.name`]: said };
		const until = mins ? new Date(Date.now() + mins * 60000) : null;
		if (until) values[`rogues.named.${key}.until`] = untilSaid(until);
		const op = { kind: 'set', tree: 'locations', node, values };
		const p = await ask(box, op);
		if (!p) return;
		confirm(ctx, box, op, p, [
			h('div', null, h('strong', null, `Mark known: ${said}`), ' ', h('span', { class: 'mono' }, radio.checked ? `every BSSID that begins ${key}` : key)),
			h('div', { class: 'sub' }, `Set on ${ctx.name('locations', node)}. `,
				until ? `Known until ${until.toLocaleString([], { weekday: 'short', hour: '2-digit', minute: '2-digit' })}, and ten minutes past it while the scan radios still hold it; then, heard again, it is a rogue or a suspect.`
					: 'Known for good: it raises no alert. Mark known only a network you know is yours or harmless.'),
		], []);
	};
	box.replaceChildren(h('div', { class: 'markknown', 'data-editing': true },
		name, ' ', long, ' ',
		h('label', { class: 'tick', title: 'Every network its radio sends: a radio gives each of its networks a BSSID that differs in the last byte' }, radio, ' Its radio'), ' ',
		h('button', { type: 'button', class: 'button small primary', onclick: go }, 'Preview'), ' ',
		cancelButton(box), ' ', msg));
	name.focus();
}

// namedOf is the rogues.named entry of a page's fields that names a BSSID,
// whole or by its first five, four or three bytes: {key, name, until, from},
// or null.
export function namedOf(fields, bssid) {
	for (const key of [bssid, bssid.slice(0, 14), bssid.slice(0, 11), bssid.slice(0, 8)]) {
		const f = fields?.[`rogues.named.${key}.name`];
		if (f) return { key, name: f.value, until: fields[`rogues.named.${key}.until`]?.value, from: f.from };
	}
	return null;
}

// forgetNamed previews and applies forgetting a rogues.named entry where
// it is set: its name and its until go together.
export async function forgetNamed(ctx, box, entry, fields) {
	const paths = [`rogues.named.${entry.key}.name`];
	if (fields?.[`rogues.named.${entry.key}.until`]?.from === entry.from) paths.push(`rogues.named.${entry.key}.until`);
	const op = { kind: 'unset', tree: 'locations', node: entry.from, paths };
	const p = await ask(box, op);
	if (!p) return;
	confirm(ctx, box, op, p, [
		h('div', null, h('strong', null, `Forget: ${entry.name}`), ' ', h('span', { class: 'mono' }, entry.key)),
		h('div', { class: 'sub' }, `Set on ${ctx.name('locations', entry.from)}. Heard again, it is a rogue or a suspect, and raises an alert.`),
	], []);
}
