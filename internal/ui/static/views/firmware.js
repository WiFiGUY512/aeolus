// The firmware the manager keeps for its APs (0361): the sysupgrade images
// an admin gives it, on the Org's Settings tab; and on an AP's page, the
// image it runs, the flashing of another, and what came of the last flash.

import { h, link } from '../dom.js';
import { get, del, post, sendFile } from '../api.js';
import { ago, when, byteSize, releaseName, releaseNames, lasts, bandName, dateTime } from '../format.js';
import { flash, hurry, redrawNow } from '../refresh.js';
import { mayAt } from '../rights.js';
import { UNSET } from './pagesave.js';

// releaseSaid is a release as a person reads it: its version, and its
// revision where the version alone does not tell one build from the next.
function releaseSaid(version, revision) {
	if (!version) return '';
	return /^[0-9]+\.[0-9]+(\.[0-9]+)?$/.test(version) ? version : `${version} ${revision || ''}`.trim();
}

// imageSaid is an image or a build as a person reads it: a port's build by
// its tag (0427), else its release.
const imageSaid = (i) => i.build ? `build ${i.build}` : releaseSaid(i.version, i.revision);

// runsSaid is the image an AP runs, for the line under its name: OpenWrt
// 25.12.5, or OpenWrt SNAPSHOT r38195-7edc67adad.
export function runsSaid(f) {
	const r = f?.runs;
	return r?.version ? `${r.dist || 'OpenWrt'} ${releaseSaid(r.version, r.revision)}` : '';
}

// firmwarePanel is the images the manager keeps, on the Org's Settings
// tab: each with the boards it is for and how many APs run its release, and
// for an admin there, the giving of one and the letting go of one. Null
// where the manager keeps none, as an older one.
export async function firmwarePanel() {
	let f;
	try {
		f = await get('/v1/firmware');
	} catch {
		return null;
	}
	if (!f.kept) return null;
	const msg = h('div', { class: 'sub' });
	const pick = h('input', { type: 'file', hidden: true, 'aria-label': 'A sysupgrade image' });
	const add = h('button', { type: 'button', class: 'button small', title: 'A build’s sysupgrade image. What it is for, it says itself.', onclick: () => pick.click() }, 'Add an image…');
	pick.addEventListener('change', async () => {
		const file = pick.files?.[0];
		if (!file) return;
		if (file.size > f.largest) {
			msg.replaceChildren(h('span', { class: 'error' }, `${file.name} is larger than an image may be, ${byteSize(f.largest)}.`));
			return;
		}
		add.disabled = true;
		msg.replaceChildren(`Sending ${file.name}, ${byteSize(file.size)}…`);
		try {
			const res = await sendFile(`/v1/firmware?name=${encodeURIComponent(file.name)}`, file);
			const i = res.image;
			flash(res.kept ? `Kept: ${imageSaid(i)} for ${i.boards.join(', ')}.` : `The manager keeps that image already: ${imageSaid(i)} for ${i.boards.join(', ')}.`);
			redrawNow();
		} catch (e) {
			add.disabled = false;
			msg.replaceChildren(h('span', { class: 'error' }, e.message));
		}
	});
	const letGo = (i, cell) => {
		cell.replaceChildren(h('span', { 'data-editing': true },
			h('button', { type: 'button', class: 'button small danger', onclick: async (e) => {
				e.currentTarget.disabled = true;
				try {
					await del(`/v1/firmware/${i.sha256}`);
					flash(`Let go: ${imageSaid(i)} for ${i.boards.join(', ')}.`);
					redrawNow();
				} catch (err) {
					cell.replaceChildren(h('span', { class: 'error' }, err.message));
				}
			} }, 'Let go'), ' ',
			h('button', { type: 'button', class: 'button small', onclick: () => redrawNow() }, 'Keep')));
	};
	const rows = (f.releases || []).flatMap((r) => r.images.map((i, n) => {
		const cell = h('td', { class: 'nowrap' });
		if (f.may_add) cell.append(h('button', { type: 'button', class: 'button small', title: 'Let go of this image', onclick: () => letGo(i, cell) }, '✕'));
		return h('tr', null,
			// A port's build by its tag, each build a release of its own
			// (0427), with the OpenWrt it is built on under it.
			h('td', null, n === 0 && [h('strong', null, imageSaid(r)),
				h('div', { class: 'sub' }, [r.dist, r.build ? releaseSaid(r.version, r.revision) : /^[0-9]/.test(r.version) && r.revision].filter(Boolean).join(' · '))]),
			h('td', { class: 'mono' }, i.boards.join(', '), i.compat && h('div', { class: 'sub warn', title: i.compat_message || null }, `config form ${i.compat}: an AP of an older form refuses it`)),
			h('td', { class: 'num' }, byteSize(i.size)),
			h('td', { class: 'sub', title: when(i.added) }, `${ago(i.added)}${i.by ? ` · ${i.by}` : ' · put on its disk'}`),
			h('td', { class: 'num' }, n === 0 ? r.aps || '' : ''),
			cell);
	}));
	const elsewhere = (f.running_only || []).sort((a, b) => b.aps - a.aps);
	return h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, 'Firmware', h('span', { class: 'note' }, 'Images the manager keeps: added here, or fetched from a kind’s list under Firmware by kind of AP. An AP is flashed with one from its own page, under About.'),
			f.may_add && h('span', { class: 'controls' }, add, pick)),
		rows.length ? h('table', { class: 'list' },
			h('tr', null, ['Release', 'For', 'Size', 'Added', 'APs on it', ''].map((c, n) => h('th', { class: n === 2 || n === 4 ? 'num' : null }, c))),
			rows)
			: h('div', { class: 'edit' }, h('div', { class: 'sub' }, f.may_add ? 'None yet. Add a build’s sysupgrade image: which boards it is for and what release it is, it says itself.' : 'None yet.')),
		h('div', { class: 'edit' },
			elsewhere.length > 0 && h('div', { class: 'sub' },
				'APs also run, with no image of it here: ', elsewhere.map((o) => `${releaseName(o.id)} (${o.aps})`).join(', '), '.'),
			msg));
}

