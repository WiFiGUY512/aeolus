// Client health (0368): the clients of a folder a fault touches, counted
// by cause, each judged where it was heard last by the lines its AP's
// folders set (Settings, Client health). A part of a folder's Clients of
// its own; each count narrows the list to its clients.

import { h, link } from '../dom.js';
import { spanPicker } from '../chart.js';
import { get } from '../api.js';
import { ago, bandName } from '../format.js';
import { clientLink } from './journey.js';
import { redrawNow } from '../refresh.js';

// The hours looked at and the cause picked, kept as the page is drawn again.
const view = { hours: 2, cause: '' };
const HOURS = [[2, '2 hours'], [6, '6 hours'], [24, 'A day']];

// Each cause: what it is called, the chip it wears, and what it means.
export const CAUSES = {
	'no-join': ['Not getting on', 'bad', 'Its latest attempt to get on a network failed.'],
	rejoins: ['Back again and again', 'warn', 'It came online at one AP more times in the last hour than the line set.'],
	weak: ['Weak signal', 'warn', 'The AP it is on hears it at or under the line set, over five minutes or more.'],
	resent: ['Sent again too much', 'warn', 'More of what was sent to it was sent again than the line set, over the minutes it was busy.'],
	slow: ['Slow', 'warn', 'On 5 or 6 GHz, its rate over the minutes it was busy is under the line set.'],
};

const STAGE = { auth: 'authentication', assoc: 'association', signin: 'sign-in', key: 'its key', dhcp: 'DHCP', gateway: 'its gateway', dns: 'DNS', internet: 'the internet' };

// healthTile is the folder's clients a fault touches, for its Overview: how
// many of how many, and the fault that touches the most. Null from a
// manager that does not count them.
export function healthTile(r, base, cell) {
	if (!r) return null;
	const most = (r.causes || []).filter((c) => c.clients).sort((a, b) => b.clients - a.clients)[0];
	return cell('Clients with a fault, 2 h', r.affected ? `${r.affected} of ${r.clients}` : 'none',
		most ? `${CAUSES[most.cause]?.[0] || most.cause}: ${most.clients}` : `of ${r.clients} seen`, r.affected ? 'warn' : '', `${base}/clients/health`);
}

// healthPanel is the health of a folder's clients, id its node.
export async function healthPanel(id) {
	let r;
	try {
		r = await get(`/v1/clients/health?under=${encodeURIComponent(id)}&hours=${view.hours}`);
	} catch (e) {
		return h('section', { class: 'panel' }, h('h2', null, 'Client health'), h('p', { class: 'error pad' }, e.message));
	}
	if (view.cause && !r.causes.some((c) => c.cause === view.cause && c.clients)) view.cause = '';
	const hours = spanPicker(view.hours, (v) => { view.hours = v; redrawNow(); }, HOURS);
	const head = h('h2', null, 'Client health', h('span', { class: 'note' }, `${r.affected} of ${r.clients} clients with a fault`), hours);
	const pick = (cause) => { view.cause = view.cause === cause ? '' : cause; redrawNow(); };
	// The counts, each a button that narrows the list to its clients.
	const counts = h('div', { class: 'nowstrip', role: 'group', 'aria-label': 'Clients by fault' },
		r.causes.map((c) => {
			const [label, cls, what] = CAUSES[c.cause] || [c.cause, '', ''];
			return h('button', { type: 'button', class: `scell${view.cause === c.cause ? ' on' : ''}`, title: what, disabled: !c.clients, 'aria-pressed': view.cause === c.cause ? 'true' : 'false', onclick: () => pick(c.cause) },
				h('div', { class: 'slabel' }, label), h('div', { class: `sbig ${c.clients ? cls : ''}` }, String(c.clients)));
		}));
	const by = (list, said) => (list || []).filter((t) => t.affected).slice(0, 6).map((t) => `${said(t)} ${t.affected} of ${t.clients}`).join(' · ');
	const where = [by(r.by?.band, (t) => bandName(t.key)), by(r.by?.ssid, (t) => t.key), by(r.by?.ap, (t) => t.name || t.key)].filter(Boolean);
	const about = h('p', { class: 'sub pad' }, 'Each client is judged where it was heard last, over the time shown, by the lines its AP’s sites set: ',
		link(`/sites/${encodeURIComponent(id)}/settings`, 'Settings, Client health'), '. A client with a name a person gave it that struggles is an alert too.',
		where.length > 0 && h('span', null, ' With a fault: ', where.join('; '), '.'));
	const rows = r.list.filter((c) => !view.cause || c.causes.includes(view.cause));
	if (!rows.length) return h('section', { class: 'panel' }, head, counts, about, h('p', { class: 'sub pad' }, 'No client here has a fault by these lines.'));
	const num = (v, unit, bad) => (v == null ? h('span', { class: 'sub' }, '—') : h('span', { class: bad ? 'chip warn mono' : 'mono' }, `${v} ${unit}`));
	return h('section', { class: 'panel' }, head, counts, about,
		h('table', { class: 'list wraps' },
			h('tr', null, ['Client', 'On', 'Band', 'Signal', 'Rate', 'Sent again', 'What'].map((t) => h('th', null, t))),
			rows.map((c) => h('tr', null,
				h('td', null, clientLink(c.mac, c.name || c.mac), c.name && h('div', { class: 'sub mono' }, c.mac)),
				h('td', null, h('div', { class: 'nowrap' }, c.ap_name), h('div', { class: 'sub nowrap' }, [c.ssid, `last ${ago(c.last)}`].filter(Boolean).join(' · '))),
				h('td', { class: 'nowrap' }, c.band ? bandName(c.band) : h('span', { class: 'sub' }, '—')),
				h('td', { class: 'nowrap' }, num(c.signal, 'dBm', c.causes.includes('weak'))),
				h('td', { class: 'nowrap' }, num(c.rate != null ? Math.round(c.rate) : null, 'Mbit/s', c.causes.includes('slow'))),
				h('td', { class: 'nowrap', title: c.busy ? `over ${c.busy} busy minute${c.busy === 1 ? '' : 's'}` : null }, num(c.resent != null ? Math.round(c.resent * 100) : null, '%', c.causes.includes('resent'))),
				h('td', null, c.causes.map((k) => {
					const [label, cls, what] = CAUSES[k] || [k, '', ''];
					return [h('span', { class: `chip ${cls}`, title: what }, label), ' '];
				}),
				// Where it stopped, or how often it came back, under the chips.
				(c.stage || c.times > 0) && h('div', { class: 'sub' }, [c.causes.includes('no-join') && c.stage && `stopped at ${STAGE[c.stage] || c.stage}`,
					c.causes.includes('rejoins') && c.times && `${c.times} times in the hour`].filter(Boolean).join(' · ')))))));
}
