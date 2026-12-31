// An AP that is the internet gateway (0470): the network reaches the internet
// through it, over the first of its connections that works. It keeps its
// own tabs. It gains Internet, with its connections in the order they are
// used, a strip of the way out on its Overview, and its Wired tab is
// Interfaces, where each port says what it is for.
//
// Since 0481 the way out is a Gateway profile, put on one of its interfaces,
// and the rest are its backups: exits.<port> says what each is, on the AP or
// in its template. The AP is sent the connections it always was.
//
// They are one draft, saved with the page's one Save (0202). On an AP that
// is no gateway, the tab opens from its ⋯, and saving gives it the job.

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
// What an interface has of its own, besides what it is used as.
const FIELDS = ['name', 'how', 'user', 'password', 'address', 'router', 'apn', 'pin'];
// FROM are those its profile gives where it has none of its own.
const FROM = ['name', 'how', 'apn'];
const NEW = '';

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

// profilesOf are the Gateway profiles an AP may have, by ID, each as it is
// there: the Org's, with what its site or the AP itself sets of it.
export function profilesOf(page) {
	const out = {};
	for (const [p, f] of Object.entries(page.fields || {})) {
		const [top, id, field] = p.split('.');
		if (top === 'gateways' && field) (out[id] ||= {})[field] = f.value;
	}
	return out;
}
const profileName = (id, profiles) => profiles[id]?.name || id;
// howOf is how a connection gets its address: its own way, or its profile's.
const howOf = (c, profiles) => c.how || profiles[c.profile]?.how || 'automatic';
const nameOf = (c, profiles) => c.name || (c.profile && profileName(c.profile, profiles)) || c.port;

// exitsOf is what each interface is, by its name: its fields as they are in
// effect, its own or its template's.
function exitsOf(page) {
	const out = {};
	for (const [p, f] of Object.entries(page.fields || {})) {
		if (!p.startsWith('exits.')) continue;
		const at = p.lastIndexOf('.');
		(out[p.slice(6, at)] ||= {})[p.slice(at + 1)] = f.value;
	}
	return out;
}

// draftOf is what the page edits: the gateway first, then its backups, a
// password only where a new one is typed. A gateway the manager could not
// move to a profile (0481) is read as it is set, and saving moves it.
function draftOf(page, gw) {
	const all = exitsOf(page);
	const row = (port, e) => ({ port, id: e.id || '', profile: e.profile || NEW, was: port, ...Object.fromEntries(FIELDS.map((f) => [f, SEALED.includes(f) ? '' : e[f] ?? ''])) });
	const ports = Object.keys(all);
	const place = (p) => (all[p].use === 'gateway' ? 0 : all[p].order || 100);
	const used = ports.filter((p) => all[p].use === 'gateway' || all[p].use === 'backup').sort((a, b) => place(a) - place(b) || (a < b ? -1 : 1));
	if (used.length || gw?.enabled !== true) return { conns: used.map((p) => row(p, all[p])) };
	return { conns: setOf(gw).map((c) => row(c.port, c)) };
}
const json = JSON.stringify;

// idFor makes a new profile's ID from its name, one that none has.
export function idFor(name, taken) {
	const s = name.toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/g, '-').replace(/^-+/, '').slice(0, 28).replace(/-+$/, '') || 'gateway';
	for (let i = 1; ; i++) {
		const id = i === 1 ? s : `${s}-${i}`;
		if (!taken.has(id)) return id;
	}
}

// makes is the profile saving the draft d makes: the gateway's, where it has
// none yet, of what is typed for it. Its ID, and its settings.
function makes(d, taken) {
	const c = d.conns[0];
	if (!c || c.profile !== NEW) return null;
	return { id: idFor(c.name, taken), name: c.name, how: c.how || 'automatic', ...(c.how === CELLULAR && c.apn ? { apn: c.apn } : {}) };
}

