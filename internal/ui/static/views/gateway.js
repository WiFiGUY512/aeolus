// An AP that is the internet gateway (0470): the network reaches the internet
// through it, over the first of its connections that works. It keeps its
// own tabs. It gains Internet, with its connections in the order they are
// used, a strip of the way out on its Overview, and its Wired tab is
// Interfaces, where each port says what it is for.
//
// Its connections are one draft, saved with the page's one Save (0202). On
// an AP that is no gateway, the tab opens from its ⋯, and saving gives it
// the job.

import { h, heading } from '../dom.js';
import { post } from '../api.js';
import { flash, redrawNow } from '../refresh.js';
import { lasts } from '../format.js';
import { cell } from './overview.js';
import { pageSave, UNSET } from './pagesave.js';
import { ask, confirm } from './confirm.js';

// isGateway says whether an AP's config gives it the job.
export const isGateway = (cfg) => cfg.document?.gateway?.enabled === true;

// How a provider gives an address, and when a better connection is gone
// back to: a choice more is a line more.
const HOW = [['automatic', 'Automatic (most providers)'], ['pppoe', 'With a user name (PPPoE)'], ['fixed', 'A fixed address']];
// CELLULAR is the way of a modem, which is picked with it, not from HOW.
const CELLULAR = 'cellular';
const RETURN = [['5', 'Once it has worked for 5 minutes'], ['30', 'Once it has worked for 30 minutes'], ['120', 'Once it has worked for 2 hours'], ['manual', 'Only when I say so']];
// What each way needs beyond the port, as its fields.
const NEEDS = { pppoe: ['user', 'password'], fixed: ['address', 'router'], [CELLULAR]: ['apn', 'pin'] };
// SEALED are those that are never read back: not typed, they are as they were.
const SEALED = ['password', 'pin'];
const FIELDS = ['name', 'port', 'how', 'user', 'password', 'address', 'router', 'apn', 'pin'];

