// Problems › Alerts of a Locations folder (0099, 0284): what needs attention on the
// APs below it, most urgent first, each a link to its AP. The manager works
// them out on each look from what it has, so one goes when its cause does.
// Below them, the history (0109): each alert of the last day that lasted
// two minutes or more, when it began and how long it lasted. An alert of a
// client's, as one that comes online again and again (0190), opens its
// journey above the list. An AP in maintenance (0218) has its alerts last,
// greyed, said to be in maintenance, and counted apart. Each says itself
// in a few words, its short (0330), and in full a click down.

import { h, link } from '../dom.js';
import { get, post, del } from '../api.js';
import { ago, when } from '../format.js';
import { clientLink } from './journey.js';
import { flash, redrawNow } from '../refresh.js';
import { mayAt } from '../rights.js';
import { markKnown } from './knownmark.js';

const SEVERITY = { critical: ['bad', 'Critical'], warning: ['warn', 'Warning'], info: ['', 'Info'] };

const chip = (s) => h('span', { class: `chip ${SEVERITY[s]?.[0] ?? ''}` }, SEVERITY[s]?.[1] ?? s);

// said is something said in a few words, head, with the rest, more, a click
// down (0330). With no more, head alone.
export function said(head, ...more) {
	return saidBy(null, head, ...more);
}

// saidBy is said with a key of its own, by which it stays open when the
// page is drawn again (folds.js): two APs' alerts may say the same words.
function saidBy(key, head, ...more) {
	if (!more.some(Boolean)) return head;
	return h('details', { class: 'said', 'data-fold': key }, h('summary', null, head), h('div', { class: 'more' }, more));
}

// saidOf is an alert in its few words, and in full a click down, with
// what goes with it, extra; an alert from a manager before shorts, in full.
export const saidOf = (a, ...extra) => (a.short ? saidBy(`${a.ap || ''} ${a.key || ''} ${a.began || ''}`.trim() || null, a.short, a.message, ...extra) : [a.message, ...extra]);

// The client an alert is of, where it is one's (0190, 0233), as a link to
// its journey.
function journey(a) {
	const of = ['rejoins:', 'struggling:'].find((p) => a.key?.startsWith(p));
	const mac = of ? a.key.slice(of.length) : '';
	return mac && h('div', null, clientLink(mac, 'Its journey'));
}

// lasted writes how long an alert lasted: 4 min, 2 h 10 min, 3 d.
function lasted(ms) {
	const m = Math.round(ms / 60000);
	if (m < 60) return `${Math.max(1, m)} min`;
	if (m < 2880) return `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ''}`;
	return `${Math.round(m / 1440)} d`;
}

// inHand is a person's word that they have an alert in hand (0369): who
// and when, with their note, and for one who may, a way to take it back.
function inHand(a, may) {
	const k = a.acknowledged;
	// What went wrong, beside the button, which can be tried again (0443).
	const msg = h('span', { class: 'error' });
	return h('div', { class: 'sub' }, `Acknowledged: ${k.by}, ${ago(k.at)}`, k.note && `: ${k.note}`,
		may && [' ', h('button', { type: 'button', class: 'button small', title: 'It needs attention again, and is sent like any other', onclick: async (e) => {
			const trigger = e.currentTarget;
			trigger.disabled = true;
			msg.replaceChildren();
			try {
				await del(`/v1/alerts/ack?ap=${encodeURIComponent(a.ap)}&key=${encodeURIComponent(a.key)}`);
				redrawNow();
			} catch (err) {
				trigger.disabled = false;
				msg.replaceChildren(` ${err.message}`);
			}
		} }, 'Unacknowledge'), msg]);
}

