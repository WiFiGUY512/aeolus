// Gateway profiles (0481): a way out to the internet, set once and put on an
// interface of any AP. They are listed under Profiles, and each has a page:
// its settings, the interfaces that have it, and the sites with settings of
// their own of it.

import { h, link } from '../dom.js';
import { get } from '../api.js';
import { flash } from '../refresh.js';
import { value } from '../format.js';
import { ask, confirm } from './confirm.js';
import { pageSave, UNSET } from './pagesave.js';
import { field, pickFrom, returnChoices, returns, HOW_PROFILE, idFor } from './gateway.js';

const at = (id) => `/gateway-profiles/${encodeURIComponent(id)}`;
const howWords = (v) => HOW_PROFILE.find(([k]) => k === (v || 'automatic'))[1];
const usedBy = (lib, id) => (lib.exits || []).filter((e) => e.profile === id && (e.use === 'gateway' || e.use === 'backup'));

// gatewayProfilesPanel lists them, at the top of Profiles.
export async function gatewayProfilesPanel() {
	const lib = await get('/v1/library').catch(() => null);
	if (!lib) return null;
	const list = [];
	for (const g of lib.gateways || []) if (!list.some((x) => x.id === g.id)) list.push(g);
	return h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, h('span', { class: 'title' }, 'Gateway profiles'),
			h('span', { class: 'note' }, 'how a gateway reaches the internet: put on a port or modem'),
			lib.gateways_edit && h('span', { class: 'controls' }, h('a', { class: 'button small', href: '#/gateway-profiles/new' }, 'New gateway profile…'))),
		list.length === 0 ? h('div', { class: 'empty' }, 'None yet.')
			: h('table', { class: 'list' },
				h('tr', null, ['Gateway profile', 'Address from the provider', 'Used on'].map((c) => h('th', null, c))),
				list.map((g) => h('tr', null,
					h('td', null, link(at(g.id), g.values.name || g.id)),
					h('td', null, howWords(g.values.how)),
					h('td', null, usedBy(lib, g.id).length || h('span', { class: 'sub' }, 'nothing yet'))))));
}