// changesOf is what saves the draft d over what the AP's fields are: each
// field of an interface that differs, one that is gone unset, and an
// interface that is no way out any more off.
function changesOf(page, d, taken) {
	const out = {};
	const fields = page.fields || {}, all = exitsOf(page), profiles = profilesOf(page);
	const put = (path, v) => {
		const f = fields[path];
		if (v === '' || v == null) {
			if (f?.origin === 'self') out[path] = UNSET;
		} else if (json(v) !== json(f?.value)) out[path] = v;
	};
	const made = makes(d, taken);
	const on = new Set();
	d.conns.forEach((c, i) => {
		on.add(c.port);
		const at = `exits.${c.port}.`;
		const profile = i === 0 && made ? made.id : c.profile;
		const how = howOf(c, profiles);
		put(`${at}use`, i === 0 ? 'gateway' : 'backup');
		put(`${at}profile`, profile);
		put(`${at}order`, i === 0 ? '' : i);
		put(`${at}id`, c.id);
		for (const f of FROM) put(at + f, i === 0 && made ? '' : f === 'how' && !profile && c.how === 'automatic' ? '' : f === 'apn' && how !== CELLULAR ? '' : c[f]);
		for (const [way, needs] of Object.entries(NEEDS))
			for (const f of needs) {
				if (FROM.includes(f) || (SEALED.includes(f) && way === how && !c[f])) continue;
				put(at + f, way === how ? c[f] : '');
			}
	});
	for (const [port, e] of Object.entries(all)) {
		if (on.has(port) || (e.use !== 'gateway' && e.use !== 'backup')) continue;
		put(`exits.${port}.use`, 'none');
		for (const f of ['profile', 'order', 'id', ...FIELDS]) put(`exits.${port}.${f}`, '');
	}
	// One of 0470 the manager could not move goes to the new form whole.
	for (const p of Object.keys(fields)) if (p.startsWith('gateway.') && fields[p].origin === 'self') out[p] = UNSET;
	return out;
}

// sealedAt says whether an interface has a secret set, which only it can say.
const sealedAt = (page, c, f) => !!page.fields?.[`exits.${c.port}.${f}`];

// wrong is what keeps the draft from being saved.
function wrong(page, d) {
	const profiles = profilesOf(page);
	if (!d.conns.length) return 'Add a connection first.';
	if (d.conns.some((c) => !c.name && !c.profile)) return 'Give each connection a name.';
	const names = d.conns.map((c) => nameOf(c, profiles).toLowerCase());
	const twice = names.findIndex((n, i) => names.indexOf(n) !== i);
	if (twice >= 0) return `Two connections are named ${nameOf(d.conns[twice], profiles)}.`;
	const c = d.conns.find((x) => !x.port);
	if (c) return `Pick the interface of ${nameOf(c, profiles)}.`;
	const p = d.conns.find((x) => howOf(x, profiles) === 'pppoe' && !(x.user && (x.password || sealedAt(page, x, 'password'))));
	if (p) return `${nameOf(p, profiles)} needs the PPPoE user name and password.`;
	const f = d.conns.find((x) => howOf(x, profiles) === 'fixed' && !(x.address && x.router));
	return f ? `${nameOf(f, profiles)} needs its address and the provider’s router.` : '';
}

// becomes is what saving would change, in words.
function becomes(page, gw, d) {
	const profiles = profilesOf(page);
	const was = draftOf(page, gw), out = [];
	const called = (c) => nameOf(c, profiles);
	const order = (s) => s.conns.map(called).join(', then ');
	if (gw?.enabled !== true) out.push('This AP becomes the internet gateway');
	if (order(was) !== order(d)) out.push(`Connections: ${was.conns.length ? `${order(was)} → ` : ''}${order(d)}`);
	const [a, b] = [was.conns[0], d.conns[0]];
	if (b && (a?.port !== b.port || a?.profile !== b.profile || b.profile === NEW)) out.push(`Gateway: ${b.port}, profile ${b.profile === NEW ? `${b.name} (new)` : profileName(b.profile, profiles)}`);
	for (const c of d.conns) {
		const o = was.conns.find((x) => x.port === c.port);
		if (!o) out.push(howOf(c, profiles) === CELLULAR ? `${called(c)}: the modem, ${c.port}` : `${called(c)}: ${c.port}, which leaves your network`);
		else if (json({ ...o, name: '', profile: '' }) !== json({ ...c, name: '', profile: '' })) out.push(`${called(c)}: its settings`);
	}
	for (const o of was.conns) if (!d.conns.some((c) => c.port === o.port)) out.push(`${o.port}: off`);
	return out;
}

// others are the APs of the same site that are its gateway already.
export function others(ctx, id, lib) {
	const nodes = ctx.trees.locations.nodes;
	const site = nodes.get(id)?.parent;
	return (lib?.exits || []).filter((e) => e.use === 'gateway' && e.ap !== id && nodes.get(e.ap)?.parent === site).map((e) => nodes.get(e.ap)?.name || e.ap);
}
const twoGateways = (names) => names.length > 0 && h('div', { class: 'sub warn' }, `This site already has a gateway: ${list(names)}. That is right only where they serve different networks.`);