const list = (names) => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`);

// rank is what a connection is called by its place, and hint its mouseover:
// it names what has to go down first, whatever that is.
const rank = (i) => ['Primary connection', 'Backup connection', 'Second backup', 'Third backup'][i] || `Backup ${i}`;
function hint(conns, i) {
	if (!i) return 'Used whenever it works';
	const before = conns.slice(0, i).map((c) => c.name || 'the one above');
	return before.length === 1 ? `In case ${before[0]} goes down` : `In case ${list(before)} ${before.length === 2 ? 'both' : 'all'} go down`;
}

// setOf is the connections a config has, in their order.
function setOf(gw) {
	return Object.entries(gw?.connections || {}).map(([id, c]) => ({ id, how: 'automatic', ...c }))
		.sort((a, b) => (a.order || 99) - (b.order || 99) || (a.id < b.id ? -1 : 1));
}

// nowOf is a gateway as it is: its connections as they are set, each with
// what the AP last said of it, which is nothing until it runs the config.
function nowOf(cfg) {
	const r = cfg.condition?.state?.report || {};
	const g = r.gateway;
	const conns = setOf(cfg.document?.gateway).map((c) => ({ ...c, now: g?.connections?.find((x) => x.id === c.id && x.port === c.port) }));
	return { g, conns, active: conns.find((c) => c.id === g?.active), could: r.could_gateway, report: r };
}

// STATES are how a connection stands: its chip, and what it means.
const STATES = {
	up: ['idle', 'Ready', () => 'it reaches the internet'],
	down: ['bad', 'Down', () => 'connected, but nothing on the internet answers'],
	checking: ['idle', 'Checking', () => 'being looked at'],
	'no-link': ['bad', 'Not connected', (c) => `nothing is connected on ${c.port}, or it is off`],
	'no-address': ['bad', 'No address', () => 'the provider’s box gives it no address'],
	overlap: ['bad', 'Clashes', (c) => `its address, ${c.now.address || 'the one it was given'}, is one of your own network’s: its cable goes back into your network, or the provider’s box uses the same addresses as you and must use others`],
};
// CELL is what is different of a modem: it has no cable, and OpenWrt says why
// it has no connection. A word it uses more is a line more.
const NO_SERVICE = {
	SIM_NOT_INITIALIZED: 'there is no SIM in it, or it cannot be read', SIM_ILLEGAL_STATE: 'the SIM is not accepted: ask the carrier whether it is active',
	PIN_NOT_SPECIFIED: 'the SIM asks for its PIN: type it in here', PIN_FAILED: 'the SIM’s PIN is wrong', PIN_TRIES_BELOW_LIMIT: 'the SIM’s PIN was wrong too often: put the SIM in a phone and enter it there',
	PUK_NEEDED: 'the SIM is locked: put it in a phone and unlock it with its PUK, which the carrier has', NETWORK_REGISTRATION_FAILED: 'no carrier lets it on: check the SIM is active, and the signal',
	CALL_FAILED: 'the carrier lets it on, but gives no internet: check the APN', NO_DEVICE: 'the modem does not answer',
	NO_DATA_PATH: 'the modem answers, but the way for its data did not open', SIM_LOCKED_TO_CARRIER: 'the modem is locked to another carrier than the SIM’s: that carrier can unlock it',
};
const CELL = {
	down: ['bad', 'Down', () => 'on the carrier’s network, but nothing on the internet answers'],
	'no-link': ['bad', 'No modem', () => 'the modem is not there, or is still starting'],
	'no-address': ['bad', 'No service', (c) => {
		// Its protocol's own words first: they say it of this SIM and place.
		const why = c.now.says || NO_SERVICE[c.now.why] || `the modem has no connection yet${c.now.why ? ` (${c.now.why})` : ''}`;
		return c.now.again == null ? why : `${why} · tried again ${c.now.again < 60 ? 'within a minute' : `in ${Math.round(c.now.again / 60)} min`}`;
	}],
	overlap: ['bad', 'Clashes', (c) => `its address, ${c.now.address || 'the one it was given'}, is one of your own network’s`],
};
function stands(c, active) {
	if (!c.now) return ['idle', 'Not on the AP yet', 'the AP takes it up on its next poll'];
	const [cls, words, says] = (c.how === CELLULAR && CELL[c.now.state]) || STATES[c.now.state] || STATES.checking;
	if (c.now.state === 'up' && active?.id === c.id) return ['ok', 'In use', `for ${lasts(c.now.good ?? c.now.ago)} without a miss`];
	return [cls, words, says(c)];
}

// headChip is what the AP's name has beside its gate where the internet is
// not as it should be.
export function headChip(cfg) {
	const { g, conns, active } = nowOf(cfg);
	return g?.running && (!g.online ? h('span', { class: 'chip bad' }, 'No internet')
		: active && active !== conns[0] && h('span', { class: 'chip warn', title: `${conns[0].name}: ${stands(conns[0], active)[2]}` }, `On ${active.name}`));
}

// pathStrip is the way out, a step a cell: the one that is broken is red.
export function pathStrip(cfg, base) {
	const { g, conns, active, report } = nowOf(cfg);
	const to = `#${base}/internet`;
	if (!g?.running)
		return h('section', { class: 'nowstrip gwpath', 'aria-label': 'The way to the internet' },
			cell('Internet', 'Not known', g ? 'nothing on the AP looks after its connections' : 'the AP has not taken this up yet', g ? 'warn' : '', to));
	const first = conns[0];
	const off = active && active !== first;
	const next = conns.filter((c) => c !== active && c.now?.state === 'up');
	const wire = (report.ports || []).find((p) => p.uplink && p.up);
	return h('section', { class: 'nowstrip gwpath', 'aria-label': 'The way to the internet' },
		cell('Internet', g.online ? 'Working' : 'Not reached', g.online ? 'checked every 5 s' : 'no connection works', g.online ? '' : 'bad', to),
		cell(off ? `Connection, instead of ${first.name}` : 'Connection', g.online && active ? active.name : 'None works',
			g.online && active ? `${active.port} · for ${lasts(g.since || 0)}` : list(conns.map((c) => c.name)), !g.online ? 'bad' : off ? 'warn' : '', to),
		cell('Backup', next.length ? next[0].name : 'None', next.length ? 'ready' : conns.length > 1 ? 'nothing left to move to' : 'none is set', next.length ? '' : 'warn', to),
		cell('This gateway', 'On', 'its firewall is on', '', to),
		cell('Your network', wire ? wire.name : 'Connected', g.address ? `at ${g.address.split('/')[0]}` : '', '', `#${base}/wired`));
}

const field = (label, title, input, note) => h('label', { class: 'field' },
	h('span', { class: `label${title ? ' described' : ''}`, title }, label), input, note && h('span', { class: 'hint' }, h('span', null, note)));
