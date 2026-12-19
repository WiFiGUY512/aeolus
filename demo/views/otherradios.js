// The radios an AP has beside its Wi-Fi (0386): its Bluetooth radio (0156),
// and, where its firmware has one, the radio that runs Zigbee and Thread
// (0379, 0384). Under Radios each has a card beside the bands', with what
// Aeolus sets of the whole radio and how it does; under Networks, the
// network each is part of: Thread's, which a home hub makes or gives, and
// Zigbee's, which is the hub's own. Bluetooth has none.

import { h } from '../dom.js';
import { ago, origin } from '../format.js';
import { followButton } from './follow.js';
import { bluetooth } from './health.js';

// The addresses the Zigbee and Thread doors are open to: one setting for
// both, as the radio's firmware has it.
const ALLOWED = 'system.iot_radio.allowed';
// The switch whose turning starts the border router again, and what a
// change of the others is said to do.
const THREAD_DOOR = 'system.iot_radio.thread_rest';
const QUIET = 'Applying these does not interrupt Wi-Fi.';
// The VLAN the border router's backbone is on (0387).
const BACKBONE = 'system.iot_radio.backbone_vlan';
// Each card: its name, and the switches Aeolus sets of that radio, each a
// path, its label, what it is while unset (as the schema has it) and what
// it does. One more is a line here.
const CARDS = [
	{ key: 'bluetooth', title: 'Bluetooth', note: 'for Home Assistant', switches: [
		['system.ble_proxy', 'Lent', false, 'The AP listens for Bluetooth LE advertisements and hands each to a Home Assistant that connects to it, as an ESPHome Bluetooth proxy does.'],
	] },
	{ key: 'zigbee', title: 'Zigbee', note: 'for a home hub', switches: [
		['system.iot_radio.zigbee', 'Coordinator', true, 'The AP runs a Zigbee coordinator on its Thread and Zigbee radio. With no home hub connected to it, it does nothing.'],
		['system.iot_radio.zigbee_tcp', 'Lent', false, 'Its serial line, on TCP port 6638, which asks no password, is open to the addresses let in. ZHA or Zigbee2MQTT takes it as an EZSP radio, one hub at a time.'],
	] },
	{ key: 'thread', title: 'Thread', note: 'for a home hub', switches: [
		['system.iot_radio.thread', 'Border router', true, 'The AP runs a Thread border router on its Thread and Zigbee radio. With no Thread network given to it, it does nothing.'],
		['system.iot_radio.thread_rest', 'Lent', false, 'Its REST API, on port 8081, which asks no password, is open to the addresses let in. Home Assistant adds it as an OpenThread Border Router. Turned on or off, the border router starts again.'],
	] },
];
// The paths the cards set, for whatever else shows settings to leave out.
export const OTHER_RADIO_PATHS = new Set([...CARDS.flatMap((c) => c.switches.map(([p]) => p)), ALLOWED, BACKBONE]);

const SERVICES = { cpcd: 'Chip link', otbr: 'Border router', zigbeed: 'Coordinator', hci_bridge: 'Bluetooth bridge' };
const MODES = { multiprotocol: 'Thread, Zigbee and Bluetooth', ble: 'Bluetooth alone', unknown: 'firmware not known' };
// A role in a Thread network, and how it is: attached, looking, or none.
const STATES = { leader: ['ok', 'leader'], router: ['ok', 'router'], child: ['ok', 'child'], detached: ['warn', 'detached: looking for its network'], disabled: ['idle', 'no network'] };

const row = (label, ...v) => v.some((x) => x != null && x !== false && x !== '') &&
	h('div', { class: 'row' }, h('div', { class: 'label' }, label), h('div', { class: 'value ways' }, ...v));
const mono = (s) => h('span', { class: 'mono' }, s);
const sub = (s) => h('span', { class: 'sub' }, s);
const dot = (xs) => xs.filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x]));
const reportOf = (cfg) => cfg?.condition?.state?.report;
// Where a home hub would reach the AP: the address it calls the manager
// from, an IPv6 one in its brackets.
function hostOf(cfg) {
	const from = cfg?.condition?.seen?.source || '';
	return from.includes(':') ? `[${from}]` : from || '<the AP>';
}

