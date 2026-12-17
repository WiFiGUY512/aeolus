// Maintenance (0218) and its test window (0344) on an AP's page: a banner
// while the AP is in maintenance, and Test window… in its heading, which
// holds it still for a test in one change, and ends by itself: on the AP by
// its clock, and on the manager, where the change ends itself (0345) and
// its settings go.

import { h } from '../dom.js';
import { get, post } from '../api.js';
import { flash, hurry, redrawNow } from '../refresh.js';
import { bandName } from '../format.js';
import { ask, confirm } from './confirm.js';

const FOR = [[30, '30 minutes'], [60, '1 hour'], [120, '2 hours'], [240, '4 hours'], [480, '8 hours']];
const PATHS = ['maintenance.on', 'maintenance.until', 'maintenance.why', 'maintenance.hold'];
const HELD = 'no channel or power moves, no steering, no agent updates and no client tests on a schedule';

// untilOf reads maintenance.until: a day and a time in UTC, or a day alone,
// as it begins.
function untilOf(s) {
	if (!s) return null;
	const t = new Date(s.length === 10 ? `${s}T00:00:00Z` : s.replace(/Z$/, ':00Z'));
	return Number.isNaN(t.getTime()) ? null : t;
}

// untilSaid is a time as maintenance.until takes it: UTC, to the minute.
const untilSaid = (t) => t.toISOString().slice(0, 16) + 'Z';

const hhmm = (t) => t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

// left says how long it is until a time, in milliseconds: hours and minutes.
function left(t) {
	const m = Math.max(0, Math.round((t - Date.now()) / 60000));
	return m >= 60 ? `${Math.floor(m / 60)} h ${m % 60} min left` : `${m} min left`;
}

// send makes a change, says so and redraws; one that fails is said in the box.
async function send(box, op, reason, said, path = '/v1/changes') {
	try {
		const res = await post(path, path === '/v1/changes' ? { op, reason } : { ...op, reason });
		hurry(150);
		flash(`${said} Saved as change #${res.change.seq}.`);
		box.replaceChildren();
		redrawNow();
	} catch (e) {
		box.replaceChildren(h('div', { class: 'error' }, e.message));
	}
}

// windowOf is the AP's maintenance as its folders say, now: null where it is
// not in maintenance, or its end has come.
function windowOf(cfg, page) {
	const m = cfg.document?.maintenance;
	if (m?.on !== true) return null;
	const until = untilOf(m.until);
	if (until && !(until > new Date())) return null;
	return { until, why: m.why || '', hold: m.hold === true && until != null, from: page.fields?.['maintenance.on']?.from };
}

// endOf is the change that ends itself (0345) and set maintenance.on at
// node, if the caller may read what ends: its seq, or null.
async function endOf(node) {
	try {
		const { ends } = await get('/v1/ends');
		const e = (ends || []).find((x) => x.steps.some((s) => s.tree === 'locations' && s.node === node && s.path === 'maintenance.on'));
		return e ? e.seq : null;
	} catch {
		return null;
	}
}