const pickFrom = (choices, value, set, off = () => null) => h('select', { onchange: (e) => set(e.target.value) },
	choices.map(([v, words]) => h('option', { value: v, selected: v === value, disabled: !!off(v) }, off(v) ? `${words}: ${off(v)}` : words)));

// draftOf is what the page edits: the connections as they are set, a
// password only where a new one is typed, and when to go back.
const draftOf = (gw) => ({
	conns: setOf(gw).map((c) => ({ id: c.id, ...Object.fromEntries(FIELDS.map((f) => [f, SEALED.includes(f) ? '' : c[f] ?? ''])), sealed: { password: !!c.password, pin: !!c.pin } })),
	back: String(gw?.go_back ?? 5),
	check: (gw?.check || []).join(', '),
});
const json = JSON.stringify;

// idFor makes a new connection's ID from its name, one that none has.
function idFor(name, taken) {
	const s = name.toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+|-+$/g, '').slice(0, 13).replace(/-+$/, '') || 'link';
	for (let i = 1; ; i++) {
		const id = i === 1 ? s : `${s}-${i}`;
		if (!taken.has(id)) return id;
	}
}

// changesOf is what saves the draft d over what gw has: each field that
// differs, one that is gone unset, and the job itself where it is new.
function changesOf(gw, d) {
	const out = {};
	const was = gw?.connections || {};
	const taken = new Set([...Object.keys(was), ...d.conns.map((c) => c.id).filter(Boolean)]);
	const put = (path, v, old) => {
		if (v === '' || v == null) {
			if (old != null) out[path] = UNSET;
		} else if (json(v) !== json(old)) out[path] = v;
	};
	const kept = new Set();
	d.conns.forEach((c, i) => {
		const id = c.id || idFor(c.name, taken);
		taken.add(id);
		kept.add(id);
		const old = was[id] || {}, at = `gateway.connections.${id}.`;
		put(`${at}name`, c.name, old.name);
		put(`${at}order`, i + 1, old.order);
		put(`${at}port`, c.port, old.port);
		put(`${at}how`, c.how === 'automatic' && old.how == null ? '' : c.how, old.how);
		for (const [how, needs] of Object.entries(NEEDS))
			for (const f of needs) {
				if (SEALED.includes(f) && c.how === how && !c[f]) continue;
				put(at + f, c.how === how ? c[f] : '', old[f]);
			}
	});
	for (const [id, old] of Object.entries(was))
		if (!kept.has(id)) for (const f of Object.keys(old)) out[`gateway.connections.${id}.${f}`] = UNSET;
	put('gateway.go_back', d.back === '5' && gw?.go_back == null ? '' : d.back === 'manual' ? 'manual' : Number(d.back), gw?.go_back);
	const check = d.check.split(/[\s,]+/).filter(Boolean);
	put('gateway.check', check.length ? check : '', gw?.check);
	if (gw?.enabled !== true && d.conns.length) out['gateway.enabled'] = true;
	return out;
}

// wrong is what keeps the draft from being saved.
function wrong(d) {
	if (!d.conns.length) return 'Add a connection first.';
	if (d.conns.some((c) => !c.name)) return 'Give each connection a name.';
	const names = d.conns.map((c) => c.name.toLowerCase());
	const twice = d.conns.find((c, i) => names.indexOf(c.name.toLowerCase()) !== i);
	if (twice) return `Two connections are named ${twice.name}.`;
	const c = d.conns.find((x) => !x.port);
	if (c) return `Say what ${c.name} comes in on.`;
	const p = d.conns.find((x) => x.how === 'pppoe' && !(x.user && (x.password || x.sealed?.password)));
	if (p) return `${p.name} needs the user name and password the provider gave you.`;
	const f = d.conns.find((x) => x.how === 'fixed' && !(x.address && x.router));
	return f ? `${f.name} needs its address and the provider’s router.` : '';
}