// switchRow is one switch of a radio: on or off, where that comes from, and
// for one who may set it here, a draft of the page's one save (0202), with
// Follow where it is set here.
function switchRow(at, [path, label, unset, title], box) {
	const { ctx, node, page, save, edit } = at;
	const r = page.fields?.[path];
	const on = r ? r.value === true : unset;
	const sw = h('input', { type: 'checkbox', class: 'switch', role: 'switch', 'aria-label': `${at.card}: ${label}`, title, disabled: !save });
	sw.checked = on;
	if (save) {
		const part = {
			changes: () => (sw.checked !== on ? { [path]: sw.checked } : {}),
			dirty: () => sw.checked !== on,
			undo: () => { sw.checked = on; },
			take: (values) => { if (path in values) sw.checked = values[path] === true; },
			// On a page whose save says nothing of the whole change, each
			// part says its own.
			summary: (values) => [
				h('div', null, h('strong', null, `${at.card} on ${page.node.name}`)),
				h('ul', { class: 'becomes' }, h('li', null, `${label}: `, values[path] ? 'on' : 'off')),
			],
			notes: () => [path === THREAD_DOOR
				? h('div', { class: 'sub' }, 'The Thread border router starts again on each AP that has one: its Thread devices are a minute or two in coming back.')
				: h('div', { class: 'sub' }, QUIET)],
		};
		sw.addEventListener('change', () => save.changed(part, { [path]: sw.checked }));
		save.register(part);
	}
	return h('div', { class: 'row' },
		h('div', { class: 'label', title }, label),
		h('div', { class: 'value' }, sw),
		r ? origin('locations', node, r, (id) => ctx.name('locations', id)) : sub(unset ? 'on unless set off' : 'off unless set on'),
		edit && r?.origin === 'self' && followButton(ctx, 'locations', node, edit.nodeName, edit.parentName, [path], box, undefined, undefined, save));
}

// allowedRow is the addresses the two doors are open to, one field for
// both: as text, each apart by a comma or a space.
function allowedRow(at, box) {
	const { ctx, node, page, save, edit } = at;
	const r = page.fields?.[ALLOWED];
	const was = (r?.value || []).join(', ');
	const input = h('input', { type: 'text', value: was, placeholder: 'none: both doors stay shut', 'aria-label': 'Addresses let in', disabled: !save, size: 34 });
	const read = () => input.value.split(/[\s,]+/).filter(Boolean);
	if (save) {
		const part = {
			changes: () => (read().join(', ') !== was ? { [ALLOWED]: read() } : {}),
			dirty: () => read().join(', ') !== was,
			undo: () => { input.value = was; },
			take: (values) => { if (Array.isArray(values[ALLOWED])) input.value = values[ALLOWED].join(', '); },
			summary: (values) => [
				h('div', null, h('strong', null, `Home hub on ${page.node.name}`)),
				h('ul', { class: 'becomes' }, h('li', null, 'Let in to the Zigbee and Thread doors: ', (values[ALLOWED] || []).join(', ') || 'no one')),
			],
			notes: () => [h('div', { class: 'sub' }, QUIET)],
		};
		input.addEventListener('input', () => save.changed(part, { [ALLOWED]: read() }));
		save.register(part);
	}
	return h('div', { class: 'row' },
		h('div', { class: 'label', title: 'The addresses the Zigbee and Thread doors are open to, IPv4 or IPv6, each an address or a block: normally the home hub alone. With none, both stay shut, whatever is lent.' }, 'Let in'),
		h('div', { class: 'value' }, input),
		r && origin('locations', node, r, (id) => ctx.name('locations', id)),
		edit && r?.origin === 'self' && followButton(ctx, 'locations', node, edit.nodeName, edit.parentName, [ALLOWED], box, undefined, undefined, save));
}

