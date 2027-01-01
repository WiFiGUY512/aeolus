// The Scan radio part of the Radios tab (0486): what each AP's scan radio is doing
// now, what it is used for, and how often its driver was brought back. An
// AP with none is not listed on a folder; on its own page, that is said.

import { get } from '../api.js';
import { h, link } from '../dom.js';
import { ago, bandName, scanDoing } from '../format.js';
import { radiosOf, upFor } from './sections.js';

const BAD = new Set(['healing', 'waiting', 'missing']);

const upper = (t) => t[0].toUpperCase() + t.slice(1);
const chip = (s) => h('span', { class: `chip ${BAD.has(s.state) || s.networks === 0 ? 'warn' : 'here'}` }, upper(scanDoing(s.state)));
const heard = (s) => (s.networks == null ? 'no look yet' : `${s.networks} network${s.networks === 1 ? '' : 's'}, ${upFor(s.looked_ago ?? 0)} ago`);
const restarts = (s) => (!s.heals ? 'none' : `${s.heals}${s.healed_ago != null ? `, last ${upFor(s.healed_ago)} ago` : ''}${s.heal_failed ? `, ${s.heal_failed} failed` : ''}`);

// coordination says whether AP coordination hears through it (0173).
function coordination(rrm) {
	if (!rrm) return 'off';
	if (rrm.scan_out) return 'not now: out of service, so the serving radios scan';
	return rrm.listens === 'scan-radio' ? 'yes' : rrm.listens === 'serving' ? 'no: the serving radios scan' : 'not reported';
}

// What the survey is doing on an AP that has it on (0490).
const SURVEY = { listening: 'listening now', waiting: 'on', held: 'held: test window', 'no-radio': 'no scan radio', 'no-room': 'no gap between scans',
	'no-channels': 'no DFS channels here', refused: 'refused', stopped: 'not running' };
const SURVEY_BAD = new Set(['no-room', 'refused', 'stopped']);

const listened = (s) => (s < 60 ? `${s} s` : upFor(s));

// surveyPanel is the radar survey (0490): on each AP that has it on or has
// listened lately, each block's time listened and the radar found there.
async function surveyPanel(node, rows, alone) {
	const res = await get(`/v1/radar?under=${encodeURIComponent(node)}`).catch(() => null);
	const by = new Map((res?.aps || []).map((a) => [a.ap, a.blocks]));
	const on = rows.map(({ ap, cfg }) => ({ ap, r: cfg?.condition?.state?.report?.radar, blocks: by.get(ap.id) || [] }))
		.filter((x) => x.blocks.length || (x.r && (alone || x.r.state !== 'no-radio')));
	const lines = on.flatMap(({ ap, r, blocks }) => (blocks.length ? blocks : [null]).map((b, i) => h('tr', null,
		!alone && h('td', null, i === 0 && link(`/aps/${encodeURIComponent(ap.id)}/radios/scan`, ap.name)),
		h('td', null, i === 0 && h('span', { class: `chip ${!r ? 'idle' : SURVEY_BAD.has(r.state) ? 'warn' : 'here'}`, title: r?.why }, r ? SURVEY[r.state] || r.state : 'off')),
		h('td', { class: 'mono' }, b ? (b.low === b.high ? b.low : `${b.low}–${b.high}`) : '—'),
		h('td', { title: b && `${b.looks} times` }, b ? listened(b.seconds) : 'not yet'),
		h('td', null, !b ? '—' : b.hits ? h('span', { class: 'chip warn' }, b.hits) : '0'),
		h('td', { class: 'sub nowrap' }, b?.last_hit ? ago(b.last_hit) : '—'))));
	return h('section', { class: 'panel' },
		h('h2', null, 'Radar survey', h('span', { class: 'note' }, res ? `DFS channels not in use, last ${res.hours / 24} days` : 'could not be read')),
		lines.length
			? h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, !alone && h('th', null, 'AP'), h('th', null, 'Survey'), h('th', { title: 'Listened to together. Radar found closes the whole block, so which of its channels it was on is not known' }, 'Channels'),
					h('th', { title: 'Time spent listening there in all. Radar at any other time is not heard' }, 'Listened'),
					h('th', { title: 'Times radar was found' }, 'Radar'), h('th', null, 'Last radar')),
				lines))
			: h('div', { class: 'sub' }, 'Off. Turn it on under Settings, More settings, Scan radio.'));
}

export async function scanRadioSection(ctx, node, rows, alone) {
	const all = rows.map(({ ap, cfg }) => {
		const state = cfg?.condition?.state;
		return { ap, at: state?.at, report: state?.report, s: state?.report?.scan_radio, radio: radiosOf(cfg).scanning };
	}).filter((x) => x.s);
	if (!all.length) return h('div', { class: 'banner info' }, alone ? 'This AP has no scan radio.' : 'No AP here has a scan radio.');
	const base = (ap) => `/aps/${encodeURIComponent(ap.id)}`;
	if (alone) {
		const { ap, at, report, s, radio } = all[0];
		const row = (label, title, ...body) => h('div', { class: 'row' }, h('div', { class: 'label', title }, label), h('div', { class: 'value' }, body));
		return [h('section', { class: 'panel' },
			h('h2', { class: 'withcontrols' }, 'Scan radio', h('span', { class: 'note' }, at ? `reported ${ago(at)}` : '')),
			row('Now', 'What it is doing as of the last report', chip(s)),
			row('Radio', 'The radio kept for listening. It serves no network', radio ? `${radio.radio}, ${bandName(radio.band)}` : 'not reported'),
			row('Last look', 'Networks heard in its latest full look', heard(s), ' · ', link(`${base(ap)}/radios/airspace`, 'Networks heard')),
			row('AP coordination', 'Whether channel ratings and neighbours come from this radio, so the serving radios need not leave their channel', coordination(report.rrm), ' · ', link(`${base(ap)}/radios/ratings`, 'Ratings')),
			row('Client tests', 'It can join this AP’s networks as a client would. It does not listen meanwhile', s.state === 'lent' ? 'running now' : 'not running', ' · ', link(`${base(ap)}/assurance`, 'Client tests')),
			row('Driver restarts', 'Times airscan bound its driver again because it heard nothing', restarts(s))), await surveyPanel(node, rows, true)];
	}
	return [h('section', { class: 'panel' },
		h('h2', null, 'Scan radios', h('span', { class: 'note' }, `${all.length} of ${rows.length} APs have one`)),
		h('div', { class: 'widetable' }, h('table', { class: 'list' },
			h('tr', null, ['AP', 'Now', 'Radio', 'Last look', 'AP coordination uses it', 'Driver restarts', 'Reported'].map((c) => h('th', null, c))),
			all.map(({ ap, at, report, s, radio }) => h('tr', null,
				h('td', null, link(`${base(ap)}/radios/scan`, ap.name)), h('td', null, chip(s)),
				h('td', { class: 'mono' }, radio ? `${radio.radio} ${bandName(radio.band)}` : '—'), h('td', null, heard(s)),
				h('td', null, coordination(report.rrm)), h('td', null, restarts(s)), h('td', { class: 'sub nowrap' }, at ? ago(at) : '—')))))), await surveyPanel(node, rows, false)];
}