// becomes is what saving would change, in words.
function becomes(gw, d) {
	const was = draftOf(gw), out = [];
	const order = (s) => s.conns.map((c) => c.name).join(', then ');
	if (gw?.enabled !== true) out.push('This AP becomes the internet gateway');
	if (order(was) !== order(d)) out.push(`Connections: ${was.conns.length && gw?.enabled ? `${order(was)} → ` : ''}${order(d)}`);
	for (const c of d.conns) {
		const o = was.conns.find((x) => x.id && x.id === c.id);
		if (!o || o.port !== c.port) out.push(c.how === CELLULAR ? `${c.name} is the modem, ${c.port}` : `${c.name} comes in on ${c.port}, which leaves your network`);
		else if (json({ ...o, name: '' }) !== json({ ...c, name: '' })) out.push(`${c.name}: its settings`);
	}
	for (const o of was.conns) if (!d.conns.some((c) => c.id === o.id)) out.push(`${o.name} is taken away: ${o.how === CELLULAR ? 'the modem is not used' : `${o.port} is a spare port, on nothing`}`);
	if (was.back !== d.back && d.conns.length > 1) out.push(`Go back to ${d.conns[0].name}: ${(RETURN.find(([k]) => k === d.back)?.[1] || `after ${d.back} minutes`).toLowerCase()}`);
	if (was.check !== d.check) out.push(`Checked against ${d.check || 'the usual addresses'}`);
	return out;
}

// portsOf is every port of the AP: those a connection could be on, as the
// AP says them, and the cable to the network.
function portsOf(now) {
	const seen = new Map();
	for (const p of now.report.ports || []) seen.set(p.name, { name: p.name, network: p.uplink, link: p.carrier, says: p.up ? speedOf(parseInt(p.speed, 10)) : 'nothing plugged in', bridged: !p.spare && !p.uplink });
	for (const p of now.could?.ports || []) {
		const o = seen.get(p.name) || { name: p.name };
		seen.set(p.name, { ...o, link: p.link, free: true, says: p.link ? speedOf(p.speed) : p.on ? 'nothing plugged in' : 'off until it is used' });
	}
	for (const m of now.could?.modems || []) seen.set(m.name, { name: m.name, modem: true, free: true, link: true, says: 'built in or on USB' });
	const hosts = now.report.wired || [];
	// The modem first: it is not found on the box, as a port is.
	return [...seen.values()].sort((a, b) => !!b.modem - !!a.modem).map((p) => ({ ...p, hosts: hosts.filter((x) => x.port === p.name).length }));
}
const speedOf = (m) => (m >= 1000 ? `${m / 1000} Gbit/s` : m > 0 ? `${m} Mbit/s` : 'connected');

// routerNote is what is left to do on the network's own router, which still
// gives out addresses and runs the networks.
function routerNote(now) {
	const at = now.g?.address?.split('/')[0];
	if (!at) return null;
	const router = now.g.router;
	return h('section', { class: 'panel' }, h('h2', null, 'Send your network’s internet traffic here'),
		h('p', { class: 'gwsays' }, `On your ${router ? `router (${router})` : 'network’s router'}, set the route to the internet, also called the default route or gateway, to `,
			h('strong', { class: 'mono' }, at), '. Until you do, your network keeps using the internet it has.'),
		h('p', { class: 'sub gwsays' }, `Everything else stays with that router: it gives out addresses and runs your networks as before. Keep ${at} the same for this AP, with a reservation where it gets it by DHCP.`));
}

const WHY = { down: 'stopped reaching the internet', 'no-link': 'lost its link', 'no-address': 'lost its address', overlap: 'got an address of your own network’s', checking: 'lost its link', removed: 'was taken away' };
function lately(now) {
	const name = (id) => now.conns.find((c) => c.id === id)?.name || id;
	const moves = now.g?.moves || [];
	return moves.length > 0 && h('section', { class: 'panel' }, h('h2', null, 'Moves lately'),
		moves.slice(0, 6).map((m) => h('div', { class: 'row' }, h('div', { class: 'label' }, `${lasts(m.ago)} ago`),
			h('div', { class: 'gwwhat' }, `To ${name(m.to)}: ${m.why === 'better' ? 'it works again' : m.why === 'asked' ? 'someone asked for it' : `${name(m.from)} ${WHY[m.why] || 'stopped working'}`}`))));
}