// gatewayProfilePage is one of them, or a new one.
export async function gatewayProfilePage(ctx, id) {
	const lib = await get('/v1/library');
	const fresh = id === 'new' && !lib.gateways.some((g) => g.id === 'new');
	const all = lib.gateways.filter((g) => g.id === id);
	const g = fresh ? { at: ctx.trees.locations.root, values: {}, can_edit: lib.gateways_edit } : all[0];
	if (!g) return { main: [h('div', { class: 'banner info' }, `No Gateway profile ${id} that you can view.`)] };
	const v = g.values;
	const used = fresh ? [] : usedBy(lib, id);
	const box = h('div', { class: 'edit flush' });
	const draft = () => ({ name: v.name || '', how: v.how || 'automatic', apn: v.apn || '', back: String(v.go_back ?? 5), check: (v.check || []).join(', ') });
	let d = draft();
	const start = JSON.stringify(d);
	const save = g.can_edit && pageSave(ctx, 'locations', g.at);
	const body = h('div');
	const key = () => (fresh ? idFor(d.name, new Set(['new', ...lib.gateways.map((x) => x.id)])) : id);
	const part = {
		changes: () => {
			const out = {};
			const put = (f, x, dflt) => {
				const p = `gateways.${key()}.${f}`;
				if (x === '' || (x === dflt && v[f] == null)) {
					if (v[f] != null) out[p] = UNSET;
				} else if (JSON.stringify(x) !== JSON.stringify(v[f])) out[p] = x;
			};
			put('name', d.name);
			put('how', d.how, 'automatic');
			put('apn', d.how === 'cellular' ? d.apn : '');
			put('go_back', d.back === 'manual' ? 'manual' : Number(d.back), 5);
			const check = d.check.split(/[\s,]+/).filter(Boolean);
			put('check', check.length ? check : '');
			return out;
		},
		dirty: () => JSON.stringify(d) !== start,
		blocked: () => !d.name,
		summary: (values) => [h('strong', null, fresh ? `New Gateway profile: ${d.name}` : `Gateway profile ${v.name || id}`),
			h('ul', { class: 'becomes' }, Object.entries(values).map(([p, x]) => h('li', null, `${LABEL[p.split('.')[2]]}: `, x === UNSET ? 'as usual' : value(p, x))))],
		notes: () => (used.length ? [h('div', { class: 'sub warn' }, 'The internet may stop for some seconds on each gateway that has this profile.')] : []),
		undo: () => { d = JSON.parse(start); draw(); },
	};
	const told = () => save.changed(part);
	const text = (k, placeholder) => h('input', { type: 'text', maxlength: 100, value: d[k], placeholder, oninput: (e) => { d[k] = e.target.value.trim(); told(); } });
	const draw = () => body.replaceChildren(h('div', { class: 'fieldform gwform' }, h('div', { class: 'fields' },
		field('Name', 'Such as Cellular or Fiber', text('name', 'Cellular')),
		field('Address from the provider', 'How the provider gives the gateway its address', pickFrom(HOW_PROFILE, d.how, (x) => { d.how = x; draw(); told(); }),
			{ pppoe: 'The user name and password are set on each AP.', fixed: 'The address is set on each AP.', cellular: 'A SIM’s PIN is set on each AP.' }[d.how]),
		d.how === 'cellular' && field('APN', 'The carrier’s name for its internet service. Leave it empty to use the SIM’s own', text('apn', 'the SIM’s own')),
		field('Return from a backup', 'When the gateway works again after going down', pickFrom(returnChoices(d.back), d.back, (x) => { d.back = x; told(); })),
		field('Checked against', 'Addresses on the internet that answer a ping. One that answers is enough', text('check', '1.1.1.1, 8.8.8.8, 9.9.9.9'), 'Two to four, with commas between. Leave it empty unless one of these is blocked.'))));
	const row = (label, x) => h('div', { class: 'row' }, h('div', { class: 'label' }, label), h('div', { class: 'value' }, x));
	if (save) {
		draw();
		save.register(part);
	} else body.replaceChildren(row('Address from the provider', howWords(v.how)), ...(v.apn ? [row('APN', v.apn)] : []), row('Return from a backup', returns(v.go_back)), row('Checked against', (v.check || ['1.1.1.1', '8.8.8.8', '9.9.9.9']).join(', ')));
	const remove = async () => {
		const op = { kind: 'unset', tree: 'locations', node: g.at, paths: Object.keys(v).map((f) => `gateways.${id}.${f}`) };
		const p = await ask(box, op);
		if (p) confirm(ctx, box, op, p, [h('strong', null, `Gateway profile ${v.name || id} is removed`)], [], () => { flash('Removed.'); location.hash = '#/profiles'; });
	};
	return {
		main: [
			h('div', { class: 'crumbs' }, link('/profiles', 'Profiles'), ' › ', fresh ? 'New gateway profile' : v.name || id),
			h('div', { class: 'head' }, h('div', { class: 'title' }, h('h1', null, fresh ? 'New gateway profile' : v.name || id),
				h('div', { class: 'sub' }, 'Gateway profile · made at ', link(`/sites/${encodeURIComponent(g.at)}`, ctx.name('locations', g.at)))),
			!fresh && g.can_edit && h('div', { class: 'headacts' }, h('button', { type: 'button', class: 'button small headbtn', disabled: used.length > 0 || all.length > 1,
				title: used.length ? 'An interface has it: change that first' : all.length > 1 ? 'A site has settings of its own of it' : null, onclick: remove }, 'Remove…'))),
			box,
			h('section', { class: 'panel' }, h('h2', null, 'The gateway'), body),
			!fresh && h('section', { class: 'panel' }, h('h2', null, 'Used on'),
				used.length === 0 ? h('div', { class: 'empty' }, 'Nothing yet. Pick it for a port or modem on an AP’s Wired tab.')
					: h('table', { class: 'list' }, h('tr', null, ['AP', 'Interface', 'Used as'].map((c) => h('th', null, c))),
						used.map((e) => h('tr', null, h('td', null, link(`/aps/${encodeURIComponent(e.ap)}`, ctx.name('locations', e.ap))), h('td', { class: 'mono' }, e.port), h('td', null, e.use === 'gateway' ? 'Gateway' : 'Backup'))))),
			all.length > 1 && h('section', { class: 'panel' }, h('h2', null, 'Changed at'),
				all.slice(1).map((x) => row(ctx.name('locations', x.at), Object.keys(x.values).sort().map((f) => `${LABEL[f]}: ${value(`gateways.${id}.${f}`, x.values[f])}`).join(' · ')))),
			save && save.bar,
		],
	};
}
const LABEL = { name: 'Name', how: 'Address from the provider', apn: 'APN', go_back: 'Return from a backup', check: 'Checked against' };
