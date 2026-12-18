// A network's guest portal (0371): who it let on, on a network's card. The
// APs of the network let clients on themselves and tell the manager, which
// keeps the list for the others and for this: each client, the AP it
// agreed at, since when and until when; and End, which takes one off the
// network on every AP within seconds, to be shown the portal again.
//
// Where the portal takes vouchers (0372), the card has them too: the codes
// a person makes here, so many at once, each good for so long from its
// first use on so many devices; what has become of each; and Revoke.

import { h } from '../dom.js';
import { get, post } from '../api.js';
import { ago, when, lasts } from '../format.js';
import { clientLink } from './journey.js';

const at = (folder, network) => `folder=${encodeURIComponent(folder)}&network=${encodeURIComponent(network)}`;

// fetchSessions reads who a network's portal let on, in the folder it is
// defined in: null where it cannot.
function fetchSessions(folder, network) {
	return get(`/v1/portal/sessions?${at(folder, network)}`).catch(() => null);
}

// fetchVouchers reads a network's vouchers: null where it cannot.
function fetchVouchers(folder, network) {
	return get(`/v1/portal/vouchers?${at(folder, network)}`).catch(() => null);
}

// opener is a card's line that opens to a list: its label, a count that
// load fills, and a button that shows and hides what draw makes of what
// load read.
function opener(label, show, hide, load, count, draw, failed) {
	const box = h('div', null);
	const said = h('span', { class: 'sub' }, '…');
	let open = false;
	const toggle = h('button', { type: 'button', class: 'button small' }, show);
	const read = async () => {
		const r = await load();
		said.textContent = r ? count(r) : '';
		if (open) box.replaceChildren(r ? draw(r, read) : h('div', { class: 'sub' }, failed));
	};
	toggle.onclick = () => {
		open = !open;
		toggle.textContent = open ? hide : show;
		if (open) read(); else box.replaceChildren();
	};
	read();
	return h('div', { class: 'keys' },
		h('div', { class: 'row' }, h('div', { class: 'label' }, label), h('div', { class: 'value' }, said, ' ', toggle)),
		box);
}

// portalBlock is a network card's lines for its portal: its guests, and
// where it takes vouchers, those.
export function portalBlock(ctx, n) {
	return [
		n.fields.portal?.value === 'voucher' && opener('Vouchers', 'Vouchers', 'Hide vouchers', () => fetchVouchers(n.from, n.id),
			(r) => `${r.usable} that still let someone on`, (r, reload) => vouchers(r, reload), 'Cannot read the vouchers.'),
		opener('Portal guests', 'Guests', 'Hide guests', () => fetchSessions(n.from, n.id),
			(r) => `${r.live} let on now`, (r, reload) => guests(ctx, r, reload), 'Cannot read who is let on.'),
	];
}

// run does what a button asks of the manager, says why where it would not,
// and reads the list again.
async function run(msg, path, body, reload, done) {
	msg.textContent = '';
	msg.className = 'sub';
	try {
		const r = await post(path, body);
		done?.(r);
		reload();
	} catch (e) {
		msg.textContent = e.message;
		msg.className = 'sub warn';
	}
}

// guests is those let on now, and those of the last day whose time ran out
// or a person ended.
function guests(ctx, r, reload) {
	const msg = h('div', { class: 'sub' });
	if (!r.sessions.length) return h('div', { class: 'sub' }, 'No one has been let on in the last day.');
	const end = (s) => {
		if (!window.confirm(`End ${s.name || s.mac}'s time on this network? It is shown the portal again, on every AP, within seconds.`)) return;
		run(msg, '/v1/portal/sessions/end', { folder: r.folder, network: r.network, mac: s.mac }, reload);
	};
	const left = (s) => Math.max(0, (new Date(s.until).getTime() - Date.now()) / 1000);
	const rows = r.sessions.map((s) => h('tr', { class: s.live ? null : 'idle' },
		h('td', null, clientLink(s.mac, s.name || s.mac), s.name && h('div', { class: 'sub mono' }, s.mac)),
		h('td', { title: when(s.at) }, ctx.name('locations', s.ap), h('div', { class: 'sub' }, ago(s.at))),
		h('td', { title: when(s.until) }, s.live ? `${lasts(left(s))} more`
			: s.ended_at ? h('span', { class: 'chip idle' }, `ended by ${s.ended_by || 'a person'}`) : h('span', { class: 'sub' }, 'its time ran out'),
			// A card may be narrow: what can be done is under what is said.
			s.live && r.can_end && h('div', null, h('button', { type: 'button', class: 'button small danger', onclick: () => end(s) }, 'End')))));
	return h('div', null,
		h('table', { class: 'list' }, h('tr', null, ['Client', 'Agreed at', 'Let on for'].map((c) => h('th', null, c))), rows),
		msg);
}