// maintenanceBanner says the AP is in maintenance (0218), or in a test
// window (0344) with what it holds, until when; with, for one who may
// change it, a test window's More time and End now.
export function maintenanceBanner(ctx, id, page, cfg, edit, box) {
	const w = windowOf(cfg, page);
	if (!w) return null;
	const end = w.until ? `until ${hhmm(w.until)} (${left(w.until)})` : 'until it is taken off';
	const why = w.why ? `: ${w.why}` : '';
	if (!w.hold) {
		return h('div', { class: 'banner info' }, h('strong', null, 'In maintenance'),
			` ${end}${why}. Its alerts are kept and listed, and none is sent.`);
	}
	const at = w.from || id;
	const where = at !== id ? ` Set at ${ctx.name('locations', at)}: it holds every AP there.` : '';
	// Only what is set where the window is, so the unset takes all of it.
	const set = PATHS.filter((p) => page.fields?.[p]?.from === at);
	return h('div', { class: 'banner info', style: { 'align-items': 'center', gap: '8px', 'flex-wrap': 'wrap' } },
		h('strong', null, 'Test window'),
		h('span', null, ` ${end}${why}. Held still: ${HELD}. Its alerts are kept, and none is sent. It ends by itself.${where}`),
		edit && h('span', { class: 'controls' },
			h('button', { type: 'button', class: 'button small', onclick: async () => {
				const later = new Date(Math.max(w.until.getTime(), Date.now()) + 60 * 60000);
				const said = `The test window now ends at ${hhmm(later)}.`;
				const seq = await endOf(at);
				// Its end moved, and maintenance.until with it, as part of
				// the change, so both go at the end (0345).
				if (seq) {
					send(box, { until: later.toISOString(), tree: 'locations', node: at, values: { 'maintenance.until': untilSaid(later) } },
						'test window one hour longer', said, `/v1/ends/${seq}`);
					return;
				}
				send(box, { kind: 'set', tree: 'locations', node: at, path: 'maintenance.until', value: untilSaid(later) },
					'test window one hour longer', said);
			} }, '1 h more'),
			h('button', { type: 'button', class: 'button small', onclick: async () => {
				const said = 'The test window is over: the AP moves and steers again within a minute.';
				const seq = await endOf(at);
				// Its end now: the window, and what was set with it, put back.
				if (seq) {
					send(box, {}, 'test window ended', said, `/v1/ends/${seq}`);
					return;
				}
				send(box, { kind: 'unset', tree: 'locations', node: at, paths: set }, 'test window ended', said);
			} }, 'End now')));
}

// The test network a test window can put up (0419): its own Services
// folder, named for the AP, under the Services root, with one network.
const TEST_NET = 'testwin';
const SECURITY = [['owe', 'Enhanced Open (OWE): no key, encrypted'], ['open', 'Open: no key, not on 6 GHz']];
const BSSID = /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/;