// internetTab is the tab only a gateway has, or an AP being made one.
export function internetTab(ctx, id, page, cfg, edit, acts, base) {
	const now = nowOf(cfg);
	const gw = cfg.document?.gateway;
	const on = isGateway(cfg);
	const out = [on && pathStrip(cfg, base)];
	if (!edit) return [...out, on ? listed(now) : h('div', { class: 'banner info' }, 'This AP is not the internet gateway.'), lately(now)].filter(Boolean);
	if (!now.could)
		return [...out, h('div', { class: 'banner info' }, on ? 'The AP has not said which ports it has: its settings can be changed once it reports.'
			: 'This AP has not said what it has for this. Its agent is older than the feature, or it has not reported: once its agent is up to date and it reports, come back here.'), on && listed(now)].filter(Boolean);
	if (!on)
		out.push(h('div', { class: 'banner info' }, h('div', null, h('strong', null, `Make ${page.node.name} the internet gateway. `),
			'Plug the provider’s cable into one of its ports, and add it here. Its radios, networks and settings stay as they are, and nothing changes until you save.')));
	if (!now.could.firewall)
		out.push(h('div', { class: 'banner problems' }, h('strong', null, 'This AP’s firewall is off'),
			h('div', null, 'Without it nothing would keep the internet out, so it cannot be the gateway yet. On the AP, run ', h('span', { class: 'mono' }, '/etc/init.d/firewall enable'), ' and then ', h('span', { class: 'mono' }, '/etc/init.d/firewall start'), '.')));

	const ports = portsOf(now).filter((p) => p.free);
	let d = draftOf(gw), start = json(d), open = null;
	const blank = () => ({ id: '', name: '', port: '', how: 'automatic', user: '', password: '', address: '', router: '', apn: '', pin: '' });
	if (!d.conns.length) {
		d.conns.push(blank());
		start = json(d);
		open = d.conns[0];
	}
	const save = pageSave(ctx, 'locations', id);
	const msg = h('div', { class: 'error gwerror' });
	const body = h('div', { class: 'gwpart' });
	const part = {
		changes: () => {
			const why = wrong(d);
			if (why) throw new Error(why);
			return changesOf(gw, d);
		},
		// An AP that had the job before has its connections still: giving it
		// the job again is a change by itself.
		dirty: () => json(d) !== start || (!on && setOf(gw).length > 0),
		blocked: () => !!wrong(d),
		open: () => !on,
		summary: () => [h('strong', null, 'This will change'), h('ul', { class: 'becomes' }, becomes(gw, d).map((x) => h('li', null, x)))],
		notes: () => [h('div', { class: 'sub warn' }, on ? 'Internet may stop for some seconds. If none of the connections works 90 seconds on, and one did before, the AP puts the old settings back by itself.'
			: 'The AP’s network restarts for some seconds. If it cannot reach the manager 90 seconds on, it puts the old settings back by itself.')],
		undo: () => {
			d = JSON.parse(start);
			open = on ? null : d.conns[0];
			draw();
		},
	};
	const told = () => {
		msg.replaceChildren(json(d) !== start ? wrong(d) : '');
		save.changed(part);
	};
	const changed = () => { draw(); told(); };
	const text = (c, k, placeholder, type = 'text') => h('input', { type, value: c[k] || '', placeholder, autocomplete: type === 'password' ? 'new-password' : 'off', oninput: (e) => { c[k] = SEALED.includes(k) ? e.target.value : e.target.value.trim(); told(); } });
	const taken = (name, c) => {
		const other = d.conns.find((x) => x !== c && x.port === name);
		return other ? `${other.name || 'another connection'} is on it` : null;
	};
	const portSays = (p) => p.modem ? `The modem (${p.name})` : `${p.name}, ${p.says}${p.hosts ? ` (${p.hosts} device${p.hosts === 1 ? '' : 's'} of your network on it now)` : ''}`;
	const connForm = (c) => h('div', { class: 'fieldform gwform', 'data-editing': true }, h('div', { class: 'fields' },
		field('Name', 'What you call it: Starlink, Fiber', text(c, 'name', 'Starlink')),
		field('Comes in on', 'The modem, or the port its cable is in. A port leaves your network and carries nothing else', pickFrom([...(c.port ? [] : [['', ports.some((p) => p.modem) ? 'Pick the modem or a port' : 'Pick a port']]), ...ports.map((p) => [p.name, portSays(p)]), ...(c.port && !ports.some((p) => p.name === c.port) ? [[c.port, `${c.port}, not there now`]] : [])], c.port, (v) => {
			const cell = ports.some((p) => p.modem && p.name === v);
			if (cell !== (c.how === CELLULAR)) c.how = cell ? CELLULAR : 'automatic';
			c.port = v;
			changed();
		}, (name) => name && taken(name, c))),
		c.how !== CELLULAR && field('Address from the provider', 'How the provider gives this box its address', pickFrom(HOW, c.how, (v) => { c.how = v; changed(); }, (v) => v === 'pppoe' && !now.could.pppoe && 'ppp-mod-pppoe is not installed on this AP')),
		c.how === 'pppoe' && [field('User name', 'The provider gave it to you, with a password', text(c, 'user')),
			field('Password', null, text(c, 'password', c.sealed?.password ? 'set; type a new one to change it' : '', 'password'))],
		c.how === CELLULAR && [field('APN', 'The carrier’s name for its internet service. Leave it empty to use the SIM’s own: change it only if the carrier says so', text(c, 'apn', 'the SIM’s own')),
			field('SIM PIN', 'Only for a SIM that asks for one. A wrong PIN can lock the SIM', text(c, 'pin', c.sealed?.pin ? 'set; type a new one to change it' : 'none', 'password'))],
		c.how === 'fixed' && [field('Address', 'With its prefix', text(c, 'address', '203.0.113.10/29')), field('Provider’s router', 'The provider may call it the gateway', text(c, 'router', '203.0.113.9'))]),
	h('div', { class: 'actions' }, h('button', { type: 'button', class: 'button', onclick: () => { open = null; draw(); } }, 'Done')));
	const small = (label, title, onclick, off) => h('button', { type: 'button', class: 'button small', title, 'aria-label': title, onclick, disabled: off }, label);
	const move = (i, by) => () => { [d.conns[i], d.conns[i + by]] = [d.conns[i + by], d.conns[i]]; changed(); };
	const draw = () => {
		const spare = ports.filter((p) => !taken(p.name));
		body.replaceChildren(h('section', { class: 'panel' },
			h('h2', null, 'Internet connections', h('span', { class: 'note' }, 'used from the top down')),
			d.conns.map((c, i) => {
				const known = c.id && now.conns.find((x) => x.id === c.id);
				const same = known && on && known.port === c.port;
				const [cls, words, says] = same ? stands(known, now.active) : ['idle', 'Not saved yet', ''];
				return [h('div', { class: 'row gwconn' },
					h('div', { class: 'label described', title: hint(d.conns, i) }, rank(i)),
					h('div', { class: 'gwwhat' }, h('strong', null, c.name || 'New connection'), h('span', { class: `chip ${cls}` }, words),
						h('div', { class: 'sub' }, [c.port || 'no port picked', says, same && known.now?.state === 'up' && known.now.address?.split('/')[0]].filter(Boolean).join(' · '))),
					h('div', { class: 'gwbuttons' },
						small('↑', `Use ${c.name || 'it'} sooner`, move(i, -1), i === 0),
						small('↓', `Use ${c.name || 'it'} later`, move(i, 1), i === d.conns.length - 1),
						small('Edit', `Edit ${c.name || 'it'}`, () => { open = open === c ? null : c; draw(); }),
						small('Remove', d.conns.length === 1 ? 'A gateway needs a connection' : `Remove ${c.name || 'it'}`, () => { d.conns.splice(i, 1); open = null; changed(); }, d.conns.length === 1))),
				open === c && connForm(c)];
			}),
			h('div', { class: 'row gwbuttons' },
				spare.length && d.conns.length < 8 ? h('button', { type: 'button', class: 'button', title: hint([...d.conns, {}], d.conns.length), onclick: () => {
					open = blank();
					d.conns.push(open);
					changed();
				} }, 'Add a backup connection') : h('span', { class: 'sub' }, 'Everything the internet could come in on is in use.'),
				acts && now.g?.online && now.active && now.active !== now.conns[0] && now.conns[0].now?.state === 'up' && h('button', { type: 'button', class: 'button', title: 'What is under way, as a call or a download, starts again', onclick: async (e) => {
					e.currentTarget.disabled = true;
					try {
						await post(`/v1/aps/${encodeURIComponent(id)}/actions`, { kind: 'best-connection' });
						flash(`Going back to ${now.conns[0].name}: asked of ${page.node.name}; it acts on its next poll.`);
						redrawNow();
					} catch (err) {
						msg.replaceChildren(err.message);
					}
				} }, `Go back to ${now.conns[0].name} now`)),
			d.conns.length > 1 && h('div', { class: 'row' },
				h('div', { class: 'label described', title: `When ${d.conns[0].name || 'the primary'} works again after going down` }, `Go back to ${d.conns[0].name || 'the primary'}`),
				pickFrom(RETURN.some(([k]) => k === d.back) ? RETURN : [...RETURN, [d.back, `Once it has worked for ${d.back} minutes`]], d.back, (v) => { d.back = v; told(); })),
			h('details', { class: 'fold' }, h('summary', null, 'When is a connection down?'),
				h('p', { class: 'sub gwsays' }, 'When its cable is out, or when nothing on the internet has answered over it for about 15 seconds, even with its light on. Backups are checked too, so you hear of one that has failed before you need it. Calls and downloads under way start again after a move.'),
				h('div', { class: 'fieldform gwform' }, field('Checked against', 'Addresses on the internet that answer a ping. One that answers is enough', text(d, 'check', '1.1.1.1, 8.8.8.8, 9.9.9.9'), 'Two to four, with commas between. Leave it empty unless one of these is blocked where you are.'))),
			msg));
	};
	draw();
	save.register(part);
	return [...out, body, on && routerNote(now), lately(now), save.bar].filter(Boolean);
}