// portsOf is every port of the AP: those a connection could be on, as the
// AP says them, and the cable to the network.
function portsOf(now) {
	const seen = new Map();
	for (const p of now.report.ports || []) seen.set(p.name, { name: p.name, network: p.uplink, link: p.carrier, says: p.up ? speedOf(parseInt(p.speed, 10)) : 'nothing plugged in', bridged: !p.spare && !p.uplink });
	for (const p of now.could?.ports || []) {
		const o = seen.get(p.name) || { name: p.name };
		seen.set(p.name, { ...o, link: p.link, free: true, says: p.link ? speedOf(p.speed) : p.on ? 'nothing plugged in' : 'off until it is used' });
	}
	for (const m of now.could?.modems || []) seen.set(m.name, { name: m.name, modem: true, free: true, link: true, says: 'built in or on USB', canOff: m.can_off, radio: m.radio, why: m.why });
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

// internetTab is the tab only a gateway has, or an AP being made one. lib is
// GET /v1/library, for the profiles and who may make one.
export function internetTab(ctx, id, page, cfg, edit, acts, base, lib) {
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
			'Pick the interface and a Gateway profile, or make a new one here. Radios and networks stay as they are, and nothing changes until you save.')));
	if (!now.could.firewall)
		out.push(h('div', { class: 'banner problems' }, h('strong', null, 'This AP’s firewall is off'),
			h('div', null, 'Without it nothing would keep the internet out, so it cannot be the gateway yet. On the AP, run ', h('span', { class: 'mono' }, '/etc/init.d/firewall enable'), ' and then ', h('span', { class: 'mono' }, '/etc/init.d/firewall start'), '.')));

	const ports = portsOf(now).filter((p) => p.free);
	const profiles = profilesOf(page);
	const taken = new Set([...Object.keys(profiles), ...(lib?.gateways || []).map((g) => g.id)]);
	const modem = (name) => ports.some((p) => p.modem && p.name === name);
	let d = draftOf(page, gw), start = json(d), open = null;
	const blank = () => ({ port: '', id: '', profile: NEW, was: '', ...Object.fromEntries(FIELDS.map((f) => [f, ''])) });
	if (!d.conns.length) {
		d.conns.push(blank());
		start = json(d);
		open = d.conns[0];
	}
	const called = (c) => nameOf(c, profiles);
	const save = pageSave(ctx, 'locations', id);
	const msg = h('div', { class: 'error gwerror' });
	const body = h('div', { class: 'gwpart' });
	const part = {
		changes: () => {
			const why = wrong(page, d);
			if (why) throw new Error(why);
			return changesOf(page, d, taken);
		},
		dirty: () => json(d) !== start,
		blocked: () => !!wrong(page, d),
		open: () => !on,
		summary: () => [h('strong', null, 'This will change'), h('ul', { class: 'becomes' }, becomes(page, gw, d).map((x) => h('li', null, x)))],
		notes: () => [h('div', { class: 'sub warn' }, on ? 'Internet may stop for some seconds. If none of the connections works 90 seconds on, and one did before, the AP puts the old settings back by itself.'
			: 'The AP’s network restarts for some seconds. If it cannot reach the manager 90 seconds on, it puts the old settings back by itself.'), !on && twoGateways(others(ctx, id, lib))],
		undo: () => {
			d = JSON.parse(start);
			open = on ? null : d.conns[0];
			draw();
		},
	};
	// A new profile is the Org's, for any AP to have; the AP's own for one
	// who may not change the Org.
	const profilePart = {
		node: lib?.gateways_edit ? ctx.trees.locations.root : id,
		changes: () => {
			const m = json(d) !== start && !wrong(page, d) && makes(d, taken);
			return m ? Object.fromEntries(Object.entries(m).filter(([k]) => k !== 'id').map(([k, v]) => [`gateways.${m.id}.${k}`, v])) : {};
		},
		dirty: () => Object.keys(profilePart.changes()).length > 0,
		summary: () => [h('div', { class: 'sub' }, `New Gateway profile: ${d.conns[0].name}`)],
		undo: () => {},
	};
	const told = () => {
		msg.replaceChildren(json(d) !== start ? wrong(page, d) : '');
		save.changed(part);
		save.changed(profilePart);
	};
	const changed = () => { draw(); told(); };
	const text = (c, k, placeholder, type = 'text') => h('input', { type, value: c[k] || '', placeholder, autocomplete: type === 'password' ? 'new-password' : 'off', oninput: (e) => { c[k] = SEALED.includes(k) ? e.target.value : e.target.value.trim(); told(); } });
	const inUse = (name, c) => {
		const other = d.conns.find((x) => x !== c && x.port === name);
		return other ? `${called(other) || 'another connection'} is on it` : null;
	};
	const portSays = (p) => p.modem ? `Modem (${p.name})` : `${p.name}, ${p.says}${p.hosts ? ` (${p.hosts} device${p.hosts === 1 ? '' : 's'} of your network on it now)` : ''}`;
	// A profile is for a modem or for a port, by how it gets its address.
	const unfit = (c) => (pid) => pid && c.port && (profiles[pid].how === CELLULAR) !== modem(c.port) ? (modem(c.port) ? 'not for a modem' : 'for a modem') : null;
	const connForm = (c, i) => {
		const how = howOf(c, profiles);
		return h('div', { class: 'fieldform gwform', 'data-editing': true }, h('div', { class: 'fields' },
			field('Interface', 'The modem, or the port the provider’s cable is in. A port leaves your network and carries nothing else', pickFrom([...(c.port ? [] : [['', ports.some((p) => p.modem) ? 'Pick the modem or a port' : 'Pick a port']]), ...ports.map((p) => [p.name, portSays(p)]), ...(c.port && !ports.some((p) => p.name === c.port) ? [[c.port, `${c.port}, not there now`]] : [])], c.port, (v) => {
				if (modem(v) !== (how === CELLULAR)) {
					c.profile = NEW;
					c.how = modem(v) ? CELLULAR : 'automatic';
				}
				c.port = v;
				changed();
			}, (name) => name && inUse(name, c))),
			field('Gateway profile', 'How it reaches the internet and how it is checked, kept once and used on any AP', pickFrom([[NEW, i === 0 ? 'New profile' : 'None'], ...Object.keys(profiles).map((p) => [p, profileName(p, profiles)])], c.profile, (v) => {
				c.profile = v;
				for (const f of FROM) c[f] = '';
				if (v === NEW) c.how = modem(c.port) ? CELLULAR : 'automatic';
				changed();
			}, unfit(c)), c.profile && h('a', { href: `#/gateway-profiles/${encodeURIComponent(c.profile)}` }, 'Open the profile')),
			c.profile === NEW && field(i === 0 ? 'Profile name' : 'Name', 'Such as Starlink or Fiber', text(c, 'name', 'Starlink')),
			c.profile === NEW && how !== CELLULAR && field('Address from the provider', 'How the provider gives this box its address', pickFrom(HOW, how, (v) => { c.how = v; changed(); }, (v) => v === 'pppoe' && !now.could.pppoe && 'ppp-mod-pppoe is not installed on this AP')),
			c.profile === NEW && how === CELLULAR && field('APN', 'The carrier’s name for its internet service. Leave it empty to use the SIM’s own', text(c, 'apn', 'the SIM’s own')),
			how === 'pppoe' && [field('User name', 'From the provider', text(c, 'user')),
				field('Password', null, text(c, 'password', sealedAt(page, c, 'password') ? 'set; type a new one to change it' : '', 'password'))],
			how === CELLULAR && field('SIM PIN', 'Only for a SIM that asks for one. A wrong PIN can lock the SIM', text(c, 'pin', sealedAt(page, c, 'pin') ? 'set; type a new one to change it' : 'none', 'password')),
			how === 'fixed' && [field('Address', 'With its prefix', text(c, 'address', '203.0.113.10/29')), field('Provider’s router', 'The provider may call it the gateway', text(c, 'router', '203.0.113.9'))]),
		h('div', { class: 'actions' }, h('button', { type: 'button', class: 'button', onclick: () => { open = null; draw(); } }, 'Done')));
	};
	const small = (label, title, onclick, off) => h('button', { type: 'button', class: 'button small', title, 'aria-label': title, onclick, disabled: off }, label);
	const move = (i, by) => () => { [d.conns[i], d.conns[i + by]] = [d.conns[i + by], d.conns[i]]; changed(); };
	const draw = () => {
		const spare = ports.filter((p) => !inUse(p.name));
		const named = d.conns.map((c) => ({ name: called(c) }));
		const first = profiles[d.conns[0].profile];
		body.replaceChildren(h('section', { class: 'panel' },
			h('h2', null, 'Internet connections', h('span', { class: 'note' }, 'used from the top down')),
			d.conns.map((c, i) => {
				const same = on && now.conns.find((x) => x.port === c.port);
				const [cls, words, says] = same ? stands(same, now.active) : ['idle', 'Not saved yet', ''];
				const it = called(c) || 'it';
				return [h('div', { class: 'row gwconn' },
					h('div', { class: 'label described', title: hint(named, i) }, i ? rank(i) : 'Gateway'),
					h('div', { class: 'gwwhat' }, h('strong', null, called(c) || 'New connection'), h('span', { class: `chip ${cls}` }, words),
						h('div', { class: 'sub' }, [c.port || 'no interface picked', c.profile && `profile ${profileName(c.profile, profiles)}`, page.fields?.[`exits.${c.port}.use`]?.origin === 'template' && 'from its template', says, same && same.now?.state === 'up' && same.now.address?.split('/')[0]].filter(Boolean).join(' · '))),
					h('div', { class: 'gwbuttons' },
						small('↑', `Use ${it} sooner`, move(i, -1), i === 0),
						small('↓', `Use ${it} later`, move(i, 1), i === d.conns.length - 1),
						small('Edit', `Edit ${it}`, () => { open = open === c ? null : c; draw(); }),
						small('Remove', d.conns.length === 1 ? 'A gateway needs a connection' : `Remove ${it}`, () => { d.conns.splice(i, 1); open = null; changed(); }, d.conns.length === 1))),
				open === c && connForm(c, i)];
			}),
			h('div', { class: 'row gwbuttons' },
				spare.length && d.conns.length < 8 ? h('button', { type: 'button', class: 'button', title: hint([...named, {}], d.conns.length), onclick: () => {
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
			first && d.conns.length > 1 && h('div', { class: 'row' },
				h('div', { class: 'label described', title: `When ${called(d.conns[0])} works again after going down` }, `Return to ${called(d.conns[0])}`),
				h('div', null, returns(first.go_back), h('div', { class: 'sub' }, 'Set in its ', h('a', { href: `#/gateway-profiles/${encodeURIComponent(d.conns[0].profile)}` }, 'Gateway profile')))),
			h('details', { class: 'fold' }, h('summary', null, 'When is a connection down?'),
				h('p', { class: 'sub gwsays' }, 'When its cable is out, or when nothing on the internet has answered over it for about 15 seconds, even with its light on. Backups are checked too, so you hear of one that has failed before you need it. Calls and downloads under way start again after a move.')),
			msg));
	};
	draw();
	save.register(part);
	save.register(profilePart);
	return [...out, body, on && routerNote(now), lately(now), save.bar].filter(Boolean);
}

// RETURN is offered, and returns says one, that is not among them too.
export const returnChoices = (v) => (RETURN.some(([k]) => k === v) ? RETURN : [...RETURN, [v, `Once it has worked for ${v} minutes`]]);
export const returns = (v) => returnChoices(String(v ?? 5)).find(([k]) => k === String(v ?? 5))[1];
export const HOW_PROFILE = [...HOW, [CELLULAR, 'Cellular (a modem)']];
export { field, pickFrom };

// listed is the connections for one who may not change them.
function listed(now) {
	return h('section', { class: 'panel' }, h('h2', null, 'Internet connections', h('span', { class: 'note' }, 'used from the top down')),
		now.conns.map((c, i) => {
			const [cls, words, says] = stands(c, now.active);
			return h('div', { class: 'row gwconn' }, h('div', { class: 'label described', title: hint(now.conns, i) }, rank(i)),
				h('div', { class: 'gwwhat' }, h('strong', null, c.name), h('span', { class: `chip ${cls}` }, words), h('div', { class: 'sub' }, `${c.port} · ${says}`)));
		}));
}

// What an interface is used as is one word: gateway:<profile>, backup, none,
// or empty where nothing sets it. useWords says it.
const isGw = (v) => !!v?.startsWith('gateway:');
const useWords = (v, profiles) => (isGw(v) ? `Gateway: ${profileName(v.slice(8), profiles)}` : { backup: 'Backup', none: 'Off', '': 'Not set' }[v]);

// radioIs is how the radio of a modem that is Off is (0481): the AP's OpenWrt
// turns it off, where it can, and says so.
function radioIs(p) {
	if (!p.canOff) return h('div', { class: 'sub', title: 'It is not used for the internet. Turning its radio off needs OpenWrt’s modem-power package' }, 'radio stays on: no modem-power on this AP');
	const [cls, words] = { off: ['ok', 'Radio off'], failed: ['bad', 'Radio not off'], absent: ['idle', 'Modem not there'] }[p.radio] || ['idle', 'Turning off'];
	return [' ', h('span', { class: `chip ${cls}`, title: p.why || '' }, words), p.radio === 'failed' && p.why && h('div', { class: 'sub' }, p.why)];
}

// useSelect picks it for interface p, now v. The gateway is on one interface,
// holder: it is grey on all the others, as it is where bar says why none may
// have it. A modem takes the profiles for a modem, a port the rest.
function useSelect(p, v, profiles, holder, bar, unset, set) {
	const none = bar || (holder && holder !== p.name ? `on ${holder}` : null);
	const mine = Object.keys(profiles).filter((k) => (profiles[k].how === CELLULAR) === !!p.modem);
	if (isGw(v) && !mine.includes(v.slice(8))) mine.push(v.slice(8));
	return h('select', { 'aria-label': `${p.name} is used as`, onchange: (e) => set(e.target.value) },
		unset && h('option', { value: '', selected: v === '' }, 'Not set'),
		mine.length ? mine.map((k) => h('option', { value: `gateway:${k}`, selected: v === `gateway:${k}`, disabled: !isGw(v) && !!none }, `Gateway: ${profileName(k, profiles)}${!isGw(v) && none ? ` (${none})` : ''}`))
			: h('option', { value: 'gateway:', disabled: true }, `Gateway (${none || 'no profile yet'})`),
		h('option', { value: 'backup', selected: v === 'backup', disabled: !holder && v !== 'backup' }, holder || v === 'backup' ? 'Backup' : 'Backup (no gateway yet)'),
		h('option', { value: 'none', selected: v === 'none' }, 'Off'));
}

// templateInterfaces is a template's part of the same (0481): what each port
// and modem of its APs is used as, where an AP says nothing itself. lib is
// GET /v1/library?ports=<the template>, which says what its APs have.
export function templateInterfaces(ctx, t, lib) {
	const nodes = ctx.trees.locations.nodes;
	// The profiles offered where the template is made: the Org's, with what a
	// site on the way there sets of them.
	const above = [];
	for (let n = t.at; n && !above.includes(n); n = nodes.get(n)?.parent) above.unshift(n);
	const profiles = {};
	for (const n of above) for (const g of lib.gateways || []) if (g.at === n) profiles[g.id] = { ...profiles[g.id], ...g.values };
	const all = exitsOf({ fields: Object.fromEntries(Object.entries(t.values).map(([p, v]) => [p, { value: v }])) });
	const ports = [...(t.ports || [])];
	for (const name of Object.keys(all)) if (!ports.some((p) => p.name === name)) ports.push({ name, aps: 0, modem: all[name].how === CELLULAR || profiles[all[name].profile]?.how === CELLULAR });
	const at = (e) => (!e?.use ? '' : e.use === 'gateway' ? `gateway:${e.profile || ''}` : e.use);
	const was = Object.fromEntries(ports.map((p) => [p.name, at(all[p.name])]));
	let d = { ...was };
	const save = t.can_edit && ports.length > 0 && pageSave(ctx, 'locations', t.at);
	const holder = () => ports.find((p) => isGw(d[p.name]))?.name;
	const takers = t.aps.filter((a) => !a.left_out);
	// Sites where more than one AP would be the gateway.
	const crowded = () => {
		const at = new Map();
		const count = (ap) => at.set(nodes.get(ap)?.parent, (at.get(nodes.get(ap)?.parent) || new Set()).add(ap));
		for (const a of takers) count(a.ap);
		for (const e of lib.exits || []) if (e.use === 'gateway') count(e.ap);
		return [...at].filter(([site, aps]) => aps.size > 1 && takers.some((a) => nodes.get(a.ap)?.parent === site)).map(([site]) => ctx.name('locations', site));
	};
	const part = {
		changes: () => ({}),
		ops: () => {
			const values = {}, paths = [];
			for (const p of ports) {
				const v = d[p.name], has = all[p.name] || {};
				if (v === was[p.name]) continue;
				const f = `exits.${p.name}.`;
				const keep = v === '' || v === 'none' ? [] : isGw(v) ? ['profile'] : ['profile', ...FROM, 'id'];
				for (const k of Object.keys(has)) if (k !== 'use' && !keep.includes(k)) paths.push(f + k);
				if (v === '') {
					if (has.use) paths.push(`${f}use`);
					continue;
				}
				values[`${f}use`] = isGw(v) ? 'gateway' : v;
				if (isGw(v)) values[`${f}profile`] = v.slice(8);
				if (v === 'backup' && p.modem && !has.how && !has.profile) values[`${f}how`] = CELLULAR;
			}
			return [paths.length && { kind: 'unset-template', template: t.id, paths }, Object.keys(values).length && { kind: 'set-template', template: t.id, values }].filter(Boolean);
		},
		dirty: () => json(d) !== json(was),
		summary: () => [h('strong', null, `Template ${t.name}`), h('ul', { class: 'becomes' }, ports.filter((p) => d[p.name] !== was[p.name]).map((p) => h('li', null, `${p.name}: ${useWords(was[p.name], profiles)} → ${useWords(d[p.name], profiles)}`))),
			h('div', { class: 'sub' }, 'An AP’s own setting of an interface comes before this.')],
		notes: () => [h('div', { class: 'sub warn' }, 'The internet, or an AP’s network, may stop for some seconds. An AP that cannot reach the manager 90 seconds on puts its old settings back by itself.'),
			holder() && !Object.values(was).some(isGw) && crowded().length > 0 && h('div', { class: 'sub warn' }, `More than one AP would be a gateway at ${list(crowded())}. That is right only where they serve different networks.`)],
		undo: () => { d = { ...was }; draw(); },
	};
	// What else is set of it, as an imported template may.
	const more = (name) => Object.entries(all[name] || {}).filter(([k]) => !['use', 'profile', 'how', 'id'].includes(k)).map(([k, v]) => `${k === 'apn' ? 'APN' : k} ${v}`).join(' · ');
	const body = h('div', { class: 'widetable' });
	const draw = () => body.replaceChildren(h('table', { class: 'list' },
		h('tr', null, ['Interface', 'APs that have it', 'Used for'].map((c) => heading(c))),
		ports.map((p) => h('tr', null,
			h('td', null, p.modem ? ['Modem ', h('span', { class: 'mono sub' }, p.name)] : h('strong', { class: 'mono' }, p.name)),
			h('td', null, t.ports_from ? `${p.aps} of ${t.ports_from}` : 'not known'),
			h('td', null, save ? useSelect(p, d[p.name], profiles, holder(), null, true, (v) => { d[p.name] = v; draw(); save.changed(part); }) : useWords(was[p.name], profiles),
				more(p.name) && h('div', { class: 'sub' }, more(p.name)))))));
	draw();
	if (save) save.register(part);
	return [h('section', { class: 'panel' }, h('h2', null, 'Interfaces', h('span', { class: 'note' }, 'one is the gateway; the others can back it up')),
		ports.length ? body : h('div', { class: 'empty' }, 'No AP that takes this template has said which ports it has.'),
		save && h('div', { class: 'row sub' }, h('a', { href: '#/profiles' }, 'Gateway profiles'))), save && save.bar];
}

// interfacesPanel is every port and modem of an AP and what each is used as
// (0481), above its ports' own settings. One is the gateway: with it on one,
// it is grey on all the others. edit lets it be picked, as one draft.
export function interfacesPanel(ctx, id, page, cfg, base, edit, lib) {
	const now = nowOf(cfg);
	const profiles = profilesOf(page);
	const all = exitsOf(page);
	const ports = portsOf(now);
	const at = (port) => (!all[port]?.use ? '' : all[port].use === 'gateway' ? `gateway:${all[port].profile || ''}` : all[port].use);
	const was = Object.fromEntries(ports.map((p) => [p.name, at(p.name)]));
	let d = { ...was };
	const save = edit && now.could && pageSave(ctx, 'locations', id);
	const holder = () => ports.find((p) => isGw(d[p.name]))?.name;
	const words = (v) => useWords(v, profiles);
	const part = {
		changes: () => {
			const out = {};
			for (const p of ports) {
				const v = d[p.name];
				if (v === was[p.name]) continue;
				const f = `exits.${p.name}.`;
				const own = (k) => page.fields?.[f + k]?.origin === 'self';
				if (v === '') {
					for (const k of Object.keys(all[p.name] || {})) if (own(k)) out[f + k] = UNSET;
					continue;
				}
				out[`${f}use`] = isGw(v) ? 'gateway' : v;
				if (isGw(v)) {
					out[`${f}profile`] = v.slice(8);
					// The profile says these now.
					for (const k of [...FROM, 'order']) if (own(k)) out[f + k] = UNSET;
				}
				if (v === 'backup' && p.modem && !all[p.name]?.how && !all[p.name]?.profile) out[`${f}how`] = CELLULAR;
			}
			return out;
		},
		dirty: () => json(d) !== json(was),
		summary: () => [h('strong', null, 'This will change'), h('ul', { class: 'becomes' }, ports.filter((p) => d[p.name] !== was[p.name]).map((p) => h('li', null, `${p.name}: ${words(was[p.name])} → ${words(d[p.name])}`)))],
		notes: () => [h('div', { class: 'sub warn' }, 'The internet, or the AP’s network, may stop for some seconds. If it cannot reach the manager 90 seconds on, the AP puts the old settings back by itself.'),
			ports.some((p) => p.modem && d[p.name] === 'none' && was[p.name] !== 'none') && h('div', { class: 'sub' }, ports.some((p) => p.modem && !p.canOff && d[p.name] === 'none') ? 'The modem is not used for the internet. Its radio stays on: this AP has no modem-power package.' : 'The modem’s radio is turned off, and stays off through restarts.'),
			holder() && !Object.values(was).some(isGw) && twoGateways(others(ctx, id, lib))],
		undo: () => { d = { ...was }; draw(); },
	};
	const body = h('div', { class: 'widetable' });
	const pick = (p) => {
		const v = d[p.name];
		const own = page.fields?.[`exits.${p.name}.use`]?.origin;
		return [useSelect(p, v, profiles, holder(), now.could.firewall ? null : 'the AP’s firewall is off',
			// Not set is offered where nothing above sets it.
			own !== 'template' || v === '', (x) => { d[p.name] = x; draw(); save.changed(part); }),
		p.modem && v === 'none' && was[p.name] === 'none' && radioIs(p),
		own === 'template' && h('div', { class: 'sub' }, 'from its template')];
	};
	const draw = () => body.replaceChildren(h('table', { class: 'list' },
		h('tr', null, ['Interface', 'Link', 'Used for'].map((c) => heading(c))),
		ports.map((p) => {
			const i = now.conns.findIndex((c) => c.port === p.name);
			const c = now.conns[i];
			const s = c && stands(c, now.active);
			return h('tr', null,
				h('td', null, p.modem ? ['Modem ', h('span', { class: 'mono sub' }, p.name)] : h('strong', { class: 'mono' }, p.name)),
				h('td', null, p.says),
				h('td', null, p.network ? ['Your network', h('div', { class: 'sub' }, 'the cable to your switch or router')]
					: save && p.free ? [pick(p), c && d[p.name] === was[p.name] && [' ', h('span', { class: `chip ${s[0]}`, title: s[2] }, s[1]), i > 0 && h('div', { class: 'sub' }, h('a', { href: `#${base}/internet`, title: hint(now.conns, i) }, `${rank(i)}: ${c.name}`))]]
						: c ? [h('a', { href: `#${base}/internet`, title: hint(now.conns, i) }, `${i ? rank(i) : 'Gateway'}: ${c.name}`), ' ', h('span', { class: `chip ${s[0]}`, title: s[2] }, s[1])]
							: p.bridged ? 'Your network' : h('span', { class: 'sub' }, words(was[p.name]))));
		})));
	draw();
	if (save) save.register(part);
	return [h('section', { class: 'panel' }, h('h2', null, 'All interfaces', h('span', { class: 'note' }, 'one is the gateway; the others can back it up')), body,
		save && h('div', { class: 'row sub' }, h('a', { href: '#/profiles' }, 'Gateway profiles'))), save && save.bar];
}

// gatewayButton is the ⋯ item that gives an AP the job, or takes it away.
export function gatewayButton(ctx, id, name, page, cfg, box, base, cls) {
	if (!isGateway(cfg))
		return h('a', { class: `button small ${cls}`, href: `#${base}/internet/new`, title: 'Have your network reach the internet through this AP, with backup connections' }, 'Make it the internet gateway…');
	return h('button', { type: 'button', class: `button small ${cls}`, title: 'It is an AP like any other again', onclick: async () => {
		const all = exitsOf(page);
		const used = Object.keys(all).filter((p) => all[p].use === 'gateway' || all[p].use === 'backup');
		const op = { kind: 'set', tree: 'locations', node: id, ...(used.length ? { values: Object.fromEntries(used.map((p) => [`exits.${p}.use`, 'none'])) } : { path: 'gateway.enabled', value: false }) };
		const p = await ask(box, op);
		if (!p) return;
		confirm(ctx, box, op, p,
			[h('strong', null, `${name} stops being the internet gateway`),
				h('ul', { class: 'becomes' }, setOf(cfg.document.gateway).map((c) => h('li', null, `${c.port}: off`)), h('li', null, 'Its Gateway profile is kept'))],
			[h('div', { class: 'sub warn' }, 'Point your router’s internet route somewhere else first: your network has no internet through this AP from the moment you apply.')],
			() => { location.hash = `#${base}/overview`; });
	} }, 'Stop being the internet gateway…');
}