// acknowledge asks, in an alert's own cell, for a note, and says the
// person has the alert in hand (0369).
function acknowledge(a, cell) {
	const note = h('input', { type: 'text', maxlength: 200, placeholder: 'A note, if you like', 'aria-label': 'A note' });
	const msg = h('span', { class: 'error' });
	const go = async (e) => {
		// The button, kept: after the await the event has none (0443).
		const trigger = e.currentTarget;
		trigger.disabled = true;
		try {
			await post('/v1/alerts/ack', { ap: a.ap, key: a.key, note: note.value.trim() });
			flash(`${a.name}: alert acknowledged. It is no longer counted or sent; its end still is.`);
			redrawNow();
		} catch (err) {
			trigger.disabled = false;
			msg.replaceChildren(err.message);
		}
	};
	cell.replaceChildren(h('span', { 'data-editing': true }, note, ' ',
		h('button', { type: 'button', class: 'button small primary', onclick: go }, 'Acknowledge'), ' ',
		h('button', { type: 'button', class: 'button small', onclick: () => redrawNow() }, 'Cancel'), ' ', msg));
	note.focus();
}

// testSend sends a test alert where the folder's alerts go (0369), and
// says of each place whether it went.
function testSend(id, box) {
	return h('button', { type: 'button', class: 'button small', title: 'Send a test alert to this site’s webhook, ntfy topic and mail addresses', onclick: async (e) => {
		const b = e.currentTarget;
		b.disabled = true;
		box.replaceChildren('Sending…');
		try {
			const r = await post('/v1/notify/test', { node: id });
			const NAMES = { webhook: 'the webhook', ntfy: 'the ntfy topic', email: 'mail' };
			box.replaceChildren(...(r.sent.length ? r.sent.flatMap((s) => [h('span', { class: `chip ${s.sent ? 'ok' : 'bad'}`, title: s.error || null }, `${NAMES[s.to] || s.to}: ${s.sent ? 'sent' : 'not sent'}`),
				!s.sent && h('span', { class: 'sub' }, ` ${s.error} `), ' '])
				: ['Nowhere is set for this site’s alerts to go: Settings, Alerts.']));
		} catch (err) {
			box.replaceChildren(h('span', { class: 'error' }, err.message));
		}
		b.disabled = false;
	} }, 'Send test alert');
}