// What was last read of how the APs have held up (0396), shown at once
// when the page is drawn again while it is read anew: every minute of
// their radios is read for it, which takes a moment.
let soakRead = null;

// since is how long ago a time was, as a span: 9 days, 3 hours.
const since = (t) => lasts(Math.max(0, (Date.now() - new Date(t).getTime()) / 1000));

// soakRows is each AP's row: the build it runs and since when, the times
// it restarted since, the times a radio's firmware crashed, the minutes
// its radios have no record of, and for how long nothing of that happened.
export function soakRows(aps) {
	return aps.map((a) => {
		// Restarts and gaps in the AP's maintenance (0414) are a test window's
		// or a flash's: said apart, and not counted against the build.
		const restarts = (a.restarts || []).filter((r) => !r.maintenance), held = (a.restarts || []).filter((r) => r.maintenance);
		const crashes = a.fw_crashes || [];
		const missed = (a.radios || []).filter((r) => r.missed > 0);
		const updates = (a.radios || []).reduce((n, r) => Math.max(n, r.at_updates || 0), 0);
		const maint = (a.radios || []).reduce((n, r) => Math.max(n, r.at_maintenance || 0), 0);
		const idle = (a.radios || []).reduce((n, r) => Math.max(n, r.at_idle || 0), 0);
		const now = (a.radios || []).some((r) => (r.gaps || []).some((g) => g.ongoing && !g.maintenance));
		const gaps = (r) => (r.gaps || []).filter((g) => !g.update && !g.maintenance && !g.idle).slice(0, 8)
			.map((g) => `${dateTime(g.at)}: ${g.minutes} min${g.ongoing ? ', and it goes on' : ''}`).join('\n');
		return h('tr', null,
			h('td', null, link(`/aps/${encodeURIComponent(a.ap)}/activity`, a.name || a.ap)),
			h('td', { class: 'mono' }, a.build || releaseName(a.release || '') || '—'),
			h('td', { class: 'nowrap', title: `${when(a.since)}${a.since_is === 'flashed' ? ': it came up on this build' : a.since_is === 'asked' ? ': the time asked' : ': as far back as what is kept of it goes'}` },
				a.since_is === 'record' ? `over ${since(a.since)}` : since(a.since)),
			h('td', { class: 'num', title: [...restarts.map((r) => `${dateTime(r.at)}: ${r.text}`), ...held.map((r) => `${dateTime(r.at)}: ${r.text}, in maintenance`)].join('\n') || null },
				restarts.length ? h('span', { class: 'chip warn' }, String(restarts.length)) : '0', held.length > 0 && h('span', { class: 'sub' }, ` +${held.length} in maintenance`)),
			h('td', { class: 'num', title: crashes.map((c) => `${dateTime(c.at)}: ${c.text}`).join('\n') || null },
				crashes.length ? h('span', { class: 'chip bad' }, String(crashes.length)) : '0'),
			h('td', { title: [updates && `And ${updates} at updates of its agent, which are the record's and not the radio's.`, maint && `And ${maint} in its maintenance: a test window's or a flash's.`, idle && `And ${idle} with no network to have on the air.`].filter(Boolean).join(' ') || null },
				missed.length ? missed.map((r, n) => [n > 0 && ' · ', h('span', { class: `nowrap ${now ? 'error' : 'warn'}`, title: gaps(r) }, `${bandName(r.band)} ${r.missed} min`)]) : 'none'),
			h('td', { class: 'nowrap', title: a.steady_since ? `Since ${when(a.steady_since)}` : now ? null : `It last reported ${when(a.reported)}.` },
				a.steady_since ? since(a.steady_since)
					: now ? h('span', { class: 'chip bad' }, 'a radio sends no minutes') : h('span', { class: 'chip warn' }, 'not heard from')));
	});
}