// backboneRow is the VLAN the border router's backbone is on (0387): a
// number, or nothing for the network the AP is managed on.
function backboneRow(at, box) {
	const { ctx, node, page, save, edit } = at;
	const r = page.fields?.[BACKBONE];
	const was = r?.value != null ? String(r.value) : '';
	const title = 'The network the border router announces itself on and routes Thread to. What reaches its Thread devices, as a home hub, has to be on it. Blank: the network the AP is managed on. Changed, the border router starts again.';
	const input = h('input', { type: 'number', min: 1, max: 4094, value: was, placeholder: 'management', 'aria-label': 'Thread: backbone VLAN', title, disabled: !save, style: 'width: 8em' });
	if (save) {
		const part = {
			changes: () => (input.value.trim() !== was && input.value.trim() !== '' ? { [BACKBONE]: Number(input.value) } : {}),
			dirty: () => input.value.trim() !== was && input.value.trim() !== '',
			undo: () => { input.value = was; },
			take: (values) => { if (typeof values[BACKBONE] === 'number') input.value = String(values[BACKBONE]); },
			summary: (values) => [
				h('div', null, h('strong', null, `Thread on ${page.node.name}`)),
				h('ul', { class: 'becomes' }, h('li', null, 'Backbone: ', `VLAN ${values[BACKBONE]}`)),
			],
			notes: () => [h('div', { class: 'sub' }, 'The Thread border router starts again on each AP that has one, on its new backbone: its Thread devices are a minute or two in coming back.')],
		};
		input.addEventListener('input', () => save.changed(part, { [BACKBONE]: Number(input.value) }));
		save.register(part);
	}
	return h('div', { class: 'row' },
		h('div', { class: 'label', title }, 'Backbone VLAN'),
		h('div', { class: 'value' }, input),
		r ? origin('locations', node, r, (id) => ctx.name('locations', id)) : sub('unset: its management network'),
		edit && r?.origin === 'self' && followButton(ctx, 'locations', node, edit.nodeName, edit.parentName, [BACKBONE], box, undefined, undefined, save));
}

// service is one daemon's chip: up, starting, or not running; and up but
// of no use, where it runs and does not answer, or its link to the chip
// is down.
function service(key, s) {
	if (!s) return null;
	const stuck = s.up && s.answering === false, linkless = key === 'cpcd' && s.up && s.link === false;
	const [cls, word] = stuck ? ['bad', 'not answering'] : linkless ? ['bad', 'link down'] : s.up ? ['ok', 'up'] : s.waiting ? ['warn', 'starting'] : ['bad', 'not running'];
	const more = [s.up && s.since && `since ${ago(s.since * 1000)}`, s.version].filter(Boolean).join(' · ');
	return [h('span', { class: `chip ${cls}`, title: more }, `${SERVICES[key] || key} ${word}`), ' '];
}

// door is how a home hub uses the radio: open, where, for whom, and who is
// on it; or shut, and what it lacks.
function door(l, url) {
	if (!l) return null;
	const allowed = l.allowed || [];
	if (!l.enabled) return sub(allowed.length ? 'shut' : 'shut: no address is let in');
	return dot([h('span', { class: 'chip ok' }, 'open'), mono(url), `for ${allowed.join(', ')}`, l.client && h('span', null, mono(l.client), ' connected')]);
}

// The state of each radio on one AP, by its latest report: the lines a card
// says of it, or nothing where the AP has not that radio or does not lend
// it.
const NOW = {
	bluetooth(cfg) {
		const b = reportOf(cfg)?.ble, now = bluetooth(b);
		if (!now) return null;
		return [h('span', { class: now[2] === 'warn' ? 'warn' : '' }, now[0] === '—' ? now[1] : `${now[0]} ${now[1]}`),
			b?.radio && b?.running !== false && sub(` · ESPHome ${cfg?.condition?.seen?.source || '<the AP>'}:${b.port || 6053}`)];
	},
	zigbee(cfg) {
		const r = reportOf(cfg)?.iot_radio, z = r?.zigbee;
		if (!r) return null;
		if (!r.enabled) return [sub('its radio is switched off on the AP')];
		if (!z?.enabled) return [sub('off')];
		return [service('cpcd', r.services?.cpcd), service('zigbeed', r.services?.zigbeed), door(z.tcp, `socket://${hostOf(cfg)}:${z.tcp?.port || 6638}`)];
	},
	thread(cfg) {
		const r = reportOf(cfg)?.iot_radio, t = r?.thread;
		if (!r) return null;
		if (!r.enabled) return [sub('its radio is switched off on the AP')];
		if (!t?.enabled) return [sub('off')];
		return [service('cpcd', r.services?.cpcd), service('otbr', r.services?.otbr), door(t.rest, `http://${hostOf(cfg)}:${t.rest?.port || 8081}`),
			t.backbone && [' · ', h('span', { title: 'The network its border router announces itself on: what reaches its Thread devices, as a home hub, is on that network' }, 'backbone ', mono(t.backbone))]];
	},
};

