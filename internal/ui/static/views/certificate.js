// The manager's certificate and its renewal (0375), under Admin, This manager
// tab, for an admin at the Org: the one it serves and when it ends, the
// next one and which APs hold it, the one before; and the renewal by hand:
// make the next one now, serve it now, drop it, or forget the one before.

import { h } from '../dom.js';
import { get, post } from '../api.js';
import { when } from '../format.js';
import { flash, redrawNow } from '../refresh.js';

// day writes a time as its day; inDays how far off it is.
const day = (t) => String(t).slice(0, 10);
const inDays = (t) => {
	const d = Math.round((new Date(t) - Date.now()) / 86400000);
	return d > 1 ? `in ${d} days` : d === 1 ? 'tomorrow' : d === 0 ? 'today' : `${-d} days ago`;
};

// certificatePanel is the panel. Null for anyone who may not see it, or
// from an older manager.
export async function certificatePanel() {
	let c;
	try {
		c = await get('/v1/system/certificate');
	} catch {
		return null;
	}
	const msg = h('div', { class: 'sub' });
	const act = (action, said, sure, force) => async (e) => {
		if (sure && !window.confirm(sure)) return;
		// The button, kept: after the await the event has none (0443).
		const trigger = e.currentTarget;
		trigger.disabled = true;
		try {
			await post('/v1/system/certificate', force ? { action, force: true } : { action });
			flash(said);
			redrawNow();
		} catch (err) {
			trigger.disabled = false;
			msg.replaceChildren(h('span', { class: 'error' }, err.message));
		}
	};
	const row = (k, ...v) => h('div', { class: 'row' }, h('span', { class: 'key' }, k), h('span', { class: 'value' }, ...v));
	const print = (x) => h('span', { class: 'mono', title: x.fingerprint }, `${x.fingerprint.slice(0, 23)}…`);
	const cur = c.current, next = c.next, prev = c.previous;
	const soon = (new Date(cur.ends) - Date.now()) / 86400000 <= 30;
	const lacking = (c.lacking || []).map((a) => a.name);
	return h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, 'Certificate', h('span', { class: 'note' }, 'What every AP knows this manager by. It is renewed by itself before it ends.'),
			h('span', { class: 'controls' },
				!next && h('button', { type: 'button', class: 'button small', title: 'Make the next certificate now: the APs are given it, and nothing else changes until it is served',
					onclick: act('renew', 'The next certificate is made: the APs are given it as they call.') }, 'Renew now'),
				next && h('button', { type: 'button', class: 'button small', onclick: act('switch', 'The next certificate is served from now on.',
					lacking.length
						? `These APs do not hold the next certificate yet, and will no longer know the manager: ${lacking.join(', ')}. Each is then joined again by hand. Serve it all the same?`
						: 'Serve the next certificate now? Every AP that calls holds it. Your browser will ask about the certificate again, and a script or MCP adapter that pins the old one needs the new one.',
					lacking.length > 0) }, 'Serve it now'),
				next && h('button', { type: 'button', class: 'button small', title: 'Drop the next certificate; the APs let go of it', onclick: act('discard', 'The next certificate is dropped.') }, 'Drop it'))),
		row('Serves', print(cur), h('span', { class: soon ? 'warn' : 'sub' }, ` · ends ${day(cur.ends)}, ${inDays(cur.ends)}`),
			h('span', { class: 'sub', title: when(cur.from) }, ` · for ${cur.names.join(', ')}`)),
		next
			? row('Next', print(next), h('span', { class: 'sub' }, ` · ends ${day(next.ends)}`),
				h('span', { class: lacking.length ? 'warn' : 'sub' }, ` · held by ${c.hold} of the ${c.aps} APs that call`),
				lacking.length > 0 && h('span', { class: 'sub' }, ` · not yet: ${lacking.join(', ')}`),
				h('div', { class: 'sub' }, `Served by itself ${new Date(c.switches) > Date.now() ? `on ${day(c.switches)} once` : 'as soon as'} every AP holds it, and on ${day(c.switches_whoever)} whoever does.`))
			: row('Next', h('span', { class: 'sub' }, `made by itself on ${day(c.renews)}, ${inDays(c.renews)}; the APs are then given it, and it is served a month before this one ends`)),
		c.advertise && row('APs use', h('span', { class: 'mono', title: 'The address APs are told to reach this manager at (aeolus serve -advertise, or AEOLUS_ADVERTISE in serve.env): for a manager behind NAT, a load balancer or Kubernetes. An AP keeps the address it joined with.' }, c.advertise),
			cur.covers
				? h('span', { class: 'sub' }, ' · given to every AP that joins from now on')
				: h('span', { class: 'warn' }, ` · not in this certificate, so an AP that joins is given the address it fetched the installer at. ${
					next?.covers ? 'The next one has it: serve it once every AP holds it.' : next ? 'The next one lacks it too: drop it, then renew.' : 'Renew now makes the next certificate with it.'}`)),
		prev && row('Before', print(prev), h('span', { class: 'sub' }, ` · the APs hold it until it ends, ${day(prev.ends)}, so that a manager put back from an older backup is still known`), ' ',
			h('button', { type: 'button', class: 'button small', title: 'The APs let go of it: for a certificate whose key is no longer trusted',
				onclick: act('forget', 'The certificate before is forgotten.', 'Forget the certificate before? A manager put back from a backup made before the switch is then a stranger to the APs.') }, 'Forget')),
		msg);
}