// held is one AP's soak in numbers (0420): its restarts outside maintenance
// and in it, its radios' firmware crashes, the minutes its radios have no
// record of that are the build's (not at updates, in maintenance or idle,
// 0414), whether one is missing now, the reports the manager refused from
// it since it came up on its build, and how long it has been steady.
function held(a, refused) {
	const restarts = (a.restarts || []).filter((r) => !r.maintenance).length;
	const inMaint = (a.restarts || []).length - restarts;
	const crashes = (a.fw_crashes || []).length;
	const missing = (a.radios || []).reduce((n, r) => n + (r.missed || 0), 0);
	const now = (a.radios || []).some((r) => (r.gaps || []).some((g) => g.ongoing && !g.maintenance));
	const steady = a.steady_since ? (Date.now() - new Date(a.steady_since).getTime()) / 1000 : null;
	const on = (Date.now() - new Date(a.since).getTime()) / 1000;
	return { restarts, inMaint, crashes, missing, now, refused, steady, on };
}

// refusedSince counts the reports-refused alerts (0290) of each AP that
// began at or after it came up on its build, from the alerts' history.
function refusedSince(aps, history) {
	const since = new Map(aps.map((a) => [a.ap, new Date(a.since).getTime()]));
	const out = new Map();
	for (const x of history || [])
		if (x.kind === 'reports-refused' && since.has(x.ap) && new Date(x.began).getTime() >= since.get(x.ap))
			out.set(x.ap, (out.get(x.ap) || 0) + 1);
	return out;
}

// builds is the APs' soaks a build at a time (0420), the most APs first:
// each with its APs and their numbers summed, the shortest time on it and
// the shortest steady, and whether it is clean: no restart outside
// maintenance, no radio crash, no minute missing, no report refused, and
// every AP steady.
function builds(aps, refused) {
	const by = new Map();
	for (const a of aps) {
		const b = a.build || releaseName(a.release || '') || 'unknown';
		if (!by.has(b)) by.set(b, []);
		by.get(b).push({ a, n: held(a, refused.get(a.ap) || 0) });
	}
	return [...by.entries()].map(([build, list]) => {
		const sum = (k) => list.reduce((s, x) => s + x.n[k], 0);
		const steadies = list.map((x) => x.n.steady);
		const t = { build, list, restarts: sum('restarts'), inMaint: sum('inMaint'), crashes: sum('crashes'), missing: sum('missing'), refused: sum('refused'),
			now: list.some((x) => x.n.now), on: Math.min(...list.map((x) => x.n.on)), steady: steadies.includes(null) ? null : Math.min(...steadies) };
		t.clean = !t.restarts && !t.crashes && !t.missing && !t.refused && t.steady != null;
		return t;
	}).sort((x, y) => y.list.length - x.list.length || x.build.localeCompare(y.build));
}