// testWindowButton is Test window… in an AP's heading (0344), for one who
// may change its settings, where it is not in one already: how long, and
// what for, then held still in one change. More for the test (0419) puts
// what a bench test asks for in the same change, so all of it goes at the
// window's end: a test network of its own, beside the AP's networks or in
// their place; a band's channel set; the scheduled speed tests where they
// are set paused, so nothing else loads the speed server; and, as its own
// entry known until the end (0417), another's test AP the scan radios will
// hear on the wire.
export function testWindowButton(ctx, id, name, cfg, page, box, cls = 'rename head') {
	if (windowOf(cfg, page)?.hold) return null;
	return h('button', { type: 'button', class: `button small ${cls}`, title: `Hold it still for a test: ${HELD}`, onclick: () => {
		const dur = h('select', { 'aria-label': 'For how long' }, FOR.map(([m, label]) => h('option', { value: String(m), selected: m === 60 }, label)));
		const why = h('input', { type: 'text', maxlength: 200, placeholder: 'What is tested, by whom', 'aria-label': 'What for', style: { 'min-width': '260px' } });
		const kit = testKit(ctx, id, page);
		const msg = h('div', { class: 'error' });
		box.replaceChildren(h('div', { class: 'preview', 'data-editing': true },
			h('div', null, h('strong', null, `Test window on ${name}`)),
			h('div', { class: 'sub' }, `Held still: ${HELD}. Its alerts are kept, and none is sent. It ends by itself, by the AP's own clock, whether it reaches the manager or not, and through a sysupgrade; and on the manager, which takes its settings away then.`),
			h('div', { class: 'row' }, 'For ', dur, ' ', why),
			kit.el, msg,
			h('div', { class: 'actions' },
				h('button', { type: 'button', class: 'button primary', onclick: async (e) => {
					const go = e.currentTarget;
					// To the next whole minute, as maintenance.until is said.
					const end = new Date(Math.ceil((Date.now() + Number(dur.value) * 60000) / 60000) * 60000);
					const values = { 'maintenance.on': true, 'maintenance.until': untilSaid(end), 'maintenance.hold': true };
					if (why.value.trim()) values['maintenance.why'] = why.value.trim();
					let more;
					try {
						more = kit.ops(end);
					} catch (err) {
						msg.replaceChildren(err.message);
						return;
					}
					go.disabled = true;
					if (!more.window.length && !more.known) {
						send(box, { kind: 'set', tree: 'locations', node: id, values, until: end.toISOString() },
							`test window for ${dur.selectedOptions[0].textContent}`, `${name} holds still from its next poll, within a minute, until ${hhmm(end)}.`);
						return;
					}
					// The window and what comes with it, one change that ends
					// itself, previewed first: a test network or a channel set
					// restarts radios, and the preview names the APs.
					const radio = more.radio || {};
					const op = more.window.length
						? { kind: 'batch', ops: [...more.window, { kind: 'set', tree: 'locations', node: id, values: { ...values, ...radio } }], until: end.toISOString() }
						: { kind: 'set', tree: 'locations', node: id, values, until: end.toISOString() };
					const p = await ask(box, op);
					if (!p) return;
					confirm(ctx, box, op, p, [
						h('div', null, h('strong', null, `Test window on ${name} until ${hhmm(end)}`)),
						h('ul', { class: 'sub' }, more.said.map((s) => h('li', null, s))),
					], h('div', { class: 'banner warn' }, more.restarts
						? 'A test network or a channel set restarts this AP\'s radios as the window starts and again as it ends: its clients drop for a few seconds and join again, here or on another AP.'
						: 'Nothing restarts.'), () => {
						// Another's test AP, known by an entry of its own (0417)
						// that ends with the window and ten minutes past it.
						if (more.known) post('/v1/changes', { op: more.known }).catch((err) => flash(`The test AP was not marked known: ${err.message}`));
					});
				} }, 'Start'),
				h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel'))));
	} }, 'Test window…');
}

// testKit is More for the test: its fields, folded away until opened, and
// ops(end), what they ask for: window, the ops made with the window and
// ended with it; radio, the AP's own radio fields to set with its
// maintenance; known, a change of its own for another's test AP; said,
// what each is in words; restarts, whether any restarts radios. It throws
// what is missing.
function testKit(ctx, id, page) {
	const bands = (page.hardware?.bands || []).filter((b) => b.aps > 0 || page.node.kind === 'ap');
	const net = h('input', { type: 'checkbox' });
	const ssid = h('input', { type: 'text', maxlength: 32, placeholder: 'SSID', 'aria-label': 'Test network SSID', value: `${(page.node.name || 'ap').toLowerCase().replace(/[^a-z0-9-]+/g, '-').slice(0, 20)}-test` });
	const sec = h('select', { 'aria-label': 'Security' }, SECURITY.map(([v, label]) => h('option', { value: v }, label)));
	const bandBoxes = bands.map((b) => [b.band, h('input', { type: 'checkbox', checked: b.band !== '2g' })]);
	const vlan = h('input', { type: 'number', min: 1, max: 4094, value: 20, 'aria-label': 'VLAN', style: { width: '6em' } });
	const alone = h('input', { type: 'checkbox' });
	const pin = h('input', { type: 'checkbox' });
	const pinBand = h('select', { 'aria-label': 'Band' }, bands.map((b) => h('option', { value: b.band }, bandName(b.band))));
	const pinChan = h('select', { 'aria-label': 'Channel' });
	const pinWidth = h('select', { 'aria-label': 'Width' });
	// 2.4 GHz's 12 and 13 only outside North America, as the channel map has it.
	const country = page.fields?.['system.country']?.value;
	const top2g = country === 'US' || country === 'CA' ? 11 : 13;
	const fillPin = () => {
		const b = bands.find((x) => x.band === pinBand.value);
		pinChan.replaceChildren(...(b?.map?.rows || []).flat().filter((c) => b.band !== '2g' || c <= top2g).map((c) => h('option', { value: String(c) }, String(c))));
		pinWidth.replaceChildren(...(b?.widths || []).filter((w) => w.ok).map((w) => h('option', { value: String(w.width) }, `${w.width} MHz`)));
	};
	pinBand.addEventListener('change', fillPin);
	fillPin();
	// The scheduled speed tests, where they are set for this AP.
	const speed = page.fields?.['assurance.tests.speed'];
	const pause = h('input', { type: 'checkbox' });
	const known = h('input', { type: 'text', maxlength: 17, placeholder: 'BSSID, aa:bb:cc:dd:ee:ff', 'aria-label': 'Test AP BSSID', size: 18 });
	const knownName = h('input', { type: 'text', maxlength: 64, placeholder: 'What it is', 'aria-label': 'Test AP name' });
	const el = h('details', { class: 'testkit' }, h('summary', null, 'More for the test'),
		h('div', { class: 'row' }, h('label', { class: 'tick' }, net, ' A test network'), ' ', ssid, ' ', sec, ' ',
			bandBoxes.map(([b, x]) => h('label', { class: 'tick' }, x, ` ${bandName(b)}`)), ' VLAN ', vlan, ' ',
			h('label', { class: 'tick', title: 'Only the test network on this AP for the window: its own networks go off the air until the end' }, alone, ' in place of its networks')),
		bands.length > 0 && h('div', { class: 'row' }, h('label', { class: 'tick' }, pin, ' Set a channel'), ' ', pinBand, ' ', pinChan, ' at ', pinWidth),
		speed && h('div', { class: 'row' }, h('label', { class: 'tick', title: 'So nothing else loads the speed server meanwhile' }, pause,
			` Pause the scheduled speed tests of ${ctx.name('locations', speed.from) || 'the folder they are set at'}`)),
		h('div', { class: 'row' }, 'Another’s test AP heard on the wire: ', known, ' ', knownName));
	const ops = (end) => {
		const window = [], said = [], radio = {};
		let restarts = false, knownOp = null;
		if (net.checked) {
			const name = ssid.value.trim();
			const on = bandBoxes.filter(([, x]) => x.checked).map(([b]) => b);
			const v = Number(vlan.value);
			if (!name) throw new Error('Give the test network an SSID.');
			if (!on.length) throw new Error('Pick a band for the test network.');
			if (!(v >= 1 && v <= 4094)) throw new Error('A VLAN is 1 to 4094.');
			const folder = `tw-${id.replace(/^ap-/, '').slice(-6)}`;
			const root = ctx.trees.services?.root;
			if (!root) throw new Error('There is no Profiles root to put the test network under.');
			window.push(
				{ kind: 'add-folder', tree: 'services', node: folder, name: `Test window: ${page.node.name}`, parent: root },
				{ kind: 'set', tree: 'services', node: folder, values: {
					[`network.${TEST_NET}.ssid`]: name, [`network.${TEST_NET}.security`]: sec.value, [`network.${TEST_NET}.bands`]: on,
					[`network.${TEST_NET}.transport.primary.type`]: 'vlan', [`network.${TEST_NET}.transport.primary.vlan`]: v } },
				{ kind: 'assign-services', tree: 'locations', node: id, services: alone.checked ? [folder] : [...new Set([...(page.fields?.services?.value || []), folder])] });
			said.push(`Test network ${name} (${sec.value === 'owe' ? 'OWE' : 'open'}) on ${on.map(bandName).join(', ')}, VLAN ${v}, ${alone.checked ? 'in place of the AP\'s own networks' : 'beside the AP\'s own networks'}; its profile goes at the end.`);
			restarts = true;
		}
		if (pin.checked && pinChan.value && pinWidth.value) {
			radio[`radio.${pinBand.value}.channel`] = Number(pinChan.value);
			radio[`radio.${pinBand.value}.width`] = Number(pinWidth.value);
			said.push(`${bandName(pinBand.value)} on channel ${pinChan.value} at ${pinWidth.value} MHz, back to what it was at the end.`);
			restarts = true;
		}
		if (pause.checked && speed) {
			window.push({ kind: 'set', tree: 'locations', node: speed.from, path: 'assurance.tests.speed', value: false });
			said.push(`The scheduled speed tests of ${ctx.name('locations', speed.from)} paused until the end.`);
		}
		const b = known.value.trim().toLowerCase();
		if (b) {
			if (!BSSID.test(b)) throw new Error('A test AP\'s BSSID is six bytes, as aa:bb:cc:dd:ee:ff.');
			const what = knownName.value.trim() || 'A test AP';
			knownOp = { kind: 'set', tree: 'locations', node: id, values: { [`rogues.named.${b}.name`]: what, [`rogues.named.${b}.until`]: untilSaid(end) } };
			said.push(`${b} (${what}) known until the end and ten minutes past it, an entry of its own.`);
		}
		// Radio fields alone are set with the maintenance, in the window.
		if (Object.keys(radio).length && !window.length) window.push({ kind: 'set', tree: 'locations', node: id, values: radio });
		return { window, radio: window.length ? radio : null, known: knownOp, said, restarts };
	};
	return { el, ops };
}