// chip says what the radio that runs Zigbee and Thread is, on one AP.
function chip(cfg) {
	const r = reportOf(cfg)?.iot_radio;
	if (!r) return null;
	// Its own life (0391): a reset is a moment Thread and Zigbee hear nothing.
	// Who reset it last, and why, where its firmware says (0394): its daemon
	// restarted, as by an update, is no fault of the radio's.
	const l = r.radio;
	const last = l?.last_reset ? `, last ${ago(l.last_reset * 1000)}` : '';
	// A reason the radio itself calls unknown is none given.
	const why = l?.last_reset_by === 'radio' && !/^unknown$/i.test(l.last_reset_reason_name || '') && (l.last_reset_reason_name || (l.last_reset_reason != null ? `reason ${l.last_reset_reason}` : ''));
	const times = l && (l.resets === 1 ? 'once' : `${l.resets} times`);
	const life = l && (l.resets > 0
		? (l.last_reset_by === 'daemon'
			? h('span', { class: 'sub', title: `Its daemon was restarted, as by an update or by hand: the radio did not reset by itself. Thread and Zigbee heard nothing for a moment. It has started anew ${times} since its service started.` }, `its daemon restarted${l.last_reset ? ` ${ago(l.last_reset * 1000)}` : ''}`)
			: h('span', { class: 'chip warn', title: `Each reset is a moment in which Thread and Zigbee hear nothing${why ? `. The radio's own reason for the last: ${why}${l.last_reset_reason != null && l.last_reset_reason_name ? ` (${l.last_reset_reason})` : ''}` : ''}` }, `reset ${times}${last}${why ? `: ${why}` : ''}`))
		: l.since ? h('span', { class: 'sub' }, `no reset since ${ago(l.since * 1000)}`) : null);
	return dot([mono(r.chip), MODES[r.firmware?.mode] || '', r.firmware?.version && h('span', { class: 'sub', title: r.firmware.version }, 'firmware said'),
		r.bluetooth?.hci && h('span', { class: 'sub' }, `Bluetooth as ${r.bluetooth.hci}`), service('hci_bridge', r.services?.hci_bridge), life]);
}

// otherRadios is the cards of the radios beside the Wi-Fi's, for the
// Radios tab's Settings (0386), which draws them under the bands' and
// shares its one save with them: at is { ctx, node, page, isAP, rows, save,
// edit }, rows the APs the node reaches, each with its config and
// condition. Each card has the radio's switches, there whether or not
// anything sets them, and how the radio does: on an AP's page its own, on a
// folder's a line for each AP below that has it.
export function otherRadios(at) {
	const { isAP, rows } = at;
	const box = h('div', { class: 'edit flush' });
	const shown = (key) => rows.map(({ ap, cfg }) => ({ ap, now: NOW[key](cfg) })).filter((x) => x.now);
	const cards = CARDS.map((c) => {
		const lines = shown(c.key);
		const none = isAP && c.key !== 'bluetooth' && !reportOf(rows[0]?.cfg)?.iot_radio;
		return h('section', { class: `panel band${none ? ' none' : ''}` },
			h('h2', null, c.title, h('span', { class: 'note' }, c.note)),
			c.switches.map((s) => switchRow({ ...at, card: c.title }, s, box)),
			c.key === 'thread' && backboneRow(at, box),
			none && h('div', { class: 'empty' }, `This AP has no ${c.title} radio: it makes nothing of these.`),
			isAP ? lines.map(({ now }) => row('Now', ...now)) : lines.map(({ ap, now }) => row(h('a', { href: `#/aps/${encodeURIComponent(ap.id)}/radios` }, ap.name), ...now)),
			!isAP && !lines.length && h('div', { class: 'empty' }, c.key === 'bluetooth' ? 'No AP here reports a lent Bluetooth radio.' : `No AP here has a ${c.title} radio.`));
	});
	// The radio the last two share, where an AP's page has one; and who may
	// reach their doors.
	const one = isAP ? chip(rows[0]?.cfg) : null;
	return [
		h('div', { class: 'sub lead' }, 'Its other radios: Bluetooth, and the radio Zigbee and Thread share. An AP without one makes nothing of its settings.'),
		h('div', { class: 'bands' }, cards),
		h('section', { class: 'panel' },
			h('h2', null, 'Home hub', h('span', { class: 'note' }, 'who may reach the Zigbee and Thread doors')),
			allowedRow(at, box),
			one && row('Radio', one)),
		box,
	];
}

// iotNetworks is, for the Networks tab (0386), the networks the radios
// beside the Wi-Fi's are part of, by the reports of the APs here (rows):
// Thread's, with each AP's place in it and, on an AP's page, its
// neighbours; and Zigbee's, of which the AP is only the radio. Nothing
// where no AP here has such a radio.
export function iotNetworks(rows, isAP) {
	const has = rows.map(({ ap, cfg }) => ({ ap, cfg, r: reportOf(cfg)?.iot_radio })).filter((x) => x.r?.enabled);
	if (!has.length) return [];
	const link = (ap) => (isAP ? null : h('td', null, h('a', { href: `#/aps/${encodeURIComponent(ap.id)}/networks` }, ap.name)));
	const role = (t, s) => {
		const [cls, word] = STATES[t?.state] || ['idle', s?.otbr?.up && s.otbr.answering === false ? 'its border router does not answer' : 'not said yet'];
		return [h('span', { class: `chip ${cls}` }, word), ' ', t?.border_router && h('span', { class: 'chip ok', title: "The Thread network's way to the IP network" }, 'border router')];
	};
	const threads = has.filter((x) => x.r.thread?.enabled);
	const zigbees = has.filter((x) => x.r.zigbee?.enabled);
	const one = isAP ? threads[0]?.r.thread : null;
	const attached = one && ['leader', 'router', 'child'].includes(one.state);
	const neighbours = one?.neighbor_list || [];
	return [
		threads.length > 0 && h('section', { class: 'panel' },
			h('h2', null, 'Thread network', h('span', { class: 'note', title: 'A home hub makes a Thread network on the border router it is lent, or gives it one it has. Aeolus shows it, and sets whether the border router runs and who may reach it, under Radios.' }, 'made or given by the home hub')),
			h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, [!isAP && 'AP', 'Network', 'Channel', 'PAN ID', 'Extended PAN ID', isAP ? 'This AP' : 'Its role', 'Neighbours', 'Backbone'].filter(Boolean).map((x) => h('th', null, x))),
				threads.map(({ ap, r }) => {
					const t = r.thread, set = t.provisioned;
					return h('tr', null, link(ap),
						h('td', null, set ? t.network_name || '—' : sub('none yet')),
						h('td', null, set && t.channel ? String(t.channel) : '—'),
						h('td', { class: 'mono' }, set && t.panid ? `0x${t.panid}` : '—'),
						h('td', { class: 'mono' }, set && t.extpanid ? t.extpanid : '—'),
						h('td', null, role(t, r.services)),
						h('td', null, t.neighbors != null ? String(t.neighbors) : '—'),
						h('td', { class: 'mono' }, t.backbone || '—'));
				}))),
			attached && (neighbours.length ? h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, ['Neighbour', 'RLOC16', 'Extended address', 'Heard', 'Signal'].map((x) => h('th', null, x))),
				neighbours.map((n) => h('tr', null,
					h('td', null, n.role || '—'),
					h('td', { class: 'mono' }, n.rloc16 ? `0x${n.rloc16}` : '—'),
					h('td', { class: 'mono' }, n.extaddr || '—'),
					h('td', { class: 'nowrap' }, n.age != null ? `${n.age} s ago` : '—'),
					h('td', { class: 'nowrap' }, n.rssi != null ? `${n.rssi} dBm` : '—')))))
				: h('p', { class: 'sub pad' }, one.neighbors ? `${one.neighbors} neighbours, not listed.` : 'It is alone on its network.'))),
		zigbees.length > 0 && h('section', { class: 'panel' },
			h('h2', null, 'Zigbee network', h('span', { class: 'note', title: 'The AP is the radio. The Zigbee network, its channel and its devices are kept by the software that uses the radio, as Home Assistant (ZHA) or Zigbee2MQTT.' }, 'kept by the home hub: the AP is its radio')),
			h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, [!isAP && 'AP', 'Radio', 'Home hub'].filter(Boolean).map((x) => h('th', null, x))),
				zigbees.map(({ ap, cfg, r }) => {
					const z = r.zigbee;
					return h('tr', null, link(ap),
						h('td', null, z.coordinator == null ? '—' : h('span', { class: `chip ${z.coordinator ? 'ok' : 'bad'}` }, z.coordinator ? 'ready for a coordinator' : 'its daemon is not running')),
						h('td', null, z.tcp?.client ? [mono(z.tcp.client), ' connected'] : door(z.tcp, `socket://${hostOf(cfg)}:${z.tcp?.port || 6638}`) || '—'));
				})))),
	];
}