// alertsTab draws the alerts under id; have, where given, is what the
// manager said of them already.
export async function alertsTab(ctx, id, have) {
	const [res, past] = await Promise.all([
		have || get(`/v1/alerts?under=${encodeURIComponent(id)}`),
		get(`/v1/alerts/history?under=${encodeURIComponent(id)}&hours=24`).catch(() => null), // an older manager has none
	]);
	const list = res.alerts || [];
	const c = res.counts || {};
	const tested = h('span', { class: 'sub' });
	const summary = h('div', { class: 'alertsum' },
		['critical', 'warning', 'info'].map((s) => h('span', { class: `chip ${SEVERITY[s][0]}` }, `${c[s] || 0} ${SEVERITY[s][1].toLowerCase()}`)),
		c.acknowledged > 0 && h('span', { class: 'chip', title: 'Alerts a person has acknowledged: listed and kept, not counted or sent' }, `${c.acknowledged} acknowledged`),
		c.maintenance > 0 && h('span', { class: 'chip', title: 'Alerts of APs in maintenance, and of what happened while one was: listed and kept, never sent' }, `${c.maintenance} in maintenance`),
		// A test of where this folder's alerts go, for one who may set that.
		mayAt('locations', id, 'configure') && h('span', { class: 'controls' }, testSend(id, tested), tested));
	const now = list.length
		? h('section', { class: 'panel' }, summary,
			h('table', { class: 'alerts' },
				h('thead', null, h('tr', null, ['', 'AP', 'What', 'Since', ''].map((t) => h('th', null, t)))),
				h('tbody', null, list.map((a) => {
					const may = mayAt('locations', a.ap, 'actions');
					const act = h('td', { class: 'nowrap' });
					// One that lasts and no one has acknowledged can be.
					if (may && !a.acknowledged && !a.maintenance)
						act.append(h('button', { type: 'button', class: 'button small', title: 'Say you have seen it, with a note if you like: it stays listed, but is no longer counted or sent', onclick: () => acknowledge(a, act) }, 'Acknowledge…'));
					// A rogue or a suspect can be marked known here, by an entry
					// of its own on this folder (0417): a test AP, for a while.
					const bssid = /^(rogue|rogue-wired):([0-9a-f]{2}(:[0-9a-f]{2}){5})$/.exec(a.key || '')?.[2];
					if (bssid && mayAt('locations', id, 'configure'))
						act.append(' ', h('button', { type: 'button', class: 'button small', title: 'Say what it is, and for how long it is known: it then raises no alert', onclick: () => markKnown(ctx, act, id, bssid, /"([^"]*)"/.exec(a.short || '')?.[1] || '') }, 'Mark known…'));
					return h('tr', { class: a.maintenance || a.acknowledged ? 'maint' : a.severity },
						h('td', null, a.maintenance ? h('span', { class: 'chip', title: `${SEVERITY[a.severity]?.[1] ?? a.severity}, not sent: ${a.maintenance_ended ? 'it happened while its AP was in maintenance' : 'its AP is in maintenance'}` }, 'Maintenance')
							: a.acknowledged ? h('span', { class: 'chip', title: `${SEVERITY[a.severity]?.[1] ?? a.severity}, acknowledged` }, 'Acknowledged') : chip(a.severity)),
						h('td', null, link(whereOf(a), a.name)),
						h('td', null, saidOf(a, journey(a), // Of maintenance that is over (0398), it says what happened in it.
						a.maintenance && h('div', { class: 'sub' }, a.maintenance_ended ? `It ${a.maintenance}.` : `Its AP is ${a.maintenance}.`),
							// Its kind, as Settings names it to send none of it (0369).
							a.kind && h('div', { class: 'sub' }, 'Kind: ', h('span', { class: 'mono' }, a.kind))),
						a.acknowledged && inHand(a, may)),
						h('td', { class: 'sub' }, a.since ? ago(a.since) : ''),
						act);
				}))))
		: h('section', { class: 'panel' }, summary, h('p', { class: 'sub' }, 'Nothing needs attention: every AP here is calling in, runs its config, and reports nothing wrong.'));
	return [now, past && historyPanel(past.alerts || [])];
}

// whereOf is the page an alert's name opens: its AP's; or, for a switch's
// (0357), which is the folder's the switches are set at, that folder's
// switches.
function whereOf(a) {
	const at = `/sites/${encodeURIComponent(a.ap)}`;
	return (a.kind || '').startsWith('switch-') ? `${at}/wired/switches` : at;
}

// historyPanel is the alerts of the last day that lasted, newest first:
// each with its AP, what it was, when it began and how long it lasted.
function historyPanel(list) {
	return h('section', { class: 'panel' },
		h('h2', null, 'History', h('span', { class: 'note' }, 'the last 24 hours: each alert that lasted two minutes or more, newest first')),
		list.length
			? h('table', { class: 'alerts' },
				h('thead', null, h('tr', null, ['', 'AP', 'What', 'Began', 'Lasted'].map((t) => h('th', null, t)))),
				h('tbody', null, list.map((a) => h('tr', { class: a.ended ? null : a.severity },
					h('td', null, chip(a.severity)),
					h('td', null, link(whereOf(a), a.name)),
					h('td', null, saidOf(a), a.acked_by && h('div', { class: 'sub' }, `Acknowledged: ${a.acked_by}${a.acked_at ? `, ${when(a.acked_at)}` : ''}${a.ack_note ? `: ${a.ack_note}` : ''}`)),
					h('td', { class: 'sub', title: ago(a.began) }, when(a.began)),
					h('td', { class: 'sub' }, a.ended ? lasted(new Date(a.ended) - new Date(a.began)) : `still, ${lasted(Date.now() - new Date(a.began))}`)))))
			: h('p', { class: 'sub' }, 'No alert lasted in the last 24 hours.'));
}
