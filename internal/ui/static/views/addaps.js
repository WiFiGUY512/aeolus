// Adding APs from the manager (0474), in the order a person brings one in:
// the manager has found it by itself; they click Adopt, and pick its site;
// it joins, and is put there. The manager signs in to an AP only then: one
// with no password set, as a new OpenWrt has none, is asked for none. An AP
// on another network is looked for at its address. For who may have a shell
// on every AP alone.
//
// The panel is made once and drawn again as it is, so that what was typed
// and picked is still there after the page's own redraw. A password is held
// by its field and nowhere else.

import { h, link } from '../dom.js';
import { get, post, schema } from '../api.js';
import { mayAt } from '../rights.js';
import { redrawNow } from '../refresh.js';
import { sitesToAdoptInto } from './move.js';
import { describe, input } from './edit.js';
import { tip } from '../format.js';

const EVERY = 2000; // ms between looks at the joins under way
const COUNTRY = 'system.country';
const STALE = 20000; // ms after which the page, opened or redrawn, searches again

let panel = null; // the panel, once made: {el, open}

// addAPs is the panel, or false for one who may not sign in to APs.
export function addAPs(ctx) {
	const org = ctx.trees.locations.list.find((n) => n.kind === 'org')?.id;
	if (!mayAt('locations', org, 'shell')) return false;
	panel ||= make();
	panel.open(ctx);
	return panel.el;
}