// The parts of Clients the radios beside the Wi-Fi's have (0388).
export const IOT_CLIENTS = [['thread', 'Thread'], ['zigbee', 'Zigbee']];

// meshPanels is a Thread network device by device (0389), by what each
// AP's border router says of it (meshes, each { ap, r, m }): the devices
// that have registered with the border router, by the name each gave and
// what it offers, as a Matter device's _matter._tcp; and the mesh itself,
// its routers and the AP's own children, with how well each is heard. A
// device's name and its place in the mesh are told by different addresses,
// so the two are listed apart.
function meshPanels(meshes, isAP, where) {
	const hosts = meshes.flatMap(({ ap, r, m }) => (m.srp?.hosts || []).filter((x) => !x.deleted).map((host) => ({ ap, net: r.thread.network_name, host,
		offers: (m.srp.services || []).filter((v) => !v.deleted && v.host === host.name) })));
	const nodes = meshes.flatMap(({ ap, r, m }) => [
		...(m.routers || []).map((n) => ({ ap, net: r.thread.network_name, n, kind: n.self ? 'this AP' : 'router' })),
		...(m.children || []).map((n) => ({ ap, net: r.thread.network_name, n, kind: n.rx_on_idle === false ? 'child, sleeps' : 'child' }))]);
	const lq = (n) => (n.lq_in == null ? '—' : n.lq_out != null ? `${n.lq_in} in · ${n.lq_out} out` : `${n.lq_in} in`);
	const registrar = meshes.map((x) => x.m.srp?.state).filter(Boolean);
	return [
		h('section', { class: 'panel' },
			h('h2', null, 'Thread devices', h('span', { class: 'note', title: 'The devices that have registered with a border router here, by the name each gave and what it offers. A device registers when it joins, and again from time to time.' }, 'registered with the border routers here')),
			hosts.length > 0 ? h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, [!isAP && 'Border router', 'Network', 'Name', 'Offers', 'Addresses'].filter(Boolean).map((x) => h('th', null, x))),
				hosts.map(({ ap, net, host, offers }) => h('tr', null, where(ap),
					h('td', null, net || '—'),
					h('td', { class: 'mono' }, host.name),
					h('td', null, offers.length ? offers.map((v) => h('div', { title: `${v.instance}${v.port != null ? ` · port ${v.port}` : ''}${v.txt_keys?.length ? ` · says ${v.txt_keys.join(', ')}` : ''}` }, v.type || v.instance)) : '—'),
					h('td', { class: 'mono' }, (host.addresses || []).map((a) => h('div', null, a)))))))
				: h('div', { class: 'empty' }, registrar.length && registrar.every((x) => x !== 'running') ? 'The border router takes no registrations just now.' : 'No device has registered yet.')),
		h('section', { class: 'panel' },
			h('h2', null, 'The Thread mesh', h('span', { class: 'note', title: 'The network’s routers, and the children of the border routers here: each by its addresses in the mesh, how well it is heard (0 to 3) and how strongly, where the AP hears it itself.' }, 'routers, and these border routers’ children')),
			h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, [!isAP && 'Said by', 'Network', 'What', 'RLOC16', 'Extended address', 'Link quality', 'Signal', 'Heard'].filter(Boolean).map((x) => h('th', null, x))),
				nodes.map(({ ap, net, n, kind }) => h('tr', null, where(ap),
					h('td', null, net || '—'),
					h('td', null, kind),
					h('td', { class: 'mono' }, n.rloc16 ? `0x${n.rloc16}` : '—'),
					h('td', { class: 'mono' }, n.extaddr || '—'),
					h('td', { class: 'nowrap' }, n.self ? '—' : lq(n)),
					h('td', { class: 'nowrap' }, n.avg_rssi != null ? `${n.avg_rssi} dBm` : '—'),
					h('td', { class: 'nowrap' }, n.self || n.age == null ? '—' : `${n.age} s ago`)))))),
	];
}