// listed is the connections for one who may not change them.
function listed(now) {
	return h('section', { class: 'panel' }, h('h2', null, 'Internet connections', h('span', { class: 'note' }, 'used from the top down')),
		now.conns.map((c, i) => {
			const [cls, words, says] = stands(c, now.active);
			return h('div', { class: 'row gwconn' }, h('div', { class: 'label described', title: hint(now.conns, i) }, rank(i)),
				h('div', { class: 'gwwhat' }, h('strong', null, c.name), h('span', { class: `chip ${cls}` }, words), h('div', { class: 'sub' }, `${c.port} · ${says}`)));
		}));
}

// interfacesPanel is every port of a gateway and what it is for, above its
// ports' own settings.
export function interfacesPanel(cfg, base) {
	const now = nowOf(cfg);
	return h('section', { class: 'panel' }, h('h2', null, 'All interfaces'),
		h('div', { class: 'widetable' }, h('table', { class: 'list' },
			h('tr', null, ['Interface', 'Link', 'Used for'].map((c) => heading(c))),
			portsOf(now).map((p) => {
				const i = now.conns.findIndex((c) => c.port === p.name);
				const c = now.conns[i];
				const s = c && stands(c, now.active);
				return h('tr', null,
					h('td', null, p.modem ? ['Modem ', h('span', { class: 'mono sub' }, p.name)] : h('strong', { class: 'mono' }, p.name)),
					h('td', null, p.says),
					h('td', null, p.network ? ['Your network', h('div', { class: 'sub' }, 'the cable to your switch or router')]
						: c ? [h('a', { href: `#${base}/internet`, title: hint(now.conns, i) }, `${rank(i)}: ${c.name}`), ' ', h('span', { class: `chip ${s[0]}`, title: s[2] }, s[1])]
							: p.bridged ? 'Your network' : h('span', { class: 'sub' }, 'Nothing')));
			}))));
}

