// The manager's backups of itself (0374), under Admin, This manager, for
// an admin at the Org: when they are made and how many are kept, each one
// kept, the making of one now, the taking away of a sealed one, and the
// letting go of one. `aeolus restore`, on the manager's host, puts one back.

import { h } from '../dom.js';
import { get, post, del, download } from '../api.js';
import { ago, when } from '../format.js';
import { flash, redrawNow } from '../refresh.js';

// size writes a file's size the short way.
const size = (n) => (n >= 1e9 ? `${(n / 1e9).toFixed(1)} GB` : n >= 1e6 ? `${(n / 1e6).toFixed(1)} MB` : n >= 1e3 ? `${(n / 1e3).toFixed(1)} kB` : `${n || 0} B`);

// backupsPanel is the panel; set, where given, is the button that changes
// when backups are made and their passphrase. Null where the manager keeps none, or for
// anyone who may not see them, or from an older manager.
export async function backupsPanel(set) {
	let b;
	try {
		b = await get('/v1/backups');
	} catch {
		return null;
	}
	if (!b.kept) return null;
	const msg = h('div', { class: 'sub' });
	const make = (records) => async (e) => {
		// The button, kept: after the await the event has none (0443).
		const trigger = e.currentTarget;
		trigger.disabled = true;
		try {
			const made = await post('/v1/backups', records ? { records: true } : {});
			flash(made.making ? 'Making a backup with the records: it takes minutes, and is listed here once made.' : `Made: ${made.name}, ${size(made.size)}.`);
			redrawNow();
		} catch (err) {
			trigger.disabled = false;
			msg.replaceChildren(h('span', { class: 'error' }, err.message));
		}
	};
	const letGo = (k, cell) => {
		cell.replaceChildren(h('span', { 'data-editing': true },
			h('button', { type: 'button', class: 'button small danger', onclick: async (e) => {
				e.currentTarget.disabled = true;
				try {
					await del(`/v1/backups/${encodeURIComponent(k.name)}`);
					flash(`Let go: ${k.name}.`);
					redrawNow();
				} catch (err) {
					cell.replaceChildren(h('span', { class: 'error' }, err.message));
				}
			} }, 'Let go'), ' ',
			h('button', { type: 'button', class: 'button small', onclick: () => redrawNow() }, 'Keep')));
	};
	const take = (k) => async (e) => {
		const button = e.currentTarget;
		button.disabled = true;
		try {
			await download(`/v1/backups/${encodeURIComponent(k.name)}`);
		} catch (err) {
			msg.replaceChildren(h('span', { class: 'error' }, err.message));
		}
		button.disabled = false;
	};
	const row = (k, ...v) => h('div', { class: 'row' }, h('span', { class: 'key' }, k), h('span', { class: 'value' }, ...v));
	const list = b.backups || [];
	return h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, 'Backups', h('span', { class: 'note' }, 'Of this manager: every setting, its sign-ins, and the keys the APs know it by.'),
			h('span', { class: 'controls' },
				set,
				h('button', { type: 'button', class: 'button small', disabled: b.making, onclick: make(false) }, 'Back up now'),
				h('button', { type: 'button', class: 'button small', disabled: b.making, title: 'With what the manager has recorded of the APs and clients: gigabytes, and minutes to make', onclick: make(true) }, 'With the records…'))),
		row('By itself', b.every ? `every ${b.every} hours, the newest ${b.keep} kept` : 'none: only when asked',
			b.every > 0 && b.records && h('span', { class: 'sub' }, ' · with the records')),
		row('Sealed', b.sealed ? 'yes, with the passphrase set: one can be taken away, and is put back with that passphrase'
			: h('span', { class: 'warn' }, 'no: they hold the manager’s keys in the clear, and stay on its host'),
		!b.sealed && h('span', { class: 'sub' }, ' · set a passphrase to take one away')),
		row('Kept in', h('span', { class: 'mono' }, b.dir), h('span', { class: 'sub' }, ' · on the manager’s host; aeolus restore puts one back')),
		b.making && row('Now', h('span', { class: 'chip warn' }, 'making one')),
		b.error && row('Last tried', h('span', { class: 'chip bad' }, 'failed'), ' ', b.error, b.tried && h('span', { class: 'sub' }, ` (${when(b.tried)})`)),
		list.length === 0 ? h('p', { class: 'sub pad' }, 'None yet.') : h('table', { class: 'list' },
			h('tr', null, ['Made', 'Holds', 'Size', ''].map((t) => h('th', null, t))),
			list.map((k) => {
				const cell = h('td', { class: 'nowrap' });
				if (k.sealed) cell.append(h('button', { type: 'button', class: 'button small', title: 'Take this backup away: it is sealed with the passphrase', onclick: take(k) }, 'Download'), ' ');
				cell.append(h('button', { type: 'button', class: 'button small', title: 'Let go of this backup', onclick: () => letGo(k, cell) }, '✕'));
				return h('tr', null,
					h('td', { class: 'nowrap', title: when(k.made) }, ago(k.made)),
					h('td', null, k.records ? 'settings, keys and records' : 'settings and keys', !k.sealed && h('span', { class: 'sub' }, ' · not sealed')),
					h('td', { class: 'num' }, size(k.size)),
					cell);
			})),
		msg);
}