// make builds the panel and what it does.
function make() {
	const rows = new Map(); // each AP, by address: {found, look, error, ask, busy, add, site, country, port, user, password}
	let sites = [];
	let ctx = null;
	let searching = false;
	let timer = null;
	const said = h('p', { class: 'sub pad' });
	const list = h('div');
	const address = h('input', { type: 'text', placeholder: 'address, or network/24', maxlength: 64, 'aria-label': 'An AP’s address, or a network to search' });

	// know takes what the manager says: what it found, and the joins.
	const know = (r) => {
		const there = new Set(r.found.map((f) => f.address));
		for (const [k, row] of rows) if (!there.has(k) && !row.named && !row.add && !row.look && !row.busy) rows.delete(k);
		for (const f of r.found) if (!f.ap || rows.has(f.address)) rows.set(f.address, Object.assign(rows.get(f.address) || {}, { found: f }));
		let done = false;
		for (const a of r.adding) {
			const row = rows.get(a.address);
			if (!row || (row.add && row.add.state !== 'running' && row.add.began === a.began)) continue;
			done ||= row.add?.state === 'running' && a.state === 'done';
			row.add = a;
		}
		const fresh = r.found.filter((f) => !f.ap).length;
		said.replaceChildren(searching ? 'Scanning…'
			: !r.networks.length ? 'No private network to scan. Enter an AP’s address.'
				: `${fresh ? '' : 'No new APs. '}Scanned: ${r.networks.join(', ')}.`);
		draw();
		if ([...rows.values()].some((x) => x.add?.state === 'running')) follow();
		return done;
	};

	// follow asks how the joins go until none is under way.
	const follow = () => {
		timer ||= setTimeout(async () => {
			timer = null;
			const r = await get('/v1/add').catch(() => null);
			if (!r) follow();
			else if (know(r)) redrawNow();
		}, EVERY);
	};

	// open is run each time the page is drawn: it shows what is known, and
	// searches where that is old.
	const open = async (c) => {
		ctx = c;
		sites = sitesToAdoptInto(c);
		try {
			const r = await get('/v1/add');
			const old = !r.searched || Date.now() - new Date(r.searched) > STALE;
			const search = old && !searching;
			searching ||= old;
			know(r);
			if (!search) return;
			const found = await post('/v1/add/find', { address: '' }).catch(() => get('/v1/add'));
			searching = false;
			know(found);
		} catch (e) {
			searching = false;
			said.replaceChildren(e.message);
		}
	};

	// at looks for an AP at the address typed in.
	const at = async () => {
		const a = address.value.trim();
		if (!a) return;
		one.disabled = true;
		said.replaceChildren(`Scanning ${a}…`);
		try {
			const { found } = await post('/v1/add/find', { address: a });
			if (a.includes('/')) {
				const fresh = found.filter((f) => !f.ap);
				for (const f of fresh) rows.set(f.address, Object.assign(rows.get(f.address) || {}, { found: f, named: true }));
				said.replaceChildren(`${fresh.length || 'No'} new AP${fresh.length === 1 ? '' : 's'} on ${a}.`);
				one.disabled = false;
				draw();
				return;
			}
			const [f] = found;
			const row = Object.assign(rows.get(f.address) || {}, { found: f, named: true, error: '' });
			rows.set(f.address, row);
			address.value = '';
			said.replaceChildren();
			if (!f.ap) look(row);
		} catch (e) {
			said.replaceChildren(e.message);
		}
		one.disabled = false;
		draw();
	};
	const one = h('button', { type: 'button', class: 'button', onclick: at }, 'Scan');

	const login = (row) => ({ address: row.found.address, host_key: row.found.host_key, user: row.user?.value || 'root', password: row.password?.value || '' });

	// look signs in to an AP and reads what it is: with no password first,
	// and with one asked for where that is refused.
	const look = async (row) => {
		Object.assign(row, { busy: true, error: '', add: null });
		draw();
		try {
			row.look = await post('/v1/add/look', login(row));
			// Asked for where the site has none (0487).
			row.country ||= row.look.no_country?.length ? input(COUNTRY, describe(await schema(), COUNTRY)) : null;
			row.ask = false;
		} catch (e) {
			row.look = null;
			// Refused with no password yet given: it has one, and that is all.
			row.error = row.ask || !/refused that user/.test(e.message) ? e.message : '';
			if (/refused that user/.test(e.message) && !row.ask) {
				row.ask = true;
				row.user = h('input', { type: 'text', value: 'root', maxlength: 64, autocomplete: 'off', 'aria-label': 'User' });
				row.password = h('input', { type: 'password', maxlength: 256, autocomplete: 'new-password', placeholder: 'password', 'aria-label': 'Password' });
			}
		}
		row.busy = false;
		draw();
		if (row.ask) row.password.focus();
	};

	// countryOf is the field for the country of the site picked, where that
	// site has none (0487).
	const countryOf = (row) => row.look?.no_country?.includes(row.site?.value) && row.country;

	// adopt has an AP join, and the manager put it in the site picked.
	const adopt = async (row) => {
		const country = countryOf(row) ? row.country.read() : '';
		if (country === undefined) {
			row.error = 'Pick the country the site is in.';
			draw();
			row.country.el.focus();
			return;
		}
		row.busy = true;
		row.error = '';
		draw();
		try {
			await post('/v1/add/join', { ...login(row), uplink: row.port?.value || '', site: row.site?.value || '', name: row.name?.value.trim() || '', country });
			row.add = { state: 'running', step: 'signing in', log: '', ports: [] };
			follow();
		} catch (e) {
			row.error = e.message;
		}
		row.busy = false;
		draw();
	};

	const button = (label, run, main) => h('button', { type: 'button', class: `button small${main ? ' primary' : ''}`, onclick: run }, label);
	const forget = (row) => button('Cancel', () => {
		const { found, named } = row;
		rows.set(found.address, { found, named });
		draw();
	});

	// cells are what is known of an AP, and what to do next.
	const cells = (row) => {
		const f = row.found;
		if (f.ap && !row.add) return [['Already managed: ', link(`/aps/${encodeURIComponent(f.ap)}`, f.name)], null];
		const bad = row.error && h('div', { class: 'error' }, row.error);
		if (row.busy) return ['Signing in…', null];
		const a = row.add;
		if (a) {
			const log = a.log && h('details', null, h('summary', null, 'Log'), h('pre', { class: 'log' }, a.log));
			if (a.state === 'running') return [[`${a.step[0].toUpperCase()}${a.step.slice(1)}…`, log], null];
			if (a.state === 'done') return [['Adopted', a.site && ` into ${ctx.name('locations', a.site)}`, '. ', a.ap && link(`/aps/${encodeURIComponent(a.ap)}`, 'Open AP'), log], null];
			if (a.ports.length) {
				row.port ||= h('select', { 'aria-label': 'Uplink port' }, a.ports.map((p) => h('option', { value: p }, p)));
				return [['Uplink port: ', row.port, bad], [button('Continue', () => adopt(row), true), ' ', forget(row)]];
			}
			return [[h('div', { class: 'error' }, a.error), log], button('Retry', () => look(row))];
		}
		if (row.ask) return [['Login: ', row.user, ' ', row.password, bad], [button('Sign in', () => look(row), true), ' ', forget(row)]];
		if (row.look) {
			const { ap, ready, why, packages } = row.look;
			const it = [h('strong', null, ap.model || ap.board || 'An AP'), h('div', { class: 'sub' }, ap.description || ap.release)];
			if (!ready) return [[it, h('div', { class: 'error' }, `Cannot be adopted: ${why}.`)], [button('Retry', () => look(row)), ' ', forget(row)]];
			row.name ||= h('input', { type: 'text', maxlength: 64, placeholder: 'optional', 'aria-label': 'Name' });
			row.site ||= h('select', { 'aria-label': 'Site', onchange: draw }, sites.map((s) => h('option', { value: s.id }, s.path)));
			return [[it, h('label', { title: 'What Aeolus calls this AP. Its hostname does not change. Empty: its hostname.' }, 'Name ', row.name), ' ', h('label', null, 'Site ', row.site),
				countryOf(row) && [' ', h('label', { title: tip(COUNTRY) }, 'Country ', row.country.el)],
				packages === 'unknown' && h('div', { class: 'sub' }, 'Package feed for this build could not be checked.'),
				row.look.updates[row.site.value] && h('div', { class: 'sub' }, `Firmware is updated to ${row.look.updates[row.site.value]} first (one restart).`),
				ap.no_password && h('div', { class: 'sub' }, 'No root password set.'), bad],
			[button('Adopt', () => adopt(row), true), ' ', forget(row)]];
		}
		return [[f.says || (f.openwrt ? 'OpenWrt' : 'Possibly OpenWrt'), bad], button('Adopt…', () => look(row), true)];
	};

	const draw = () => {
		list.replaceChildren(rows.size ? h('table', { class: 'list adding' }, [...rows.values()].map((row) => {
			const [what, act] = cells(row);
			return h('tr', null, h('td', { class: 'mono addr', title: `SSH host key ${row.found.fingerprint}` }, row.found.address), h('td', null, what), h('td', { class: 'act' }, act));
		})) : '');
	};

	return { open, el: h('section', { class: 'panel' },
		h('h2', null, 'Found on your network', h('span', { class: 'note' }, 'OpenWrt devices not yet managed')),
		said, list,
		h('p', { class: 'sub pad' }, 'Scan an address or a network (/22 to /30): ', address, ' ', one)) };
}
