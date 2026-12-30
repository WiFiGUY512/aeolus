// Renaming a folder or an AP (0076): any 1 to 64 characters. An AP's
// hostname is a setting of its own, which its name does not change (0476).
// Previewed and logged as any change is.

import { h } from '../dom.js';
import { oneOf } from '../words.js';
import { ask, confirm, cancelButton } from './confirm.js';

// renameButton offers to rename node ({ id, name, kind }) in tree, its form
// opening in box.
export function renameButton(ctx, tree, node, box, cls = 'rename') {
	const ap = node.kind === 'ap';
	return h('button', {
		type: 'button', class: `button small ${cls}`,
		title: ap ? 'Rename this AP: its hostname stays as it is' : `Rename this ${oneOf(tree)}`,
		onclick: () => renameForm(ctx, tree, node, box),
	}, 'Rename…');
}

// renameForm asks for a folder's or an AP's new name (0076).
function renameForm(ctx, tree, node, box) {
	const ap = node.kind === 'ap';
	const input = h('input', { type: 'text', value: node.name, maxlength: 64, 'aria-label': `New name for ${node.name}` });
	const out = h('div');
	const msg = h('div', { class: 'error' });
	const review = async () => {
		msg.replaceChildren();
		const name = input.value.trim();
		if (!name || [...name].length > 64) {
			msg.replaceChildren('A name is 1 to 64 characters.');
			return;
		}
		if (name === node.name) {
			msg.replaceChildren('That is its name already.');
			return;
		}
		const op = { kind: 'rename', tree, node: node.id, name };
		const p = await ask(out, op, box);
		if (!p) return;
		confirm(ctx, out, op, p, [
			h('div', null, h('strong', null, 'Rename: '), node.name, ' → ', name),
			ap && h('div', { class: 'sub' }, 'Its hostname does not change: that is set under Settings.'),
		], []);
	};
	input.addEventListener('keydown', (e) => { if (e.key === 'Enter') review(); });
	box.replaceChildren(h('div', { class: 'fieldform', 'data-editing': true },
		h('label', { class: 'field' }, h('span', { class: 'label' }, `New name for ${node.name}`), input),
		msg,
		h('div', { class: 'actions' },
			h('button', { type: 'button', class: 'button primary', onclick: review }, 'Review'),
			cancelButton(box)),
		out));
	input.focus();
	input.select();
}