// kitText is the builds' soaks as plain text, a build then its APs, for a
// release's notes or the port's launch kit (0420).
function kitText(list) {
	const lines = [`How the APs hold up, as of ${new Date().toISOString().slice(0, 16)}Z (Aeolus, from each AP's flash to its build):`];
	for (const b of list) {
		lines.push('', `${b.build}: ${b.list.length} AP${b.list.length === 1 ? '' : 's'}, on it ${lasts(b.on)} or more; restarts ${b.restarts}${b.inMaint ? ` (+${b.inMaint} in maintenance)` : ''}, radio firmware crashes ${b.crashes}, radio minutes missing ${b.missing}${b.now ? ' (one missing now)' : ''}, reports refused ${b.refused}; ${b.steady == null ? 'not every AP steady now' : `steady for ${lasts(b.steady)} at least`}.${b.clean ? (b.steady >= DAY ? ' Clean.' : ' Clean so far.') : ''}`);
		for (const { a, n } of b.list)
			lines.push(`- ${a.name || a.ap}${a.board ? ` (${a.board})` : ''}: on it since ${new Date(a.since).toISOString().slice(0, 16)}Z${a.since_is === 'flashed' ? '' : a.since_is === 'record' ? ', as far back as the record goes' : ', as asked'}; restarts ${n.restarts}${n.inMaint ? ` (+${n.inMaint} in maintenance)` : ''}, crashes ${n.crashes}, minutes missing ${n.missing}${n.now ? ' (missing now)' : ''}, refused ${n.refused}; ${n.steady == null ? 'not steady now' : `steady ${lasts(n.steady)}`}.`);
	}
	return lines.join('\n');
}

// DAY is how long, in seconds, every AP of a clean build must have been
// steady for it to be called clean, not clean so far (0420).
const DAY = 86400;

// buildsTable is the soak a build at a time (0420): a row a build, its APs
// in its title, the clean ones said so.
function buildsTable(list) {
	const num = (v, cls) => h('td', { class: 'num' }, v ? h('span', { class: `chip ${cls}` }, String(v)) : '0');
	return h('table', { class: 'list' },
		h('tr', null, ['Build', 'APs', 'On it for', 'Restarts', 'Radio crashes', 'Minutes missing', 'Reports refused', 'Steady for', ''].map((c, n) => h('th', { class: n >= 3 && n <= 6 ? 'num' : null }, c))),
		list.map((b) => h('tr', null,
			h('td', { class: 'mono' }, b.build),
			h('td', { title: b.list.map(({ a }) => a.name || a.ap).join(', ') }, String(b.list.length)),
			h('td', { class: 'nowrap', title: 'The shortest of its APs' }, `${lasts(b.on)}+`),
			h('td', { class: 'num' }, b.restarts ? h('span', { class: 'chip warn' }, String(b.restarts)) : '0', b.inMaint > 0 && h('span', { class: 'sub' }, ` +${b.inMaint} in maintenance`)),
			num(b.crashes, 'bad'),
			h('td', { class: 'num' }, b.missing ? h('span', { class: `chip ${b.now ? 'bad' : 'warn'}` }, String(b.missing)) : '0'),
			num(b.refused, 'warn'),
			h('td', { class: 'nowrap', title: 'The shortest of its APs' }, b.steady == null ? h('span', { class: 'chip warn' }, 'not all steady') : lasts(b.steady)),
			h('td', null, b.clean && h('span', { class: `chip${b.steady >= DAY ? ' ok' : ''}`, title: `No restart outside maintenance, no radio crash, no minute missing, no report refused, and every AP steady${b.steady >= DAY ? ', for a day or more' : ': for less than a day yet'}` },
				b.steady >= DAY ? 'Clean' : 'Clean so far')))));
}