// iotClients is, for the Clients tab (0388), the devices of the networks
// the radios beside the Wi-Fi's are part of, by the reports of the APs here
// (rows), for which, thread or zigbee. Thread's are those each AP's border
// router hears itself, its children and the routers next to it: one
// further in the mesh, behind another router, is not said by the AP yet.
// Zigbee's are the home hub's to know: the AP is the hub's radio, and says
// only that the hub is connected.
export function iotClients(rows, isAP, which) {
	const has = rows.map(({ ap, cfg }) => ({ ap, cfg, r: reportOf(cfg)?.iot_radio })).filter((x) => x.r?.enabled);
	const where = (ap) => (isAP ? null : h('td', null, h('a', { href: `#/aps/${encodeURIComponent(ap.id)}/clients/${which}` }, ap.name)));
	if (which === 'zigbee') {
		const zs = has.filter((x) => x.r.zigbee?.enabled);
		return [h('section', { class: 'panel' },
			h('h2', null, 'Zigbee devices', h('span', { class: 'note' }, 'kept by the home hub')),
			h('p', { class: 'sub pad' }, 'A Zigbee network’s devices are known to the software that runs it, as Home Assistant (ZHA) or Zigbee2MQTT: the AP is its radio, and passes what they say without reading it. So they are listed in the hub, and not here yet.'),
			zs.length > 0 && h('div', { class: 'widetable' }, h('table', { class: 'list' },
				h('tr', null, [!isAP && 'AP', 'Radio', 'Home hub'].filter(Boolean).map((x) => h('th', null, x))),
				zs.map(({ ap, cfg, r }) => h('tr', null, where(ap),
					h('td', null, r.zigbee.coordinator == null ? '—' : h('span', { class: `chip ${r.zigbee.coordinator ? 'ok' : 'bad'}` }, r.zigbee.coordinator ? 'ready for a coordinator' : 'its daemon is not running')),
					h('td', null, r.zigbee.tcp?.client ? [mono(r.zigbee.tcp.client), ' connected'] : door(r.zigbee.tcp, `socket://${hostOf(cfg)}:${r.zigbee.tcp?.port || 6638}`) || '—'))))),
			!zs.length && h('div', { class: 'empty' }, isAP ? 'This AP has no Zigbee radio, or it is off.' : 'No AP here has a Zigbee radio that is on.'))];
	}
	const ts = has.filter((x) => x.r.thread?.enabled);
	// Where the firmware says the whole of it (0389), that; else the
	// neighbours its border router hears.
	const meshes = ts.map((x) => ({ ...x, m: reportOf(x.cfg)?.iot_thread })).filter((x) => x.m?.answering);
	if (meshes.length) return meshPanels(meshes, isAP, where);
	const heard = ts.flatMap(({ ap, r }) => (r.thread.neighbor_list || []).map((n) => ({ ap, n, net: r.thread.network_name })));
	return [h('section', { class: 'panel' },
		h('h2', null, 'Thread devices', h('span', { class: 'note', title: 'Those each AP’s border router hears itself: its children and the routers next to it, by its last report. A device further in the mesh, behind another router, is not said by the AP yet.' }, 'heard by the border routers here')),
		heard.length > 0 && h('div', { class: 'widetable' }, h('table', { class: 'list' },
			h('tr', null, [!isAP && 'Heard by', 'Network', 'Extended address', 'RLOC16', 'Role', 'Heard', 'Signal'].filter(Boolean).map((x) => h('th', null, x))),
			heard.map(({ ap, n, net }) => h('tr', null, where(ap),
				h('td', null, net || '—'),
				h('td', { class: 'mono' }, n.extaddr || '—'),
				h('td', { class: 'mono' }, n.rloc16 ? `0x${n.rloc16}` : '—'),
				h('td', null, n.role || '—'),
				h('td', { class: 'nowrap' }, n.age != null ? `${n.age} s ago` : '—'),
				h('td', { class: 'nowrap' }, n.rssi != null ? `${n.rssi} dBm` : '—'))))),
		!heard.length && h('div', { class: 'empty' }, !ts.length ? (isAP ? 'This AP has no Thread radio, or its border router is off.' : 'No AP here runs a Thread border router.')
			: ts.some((x) => x.r.thread.provisioned) ? 'No Thread device is heard yet: the border router is alone on its network.' : 'No Thread network is on the border router yet.'))];
}
