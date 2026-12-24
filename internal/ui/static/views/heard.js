// The Heard tab (0413): the devices the APs heard asking that are on none of
// their networks, that could get online if they did it right. One that
// asks for one of our networks and never joins; one set up with a name no
// AP here has, as an old or misspelled SSID; one that only looks around.
// Those heard in the last quarter hour first, then those that asked for a
// network by name. A device with a private (random) address, as a phone
// looking around makes up, is left out unless ticked.

import { h } from '../dom.js';
import { get } from '../api.js';
import { ago, bandName, plural } from '../format.js';
import { clientLink } from './journey.js';
import { called } from '../names.js';
import { redrawNow } from '../refresh.js';

// The span looked over, and whether private addresses are shown: kept as
// the page is drawn again.
const view = { hours: 24, private: false };
const SPANS = [[1, 'An hour'], [24, 'A day'], [168, 'A week']];

// asks is what a device asked for, a chip each: our networks it named, the
// other names it asked for (what an old or misspelled SSID looks like), and
// any network at all.
function asks(a) {
	return [
		...a.ours.map((n) => h('span', { class: 'chip ok', title: 'One of our networks, by name: it should be able to join' }, n.ssid || n.network)),
		...a.others.map((x) => h('span', { class: 'chip warn', title: 'A name none of our networks has: an old or misspelled SSID, or a network elsewhere' }, x)),
		a.any && h('span', { class: 'chip idle', title: 'It asked for any network: it looks around' }, 'any network'),
	];
}

// heardBy is the AP that heard it best, how strongly and on which channel,
// and how many more heard it.
function heardBy(d) {
	const [a, ...more] = d.aps;
	if (!a) return '';
	const best = a.best != null ? `${a.best} dBm` : '';
	const where = [a.channel != null && `ch ${a.channel}`, bandName(a.band)].filter(Boolean).join(' ');
	return [h('span', null, a.name), h('span', { class: 'sub' }, ` ${[best, where].filter(Boolean).join(' · ')}`),
		more.length > 0 && h('span', { class: 'sub', title: more.map((m) => `${m.name}${m.best != null ? ` ${m.best} dBm` : ''}`).join(', ') }, ` +${more.length} more`)];
}

// wasOn is what is known of its being on before: where and when last, and
// how its attempts went; or that it never was.
function wasOn(d) {
	if (!d.known) return h('span', { class: 'sub' }, 'never on');
	const tries = d.attempts ? ` · ${plural(d.attempts, 'attempt')}${d.failed ? `, ${d.failed} failed` : ''}` : '';
	return h('span', { class: 'sub' }, `last on ${d.last_ap || 'an AP'}, ${ago(d.last_on)}${tries}`);
}

// heardPanel is the tab for the APs below a node.
export async function heardPanel(under) {
	let v;
	try {
		v = await get(`/v1/heard?${new URLSearchParams({ under, hours: String(view.hours), ...(view.private ? { private: '1' } : {}) })}`);
	} catch (e) {
		return h('div', { class: 'error' }, e.message);
	}
	const span = h('select', { 'aria-label': 'Over' }, SPANS.map(([n, t]) => h('option', { value: String(n) }, t)));
	span.value = String(view.hours);
	span.addEventListener('change', () => { view.hours = Number(span.value); redrawNow(); });
	const priv = h('input', { type: 'checkbox', checked: view.private });
	priv.addEventListener('change', () => { view.private = priv.checked; redrawNow(); });
	const row = (d) => h('tr', null,
		h('td', { class: 'nowrap' }, d.now ? h('span', { class: 'chip ok', title: 'Heard in the last quarter hour' }, 'now') : h('span', { class: 'sub' }, ago(d.last))),
		h('td', null, clientLink(d.mac, called(d.mac) || d.name || d.host || d.mac),
			d.mac !== (called(d.mac) || d.name || d.host || d.mac) && h('div', { class: 'sub mono' }, d.mac),
			h('div', { class: 'sub' }, [d.maker, d.kind, d.private && 'private address'].filter(Boolean).join(' · '))),
		h('td', null, h('div', { class: 'chiprow flush' }, asks(d.asks))),
		h('td', null, heardBy(d)),
		h('td', null, wasOn(d)));
	const note = [plural(v.total, 'device'), v.private_hidden > 0 && !view.private && `${v.private_hidden} with private addresses left out`,
		v.online_left_out > 0 && `${v.online_left_out} online left out`].filter(Boolean).join(' · ');
	return h('section', { class: 'panel' },
		h('h2', null, 'Heard, not on', h('span', { class: 'note' }, note)),
		h('div', { class: 'chiprow pad' }, h('label', { class: 'field' }, h('span', { class: 'label' }, 'Over'), span),
			h('label', { class: 'tick' }, priv, ' Private addresses')),
		h('p', { class: 'sub pad' }, 'Asking, on no network: naming one of ours and never joining, asking for a name no AP has, or only looking around. Its page has Live Trace.'),
		v.devices.length
			? h('table', { class: 'list' },
				h('tr', null, ['Heard', 'Device', 'Asks for', 'Heard best by', 'Before'].map((t) => h('th', null, t))),
				v.devices.map(row))
			: h('p', { class: 'sub pad' }, 'None: every device heard asking is on a network, or none was heard.'),
		v.total > v.devices.length && h('p', { class: 'sub pad' }, `The first ${v.devices.length} of ${v.total}.`));
}