// soakPanel is how the APs have held up on the firmware they run (0396),
// on the Org's Settings tab under the images: null where the manager is
// older than it. A build at a time first (0420), with its numbers summed
// and a copy as text for a release's notes, then each AP. It is drawn with
// what was read last and read anew behind it, so the page does not wait.
export function soakPanel() {
	const body = h('div');
	const copied = h('span', { class: 'sub' });
	let text = '';
	const copy = h('button', { type: 'button', class: 'button small', disabled: true, title: 'Each build and each AP on it, as plain text: for a release\'s notes or the port\'s launch kit', onclick: async () => {
		try {
			await navigator.clipboard.writeText(text);
			copied.replaceChildren(' Copied.');
		} catch {
			body.prepend(h('textarea', { rows: 8, readonly: true, style: { width: '100%' } }, text));
		}
	} }, 'Copy as text');
	const draw = (s, history) => {
		const aps = s?.aps || [];
		const list = aps.length ? builds(aps, refusedSince(aps, history)) : [];
		text = list.length ? kitText(list) : '';
		copy.disabled = !text;
		body.replaceChildren(...(aps.length
			? [buildsTable(list),
				h('table', { class: 'list' },
					h('tr', null, ['AP', 'Build', 'On it for', 'Restarts', 'Radio crashes', 'Minutes missing', 'Steady for'].map((c, n) => h('th', { class: n === 3 || n === 4 ? 'num' : null }, c))),
					soakRows(aps))]
			: [h('div', { class: 'edit' }, h('div', { class: 'sub' }, s ? 'No AP has reported yet.' : 'Reading the APs’ record…'))]));
	};
	draw(soakRead?.s, soakRead?.history);
	const panel = h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, 'How the APs hold up', h('span', { class: 'note' },
			'Since each came up on the build it runs: a build at a time, then each AP: its restarts, its radios’ firmware crashes, the minutes its radios have no record of, and the reports refused.'),
		h('span', { class: 'controls' }, copy, copied)),
		body);
	Promise.all([get('/v1/firmware/soak'), get('/v1/alerts/history?hours=720').then((x) => x.alerts || [], () => [])]).then(([s, history]) => {
		soakRead = { s, history };
		draw(s, history);
	}).catch(() => {
		if (!soakRead) panel.remove();
	});
	return panel;
}

const ASKED = {
	asked: ['', 'asked'], refused: ['bad', 'not flashed'], expired: ['warn', 'not taken up'], flashing: ['warn', 'flashing'],
	flashed: ['ok', 'flashed'], 'not-taken': ['bad', 'did not take'], 'not-back': ['bad', 'not back'],
};

// asked is the last flash asked of an AP, in a line: what was asked, by
// whom, and what came of it.
function asked(a, runs) {
	if (!a) return null;
	const [cls, word] = ASKED[a.state] || ['', a.state];
	const rel = releaseName(a.release || '');
	const more = a.state === 'refused' ? a.result
		: a.state === 'expired' ? 'the AP did not take it up within ten minutes'
			: a.state === 'flashing' ? 'it said it flashes; it is back in a few minutes'
				: a.state === 'not-taken' ? `it runs ${runs}, not what was asked`
					: a.state === 'not-back' ? 'it has not been heard from since it said it flashes'
						: a.state === 'asked' ? 'it fetches the image and checks it first' : '';
	return h('div', { class: 'sub' }, h('span', { class: `chip ${cls}` }, word), ` ${rel} · ${ago(a.at)} · ${a.actor}`, more && ` · ${more}`);
}