// shown is a code as a person reads it out: in two halves.
const shown = (code) => (code ? `${code.slice(0, 4)}-${code.slice(4)}` : '—');

// STATE says what has become of a voucher.
const STATE = { unused: 'not used yet', 'in use': 'in use', 'used up': 'its time ran out', expired: 'never used in its time', revoked: 'revoked' };

// lastMade is the vouchers a person just made, a network: shown above the
// list, to copy and hand out, through the list being read again.
const lastMade = new Map();

// vouchers is a network's vouchers, the latest made first, and the form
// that makes more.
function vouchers(r, reload) {
	const msg = h('div', { class: 'sub' });
	const key = at(r.folder, r.network);
	const fresh = lastMade.get(key);
	const revoke = (v) => {
		if (!window.confirm(`Revoke ${shown(v.code)}? It lets no one on any longer, and ${v.used.length ? 'those it let on are off within seconds' : 'no one has used it'}.`)) return;
		run(msg, '/v1/portal/vouchers/revoke', { folder: r.folder, network: r.network, id: v.id }, reload);
	};
	const usable = (v) => v.state === 'unused' || v.state === 'in use';
	const rows = r.vouchers.map((v) => h('tr', { class: usable(v) ? null : 'idle' },
		h('td', { class: 'mono' }, shown(v.code), v.note && h('div', { class: 'sub' }, v.note)),
		h('td', null, lasts(v.minutes * 60), h('div', { class: 'sub' }, `${v.used.length} of ${v.devices} ${v.devices === 1 ? 'device' : 'devices'}`)),
		h('td', { title: when(v.ends) }, STATE[v.state] || v.state,
			usable(v) && h('div', { class: 'sub' }, v.state === 'unused' ? `to be used by ${when(v.ends)}` : `until ${when(v.ends)}`),
			r.can_edit && usable(v) && h('div', null, h('button', { type: 'button', class: 'button small danger', onclick: () => revoke(v) }, 'Revoke')))));
	// The form that makes more: a line of small boxes that wraps in a
	// narrow card.
	const num = (value, min, max) => h('input', { type: 'number', min, max, step: 1, value, style: { width: '5em', flex: '0 0 5em', 'min-width': '0' } });
	const count = num(10, 1, 200), minutes = num(1440, 5, 43200), devices = num(1, 1, 32), days = num(30, 1, 365);
	const note = h('input', { type: 'text', maxlength: 100, placeholder: 'a note, as who they are for', style: { flex: '1 1 9em', 'min-width': '0' } });
	const word = (text) => h('span', { class: 'sub', style: { flex: '0 1 auto', 'min-width': '0' } }, text);
	const make = () => run(msg, '/v1/portal/vouchers', { folder: r.folder, network: r.network, count: Number(count.value), minutes: Number(minutes.value),
		devices: Number(devices.value), valid_days: Number(days.value), note: note.value }, reload, (res) => lastMade.set(key, res.made));
	return h('div', null,
		fresh && h('div', { class: 'banner info' }, `Made ${fresh.length}, each good for ${lasts(fresh[0].minutes * 60)} from its first use:`,
			h('pre', { class: 'mono' }, fresh.map((v) => shown(v.code)).join('\n'))),
		r.vouchers.length
			? h('table', { class: 'list' }, h('tr', null, ['Code', 'Good for', 'What became of it'].map((c) => h('th', null, c))), rows)
			: h('div', { class: 'sub' }, 'No vouchers yet.'),
		r.can_edit && h('div', { class: 'row' }, h('div', { class: 'label' }, 'Make'),
			h('div', { class: 'value', style: { display: 'flex', 'flex-wrap': 'wrap', gap: '6px', 'align-items': 'center' } },
				count, word('each good for'), minutes, word('minutes, on'), devices, word('device(s), first used within'), days, word('days'), note,
				h('button', { type: 'button', class: 'button small', style: { flex: 'none' }, onclick: make }, 'Make'))),
		msg);
}