// gatewayButton is the ⋯ item that gives an AP the job, or takes it away.
export function gatewayButton(ctx, id, name, cfg, box, base, cls) {
	if (!isGateway(cfg))
		return h('a', { class: `button small ${cls}`, href: `#${base}/internet/new`, title: 'Have your network reach the internet through this AP, with backup connections' }, 'Make it the internet gateway…');
	return h('button', { type: 'button', class: `button small ${cls}`, title: 'It is an AP like any other again', onclick: async () => {
		const op = { kind: 'set', tree: 'locations', node: id, path: 'gateway.enabled', value: false };
		const p = await ask(box, op);
		if (!p) return;
		const conns = setOf(cfg.document.gateway);
		const ports = conns.filter((c) => c.how !== CELLULAR).map((c) => c.port);
		confirm(ctx, box, op, p,
			[h('strong', null, `${name} stops being the internet gateway`),
				h('ul', { class: 'becomes' }, conns.length > ports.length && h('li', null, 'The modem is not used'), ports.length > 0 && h('li', null, `${list(ports)} ${ports.length === 1 ? 'is a spare port' : 'are spare ports'}, on nothing`), h('li', null, 'Its connections are kept here, for if you give it the job again'))],
			[h('div', { class: 'sub warn' }, 'Point your router’s internet route somewhere else first: your network has no internet through this AP from the moment you apply.')],
			() => { location.hash = `#${base}/overview`; });
	} }, 'Stop being the internet gateway…');
}