// flashAsk asks in box whether the AP is to flash itself, and with which
// of the releases there is an image of for its board.
function flashAsk(box, id, name, fw, clients) {
	const fits = fw.fits || [];
	const first = fits.find((x) => !x.runs) || fits[0];
	const pick = h('select', { 'aria-label': 'The release to flash' }, fits.map((x) => h('option', { value: x.release, selected: x === first },
		`${imageSaid(x)}${x.build ? ` · ${releaseSaid(x.version, x.revision)}` : ''}${x.runs ? ' · it runs this now' : ''}`)));
	const note = h('div', { class: 'sub warn' });
	const sync = () => {
		const x = fits.find((y) => y.release === pick.value);
		note.replaceChildren(x?.compat ? `This image is of config form ${x.compat}: an AP whose config is of an older form refuses it, and is not flashed.` : '');
		note.hidden = !x?.compat;
	};
	pick.addEventListener('change', sync);
	sync();
	box.replaceChildren(h('div', { class: 'preview', 'data-editing': true },
		h('div', null, h('strong', null, `Flash ${name}?`)),
		h('div', null, pick),
		h('div', { class: 'sub warn' }, `Off the air, and its wired clients cut off, for a few minutes${clients ? `: ${clients} client${clients === 1 ? ' is' : 's are'} on it now` : ''}.`),
		h('div', { class: 'sub' }, 'It checks the image first, and flashes only one that came whole and that its own sysupgrade takes. Its config is kept.'),
		note,
		h('div', { class: 'actions' },
			h('button', { type: 'button', class: 'button danger', onclick: async (e) => {
				e.currentTarget.disabled = true;
				const x = fits.find((y) => y.release === pick.value);
				try {
					await post(`/v1/aps/${encodeURIComponent(id)}/firmware`, { release: pick.value, again: !!x?.runs });
					box.replaceChildren();
					hurry(600);
					flash(`Flash: asked of ${name}. It fetches and checks the image, then restarts into it.`);
					redrawNow();
				} catch (err) {
					box.replaceChildren(h('div', { class: 'error' }, err.message));
				}
			} }, 'Flash'),
			h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel'))));
}

// kindFirmware says whether a path names the releases one kind of AP runs
// (0425): boards.<board>.system.firmware.releases.
export const kindFirmware = (p) => /^boards\.[^.]+\.system\.firmware\.releases$/.test(p);

// kindsPanel is the firmware of each kind of AP at a Locations node (0425),
// on its Settings tab: a line a kind, with its APs, what they run now, and
// a pulldown of the releases the manager keeps an image of for its board,
// to name the one they run here. On an AP's page it is the AP's own: one
// named there is its alone. What is picked is a draft of the page's save.
// Null where the manager keeps no firmware, or no kind of AP is here.
export async function kindsPanel(ctx, here, page, save) {
	let k;
	try {
		k = await get(`/v1/firmware/kinds?at=${encodeURIComponent(here)}`);
	} catch {
		return null;
	}
	const kinds = k.kinds || [];
	if (!kinds.length) return null;
	const isAP = page.node.kind === 'ap';
	const root = here === ctx.trees.locations.root;
	const name = (id) => ctx.name('locations', id);
	// What a kind runs by what is named: the first of the releases with an
	// image for its board, which the manager says.
	// A port's build is said by its tag.
	const said = (r, kind) => {
		const build = kind.offers.find((o) => o.id === r?.release)?.build;
		return r?.release ? (build ? `build ${build}` : releaseName(r.release))
			: r?.releases?.length ? `${r.releases.map(releaseName).join(', ')}, none with an image for it`
				: isAP ? 'keeps what it runs' : 'each keeps what it runs';
	};
	const KEEP = '\u0000keep', FETCH = '\u0000fetch:';
	// A kept release, as an option: a port's build by its tag, which says
	// it; a release by its version.
	const keptOption = (o) => h('option', { value: o.id, title: `${o.dist || 'OpenWrt'} ${releaseSaid(o.version, o.revision)}` }, o.build ? `build ${o.build}` : releaseSaid(o.version, o.revision));
	const rows = kinds.map((kind) => {
		const set = kind.here; // null, unset; [], keep what it runs; or the releases
		const initial = set == null ? '' : set.length === 0 ? KEEP : set.length === 1 ? set[0] : JSON.stringify(set);
		const offered = new Set(kind.offers.map((o) => o.id));
		const sel = h('select', { 'aria-label': `The firmware ${kind.model || kind.board} runs here`, style: { maxWidth: '100%' } },
			h('option', { value: '' }, root ? 'Keep what each runs' : `As ${kind.above ? name(kind.above.from) : 'above'}: ${said(kind.above, kind)}`),
			!root && h('option', { value: KEEP }, isAP ? 'Keep what it runs' : 'Keep what each runs'),
			kind.offers.map(keptOption),
			// One named that the manager no longer keeps, one named without
			// its build (any build of it, 0427), or a list named by hand,
			// is shown as it is, to be changed.
			set?.length === 1 && !offered.has(set[0]) && h('option', { value: set[0] }, kind.offers.some((o) => releaseNames(set[0], o.id))
				? `${releaseName(set[0])}, any build of it`
				: `${releaseName(set[0])} (no image of it for this kind now)`),
			set?.length > 1 && h('option', { value: initial }, `${set.map(releaseName).join(', ')} (the first with an image)`));
		sel.value = initial;
		sel.disabled = !save || !!kind.held;
		const read = () => {
			if (sel.value === initial) return {};
			const v = sel.value === '' ? UNSET : sel.value === KEEP ? [] : sel.value.startsWith('[') ? JSON.parse(sel.value) : [sel.value];
			return { [kind.path]: v };
		};
		const runs = Object.entries(kind.runs || {}).sort((a, b) => b[1] - a[1]);
		const note = h('div', { class: 'sub' }, !kind.offers.length && (k.may_fetch
			? 'No image kept for it yet: fetch one from the list.'
			: 'No image for it yet: add one on the Org’s Settings, under Firmware.'));
		const tr = h('tr', null,
			h('td', null, kind.model || kind.board, kind.model && h('div', { class: 'sub mono' }, kind.board)),
			!isAP && h('td', { class: 'num' }, String(kind.aps)),
			h('td', null, runs.length ? runs.map(([rel, n], i) => [i > 0 && ', ', h('span', { class: 'mono' }, releaseName(rel)), !isAP && ` (${n})`]) : h('span', { class: 'sub' }, 'not said')),
			h('td', null, sel,
				kind.held && h('div', { class: 'sub' }, `Locked at ${name(kind.held)}`),
				note));
		return { kind, sel, read, initial, tr, note, offered, last: initial };
	});
	const part = save && {
		changes: () => Object.assign({}, ...rows.map((r) => r.read())),
		dirty: () => rows.some((r) => r.sel.value !== r.initial),
		blocked: () => false,
		undo: () => { for (const r of rows) r.sel.value = r.last = r.initial; },
		summary: () => [],
	};
	if (save) save.register(part);
	// What the manager's sources offer for each kind and it does not keep
	// (0426), for an admin at the Org: picked, it is fetched, and is then
	// the release picked.
	const fetchOne = async (r, o) => {
		const label = o.build ? `build ${o.build}` : releaseSaid(o.version, o.revision);
		r.sel.value = r.last;
		r.sel.disabled = true;
		// The page is not drawn again under it while it fetches.
		r.note.setAttribute('data-editing', '');
		r.note.replaceChildren(`Fetching ${label}${o.size ? `, ${byteSize(o.size)},` : ''} from ${o.source}…`);
		try {
			const res = await post('/v1/firmware/fetch', { board: r.kind.board, target: r.kind.target || '', sha256: o.sha256 });
			const i = res.image;
			// Its release's name, a port's by its build (0427).
			const id = res.release || `${i.version}-${i.revision}`;
			r.fetchable.delete(o.sha256);
			[...r.sel.options].find((x) => x.value === FETCH + o.sha256)?.remove();
			const group = r.sel.querySelector('optgroup');
			if (group && !group.children.length) group.remove();
			if (!r.offered.has(id)) {
				const opt = keptOption({ id, dist: i.dist, version: i.version, revision: i.revision, build: i.build });
				if (group?.isConnected) r.sel.insertBefore(opt, group);
				else r.sel.append(opt);
				r.offered.add(id);
				r.kind.offers.push({ id, build: i.build });
			}
			r.sel.value = r.last = id;
			r.note.replaceChildren(`Fetched ${label}: picked, not saved yet.`);
			save?.changed(part);
		} catch (e) {
			r.note.replaceChildren(h('span', { class: 'error' }, e.message));
		} finally {
			r.note.removeAttribute('data-editing');
			r.sel.disabled = !save || !!r.kind.held;
		}
	};
	for (const r of rows) {
		r.sel.addEventListener('change', () => {
			if (r.sel.value.startsWith(FETCH)) {
				const o = r.fetchable?.get(r.sel.value.slice(FETCH.length));
				if (o) fetchOne(r, o);
				else r.sel.value = r.last;
				return;
			}
			r.last = r.sel.value;
			save?.changed(part);
		});
		if (!k.may_fetch || !save || r.kind.held) continue;
		get(`/v1/firmware/catalog?board=${encodeURIComponent(r.kind.board)}&target=${encodeURIComponent(r.kind.target || '')}`).then((c) => {
			// Each release once: the newest image of it a source offers.
			const fresh = new Map();
			for (const o of c.offers || [])
				if (!o.kept && !r.offered.has(o.release) && ![...fresh.values()].some((x) => x.release === o.release)) fresh.set(o.sha256, o);
			r.fetchable = fresh;
			if (fresh.size) r.sel.append(h('optgroup', { label: 'Fetch, then run' }, [...fresh.values()].map((o) =>
				h('option', { value: FETCH + o.sha256, title: `${o.source}: ${o.name}` },
					// OpenWrt's older releases say no size.
					`${o.build ? `build ${o.build}` : releaseSaid(o.version, o.revision)}${o.testing ? ' · testing' : ''}${o.size ? ` · ${byteSize(o.size)}` : ''}`))));
			if ((c.failed || []).length) r.note.append(h('div', { class: 'warn', title: c.failed.join('\n') }, `A source could not be asked: ${c.failed[0]}`));
		}).catch(() => {});
	}
	return h('section', { class: 'panel' },
		h('h2', null, isAP ? 'Its firmware' : 'Firmware by kind of AP', h('span', { class: 'note' }, isAP
			? 'The release it runs. Named here, it is its own, whatever its folders name for its kind; the manager flashes it in its hours.'
			: 'The release each kind of AP here runs. The manager flashes an AP that runs another in its hours, one at a time; an AP may name its own on its page.')),
		h('table', { class: 'list' },
			h('tr', null, ['Kind', !isAP && 'APs', 'Runs now', 'Runs here'].filter(Boolean).map((c) => h('th', { class: c === 'APs' ? 'num' : null }, c))),
			rows.map((r) => r.tr)));
}

const ROLLOUT = {
	unknown: ['idle', 'not known'], 'no-image': ['idle', 'no image'], current: ['ok', 'current'], waiting: ['warn', 'waits'], asked: ['warn', 'asked'],
	flashing: ['warn', 'flashing'], settling: ['warn', 'settling'], refused: ['bad', 'refused'], 'not-taken': ['bad', 'did not take'], 'not-back': ['bad', 'not back'],
};

// rolloutSays is how an AP stands in its folders' rollout (0367), in
// words: what it should run, and what it waits for or why it was not
// flashed.
function rolloutSays(ro) {
	const rel = ro.release ? releaseName(ro.release) : (ro.releases || []).map(releaseName).join(', ');
	const more = ro.why || (ro.state === 'waiting' ? 'it is flashed next'
		: ro.state === 'asked' ? 'it fetches the image and checks it'
			: ro.state === 'flashing' ? 'it is back in a few minutes'
				: ro.state === 'settling' ? 'it is back; the next is flashed once it has been up ten minutes' : '');
	return [`It should run ${rel}`, more].filter(Boolean).join(': ');
}

// rolloutChip is an AP's standing in its folders' rollout (0367), for a
// list of APs: nothing where its folders name no release, or it runs it.
export function rolloutChip(fw) {
	const ro = fw?.rollout;
	if (!ro || ro.state === 'current') return null;
	const [cls, word] = ROLLOUT[ro.state] || ['', ro.state];
	return h('span', { class: `chip ${cls}`, title: rolloutSays(ro) }, `firmware ${word}`);
}

// rolloutLine is the same on the AP's own page, said in full, with where
// the releases are named.
function rolloutLine(ro, nameOf, id) {
	if (!ro) return null;
	const [cls, word] = ROLLOUT[ro.state] || ['', ro.state];
	return h('div', { class: 'sub' }, h('span', { class: `chip ${cls}` }, word), ` ${rolloutSays(ro)}`,
		ro.from && (ro.from === id ? ' · its own, named on its Settings' : ` · named at ${nameOf(ro.from)}`));
}

// firmwareRows are an AP's firmware in its About: the image it runs, with
// its build and kernel; how it stands in its folders' rollout (0367); for
// one who may flash it, where the manager has an image for its board,
// Flash…, which asks in box; and the last flash asked of it. Nothing where
// it has not said which image it runs and its folders name none.
export function firmwareRows(id, name, fw, clients, box, nameOf) {
	const r = fw?.runs;
	if (!r) return fw?.rollout ? [h('dt', null, 'Firmware'), h('dd', null, 'not said by its agent', rolloutLine(fw.rollout, nameOf, id))] : null;
	const can = (fw.fits || []).length > 0 && mayAt('locations', id, 'aps');
	return [h('dt', null, 'Firmware'), h('dd', null,
		`${r.dist || 'OpenWrt'} ${r.version}`, h('span', { class: 'mono' }, ` ${r.revision}`),
		can && [' ', h('button', { type: 'button', class: 'button small', title: 'Flash it with an image the manager keeps for its board', onclick: () => flashAsk(box, id, name, fw, clients) }, 'Flash…')],
		(r.build || r.kernel) && h('div', { class: 'sub' }, [r.build && `build ${r.build}`, r.kernel && `kernel ${r.kernel}`].filter(Boolean).join(' · ')),
		rolloutLine(fw.rollout, nameOf, id),
		asked(fw.asked, imageSaid(r)))];
}
