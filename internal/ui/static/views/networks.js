// The Networks tab of a Locations folder or AP (0047): the service folders
// that apply there and each network they offer, on the radios here. A
// network is edited where it is shown (0048), but it lives in its service
// folder (0013): an edit changes it there, for every location that uses that
// folder, and the preview names every AP it reaches. Steering and
// multicast-to-unicast are switched right on each network (0051), as whether
// it is broadcast here is (0489), and what
// steering asked of clients here, and what came of it over a day or a
// month, is shown below them (0138, 0139). A VXLAN transport picks one of
// the tunnels set where it is being edited (0055). The Org's tab also shows
// what the manager hears from DHCP relays (0068). The tab has one save
// (0204): each network's edits and switches, and the service folders it
// takes (0320), are drafts, saved as one change; adding or deleting a
// network is a change of its own. On a site's tab, what is changed of a
// network, and a network added, is the site's own, over its profiles', for
// it and what is below it alone (0442); a profile's networks are changed on
// the profile's page.

import { h, icon, link } from '../dom.js';
import { spanPicker } from '../chart.js';
import { get, schema } from '../api.js';
import { bandName, security, group, value, ago, when, lasts, secondsAgo, probeOnly, PROBE_ONLY } from '../format.js';
import { editing } from './fields.js';
import { configs } from './sections.js';
import { fieldsForm, changedValues, put } from './edit.js';
import { ask, confirm } from './confirm.js';
import { pageSave, UNSET, draftPart } from './pagesave.js';
import { keysBlock } from './keys.js';
import { portalBlock } from './portal.js';
import { vxlanPath, vlanPath, probed } from './path.js';
import { othersPanel } from './others.js';
import { fleetList, networkList } from './fleetlist.js';
import { dhcpStatus } from './dhcp.js';
import { iotNetworks } from './otherradios.js';
import { clientLink } from './journey.js';
import { called } from '../names.js';
import { networksAt, netsOf } from './sitenets.js';
import { servicesPanel } from './servicefolders.js';
import { treeHref } from '../words.js';
import { redrawNow } from '../refresh.js';
import { leave } from '../leave.js';

const BANDS = ['2g', '5g', '6g'];

// The order a network's fields are offered in. Any other field the schema
// has for a network follows under More settings, so a new one can be set
// before it gets a place here. What every network needs is open; the rest
// is hidden until needed (Griff, 2026-11-29: "this is too much top level",
// 0422): AAA and the captive portal each switched on, their fields shown
// only then; the others folded under their titles, open where something
// in them is set.
const MORE = 'More settings';
const SECTIONS = [
	[null, ['ssid', 'security', 'passphrase', 'pmf', 'bands', 'enabled', 'test', 'hidden', 'isolation', 'multicast_to_unicast']],
	['Traffic', [
		'transport.primary.type', 'transport.primary.vlan', 'transport.primary.concentrator', 'transport.primary.vni', 'transport.primary.probe',
		'transport.fallback.type', 'transport.fallback.vlan', 'transport.fallback.concentrator', 'transport.fallback.vni', 'transport.fallback.probe',
		'transport.switching', 'transport.ha', 'transport.failback', 'transport.holddown', 'transport.down_when_lost',
	]],
	// Who may join and what each is given: a RADIUS server, for WPA
	// Enterprise or MAC authentication, and the VLANs per-user keys put
	// clients in (0070, 0098, 0112).
	['AAA', ['radius.mac_auth', 'radius.passphrases', 'radius.auth_server', 'radius.auth_port', 'radius.auth_secret', 'radius.acct_server', 'radius.acct_port', 'radius.acct_secret', 'radius.nas_id',
		// A second server, for when the first does not answer (0376).
		'radius.backup.auth_server', 'radius.backup.auth_port', 'radius.backup.auth_secret', 'radius.retry_primary', 'radius.backup.acct_server', 'radius.backup.acct_port', 'radius.backup.acct_secret',
		'radius.vlans', 'radius.vlan_required', 'radius.das.client', 'radius.das.secret', 'radius.das.port',
		// The user a client test signs in as (0124).
		'radius.test.user', 'radius.test.password', 'radius.test.method',
		'keys.vlans'],
	'Who may join, and what each is given: a RADIUS server, for WPA Enterprise, or asked of each device by its MAC on any other network; and the VLANs a WPA2 network’s per-user keys put clients in.', 'switch'],
	// A portal its guests agree at, served by each AP (0371), or type a
	// voucher's code at (0372): for any network, whatever its security.
	['Captive portal', ['portal', 'portal_title', 'portal_text', 'portal_session', 'portal_garden'],
		'A page each AP serves, which guests agree at or type a voucher’s code at before they are let on. For any network whose clients are all on its own segment: not one whose keys or RADIUS server put some in VLANs of their own. Switching it on or off restarts the network’s Wi-Fi on each AP, once.', 'switch'],
	// What its clients may reach, held by each AP's firewall (0370).
	['What its clients reach', ['reach', 'reach_also'], 'Everything its network reaches, unless this is a network for guests.', 'fold'],
	// How fast its clients go, and what class their traffic rides (0373).
	['How fast its clients go', ['rate_limit.down_kbps', 'rate_limit.up_kbps', 'rate_limit.total_down_kbps', 'rate_limit.total_up_kbps', 'traffic_class'], 'No limit and no class, unless a network must be held back, as one for guests.', 'fold'],
	// Roaming, which the device decides, apart from steering, which Aeolus
	// does (Griff, 2026-12-01, 0429). 802.11k and 802.11v are roaming's:
	// the ways of steering that ask devices to move turn them on.
	['Roaming', ['roaming.ft', 'roaming.ft_required', 'roaming.rrm', 'roaming.btm'],
		'Devices choose their own AP, and move when they will: these help them move well. Neighbor reports and AP suggestions suit nearly every network. Fast roaming keeps calls going as people walk, though some older devices cannot join with it.', 'fold'],
	// Less is more (0428): each way of steering is for a problem seen, not
	// to be turned on because it is there. By what it moves a device to: a
	// band, or an AP.
	['Steering', ['§Which band', 'steering.suggest', 'steering.hold_back', 'steering.keep_6g', 'steering.keep_6g_from', 'steering.keep_6g_under', 'steering.community',
		'§Which AP', 'steering.sticky', 'steering.sticky_signal', 'steering.sticky_margin', 'steering.sticky_floor', 'steering.sticky_hold_down', 'steering.sticky_scan',
		// A full radio shares its clients (0381).
		'steering.balance', 'steering.balance_clients', 'steering.balance_by'],
	'Aeolus asks devices to move, or holds them off. Each way is for a problem you have seen on this network: turn on the one for it, and watch the network’s steering record to see that it helps. More of them is not better: they can work against each other, and against the devices’ own roaming.', 'fold'],
	// How many failures running of a client test make an alert (0182).
	['Client tests', ['alert_after'], null, 'fold'],
	// The DHCP servers it has: another is a rogue (0160).
	['DHCP', ['dhcp_servers'], null, 'fold'],
];

// UNDER is what belongs under what (Griff, 2026-12-01, 0428): a setting
// that means something only with another is drawn indented under it, as in
// an outline, so it is plain what it is of. One under a switch shows only
// while the switch is on. Each list follows its parent in SECTIONS.
const UNDER = {
	'roaming.ft': ['roaming.ft_required'],
	'transport.primary.type': ['transport.primary.vlan', 'transport.primary.concentrator', 'transport.primary.vni', 'transport.primary.probe'],
	'transport.fallback.type': ['transport.fallback.vlan', 'transport.fallback.concentrator', 'transport.fallback.vni', 'transport.fallback.probe', 'transport.switching'],
	'transport.switching': ['transport.ha', 'transport.failback', 'transport.holddown'],
	'radius.mac_auth': ['radius.passphrases'],
	'radius.auth_server': ['radius.auth_port', 'radius.auth_secret'],
	'radius.acct_server': ['radius.acct_port', 'radius.acct_secret'],
	'radius.backup.auth_server': ['radius.backup.auth_port', 'radius.backup.auth_secret', 'radius.retry_primary'],
	'radius.backup.acct_server': ['radius.backup.acct_port', 'radius.backup.acct_secret'],
	'radius.vlans': ['radius.vlan_required'],
	'radius.das.client': ['radius.das.secret', 'radius.das.port'],
	'radius.test.user': ['radius.test.password', 'radius.test.method'],
	'reach': ['reach_also'],
	'steering.keep_6g': ['steering.keep_6g_from', 'steering.keep_6g_under'],
	'steering.sticky': ['steering.sticky_signal', 'steering.sticky_margin', 'steering.sticky_floor', 'steering.sticky_hold_down', 'steering.sticky_scan'],
	'steering.balance': ['steering.balance_clients', 'steering.balance_by'],
};

// outline draws each setting of a network's form under the one it is of,
// a level deeper for each (UNDER), and shows those under a switch only
// while it is on, keep_6g's as its own rule says. It returns how to show
// them again, for a rule that changes what is on without a change event,
// as a switch held off.
function outline(prefix, rows) {
	const depth = (k) => {
		for (const [p, kids] of Object.entries(UNDER)) if (kids.includes(k)) return 1 + depth(p);
		return 0;
	};
	for (const [path, r] of rows) {
		const d = path.startsWith(prefix) ? depth(path.slice(prefix.length)) : 0;
		if (d) r.row.classList.add('under', `under${Math.min(d, 2)}`);
	}
	const switches = ['roaming.ft', 'steering.sticky', 'steering.balance'];
	const sync = () => {
		for (const p of switches) {
			const on = !!rows.get(prefix + p)?.it.el.checked;
			for (const k of UNDER[p]) {
				const r = rows.get(prefix + k)?.row;
				if (r) r.hidden = !on;
			}
		}
	};
	for (const p of switches) rows.get(prefix + p)?.it.el.addEventListener('change', sync);
	sync();
	return sync;
}

// ASKS are the ways of steering that ask devices to move, through 802.11k
// and 802.11v (0429), by what each is called.
const ASKS = [['steering.suggest', 'Suggest a higher band'], ['steering.sticky', 'Move sticky clients'], ['steering.balance', 'Balance clients between APs']];

// heldOn is holdable's other half (0429): a switch held on, as 802.11k and
// 802.11v are while a way of steering uses them, saying why beside it.
// Held, it sends what the person made of it, and nothing for its being held:
// turned on from off by hand, it is set on. Let go, it is as it was.
function heldOn(r) {
	if (!r) return () => {};
	const el = r.it.el, locked = el.disabled, changed = r.it.changed, read = r.it.read, initial = el.checked;
	const note = h('span', { class: 'sub', hidden: true });
	el.after(note);
	let held = false, was = el.checked;
	r.it.read = () => (held ? was : read());
	r.it.changed = () => (held ? was !== initial : changed());
	return (on, why) => {
		note.textContent = why || '';
		if (on === held) return;
		held = on;
		if (on) {
			was = el.checked;
			el.checked = true;
		} else el.checked = was;
		el.disabled = on || locked;
		note.hidden = !on;
	};
}

// What a captive portal's kinds are called in its list (0371, 0372).
const PORTAL_KINDS = { click: 'Click-through: guests agree on a page', voucher: 'Voucher: guests type a code' };

// networksTab is the Networks tab of a Locations folder or AP (0047).
export async function networksTab(ctx, id, page, fleet) {
	const org = id === ctx.trees.locations.root;
	const edit = editing(ctx, 'locations', page);
	const home = siteHome(ctx, id, page);
	const [d, at, read, relayed, steered] = await Promise.all([schema(), networksAt(page, home, !!edit),
		org ? fleetList('networks', id) : configs(page.hardware?.aps || []),
		org ? get('/v1/dhcp/relayed').catch(() => null) : null, steeringOver(id, STEERING_HOURS[0][0]).catch(() => null)]);
	const summary = org ? read : null;
	// Only the AP diagnostics on this page use these observations. The
	// editable cards and steering panel use whole-scope indicators below.
	const byID = new Map((fleet?.aps || []).map((a) => [a.id, a]));
	const reports = org ? summary.reports.map((r) => ({
		ap: { id: r.id, name: r.name },
		cfg: { condition: { state: { at: r.at, report: r }, seen: byID.get(r.id)?.seen }, document: { network: r.networks } },
	})) : read;
	const lib = tunnelsAt(page.fields);
	// The bands some AP here has a radio for: one a folder only offers ahead of its APs is not here yet.
	const bandsHere = new Set((page.hardware?.bands || []).filter((b) => !b.ahead).map((b) => b.band));
	const writable = at.folders.filter((f) => f.canEdit);
	// One save for the tab, of what is set here (0203, 0442).
	const save = edit ? pageSave(ctx, 'locations', id) : null;
	const addBox = h('div', { class: 'edit flush' });
	// Each network's card by its ID, for the service folders' draft to mark
	// the ones it takes away (0320).
	// The services folders below the ones offered here, read once for the
	// card override counts (0453).
	const variants = variantsBelow(ctx, at.folders.map((f) => f.id));
	const cards = new Map(at.nets.map((n) => [n.id, networkCard(ctx, d, n, bandsHere, lib, reports, page.node?.kind === 'ap', save, variants, summary?.paths)]));
	// A network added here is this site's own (0442): no profile is made
	// or changed for it.
	const where = edit ? { site: home } : null;
	// A profile not read leaves what reaches here unknown (0443): what was
	// read is shown, and what rests on knowing every network here, adding
	// one, deleting or importing one, waits for it.
	const short = at.failed.length > 0;
	const waiting = short && 'Waits until every profile used here is read';
	// Add a network sits on the line that says where a change is saved,
	// above the cards, so it is in sight as the tab opens (0444); its form
	// opens under it.
	return [
		short && unreadBanner(ctx, at.failed),
		servicesPanel(ctx, id, page, edit, save, cards),
		edit && h('div', { class: 'scopeline' }, destination(home, page.node?.kind === 'ap'),
			where && h('button', { type: 'button', class: at.nets.length ? 'button small' : 'button small primary', disabled: short, title: waiting || 'A network of this site’s own: no profile is made or changed', onclick: () => addForm(ctx, d, where, at.nets, addBox, lib) }, 'Add a network')),
		addBox,
		at.nets.length === 0
			? h('div', { class: 'banner info' }, short ? 'No network could be shown here: see above.' : org ? 'No network is configured at the Org level.' : 'No network reaches here yet.')
			: h('div', { class: 'bands' }, [...cards.values()]),
		summary && networkList(summary),
		dhcpStatus(id, reports, summary),
		summary?.details,
		// The networks the radios beside the Wi-Fi's are part of (0386).
		...iotNetworks(reports, page.node?.kind === 'ap'),
		// What the APs here have of their own, that is not Aeolus's (0137).
		othersPanel(page, reports, { folders: writable.map((f) => ({ id: f.id, name: ctx.name('services', f.id) })), taken: new Set(at.nets.map((n) => n.id)), bands: bandsHere, waiting, own: summary?.own }),
		steeringPanel(id, reports, at.nets, steered, summary),
		transportsStatus(reports),
		radiusStatus(reports),
		relayStatus(relayed),
		save?.bar,
	];
}

// unreadBanner says which profiles used here could not be read, and why,
// with Retry, which reads the page again (0443).
function unreadBanner(ctx, failed) {
	return h('div', { class: 'banner problems', role: 'alert' },
		h('strong', null, failed.length === 1 ? 'A profile used here could not be read' : `${failed.length} profiles used here could not be read`),
		h('ul', null, failed.map((f) => h('li', null, `Profiles › ${ctx.name('services', f.id)}: ${f.why}`))),
		h('div', null, 'Its networks are left out below, and a network that looks this site’s own may be one of them. Adding, deleting and importing a network wait until it is read; what is shown can still be changed. ',
			h('button', { type: 'button', class: 'button small', onclick: () => leave(() => redrawNow()) }, 'Retry')));
}

// destination says, before any editing, where what is changed on this tab
// is saved (0443): here, for here and below, over the profiles'.
function destination(home, ap) {
	return h('div', { class: 'sub destination' }, 'Changes made here are saved ', h('strong', null, home.at),
		ap ? ', for this AP alone' : ', for it and the sites and APs below it', '. The profiles stay as they are.');
}

// tunnelsAt lists the tunnels set at a Locations node, from the values in
// force there (0055): [{id, address, port, mtu, underlay_vlan}] by name.
export function tunnelsAt(fields) {
	const out = new Map();
	for (const [path, r] of Object.entries(fields || {})) {
		const m = path.match(/^concentrators\.([^.]+)\.(address|port|mtu|underlay_vlan)$/);
		if (!m) continue;
		if (!out.has(m[1])) out.set(m[1], { id: m[1] });
		out.get(m[1])[m[2]] = r.value;
	}
	return [...out.values()].sort((a, b) => a.id.localeCompare(b.id));
}

// A network card's home is where what is changed on it is saved (0442): on
// a profile's page, the profile, for every site that uses it; on a site's
// or an AP's, there, over its profiles', for it and what is below it alone
// (Griff, 2026-12-13: "if we add a network at the folder level it should
// not add to the profile, but should remain as a customization at that
// folder"). self is what it calls itself; at, where a change is.
function profileHome(ctx, id) {
	const label = `Profiles › ${ctx.name('services', id)}`;
	return { tree: 'services', node: id, self: 'this profile', label, at: `in ${label}`,
		reach: () => `This changes the network in ${label}, for every site that uses it.` };
}

function siteHome(ctx, id, page) {
	const label = page.node?.name || ctx.name('locations', id);
	const ap = page.node?.kind === 'ap';
	return { tree: 'locations', node: id, self: ap ? 'this AP' : 'this site', label, at: `at ${label}`,
		reach: (n) => `This changes it at ${label} alone${ap ? '' : ', and the sites and APs below it'}${n.site ? '' : `; Profiles › ${ctx.name('services', n.from)} stays as it is`}.` };
}

// place says where a value of a network comes from: a profile, or a site
// or AP (0442).
const place = (ctx, r) => (r.tree === 'locations' ? ctx.name('locations', r.from) : `Profiles › ${ctx.name('services', r.from)}`);

// atHome says whether a value of a network is its home's: set there, or
// locked there.
const atHome = (n, r) => !!r && r.from === n.home.node && (r.tree || 'services') === n.home.tree;

// setHere says whether a value of a network is set at its home, and can be
// taken away there.
const setHere = (n, r) => atHome(n, r) && r.origin === 'self';

// folderNetworksTab is a services folder's Networks tab (0435): its networks
// as Locations › Networks draws them, each a card with its Access and where
// it differs below, editable here, and Add a network into this folder. It is
// no AP's, so every band is drawn as one it may be offered on. A VXLAN
// network's tunnels are those in force at the Org and at each place that
// offers this folder, set there; where two have one name, the first read.
export async function folderNetworksTab(ctx, id, page) {
	const root = ctx.trees.locations.root;
	const places = [...new Set([root, ...(page.placements || []).filter((p) => p.from === p.node && p.services.includes(id)).map((p) => p.node)])].filter(Boolean);
	const [d, ...pages] = await Promise.all([schema(), ...places.map((x) => get(`/v1/trees/locations/nodes/${encodeURIComponent(x)}`).catch(() => null))]);
	const tunnels = new Map();
	for (const t of pages.flatMap((p) => tunnelsAt(p?.fields))) if (!tunnels.has(t.id)) tunnels.set(t.id, t);
	const lib = [...tunnels.values()].sort((a, b) => a.id.localeCompare(b.id));
	const canEdit = !!page.may?.includes('configure');
	const nets = [...netsOf(id, page, canEdit, profileHome(ctx, id)).values()];
	const save = canEdit ? pageSave(ctx, 'services', id) : null;
	const variants = variantsBelow(ctx, [id]);
	const every = new Set(BANDS);
	const addBox = h('div', { class: 'edit flush' });
	return [
		canEdit && h('div', { class: 'scopeline' },
			h('div', { class: 'sub destination' }, 'Changes made here are saved ', h('strong', null, profileHome(ctx, id).at), ', for every site that uses it.'),
			h('button', { type: 'button', class: nets.length ? 'button small' : 'button small primary', onclick: () => addForm(ctx, d, { folder: profileHome(ctx, id) }, nets, addBox, lib) }, 'Add a network')),
		addBox,
		nets.length
			? h('div', { class: 'bands' }, nets.map((n) => networkCard(ctx, d, n, every, lib, [], false, save, variants)))
			: h('div', { class: 'banner info' }, 'No network is made here or in the profiles above.'),
		save?.bar,
	];
}

// networkCard is a network: what it is, with its switches, or, once Edit is
// pressed, its form; each a draft of the page's save.
function networkCard(ctx, d, n, bandsHere, lib, reports, isAP, save, variants, paths) {
	const box = h('div', { class: 'edit' });
	const live = n.canEdit && save ? switches(ctx, n, save) : null;
	// Drawn once, so its switches keep their draft while the form is open.
	const face = h('div', null, view(ctx, n, bandsHere, live, lib, reports, isAP, paths));
	const body = h('div', null, face);
	let edits = null;
	const close = () => {
		edits?.off();
		edits = null;
		body.replaceChildren(face);
	};
	const editIt = () => {
		if (edits) return;
		box.replaceChildren();
		edits = editForm(ctx, d, n, close, lib, save);
		body.replaceChildren(edits.el);
	};
	// Made where it is saved: deleted there. A profile's network a site
	// sets some of goes back to the profile's, there (0442).
	const made = n.site ? n.from === n.home.node : n.home.tree === 'services' && n.fields.ssid?.origin === 'self';
	const varies = !n.site && n.home.tree === 'locations' && Object.values(n.fields).some((r) => setHere(n, r));
	const overrides = networkOverrides(ctx, n, variants);
	return h('section', { class: 'panel netcard' },
		h('h2', null, airSwitch(ctx, n, live),
			n.uncertain
				? h('span', { class: 'chip warn', title: 'A profile used here could not be read, and this may be its network: it can be changed once the profile is read (0443)' }, 'unsure')
				: n.site
				? h('span', { class: 'note', title: 'A network no profile has: made and changed here (0442)' },
					n.from === n.home.node ? `${n.home.self}’s own` : ['from ', link(treeHref('locations', n.from, 'networks'), ctx.name('locations', n.from))])
				: h('span', { class: 'note' }, 'from ', link(`/profiles/${encodeURIComponent(n.from)}`, ctx.name('services', n.from))),
			overrides.toggle,
			n.canEdit && save && h('span', { class: 'controls' },
				h('button', { type: 'button', class: 'button small', onclick: editIt }, 'Edit'),
				varies && h('button', { type: 'button', class: 'button small', title: `Takes away what ${n.home.label} sets of it, so it is as its profile has it`, onclick: () => { close(); asProfile(ctx, n, box); } }, 'Use the profile’s'),
				made && h('button', { type: 'button', class: 'button small danger', onclick: () => { close(); deleteNetwork(ctx, n, box); } }, 'Delete'))),
		overrides.panel,
		body,
		accessBlock(ctx, n),
		box);
}

// deleteNetwork deletes a network where it is defined: what its service
// folder sets for it is unset, in one change (0046, 0048). Every location
// that uses the folder stops offering it, and each AP removes the
// interfaces Aeolus made for it.
// A site's own network (0442) is deleted at the site: its APs, and those
// below that take it from there, stop offering it.
async function deleteNetwork(ctx, n, box) {
	const own = Object.keys(n.fields).filter((k) => setHere(n, n.fields[k])).map((k) => `network.${n.id}.${k}`).sort();
	box.replaceChildren(h('div', { class: 'sub', 'data-editing': true }, 'Checking…'));
	const below = n.site ? [] : await settingsBelow(ctx, n);
	const ops = [{ kind: 'unset', tree: n.home.tree, node: n.home.node, paths: own }, ...below.map((b) => ({ kind: 'unset', tree: 'services', node: b.node, paths: b.paths }))];
	const op = ops.length === 1 ? ops[0] : { kind: 'batch', ops };
	const p = await ask(box, op);
	if (!p) return;
	confirm(ctx, box, op, p, [
		h('div', null, h('strong', null, `Delete ${ssidOf(n)}`)),
		h('div', { class: 'sub' }, n.site
			? `It is removed from ${n.home.label}, so its APs, and those below that have it from there, stop offering it, and each AP listed removes its interfaces for it.`
			: `It is removed from ${n.home.label}, so every site that uses that profile stops offering it, and each AP listed removes its interfaces for it.`),
		below.length > 0 && h('div', { class: 'sub' }, `What ${below.map((b) => `Profiles › ${ctx.name('services', b.node)}`).join(', ')} set${below.length === 1 ? 's' : ''} for it goes with it.`),
	], [
		h('div', { class: 'sub warn' }, 'Its clients on each AP listed are disconnected, and the other networks on those APs drop for a few seconds while the Wi-Fi restarts.'),
	]);
}

// asProfile takes away what a site sets of a profile's network (0442), in
// one change: each value goes back to what is above it, a site's, or the
// profile's.
async function asProfile(ctx, n, box) {
	const own = Object.keys(n.fields).filter((k) => setHere(n, n.fields[k])).sort();
	const paths = own.map((k) => `network.${n.id}.${k}`);
	const op = { kind: 'unset', tree: n.home.tree, node: n.home.node, paths };
	box.replaceChildren(h('div', { class: 'sub', 'data-editing': true }, 'Checking…'));
	const p = await ask(box, op);
	if (!p) return;
	confirm(ctx, box, op, p, [
		h('div', null, h('strong', null, `${ssidOf(n)} at ${n.home.label}, as Profiles › ${ctx.name('services', n.from)} has it`)),
		h('ul', { class: 'becomes' }, own.map((k, i) => {
			const path = paths[i], was = n.profile?.[k];
			return h('li', null, `${group(path).label}: `, SECRET.test(path)
				? `its own → ${was ? 'the profile’s' : 'none'}`
				: [value(path, n.fields[k].value), ' → ', was?.value != null ? value(path, was.value) : 'unset']);
		})),
		h('div', { class: 'sub' }, `What a site above ${n.home.label} sets of it, if anything, stands over the profile’s here.`),
	], [
		h('div', { class: 'sub warn' }, probeOnly(paths) ? PROBE_ONLY : RESTART),
	]);
}

// settingsBelow is what the service folders below a network's own set for
// it, each folder's paths: a folder that turns it off at its locations,
// say. A network is deleted with them, in one change: left behind, each
// would be a network with no name and no way to travel, and its APs'
// configs held (Griff, 2026-11-29: Home Wi-Fi Guest's Delete, refused for
// the Gate's off). A folder below that broke hierarchy keeps its own copy
// of the network, a branch of its own, with what is below it.
async function settingsBelow(ctx, n) {
	const under = foldersBelow(ctx, n.from);
	const pages = await Promise.allSettled(under.map((id) => get(`/v1/trees/services/nodes/${encodeURIComponent(id)}`)));
	const prefix = `network.${n.id}.`;
	return under.map((id, i) => ({
		node: id,
		paths: pages[i].status !== 'fulfilled' ? [] : Object.entries(pages[i].value.fields || {})
			.filter(([path, r]) => path.startsWith(prefix) && r.from === id && (r.origin === 'self' || r.origin === 'locked'))
			.map(([path]) => path).sort(),
	})).filter((b) => b.paths.length > 0);
}

// foldersBelow is every services folder below id, depth first, but not
// one that broke hierarchy: that keeps its own copy of what it has, a
// branch of its own, with what is below it.
function foldersBelow(ctx, id) {
	const list = ctx.trees.services.list;
	const under = [];
	const walk = (at) => {
		for (const c of list.filter((x) => x.parent === at && !x.broken)) {
			under.push(c.id);
			walk(c.id);
		}
	};
	walk(id);
	return under;
}

// variantsBelow reads each services folder below those offered here, once
// for the tab: a Map of its pages by ID, each with what it sets and where it
// is offered. One that cannot be read is left out.
async function variantsBelow(ctx, folders) {
	const under = [...new Set(folders.flatMap((f) => foldersBelow(ctx, f)))];
	const pages = await Promise.allSettled(under.map((id) => get(`/v1/trees/services/nodes/${encodeURIComponent(id)}`)));
	return new Map(under.map((id, i) => [id, pages[i].status === 'fulfilled' ? pages[i].value : null]).filter(([, p]) => p));
}

// Group the settings by who supplied them (0453). A profile used at
// several sites, or setting several fields, is one override on this card.
function networkOverrides(ctx, n, variants) {
	if (n.site) return {};
	const groups = [];
	const prefix = `network.${n.id}.`;
	const own = (r, at) => r.from === at && (r.origin === 'self' || r.origin === 'locked');
	const profile = n.profile || n.fields;
	const profileLink = (id) => link(treeHref('services', id, 'networks'), `Profiles › ${ctx.name('services', id)}`);
	const add = (title, fields) => {
		if (fields.length) groups.push({ title, fields });
	};
	// A profile may itself rename an inherited SSID.
	if (profile.ssid && (profile.ssid.from !== n.from || profile.ssid.inherited != null || profile.ssid.inherited_hidden)) {
		add(profileLink(n.from), Object.entries(profile).filter(([, r]) => own(r, n.from)));
	}
	const sites = new Map();
	for (const [k, r] of Object.entries(n.fields)) {
		if (r.tree !== 'locations') continue;
		if (!sites.has(r.from)) sites.set(r.from, []);
		sites.get(r.from).push([k, r]);
	}
	for (const [id, fields] of sites) {
		const name = ctx.name('locations', id);
		const at = id === n.home.node ? `${name} (here)` : name;
		add([at, ' · ', profileLink(n.from)], fields);
	}

	const cell = (path, v) => {
		if (v == null) return h('span', { class: 'sub' }, 'Not set');
		if (SECRET.test(path) || v?.sealed) return h('span', { class: 'sub' }, 'Hidden');
		return value(path, v);
	};
	const row = ([k, r]) => {
		const path = prefix + k;
		// The nearest location setting wins over the profile (0442). A
		// restricted ancestor gives no permission to guess the old value.
		const before = r.inherited ?? (r.tree === 'locations' ? profile[k]?.value : undefined);
		return h('tr', null,
			h('th', { scope: 'row' }, group(path).label),
			h('td', null, r.inherited_hidden ? 'Unavailable' : cell(path, before)),
			h('td', null, cell(path, r.value)));
	};
	const table = ({ title, fields }) => h('table', null,
		h('caption', null, title),
		h('thead', null, h('tr', null, ['Setting', 'Inherited', 'Override'].map((label) => h('th', { scope: 'col' }, label)))),
		h('tbody', null, fields.map(row)));

	const panel = h('div', { class: 'net-overrides', id: `net-overrides-${encodeURIComponent(n.id)}`, hidden: true });
	const toggle = h('button', { type: 'button', class: 'net-override-count', hidden: true,
		'aria-expanded': 'false', 'aria-controls': panel.id, onclick: () => {
			if (!panel.hasChildNodes()) panel.append(...groups.map(table));
			panel.hidden = !panel.hidden;
			toggle.setAttribute('aria-expanded', String(!panel.hidden));
		} });
	variants.then((pages) => {
		for (const id of foldersBelow(ctx, n.from)) {
			const page = pages.get(id);
			if (!page) continue;
			const fields = Object.entries(page.fields || {}).filter(([path, r]) => path.startsWith(prefix) && own(r, id));
			if (!fields.length) continue;
			const places = (page.placements || []).filter((p) => p.from === p.node && p.services.includes(id)).map((p) => ctx.name('locations', p.node));
			add([profileLink(id), places.length ? ` · At ${places.join(', ')}` : ' · No sites yet'],
				fields.map(([path, r]) => [path.slice(prefix.length), r]));
		}
		if (!groups.length) {
			toggle.remove();
			panel.remove();
			return;
		}
		const count = groups.length === 1 ? '1 override' : `${groups.length} overrides`;
		toggle.append(count, icon('chevron'));
		toggle.title = 'Compare settings supplied by each profile or location with inherited values';
		toggle.setAttribute('aria-label', `${count} for ${ssidOf(n)}`);
		toggle.hidden = false;
	});
	return { toggle, panel };
}

// accessBlock is a network card's Access (0434): who gets on, and how, in
// one place. Its security; the RADIUS server its clients, or their devices'
// MACs, sign in at; its per-user keys, managed here, many at once too; its
// portal, and the vouchers and guests the portal keeps. The keys were managed
// on the services folder's page, and the vouchers and guests here, apart from
// how the network lets anyone on at all.
function accessBlock(ctx, n) {
	const f = (k) => n.fields?.[k]?.value;
	const row = (label, v) => h('div', { class: 'row' }, h('div', { class: 'label' }, label), h('div', { class: 'value' }, v));
	const sec = f('security');
	const enterprise = String(sec || '').endsWith('-enterprise');
	const server = (enterprise || f('radius.mac_auth')) && f('radius.auth_server');
	const portal = f('portal');
	const parts = [
		row('Security', security(sec)),
		server && row(enterprise ? 'Signs in at' : 'Devices’ MACs at',
			`${server}:${f('radius.auth_port') ?? 1812}${f('radius.backup.auth_server') ? `, then ${f('radius.backup.auth_server')}` : ''}`),
		// Per-user keys are kept in a profile (0070): a site's own network
		// has none (0442).
		sec === 'wpa2-psk' && !n.site && keysBlock(n),
		// A portal its guests agree at (0371), or type a voucher's code at (0372).
		portal === 'click' && row('Portal', `guests agree on a page, and are let on for ${lasts((f('portal_session') ?? 1440) * 60)}`),
		portal === 'voucher' && row('Portal', n.site
			? 'guests type a voucher’s code; vouchers are made for a profile’s network, so none can be made for this one'
			: 'guests type a voucher’s code, and are let on for its time'),
	];
	// Its vouchers and guests are kept by a profile's network (0442).
	return h('div', { class: 'access' }, h('h3', null, 'Access'), parts, (portal === 'click' || portal === 'voucher') && !n.site && portalBlock(ctx, n));
}

// view is one network as it is read: its settings a row each, and its
// transports drawn.
function view(ctx, n, bandsHere, live, lib, reports = [], isAP = false, paths) {
	const f = (k) => n.fields?.[k]?.value;
	const asks = f('bands') || BANDS;
	const row = (label, v) => v != null && v !== '' && h('div', { class: 'row' }, h('div', { class: 'label' }, label), h('div', { class: 'value' }, v));
	// A transport, drawn (path.js): a VXLAN one from where its tunnel starts
	// to its far end, coloured by the probes of the APs here; a VLAN one on
	// the uplink.
	const transport = (slot) => {
		const type = f(`transport.${slot}.type`);
		if (!type) return null;
		if (type !== 'vxlan') return vlanPath(f(`transport.${slot}.vlan`));
		const id = f(`transport.${slot}.concentrator`), vni = f(`transport.${slot}.vni`), ask = f(`transport.${slot}.probe`);
		const t = lib.find((c) => c.id === id) || {};
		return vxlanPath({ start: t.underlay_vlan, tunnel: id, port: t.port, mtu: t.mtu, vnis: [{ vni, by: ask ? `asks ${ask}` : null }], address: t.address },
			paths?.[vni] || probed(reports, [vni], isAP));
	};
	const primary = transport('primary'), fallback = transport('fallback');
	const switching = f('transport.switching') === 'automatic'
		? `switches automatically${f('transport.failback') === 'equal' ? '' : `, back after ${f('transport.holddown') ?? 300} s`}${f('transport.ha') ? ', HA' : ''}`
		: 'report only';
	// 802.11r where the network signs its clients in: elsewhere APs are given none (0423).
	const roaming = [f('roaming.ft') && !SIGNS_NONE_IN.has(f('security')) && '11r', f('roaming.rrm') && '11k', f('roaming.btm') && '11v'].filter(Boolean);
	// Set before they were hidden (0360): shown, and said to do nothing.
	// What each client is held to, and all of them on an AP together (0373).
	const kbps = (n) => (n >= 1000 ? `${n / 1000} Mbit/s` : `${n} kbit/s`);
	const limits = [
		f('rate_limit.down_kbps') && `each client ${kbps(f('rate_limit.down_kbps'))} down`, f('rate_limit.up_kbps') && `${f('rate_limit.down_kbps') ? '' : 'each client '}${kbps(f('rate_limit.up_kbps'))} up`,
		f('rate_limit.total_down_kbps') && `all on an AP ${kbps(f('rate_limit.total_down_kbps'))} down`, f('rate_limit.total_up_kbps') && `${f('rate_limit.total_down_kbps') ? '' : 'all on an AP '}${kbps(f('rate_limit.total_up_kbps'))} up`,
	].filter(Boolean);
	return [
		h('div', { class: 'row' },
			h('div', { class: 'label' }, 'On radios'),
			h('div', { class: 'value' }, BANDS.filter((b) => asks.includes(b)).map((b) => {
				// 6 GHz takes WPA3 and OWE only (0086).
				if (b === '6g' && !SIX_GHZ.has(f('security')))
					return h('span', { class: 'chip band none', title: '6 GHz takes WPA3 or OWE only' }, bandName(b) + (f('bands') ? ' (not allowed: WPA3 or OWE only)' : ' (not offered: WPA3 or OWE only)'));
				return bandsHere.has(b)
					? h('span', { class: 'chip band' }, bandName(b))
					: h('span', { class: 'chip band none', title: 'No radio here for this band' }, bandName(b) + ' (no radio here)');
			}))),
		primary && h('div', { class: 'pathbox' },
			h('div', { class: 'label' }, fallback ? 'Travels over, first' : 'Travels over'), primary,
			fallback && [h('div', { class: 'label' }, 'then', h('span', { class: 'sub' }, ` · ${switching}`)), fallback]),
		row('Roaming', roaming.length ? roaming.join(', ') : 'off'),
		steeringRow(ctx, n, live),
		multicastRow(ctx, n, live),
		f('hidden') && row('Hidden', 'yes'),
		f('isolation') && row('Client isolation', 'on'),
		// Held to the internet by each AP's firewall (0370).
		f('reach') === 'internet' && row('Clients reach', `the internet, nothing local${(f('reach_also') || []).length ? `; and ${f('reach_also').join(', ')}` : ''}`),
		// Off the air on an AP that cannot reach its way on (0201).
		f('transport.down_when_lost') && row('When lost', 'off the air on an AP that cannot reach it'),
		limits.length > 0 && row('Rate limit', limits.join(', ')),
		f('traffic_class') && f('traffic_class') !== 'as-marked' && row('Traffic class', f('traffic_class')),
	];
}

const ssidOf = (n) => n.fields.ssid?.value || n.id;

// The security modes 6 GHz takes (0086): WPA3, alone or in transition, and
// OWE. A WPA2 or open network is not offered there.
const SIX_GHZ = new Set(['wpa3-sae', 'wpa2-wpa3', 'owe', 'wpa3-enterprise', 'wpa2-wpa3-enterprise']);

// The security modes that sign no client in (0423): open, and OWE, which
// encrypts without asking who joins. Fast roaming (802.11r) roams the keys
// a sign-in made, so it has no place on them, and APs are given none.
const SIGNS_NONE_IN = new Set(['open', 'owe']);

// holdable greys out a switch of a network's form that its other settings
// leave no use for, and says why beside it, so the person sees what it is
// for (Griff, 2026-11-30): held, it shows off and sends no change of its
// own; let go, it is as it was, the person's or the folder's. It returns
// hold(on). A switch locked above stays so.
function holdable(r, why) {
	if (!r) return () => {};
	const el = r.it.el, locked = el.disabled, changed = r.it.changed;
	const note = h('span', { class: 'sub warn', hidden: true }, why);
	el.after(note);
	let held = false, was = el.checked;
	r.it.changed = () => !held && changed();
	return (on) => {
		if (on === held) return;
		held = on;
		if (on) {
			was = el.checked;
			el.checked = false;
		} else el.checked = was;
		el.disabled = on || locked;
		note.hidden = !on;
	};
}

// tunnelName names a tunnel with its far end, where it is set here.
export function tunnelName(lib, id) {
	const t = lib.find((c) => c.id === id);
	return t?.address ? `${id} (${t.address})` : id;
}

// lockedAbove says whether a network's field is locked other than where it
// is saved, so it cannot be changed there: above its profile, or by its
// profile for a site (0442).
const lockedAbove = (n, k) => n.fields[k]?.origin === 'locked' && !atHome(n, n.fields[k]);

// whence marks a value locked other than where the network is saved, the
// reason it cannot be changed here. Where a value merely comes from is not
// said on each row (Griff: "trim it everywhere").
function whence(ctx, n, r) {
	return r && r.origin === 'locked' && !atHome(n, r) ? h('span', { class: 'sub' }, `locked by ${place(ctx, r)}`) : null;
}

// afterUnset is what a field of a network becomes where what its home sets
// of it is taken away: what is above there, as the manager says; at a site,
// with none above, its profile's (0442).
function afterUnset(n, seen, path) {
	const a = seen.after(path);
	if (n.home.tree !== 'locations') return a;
	return a?.value != null ? { ...a, tree: 'locations' } : n.profile?.[path.slice(`network.${n.id}.`.length)] || null;
}

const RESTART = 'Applying restarts the Wi-Fi on each AP listed; its clients drop for a few seconds and reconnect.';

// The ways a network's clients are steered (0138), each a switch of its
// own, and what each does, said where it is switched.
const WAYS = [
	['suggest', 'Suggest a higher band',
		'A client that can use a higher band the AP has this network on, and is near enough for it, is asked to move there (802.11v). It may say no, and is asked three times at most while it stays joined.'],
	['hold_back', 'Hold back 2.4 GHz',
		'A client known to use a higher band is kept off 2.4 GHz for two and a half seconds as it comes to join, so that it finds the higher band first. Then 2.4 GHz is open to it again.'],
	['sticky', 'Move sticky clients',
		'A client another AP hears more strongly by its probes (5 dB unless set), or that says it hears the network there more strongly (802.11k, asked where it is weak and no other AP hears it), and heard under -65 dBm here, is told to go there; so is one whose signal stays weak while the network has a better place for it. One that stays is put off, and kept off this AP for ten seconds unless set. One that comes straight back is left alone for half an hour, and longer each time it does so again. The APs tell one another how they hear clients by radio resource management.'],
];

// switches is a network's on and off (0489), its steering and its multicast
// to unicast (0051, 0138) as a part of the page's save, where it is saved (0442): want is what each is
// to be, by path, a value or UNSET; paint, what draws them again.
function switches(ctx, n, save) {
	const want = {};
	const paints = [];
	const prefix = `network.${n.id}.`;
	const is = (k) => n.fields[k]?.value === true;
	// A way of steering, as set: band_steering is the older name of suggest
	// (0050), in force where suggest is not set.
	const wayOn = (key) => is(`steering.${key}`) || (key === 'suggest' && n.fields['steering.suggest'] === undefined && is('band_steering'));
	// 802.11k and 802.11v are on already, by the network's own settings or
	// by the other way that asks: turning this one on or off then changes
	// nothing an AP's Wi-Fi starts again for.
	const kv = (key) => (is('roaming.rrm') && is('roaming.btm')) || wayOn(key === 'suggest' ? 'sticky' : 'suggest');
	const mcKey = (v) => (v === true ? 'all' : v === false ? 'none' : 'default');
	const mcPath = `${prefix}multicast_to_unicast`;
	// On the air unless set off (0489). What it would be with what is set
	// here taken away, or null where that is not known: then it is set
	// outright.
	const airPath = `${prefix}enabled`;
	const own = n.fields.enabled, airOn = own?.value !== false;
	const airAbove = !setHere(n, own) || own.inherited_hidden ? null
		: (own.inherited ?? (n.home.tree === 'locations' ? n.profile?.enabled?.value : undefined)) !== false;
	const live = {
		paint: () => paints.forEach((f) => f()),
		onPaint: (f) => paints.push(f),
		// on says whether a way is on, as drafted or set.
		on: (key) => (`${prefix}steering.${key}` in want ? want[`${prefix}steering.${key}`] === true : wayOn(key)),
		multicast: () => (mcPath in want ? mcKey(want[mcPath]) : mcKey(n.fields.multicast_to_unicast?.value)),
		air: () => (airPath in want ? (want[airPath] === UNSET ? airAbove : want[airPath]) : airOn),
		// setAir drafts the network on or off here: taking away what is set
		// here where that does it, so it follows what is above again.
		setAir(on) {
			if (on === airOn) delete want[airPath];
			else want[airPath] = airAbove === on ? UNSET : on;
		},
		// turn is the switch on the card: the network's form, where it is
		// open, takes what it set.
		turn(on) {
			live.setAir(on);
			live.paint();
			save.changed(part, { [airPath]: on });
		},
		// set drafts a value, or, where it is what is set, none.
		set(path, v) {
			const k = path.slice(prefix.length);
			const way = k.startsWith('steering.') && k.slice('steering.'.length);
			const same = way ? (v === true) === wayOn(way) : mcKey(v === UNSET ? undefined : v) === mcKey(n.fields[k]?.value);
			if (same) delete want[path];
			else want[path] = v;
		},
		changed: () => save.changed(part),
	};
	const part = {
		tree: n.home.tree,
		node: n.home.node,
		changes: () => ({ ...want }),
		dirty: () => Object.keys(want).length > 0,
		undo: () => {
			for (const k of Object.keys(want)) delete want[k];
			live.paint();
		},
		// What the network's form sets of them, shown here too: only what
		// the card shows, so it holds no draft of another steering field
		// unseen, as one the form no longer sends (one greyed out, or the
		// form cancelled), which its summary cannot say.
		take: (values) => {
			for (const [path, v] of Object.entries(values))
				if (path === airPath) live.setAir(v !== false);
				else if (path === mcPath || WAYS.some(([key]) => path === `${prefix}steering.${key}`)) live.set(path, v);
			live.paint();
		},
		summary: (values, seen) => [
			h('div', null, h('strong', null, `${ssidOf(n)} ${n.home.at}`)),
			h('ul', { class: 'becomes' }, Object.entries(values).map(([path, v]) => {
				const k = path.slice(prefix.length);
				const after = v === UNSET ? afterUnset(n, seen, path) : null;
				if (path === airPath) return h('li', null, `Broadcast: ${airOn ? 'on' : 'off'} → ${airOn ? 'off' : 'on'}`, after && !atHome(n, after) ? ` (from ${place(ctx, after)})` : '');
				if (k === 'multicast_to_unicast') return h('li', null, `Multicast to unicast: ${MULTICAST.find(([x]) => x === mcKey(n.fields[k]?.value))[1]} → ${MULTICAST.find(([x]) => x === mcKey(v === UNSET ? undefined : v))[1]}`);
				const [key, label] = WAYS.find(([x]) => `steering.${x}` === k);
				return h('li', null, `${label}: ${wayOn(key) ? 'on' : 'off'} → ${(v === UNSET ? after?.value === true : v === true) ? 'on' : 'off'}`,
					after && !atHome(n, after) ? ` (from ${place(ctx, after)})` : '');
			})),
			Object.entries(values).some(([path, v]) => v === true && !path.endsWith('.hold_back') && path !== mcPath && path !== airPath && !kv(path.split('.').pop())) &&
				h('div', { class: 'sub' }, 'It also turns on 802.11k and 802.11v for the network, by which a client is asked.'),
			h('div', { class: 'sub' }, n.home.reach(n)),
		],
		// The Wi-Fi restarts for multicast, and for a way that asks where
		// 802.11k and 802.11v are not on already.
		notes: (values) => [
			airPath in values && airOn && h('div', { class: 'sub warn' }, `The clients on ${ssidOf(n)} are disconnected on each AP listed.`),
			Object.keys(values).some((path) => path === mcPath || path === airPath || (!path.endsWith('.hold_back') && !kv(path.split('.').pop())))
				&& h('div', { class: 'sub warn' }, RESTART),
		],
	};
	save.register(part);
	return live;
}

// airSwitch turns a network on or off where its card is, a site, an AP or a
// profile (0489), a draft of the page's save: live, where it may be changed.
// Where it may not, it says what is in force. It is drawn before the SSID,
// with On or Off under it. A test network has none: it is on only while
// someone switches it on (0179).
function airSwitch(ctx, n, live) {
	const says = h('span', { class: 'airsays', 'aria-hidden': 'true' });
	const locked = whence(ctx, n, n.fields.enabled)?.textContent;
	const sw = n.fields.test?.value !== true && h('button', {
		type: 'button', class: 'switch', role: 'switch', 'aria-label': `Broadcast ${ssidOf(n)}`,
		title: [`Whether ${ssidOf(n)} is broadcast ${n.home.tree === 'services' ? 'where this profile is used' : n.home.at}. Off keeps its settings.`, locked].filter(Boolean).join(' Cannot be changed here: '),
		disabled: !live || lockedAbove(n, 'enabled'), onclick: () => live.turn(!live.air()),
	});
	const paint = () => {
		const on = live ? live.air() : n.fields.enabled?.value !== false;
		if (!sw) return;
		says.textContent = on ? 'On' : 'Off';
		sw.classList.toggle('on', on);
		sw.setAttribute('aria-checked', String(on));
	};
	paint();
	live?.onPaint(paint);
	return [sw && h('span', { class: 'airswitch' }, sw, says), ssidOf(n),
		!sw && n.fields.enabled?.value === false && h('span', { class: 'chip idle' }, 'off')];
}

// steeringRow switches each way of steering for a network in its service
// folder (0138), a draft of the page's save: live, where it may be changed.
// A switch shows what is drafted, or in force. Turned off, what this folder
// set is unset, so it follows what is above; or, where it would then still
// be on, it is set off here.
function steeringRow(ctx, n, live) {
	const cell = h('div', { class: 'value ways' });
	const paint = () => cell.replaceChildren(...WAYS.map(([key, label, about]) => {
		const k = `steering.${key}`, path = `network.${n.id}.${k}`;
		const own = n.fields[k];
		const older = key === 'suggest' && n.fields.band_steering?.value === true;
		// What it would be with this one's taken away, at a site: its
		// profile's (0442).
		const under = n.home.tree === 'locations' ? n.profile?.[k] : undefined;
		const field = own ?? (key === 'suggest' ? n.fields.band_steering : undefined);
		const on = live ? live.on(key) : field?.value === true;
		return h('span', { class: 'each' },
			h('button', {
				type: 'button', class: 'switch' + (on ? ' on' : ''), role: 'switch', 'aria-checked': String(on), 'aria-label': label,
				title: about, disabled: !live || lockedAbove(n, k), onclick: () => {
					live.set(path, on ? (setHere(n, own) && !older && under?.value !== true ? UNSET : false) : true);
					live.paint();
					live.changed();
				},
			}),
			h('span', { class: 'switchsays' }, label), ' ',
			whence(ctx, n, field));
	}));
	paint();
	live?.onPaint(paint);
	return h('div', { class: 'row' }, h('div', { class: 'label' }, 'Steering'), cell);
}

const MULTICAST = [
	['default', 'OpenWrt default', 'Only the groups clients joined (IGMP/MLD snooping)'],
	['all', 'All', 'All multicast (ARP, IPv4, IPv6), to each client as unicast'],
	['none', 'None', 'No multicast is sent as unicast'],
];

// multicastRow picks multicast-to-unicast for a network in its service
// folder (0049, 0051): OpenWrt's default (unset), all, or none; a draft of
// the page's save: live, where it may be changed.
function multicastRow(ctx, n, live) {
	const k = 'multicast_to_unicast';
	const path = `network.${n.id}.${k}`;
	const field = n.fields[k];
	const fixed = !live || lockedAbove(n, k);
	const seg = h('span', { class: 'segmented', role: 'group', 'aria-label': 'Multicast to unicast' });
	const paint = () => {
		const now = live ? live.multicast() : field?.value === true ? 'all' : field?.value === false ? 'none' : 'default';
		seg.replaceChildren(...MULTICAST.map(([key, text, help]) => h('button', {
			type: 'button', class: key === now ? 'on' : null, 'aria-pressed': String(key === now), title: help,
			// The default is unset here; a value set above cannot be unset
			// here, nor at a site one its profile sets (0442).
			disabled: key === now || fixed || (key === 'default' && (!setHere(n, field) || (n.home.tree === 'locations' && n.profile?.[k]?.value != null))),
			onclick: () => {
				live.set(path, key === 'default' ? UNSET : key === 'all');
				live.paint();
				live.changed();
			},
		}, text)));
	};
	paint();
	live?.onPaint(paint);
	return h('div', { class: 'row' },
		h('div', { class: 'label' }, 'Multicast to unicast'),
		h('div', { class: 'value' }, seg, whence(ctx, n, field)));
}

// What a way of steering is called where its doings are shown, and what
// counts as its having worked: the client is on a higher band, or, for a
// weak one, off the band it was weak on.
const STEERED = {
	suggest: ['Suggest', ['moved'], 'moved up'],
	hold: ['Hold back', ['moved'], 'took a higher band'],
	sticky: ['Sticky clients', ['moved', 'left'], 'moved off'],
	keep: ['Keep on 6 GHz', ['stayed', 'left'], 'steered to 6 GHz'],
	// Asked to a less full AP (0381): it went, or took another band here.
	balance: ['Balance', ['left', 'moved'], 'went to a less full AP'],
};
const ASKED = { btm: 'asked to move', held: 'held off', kick: 'put off', none: '—' };
// Why a sticky client was asked to go (0289).
const WHY = { weak: 'Sticky: weak', better: 'Sticky: heard better', home: 'Client steering: its APs', nearest: 'Client steering: nearest AP' };
const CAME = {
	suggest: { moved: 'moved up', refused: 'said no', stayed: 'stayed', left: 'left', back: 'came back down' },
	hold: { moved: 'joined a higher band', joined: 'joined 2.4 GHz all the same', left: 'did not join here', back: 'came back down' },
	sticky: { moved: 'moved to a better band here', left: 'left', back: 'came back', recovered: 'was heard well again', stayed: 'stayed' },
	keep: { stayed: 'kept, and let go on 6 GHz', left: 'kept until it left' },
	balance: { left: 'went', moved: 'moved to another band here', refused: 'said no', stayed: 'stayed' },
};

// What came of an asking, by where its client was let on next (0291):
// each a chip's look and what it says. Set against how its old AP heard it
// on the same band only: on another band it is not compared.
const RESULT = {
	stronger: ['ok', 'heard better there'], weaker: ['warn', 'heard worse there'], alike: ['idle', 'heard alike there'],
	band: ['idle', 'on another band'], back: ['warn', 'back where it was'], unknown: ['idle', 'how well not known'],
};
// then is where an asking's client was let on next, and how strongly it was
// heard there, beside how its old AP heard it.
const then = (e) => {
	const x = e.after;
	if (!x) return h('span', { class: 'sub' }, '—');
	const was = e.signal != null && (x.band === e.from ? ` (was ${e.signal})` : ` (was ${e.signal} on ${bandName(e.from)})`);
	return [`→ ${x.ap_name || 'another AP'} ${bandName(x.band)}${x.signal != null ? ` ${x.signal} dBm` : ''}`,
		was && h('span', { class: 'sub', title: RESULT[e.result]?.[1] || '' }, was)];
};
// results is, of the askings weighed, how many of their clients were heard
// better and worse where they went: one chip, the rest in its title.
const results = (r) => {
	const n = Object.values(r || {}).reduce((sum, v) => sum + v, 0);
	if (!n) return null;
	const better = r.stronger || 0, worse = r.weaker || 0;
	return h('span', { class: 'chip ' + (worse > better ? 'warn' : better ? 'ok' : 'idle'), title: Object.entries(r).map(([k, v]) => `${v} ${RESULT[k]?.[1] || k}`).join(', ') },
		`Where they went: ${better} heard better, ${worse} worse`);
};

// The times steering is counted over, in hours.
const STEERING_HOURS = [[24, 'A day'], [168, 'A week'], [720, '30 days']];
const steeringOver = (id, hours) => get(`/v1/steering?under=${encodeURIComponent(id)}&hours=${hours}`);

// steeringPanel shows whether steering works here (0139): for each steered
// network, how many of the clients asked by each way then moved, over a
// day, a week or a month, as the manager counts the askings the APs say.
// Which ways are on, and where steering is not running, is as each AP last
// reported (0138). The rest is a click down: the same an AP at a time, the
// clients asked most, and the latest askings.
function steeringPanel(id, reports, nets, first, summary) {
	const ssid = (n) => nets.find((x) => x.id === n)?.fields.ssid?.value || n;
	// What the APs say now: the ways on for each network, and the APs whose
	// config has them steer and whose steering is not running.
	const on = new Map(Object.entries(summary?.steering || {}).map(([id, ways]) => [id, new Set(ways)])), stopped = [];
	for (const { ap, cfg } of reports) {
		if (summary && cfg.condition.state.report.stopped) stopped.push(ap);
		const s = cfg?.condition?.state?.report?.steer;
		if (!s) continue;
		if (!s.running) {
			stopped.push(ap);
			continue;
		}
		for (const n of s.networks || []) {
			const ways = on.get(n.network) || new Set();
			for (const w of Object.keys(STEERED)) if (n[w]) ways.add(w);
			if (ways.size) on.set(n.network, ways);
		}
	}
	const stoppedCount = summary?.counts?.stopped ?? stopped.length;
	if (!on.size && !stoppedCount && !first?.networks?.length) return null;
	const chips = (counts, ways) => Object.keys(STEERED).filter((w) => ways?.has(w) || counts?.[w]).map((w) => {
		const [name, good, did] = STEERED[w], c = counts?.[w] || {};
		const asked = c.asked || 0, worked = good.reduce((sum, g) => sum + (c[g] || 0), 0);
		if (!asked) return h('span', { class: 'chip idle', title: 'It asked no client in this time' }, `${name}: none asked`);
		return h('span', { class: 'chip ' + (worked * 2 >= asked ? 'ok' : 'warn'), title: Object.entries(c).filter(([k]) => k !== 'asked').map(([k, v]) => `${v} ${CAME[w][k] || k}`).join(', ') },
			`${name}: ${worked} of ${asked} ${did}${c.back ? `, ${c.back} came back` : ''}`);
	});
	const box = h('section', { class: 'panel' });
	const client = (c) => clientLink(c.mac, called(c.mac, c.host) || c.mac);
	const fold = (title, table) => h('details', { class: 'fold' }, h('summary', null, title), table);
	let hours = STEERING_HOURS[0][0], asked = 0;
	const pick = async (v) => {
		hours = v;
		// Only the latest asking is drawn: an answer to an earlier choice
		// that comes in late does not replace it.
		const mine = ++asked;
		const got = await steeringOver(id, v).catch(() => null);
		if (mine === asked) draw(got);
	};
	const draw = (v) => {
		const counted = new Map((v?.networks || []).map((n) => [n.network, n]));
		const ids = [...new Set([...on.keys(), ...counted.keys()])].sort((x, y) => ssid(x).localeCompare(ssid(y)));
		const rows = [];
		for (const n of ids) {
			const c = counted.get(n);
			rows.push(h('tr', null, h('td', null, ssid(n)), h('td', null, h('div', { class: 'ways' }, chips(c?.counts, on.get(n)), results(c?.results)))));
			if (c?.aps.length > 1)
				rows.push(h('tr', { class: 'under' }, h('td', { colspan: 2 }, h('details', null,
					h('summary', null, `On each of the ${c.aps.length} APs that asked`),
					h('table', { class: 'list' }, c.aps.map((a) => h('tr', null,
						h('td', null, link(`/aps/${encodeURIComponent(a.ap)}`, a.name)),
						h('td', null, h('div', { class: 'ways' }, chips(a.counts), results(a.results))))))))));
		}
		const latest = v?.latest || [], most = v?.clients || [];
		// Which network an asking was of is said where there is more than one.
		const several = ids.length > 1;
		// A part there is none of is left out: replaceChildren would write its false.
		box.replaceChildren(...[
			h('h2', null,
				h('span', { class: 'title' }, 'Steering', spanPicker(hours, pick, STEERING_HOURS)),
				h('span', { class: 'note' }, 'what was asked of clients, and what came of it')),
			!v && h('div', { class: 'banner warn' }, 'What steering asked of clients could not be read.'),
			rows.length > 0 && h('table', { class: 'list' },
				h('tr', null, ['Network', 'What came of it'].map((t) => h('th', null, t))),
				rows),
			stoppedCount > 0 && h('p', { class: 'sub pad' }, h('span', { class: 'chip warn' }, 'not running'), ' on ',
				stoppedCount > stopped.length && `${stoppedCount} APs${stopped.length ? ' including ' : ''}`,
				stopped.map((ap, i) => [i > 0 && ', ', link(`/aps/${encodeURIComponent(ap.id)}`, ap.name)]),
				': clients join there as on a network that is not steered.'),
			most.length > 0 && fold(`The ${most.length === 1 ? 'client' : `${most.length} clients`} asked most`, h('table', { class: 'list' },
				h('tr', null, ['Client', 'Asked', 'Moved', 'Said no', 'Came back', 'Last asked'].map((t) => h('th', null, t))),
				most.map((c) => h('tr', null,
					h('td', null, client(c)),
					h('td', null, String(c.asked)),
					h('td', null, String(c.moved)),
					h('td', null, c.refused ? String(c.refused) : h('span', { class: 'sub' }, '0')),
					h('td', null, c.back ? String(c.back) : h('span', { class: 'sub' }, '0')),
					h('td', { class: 'sub nowrap' }, ago(c.last)))))),
			latest.length > 0 && fold(`The latest ${latest.length === 1 ? 'asking' : `${latest.length} askings`}`, h('table', { class: 'list' },
				h('tr', null, ['When', 'AP', 'Client', several && 'Network', 'Way', 'It was', 'On', 'It answered', 'What came of it', 'Then', 'After'].filter(Boolean).map((t) => h('th', null, t))),
				latest.map((e) => h('tr', null,
					h('td', { class: 'sub nowrap', title: when(e.at) }, ago(e.at)),
					h('td', { class: 'nowrap' }, e.ap_name),
					h('td', { class: 'nowrap' }, client(e)),
					several && h('td', null, ssid(e.network)),
					h('td', { class: 'nowrap' }, (e.method === 'sticky' && WHY[e.why]) || STEERED[e.method]?.[0] || e.method),
					h('td', { class: 'nowrap' }, ASKED[e.asked] ?? e.asked),
					// For one heard better elsewhere, that AP and how it heard it (0289).
					h('td', { class: 'nowrap' }, [bandName(e.from), e.signal != null && `, ${e.signal} dBm`,
						e.elsewhere && h('span', { class: 'sub' }, `; ${e.elsewhere.name}${e.elsewhere.signal != null ? ` ${e.elsewhere.signal} dBm` : ''}`)]),
					h('td', null, e.answer === 'accepted' ? 'yes' : e.answer === 'refused' ? `no${e.code != null ? ` (${e.code})` : ''}` : '—'),
					h('td', null, CAME[e.method]?.[e.outcome] || e.outcome),
					// Where it was let on next, and how well (0291).
					h('td', { class: 'nowrap' }, then(e)),
					h('td', { class: 'nowrap' }, `${e.took} s`)))))].filter(Boolean));
	};
	draw(first);
	return box;
}

// How each verdict of a network's transport is shown (0059, 0061).
const VERDICT = {
	up: ['ok', 'answering'], down: ['bad', 'down'], unverified: ['warn', 'unverified'],
	unknown: ['idle', 'starting'], off: ['idle', 'standing by'],
};

// transportsStatus shows, for each network with a fallback on each AP here,
// which transport carries it and how each is doing, by the AP's prober
// (0061): a VLAN transport probed on the uplink, a VXLAN one on its tunnel.
// Under it, the last switch, or why a switch that is due cannot be made.
function transportsStatus(reports) {
	const rows = [];
	for (const { ap, cfg } of reports) {
		const st = cfg?.condition?.state;
		const report = st?.report;
		const vlans = new Map((report?.vlan_probes || []).map((v) => [v.vlan, v.probe]));
		const tunnels = new Map((report?.vxlan?.tunnels || []).map((t) => [t.vni, t.probe]));
		for (const [id, s] of Object.entries(report?.transports || {}).sort()) {
			const n = cfg.document?.network?.[id];
			const how = (slot) => {
				const t = n?.transport?.[slot];
				const [cls, word] = VERDICT[s[slot]] || ['idle', s[slot] || 'not reported'];
				const lease = t && report?.leases?.[t.type + (t.type === 'vlan' ? t.vlan : t.vni)];
				const p = lease ? { lease } : t?.type === 'vlan' ? vlans.get(t.vlan) : t?.type === 'vxlan' ? tunnels.get(t.vni) : null;
				return [
					h('span', { class: 'chip ' + cls }, `${!t ? slot : t.type === 'vlan' ? 'VLAN ' + t.vlan : 'VNI ' + t.vni}: ${word}`),
					p?.lease && h('div', { class: 'sub' }, `leased ${p.lease.address}${p.lease.server ? ' from ' + p.lease.server : ''}`),
				];
			};
			rows.push(h('tr', null,
				h('td', null, rows.length === 0 || rows[rows.length - 1].dataset.ap !== ap.id ? link(`/aps/${encodeURIComponent(ap.id)}`, ap.name) : null),
				h('td', null, n?.ssid || id),
				h('td', null,
					s.active === 'none' ? h('span', { class: 'chip bad' }, 'nothing') : s.active === 'fallback' ? h('span', { class: 'chip warn' }, 'fallback') : s.active,
					s.cannot_switch ? h('div', { class: 'sub' }, `cannot switch: ${s.cannot_switch}`)
						: s.last_switch && h('div', { class: 'sub' },
							`to ${s.last_switch.to} ${secondsAgo(s.last_switch.ago, st.at)}: ${s.last_switch.why}`)),
				h('td', null, how('primary')),
				h('td', null, how('fallback')),
				h('td', null, ago(st.at))));
			rows[rows.length - 1].dataset.ap = ap.id;
		}
	}
	if (!rows.length) return null;
	return h('section', { class: 'panel' },
		h('h2', null, 'Transports on each AP', h('span', { class: 'note' }, 'networks with a fallback')),
		h('table', { class: 'list' },
			h('tr', null, ['AP', 'Network', 'Carried by', 'Primary', 'Fallback', 'Reported'].map((c) => h('th', null, c))),
			rows));
}

// How each verdict of a network's RADIUS server is shown (0114).
const RADIUS = {
	up: ['ok', 'answering'], silent: ['bad', 'not answering'], unverified: ['idle', 'not checked'], unknown: ['idle', 'starting'],
};

// radiusStatus shows, for each network on each AP here that signs clients
// in against a RADIUS server, how the server is doing from that AP (0114):
// whether it answers the AP's status requests or its clients' sign-ins, how
// fast and how long ago, and what it answered the sign-ins with since the
// network was started. A server that doesn't answer is in red.
function radiusStatus(reports) {
	const rows = [];
	for (const { ap, cfg } of reports) {
		const st = cfg?.condition?.state;
		for (const r of st?.report?.radius || []) {
			const [cls, word] = RADIUS[r.verdict] || ['idle', r.verdict || 'not reported'];
			rows.push(h('tr', null,
				h('td', null, rows.length === 0 || rows[rows.length - 1].dataset.ap !== ap.id ? link(`/aps/${encodeURIComponent(ap.id)}`, ap.name) : null),
				h('td', null, cfg.document?.network?.[r.network]?.ssid || r.network),
				h('td', null, r.port === 1812 ? r.server : `${r.server} port ${r.port}`,
					r.second && h('span', { class: 'sub', title: 'The AP turns to it when the first does not answer (0376). Asked every half minute; sign-ins are counted for the first alone.' }, ' · second')),
				h('td', null,
					h('span', { class: 'chip ' + cls, title: RADIUS_SAYS[r.verdict] || '' }, word),
					r.verdict === 'silent' && h('div', { class: 'sub' }, 'down, out of reach, or it does not know this AP or its secret')),
				h('td', null, r.answered_ago == null ? '—' : `${secondsAgo(r.answered_ago, st.at)}${r.rtt_ms != null ? `, in ${r.rtt_ms} ms` : ''}`),
				h('td', null, r.requests
					? [`${r.accepts} accepted, ${r.rejects} refused`,
						(r.timeouts > 0 || r.bad > 0) && h('div', { class: 'sub' },
							[r.timeouts > 0 && `${r.timeouts} timed out`, r.bad > 0 && `${r.bad} bad answer${r.bad === 1 ? '' : 's'}`].filter(Boolean).join(', '))]
					: '—'),
				h('td', null, ago(st.at))));
			rows[rows.length - 1].dataset.ap = ap.id;
		}
	}
	if (!rows.length) return null;
	return h('section', { class: 'panel' },
		h('h2', null, 'RADIUS on each AP', h('span', { class: 'note' }, 'the server each network signs clients in against; sign-ins are counted since the network started')),
		h('table', { class: 'list' },
			h('tr', null, ['AP', 'Network', 'Server', 'Status', 'Last answer', 'Sign-ins', 'Reported'].map((c) => h('th', null, c))),
			rows));
}

// What each verdict means, on mouse-over.
const RADIUS_SAYS = {
	up: "It answers the AP's status requests, or answered a client's sign-in in the last minute and a half.",
	silent: "Three status requests in a row went unanswered, or a client's sign-in timed out and none was answered since.",
	unverified: "It takes no status requests, and no client has signed in lately: nothing says it is down.",
	unknown: 'The AP has not asked it three times yet.',
};

// relayStatus shows, for each subnet a DHCP relay copies the manager
// requests from (0068): the relay, the requests of the last 10 minutes, the
// clients and how many are new, a burst of new ones, and those that ask for
// what an OpenWiFi AP asks for. The relay's address on the subnet names it.
function relayStatus(relayed) {
	if (!relayed?.subnets.length) return null;
	const rows = relayed.subnets.map((s) => {
		const openwifi = s.clients.filter((c) => c.openwifi).length;
		const kinds = {};
		for (const c of s.clients) kinds[c.kind || 'unknown'] = (kinds[c.kind || 'unknown'] || 0) + 1;
		return h('tr', null,
			h('td', { class: 'mono' }, s.subnet),
			h('td', { class: 'mono' }, s.relay),
			h('td', null, s.requests ? `${s.requests}` : '—'),
			h('td', null, `${s.count}${s.new ? `, ${s.new} new` : ''}`,
				h('div', { class: 'sub' }, Object.entries(kinds).sort((a, b) => b[1] - a[1]).slice(0, 4).map(([k, n]) => `${n} ${k}`).join(' · '))),
			h('td', null,
				s.burst && h('div', null, h('span', { class: 'chip bad', title: 'more than 64 new clients sent their first discover within a minute: a sign of DHCP starvation' }, `${s.burst.clients} new in a minute`), ` ${ago(s.burst.at)}`),
				openwifi > 0 && h('div', null, h('span', { class: 'chip warn', title: 'their DHCP asks for options 138 and 224; see APs' }, `${openwifi} possible OpenWiFi ${openwifi === 1 ? 'AP' : 'APs'}`)),
				!s.burst && !openwifi && '—'),
			h('td', null, s.clients[0] ? ago(s.clients[0].last) : '—'));
	});
	return h('section', { class: 'panel' },
		h('h2', null, 'DHCP from relays', h('span', { class: 'note' }, `clients' requests that relays copy to the manager; their answers aren't copied${relayed.ignored ? ` · ${relayed.ignored} other packets ignored` : ''}`)),
		h('table', { class: 'list' },
			h('tr', null, ['Subnet, by its relay address', 'Relay', 'Requests, 10 min', 'Clients', 'Findings', 'Last request'].map((c) => h('th', null, c))),
			rows));
}

// The fields a transport's type shows: a VLAN's ID, or a VXLAN's
// concentrator, VNI and probe address (0059). The others stay hidden, and
// are not sent.
const FOR_TYPE = { vlan: ['vlan'], vxlan: ['concentrator', 'vni', 'probe'] };

// What only means something once there is a fallback transport, and with
// automatic switching (0022, 0061).
const WITH_FALLBACK = ['transport.switching'];
const WITH_AUTOMATIC = ['transport.ha', 'transport.failback', 'transport.holddown'];

// canonIP writes an IP address one way, so two spellings of one compare
// equal, as the manager's net.IP.Equal does (Codex's review of #93): IPv6
// in full, lower case, without leading zeros, and an IPv4-mapped one as
// IPv4. Anything it can't read stays as it was.
function canonIP(s) {
	let a = String(s).trim().replace(/^\[|\]$/g, '').toLowerCase();
	if (!a.includes(':')) return a;
	let tail = [];
	const v4 = a.match(/^(.*:)(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/);
	if (v4) {
		const b = v4.slice(2).map(Number);
		if (b.some((x) => x > 255)) return a;
		tail = [((b[0] << 8) | b[1]).toString(16), ((b[2] << 8) | b[3]).toString(16)];
		a = v4[1].endsWith('::') ? v4[1] : v4[1].slice(0, -1);
	}
	const halves = a.split('::');
	if (halves.length > 2) return a;
	const head = halves[0] ? halves[0].split(':') : [];
	const rest = halves.length === 2 && halves[1] ? halves[1].split(':') : [];
	const fill = 8 - head.length - rest.length - tail.length;
	if (halves.length === 2 ? fill < 1 : fill !== 0) return a;
	const groups = [...head, ...Array(halves.length === 2 ? fill : 0).fill('0'), ...rest, ...tail];
	if (groups.some((g) => !/^[0-9a-f]{1,4}$/.test(g))) return a;
	const full = groups.map((g) => parseInt(g, 16));
	if (full.slice(0, 5).every((g) => g === 0) && full[5] === 0xffff)
		return [full[6] >> 8, full[6] & 255, full[7] >> 8, full[7] & 255].join('.');
	return full.map((g) => g.toString(16)).join(':');
}

// farEnd is where a tunnel goes, to compare two: its address where it is
// set here, else its name.
function farEnd(lib, id) {
	const a = lib.find((t) => t.id === id)?.address;
	return a ? `address ${canonIP(a)}` : `tunnel ${id}`;
}

// pickers swaps a transport's tunnel field for a list of the tunnels set
// here (0055). A tunnel the list lacks, set where it was, stays on offer,
// marked.
function pickers(prefix, rows, inputs, lib) {
	for (const slot of ['primary', 'fallback']) {
		const path = `${prefix}transport.${slot}.concentrator`;
		const row = rows.get(path);
		if (!row) continue;
		const cur = row.it.read();
		const sel = h('select', null,
			h('option', { value: '' }, lib.length ? '—' : 'no tunnel is set here yet (Wired › Tunnels)'),
			lib.map((t) => h('option', { value: t.id, selected: t.id === cur, 'data-name': tunnelName(lib, t.id) }, tunnelName(lib, t.id))),
			cur && !lib.some((t) => t.id === cur) && h('option', { value: cur, selected: true, 'data-name': `${cur} (not set here)` }, `${cur} (not set here)`));
		const read = () => sel.value || undefined;
		const initial = JSON.stringify(read());
		const it = { el: sel, read, changed: () => JSON.stringify(read()) !== initial };
		sel.disabled = row.it.el.disabled;
		row.it.el.replaceWith(sel);
		row.it = it;
		if (inputs.has(path)) inputs.set(path, it);
	}
}

// form lays out an input for every network field the schema has, with the
// values now in fields ({field: {value, from, origin}}). Fields locked
// above folder cannot be changed there. A transport shows only the fields
// its type uses; sync shows the right ones after a type is set, and the
// switching settings only with a fallback. A VXLAN transport's tunnel is
// picked from lib, the tunnels set here.
function form(d, net, fields, folder, lib, names, self = 'this profile') {
	const prefix = `network.${net}.`;
	const keys = Object.keys(d.fields).filter((k) => k.startsWith('network.*.')).map((k) => k.slice('network.*.'.length));
	const placed = new Set(SECTIONS.flatMap(([, ks]) => ks));
	const sections = [...SECTIONS, [MORE, keys.filter((k) => !placed.has(k)).sort()]]
		.map(([title, ks, intro, how]) => [title, ks.map((k) => (k.startsWith('§') ? k : prefix + k)), intro, how]);
	const byPath = Object.fromEntries(Object.entries(fields).map(([k, r]) => [prefix + k, r]));
	const { body, inputs, rows, parts } = fieldsForm(d, sections, byPath, folder, MORE);
	pickers(prefix, rows, inputs, lib);
	const reoutline = outline(prefix, rows);
	const typeOf = (slot) => rows.get(`${prefix}transport.${slot}.type`)?.it.el.value;
	// A network may have no fallback: None, beside VLAN and VXLAN (Griff,
	// 2026-10-11). The list had it only for a network that had none yet, as
	// a dash, so a fallback once given could not be taken away. Picked for
	// a network that has one, it takes away what this folder sets of the
	// fallback, and of how the two transports are switched between, which
	// means nothing without one: automatic switching left behind has every
	// AP's config held (0061).
	const fbType = rows.get(`${prefix}transport.fallback.type`)?.it.el;
	const typeField = fields['transport.fallback.type'];
	const hadFallback = typeField?.value != null;
	// Set in this folder, locked there or not: a lock here is this folder's.
	const here = (k) => !!fields[k] && fields[k].from === folder && (fields[k].origin === 'self' || fields[k].origin === 'locked');
	const goes = Object.keys(fields).filter((k) => (k.startsWith('transport.fallback.') || WITH_FALLBACK.includes(k) || WITH_AUTOMATIC.includes(k)) && here(k));
	const where = (r) => (names ? names(r) : 'a profile above');
	// Kept from when a folder broke hierarchy, this one or one above: that
	// folder's own copy of what was above it, which can be unset nowhere.
	const kept = (k) => (fields[k]?.origin !== 'baseline' ? null
		: `kept from when ${fields[k].from === folder ? self : where(fields[k])} broke hierarchy`);
	// Why it cannot be taken away in this folder, where it cannot: it is
	// set above, or kept from above; or switching is automatic by a folder
	// above, which needs a fallback, so the config would be held.
	const sw = fields['transport.switching'];
	const stuck = !hadFallback ? null
		: kept('transport.fallback.type') ? `${kept('transport.fallback.type')}: it cannot be taken away`
			: !here('transport.fallback.type') ? `it is set in ${where(typeField)}`
				: sw?.value === 'automatic' && !here('transport.switching')
					? `switching is automatic${kept('transport.switching') ? `, ${kept('transport.switching')}` : ` in ${where(sw)}`}, which needs a fallback`
					: null;
	// What is left of a fallback that has no type, set in this folder: a
	// VLAN, a tunnel. Cleared with any other change: see editForm.
	const strays = hadFallback ? [] : goes.filter((k) => k.startsWith('transport.fallback.'));
	if (fbType) {
		let none = [...fbType.options].find((o) => o.value === '');
		if (!none) {
			none = h('option', { value: '' });
			fbType.prepend(none);
		}
		none.textContent = stuck ? `None (${stuck})` : 'None';
		none.disabled = !!stuck;
	}
	// The kinds of transport, named as everywhere else.
	for (const slot of ['primary', 'fallback'])
		for (const o of rows.get(`${prefix}transport.${slot}.type`)?.it.el.options || [])
			if (o.value) o.textContent = value(`${prefix}transport.${slot}.type`, o.value);
	// dropped is what to unset, where the fallback is None: for a network
	// that has a fallback this folder may take away, what the folder sets
	// of it and of the switching; for one that has none, what was left of
	// one here.
	const dropped = () => (!fbType || fbType.value !== '' || stuck ? [] : (hadFallback ? goes : strays).map((k) => prefix + k));
	// A VXLAN fallback can't go to the primary's far end, nor the primary to
	// the fallback's: each list greys out the other's (Griff, 2026-10-06).
	const tunnelOf = (slot) => (typeOf(slot) === 'vxlan' ? rows.get(`${prefix}transport.${slot}.concentrator`)?.it.read() : undefined);
	const guard = () => {
		for (const [slot, other] of [['primary', 'fallback'], ['fallback', 'primary']]) {
			const sel = rows.get(`${prefix}transport.${slot}.concentrator`)?.it.el;
			const theirs = tunnelOf(other);
			for (const o of sel?.options || []) {
				const same = Boolean(o.value && theirs && farEnd(lib, o.value) === farEnd(lib, theirs));
				o.disabled = same && !o.selected;
				o.textContent = same ? `${o.dataset.name} — the ${other}'s far end` : o.dataset.name || o.textContent;
			}
		}
	};
	// A VXLAN transport needs its tunnel (Griff, 2026-10-06): picking VXLAN
	// picks the first tunnel set here that isn't the other's far end.
	const fill = (slot) => {
		const sel = rows.get(`${prefix}transport.${slot}.concentrator`)?.it.el;
		if (typeOf(slot) !== 'vxlan' || !sel || sel.value) return;
		const first = [...sel.options].find((o) => o.value && !o.disabled);
		if (first) sel.value = first.value;
	};
	// clash says why the transports can't be sent as they are, if they
	// can't: a VXLAN one without its tunnel or VNI, or the two to one far
	// end.
	const clash = () => {
		// A network travels some way: none picked leaves its clients
		// nowhere (0424).
		if (rows.get(`${prefix}transport.primary.type`) && !typeOf('primary')) return 'Pick how its traffic travels: a VLAN, or a VXLAN tunnel.';
		for (const slot of ['primary', 'fallback'])
			// A VLAN transport needs its VLAN, as a VXLAN one its tunnel
			// (Griff, 2026-11-30: one was saved without it).
			if (typeOf(slot) === 'vlan' && rows.get(`${prefix}transport.${slot}.vlan`)?.it.read() == null) return `Give the ${slot} its VLAN: 1 for the network the AP itself is on, or the one your switch carries this network on.`;
			else if (typeOf(slot) === 'vxlan') {
				if (!tunnelOf(slot))
					return lib.length ? `Pick the ${slot}'s tunnel: a VXLAN transport needs one.` : 'No tunnel is set here: set one in Wired › Tunnels first.';
				if (rows.get(`${prefix}transport.${slot}.vni`)?.it.read() == null) return `Give the ${slot} a VNI: a VXLAN transport needs one.`;
			}
		const p = tunnelOf('primary'), f = tunnelOf('fallback');
		return p && f && farEnd(lib, p) === farEnd(lib, f)
			? `The fallback goes to the same far end as the primary (${farEnd(lib, f)}), so it would fail with it. Pick a tunnel to another far end, or a VLAN fallback.`
			: null;
	};
	const show = (k, on) => {
		const r = rows.get(prefix + k)?.row;
		if (r) r.hidden = !on;
	};
	const sync = () => {
		for (const slot of ['primary', 'fallback'])
			for (const [t, ks] of Object.entries(FOR_TYPE))
				for (const k of ks) show(`transport.${slot}.${k}`, typeOf(slot) === t);
		const fallback = Boolean(typeOf('fallback'));
		for (const k of WITH_FALLBACK) show(k, fallback);
		const automatic = rows.get(`${prefix}transport.switching`)?.it.el.value === 'automatic';
		for (const k of WITH_AUTOMATIC) show(k, fallback && automatic);
	};
	for (const k of ['transport.primary.type', 'transport.fallback.type', 'transport.switching'])
		rows.get(prefix + k)?.it.el.addEventListener('change', sync);
	for (const k of ['transport.primary.type', 'transport.fallback.type', 'transport.primary.concentrator', 'transport.fallback.concentrator'])
		rows.get(prefix + k)?.it.el.addEventListener('change', guard);
	for (const slot of ['primary', 'fallback'])
		rows.get(`${prefix}transport.${slot}.type`)?.it.el.addEventListener('change', () => { guard(); fill(slot); guard(); });
	// 6 GHz takes WPA3 or OWE only (0086): picking WPA2 or open unticks 6 GHz
	// and holds it off, saying why; picking WPA3 or OWE gives it back as it
	// was (Griff, 2026-10-09).
	const security = rows.get(`${prefix}security`)?.it.el;
	const bands = rows.get(`${prefix}bands`);
	const six = bands?.it.el.querySelector('input[value="6g"]');
	if (security && six) {
		const why = h('span', { class: 'sub warn', hidden: true }, '6 GHz takes WPA3 or OWE only');
		bands.row.append(why);
		let had = six.checked;
		six.addEventListener('change', () => { had = six.checked; });
		const legal = () => {
			const ok = !security.value || SIX_GHZ.has(security.value);
			if (!ok && !six.disabled) {
				had = six.checked;
				six.checked = false;
				six.disabled = true;
			} else if (ok && six.disabled) {
				six.disabled = false;
				six.checked = had;
			}
			why.hidden = ok;
		};
		security.addEventListener('change', legal);
		legal();
		// Where nobody set the bands, the network is on all it may be:
		// 6 GHz unticked by the form, for a security it does not take, is
		// no change of the person's, and was listed as one.
		if (fields.bands === undefined) {
			const read = bands.it.read;
			bands.it.changed = () => {
				try {
					return JSON.stringify(read()) !== JSON.stringify(BANDS.filter((b) => b !== '6g' || !six.disabled));
				} catch {
					return true;
				}
			};
		}
	}
	// What a network's security or bands leave no use for is greyed out,
	// saying why, so people see what it is for (Griff, 2026-11-30, 0423):
	// fast roaming on a network that signs no client in, and Keep on 6 GHz
	// on one not on 6 GHz. Keep from and Let go under show only while it
	// keeps there. Neither sends a change while so: what is set stays as
	// it was, and comes back with the security or band that has a use for
	// it.
	const ft = holdable(rows.get(`${prefix}roaming.ft`), 'Fast roaming needs WPA2, WPA3 or WPA Enterprise');
	const keepRow = rows.get(`${prefix}steering.keep_6g`);
	const hold6 = holdable(keepRow, 'Only for a network on 6 GHz');
	const keep = keepRow?.it.el;
	const uses = () => {
		ft(!!security && SIGNS_NONE_IN.has(security.value));
		const onSix = !six || six.checked;
		hold6(!onSix);
		for (const k of ['steering.keep_6g_from', 'steering.keep_6g_under']) show(k, onSix && !!keep?.checked);
		reoutline();
	};
	security?.addEventListener('change', uses);
	six?.addEventListener('change', uses);
	keep?.addEventListener('change', uses);
	uses();
	// 802.11k and 802.11v (0429). The ways of steering that ask devices to
	// move use both: while one is on, they show on, held, saying which;
	// either set off by hand, as for a device that misbehaves with it, stays
	// off, and those ways are held off, saying why. Unset, they follow.
	const kv = ['roaming.rrm', 'roaming.btm'].map((k) => [k, rows.get(prefix + k)]).filter(([, r]) => r);
	const holdOn = kv.map(([, r]) => heldOn(r));
	const holdAsk = ASKS.map(([k]) => holdable(rows.get(prefix + k), 'Needs neighbor reports (11k) and AP suggestions (11v), set off here'));
	// What the draft makes of each: what the person changed it to, else what
	// is in force, set or unset.
	const draft = (k, r) => (r.it.changed() ? r.it.read() : fields[k]?.value);
	const asks = () => {
		const off = kv.some(([k, r]) => draft(k, r) === false);
		for (const hold of holdAsk) hold(off);
		const using = ASKS.filter(([k]) => rows.get(prefix + k)?.it.el.checked).map(([, name]) => name);
		for (const hold of holdOn) hold(!off && using.length > 0, `on: ${using.join(', ')} ${using.length === 1 ? 'uses' : 'use'} it`);
		reoutline();
	};
	for (const k of [...ASKS.map(([x]) => x), 'roaming.rrm', 'roaming.btm'])
		rows.get(prefix + k)?.it.el.addEventListener('change', asks);
	asks();
	// A passphrase for the PSK modes; a RADIUS server for the enterprise ones
	// (0098), and for another network once MAC authentication is ticked
	// (0112), which only such a network offers. A server's disconnects are
	// WPA Enterprise's alone (0111). With MAC authentication, a WPA2
	// network may take each device's passphrase from the server (0115), and
	// then has no use for one of its own. Each shows only where it is used.
	if (security) {
		const mac = rows.get(`${prefix}radius.mac_auth`)?.row.querySelector('input[type=checkbox]');
		const each = rows.get(`${prefix}radius.passphrases`)?.row.querySelector('input[type=checkbox]');
		const kinds = () => {
			const enterprise = security.value.endsWith('-enterprise');
			const psk = ['wpa2-psk', 'wpa3-sae', 'wpa2-wpa3'].includes(security.value);
			const asked = enterprise || !!mac?.checked;
			const perDevice = !!mac?.checked && security.value === 'wpa2-psk';
			for (const [path, r] of rows) {
				if (path === `${prefix}radius.mac_auth`) r.row.hidden = enterprise;
				else if (path === `${prefix}radius.passphrases`) r.row.hidden = !perDevice;
				else if (path.startsWith(`${prefix}radius.das.`) || path.startsWith(`${prefix}radius.test.`)) r.row.hidden = !enterprise;
				else if (path.startsWith(`${prefix}radius.`)) r.row.hidden = !asked;
				if (path === `${prefix}passphrase`) r.row.hidden = (!psk && security.value !== '') || (perDevice && !!each?.checked);
			}
		};
		security.addEventListener('change', kinds);
		mac?.addEventListener('change', kinds);
		each?.addEventListener('change', kinds);
		kinds();
	}
	switched(parts, rows, prefix, security);
	sync();
	guard();
	return { body, inputs, rows, sync, clash, dropped };
}

// switched wires the network form's AAA and Captive portal (0422): each on
// where the network uses it, its fields shown only then. Switched on, the
// portal is a click-through page unless it was a voucher's; off, none, or
// unset as it was. AAA is on for WPA Enterprise, which signs each client in
// by a RADIUS server, and cannot be switched off there; elsewhere it is on
// with MAC authentication or per-user keys' VLANs, and switching it off
// takes both away, and with them what only they use (leftovers). A field
// changed by a switch is told as if the person changed it, so the page's
// save hears of it.
function switched(parts, rows, prefix, security) {
	const turn = (part, on) => {
		part.sw.classList.toggle('on', on);
		part.sw.setAttribute('aria-checked', String(on));
		part.box.hidden = !on;
	};
	const tell = (el) => el.dispatchEvent(new Event('change', { bubbles: true }));
	const cp = parts['Captive portal'];
	const sel = rows.get(`${prefix}portal`)?.it.el;
	if (cp && sel) {
		const first = sel.value;
		const kind = (v) => v === 'click' || v === 'voucher';
		// The list is the kind of portal alone: none is the switch's.
		for (const o of sel.options) {
			if (kind(o.value)) o.textContent = PORTAL_KINDS[o.value];
			else o.hidden = true;
		}
		cp.sw.disabled = sel.disabled;
		turn(cp, kind(sel.value));
		cp.sw.addEventListener('click', () => {
			sel.value = kind(sel.value) ? (kind(first) ? 'none' : first) : (kind(first) ? first : 'click');
			turn(cp, kind(sel.value));
			tell(sel);
		});
	}
	const aaa = parts.AAA;
	if (aaa) {
		const mac = rows.get(`${prefix}radius.mac_auth`)?.row.querySelector('input[type=checkbox]');
		const keys = rows.get(`${prefix}keys.vlans`);
		const enterprise = () => !!security?.value.endsWith('-enterprise');
		const hasKeys = () => !!keys && keys.it.el.value.trim() !== '';
		let on = enterprise() || !!mac?.checked || hasKeys();
		const paint = () => {
			if (enterprise()) on = true;
			// Not off where a lock above holds MAC authentication on.
			aaa.sw.disabled = enterprise() || (!!mac?.disabled && mac.checked);
			aaa.sw.title = enterprise() ? 'WPA Enterprise signs each client in by a RADIUS server' : '';
			turn(aaa, on);
			// Per-user keys are a WPA2 network's (0070): shown there, or where some are set.
			if (keys) keys.row.hidden = security?.value !== 'wpa2-psk' && !hasKeys();
		};
		aaa.sw.addEventListener('click', () => {
			on = !on;
			if (!on) {
				if (mac?.checked && !mac.disabled) {
					mac.checked = false;
					tell(mac);
				}
				if (hasKeys() && !keys.it.el.disabled) {
					keys.it.el.value = '';
					tell(keys.it.el);
				}
			}
			paint();
		});
		security?.addEventListener('change', paint);
		paint();
	}
}

// setOp is the change that sets a network's fields where it is saved, a
// profile or a site (0442): one path, or several at once.
function setOp(home, values) {
	const paths = Object.keys(values);
	return paths.length === 1
		? { kind: 'set', tree: home.tree, node: home.node, path: paths[0], value: values[paths[0]] }
		: { kind: 'set', tree: home.tree, node: home.node, values };
}

// shown writes a value for the preview; a secret is never shown.
// SECRET is the network fields whose values are never shown (0027): the
// passphrase, and a RADIUS server's secrets (0098).
const SECRET = /\.(passphrase|radius\.(backup\.)?(auth|acct)_secret|radius\.das\.secret|radius\.test\.password)$/;

// shown is a value as a preview says it: of a secret, only that it is new.
function shown(path, v) {
	if (!SECRET.test(path)) return value(path, v);
	return path.endsWith('.passphrase') ? 'a new passphrase' : 'a new secret';
}

// leftovers is what a change leaves set on a network that the form no
// longer shows, and that would then have it refused (0112): MAC
// authentication once the network is WPA Enterprise, which signs each
// client in already; and the RADIUS server's VLANs once nothing asks the
// server. They are cleared with the change that hides them.
function leftovers(n, values) {
	const path = (k) => `network.${n.id}.${k}`;
	const now = (k) => (path(k) in values ? values[path(k)] : n.fields[k]?.value);
	const enterprise = String(now('security') || '').endsWith('-enterprise');
	const out = {};
	if (enterprise && now('radius.mac_auth') === true) out[path('radius.mac_auth')] = false;
	// Passphrases from the server go with MAC authentication on WPA2 (0115).
	if (now('radius.passphrases') === true && (now('security') !== 'wpa2-psk' || now('radius.mac_auth') !== true || out[path('radius.mac_auth')] === false))
		out[path('radius.passphrases')] = false;
	if (!enterprise && now('radius.mac_auth') !== true) {
		if ((now('radius.vlans') || []).length) out[path('radius.vlans')] = [];
		if (now('radius.vlan_required') === true) out[path('radius.vlan_required')] = false;
	}
	return out;
}

// editForm is a network's form, a part of the page's save where it is saved
// (0204, 0442), until it is cancelled, or the page's Undo closes it. Its
// fallback taken away (None) unsets what this folder sets of it, in the
// same change as the rest: Switching set to report here stays, as unset it
// would be what is above, which may be automatic and need a fallback. What
// was left of a fallback with no type goes with any other change: the form
// rests on None for every network without one. It returns the form, el, and
// off(), which takes its draft off the page.
function editForm(ctx, d, n, close, lib, save) {
	const { body, inputs, rows, clash, dropped } = form(d, n.id, n.fields, n.home.node, lib, (r) => place(ctx, r), n.home.self);
	const msg = h('div', { class: 'error' });
	const typePath = `network.${n.id}.transport.fallback.type`, swPath = `network.${n.id}.transport.switching`;
	const field = (path) => n.fields[path.split('.').slice(2).join('.')];
	const had = field(typePath);
	const keeps = (k) => k === swPath && field(k)?.value !== 'automatic';
	const read = () => {
		const why = clash();
		if (why) throw new Error(why);
		const edits = changedValues(inputs, rows);
		const values = Object.keys(edits).length ? { ...edits, ...leftovers(n, edits) } : {};
		if (had || Object.keys(values).length)
			for (const k of dropped()) if (!keeps(k)) values[k] = UNSET;
		return values;
	};
	// Whose a value is: a profile's or a site's, or what one kept when it
	// broke hierarchy, this one or one above.
	const whose = (r) => (r.origin === 'baseline'
		? `kept from when ${atHome(n, r) ? n.home.self : place(ctx, r)} broke hierarchy`
		: `from ${place(ctx, r)}`);
	let off = null;
	const shut = () => {
		off?.();
		close();
	};
	const part = draftPart(read, shut, {
		tree: n.home.tree,
		node: n.home.node,
		// What the network's switches set, shown here too.
		take: (values) => {
			for (const [path, v] of Object.entries(values)) if (inputs.has(path)) put(inputs.get(path).el, v);
		},
		summary: (values, seen) => {
			const sets = Object.keys(values).filter((k) => values[k] !== UNSET);
			const unsets = Object.keys(values).filter((k) => values[k] === UNSET);
			const dropping = !!had && unsets.includes(typePath);
			// What the fallback becomes: none, or what a folder above sets,
			// or what a folder kept when it broke hierarchy, which this
			// one's stood over.
			const after = afterUnset(n, seen, typePath);
			const above = after?.value != null;
			const sw = afterUnset(n, seen, swPath);
			const locked = unsets.filter((k) => field(k)?.origin === 'locked').map((k) => group(k).label);
			return [
				h('div', null, h('strong', null, `${ssidOf(n)} ${n.home.at}`)),
				h('ul', { class: 'becomes' },
					sets.map((path) => h('li', null, `${group(path).label}: `, field(path) && !SECRET.test(path) ? [value(path, field(path).value), ' → '] : '', shown(path, values[path]))),
					dropping && h('li', null, `Fallback: ${value(typePath, had.value)} → ${above ? `${value(typePath, after.value)}, ${whose(after)}` : 'none'}`),
					!had && unsets.length > 0 && h('li', null, `What was left of a fallback here is cleared: ${unsets.map((k) => group(k).label).join(', ')}. It meant nothing without one.`),
					// What each setting of how the transports are switched
					// between becomes, as the manager says it would be.
					dropping && unsets.filter((k) => !k.includes('.transport.fallback.')).map((k) => {
						const r = seen.after(k);
						return h('li', null, `${group(k).label}: ${value(k, field(k)?.value)} → ${r?.value != null ? `${value(k, r.value)}, ${whose(r)}` : 'unset'}`);
					}),
					dropping && dropped().includes(swPath) && keeps(swPath) && h('li', null, `Switching: stays ${value(swPath, field(swPath).value)} here.`)),
				dropping && h('div', { class: 'sub' }, above
					? (after.origin === 'baseline'
						? `What ${n.home.self} sets of the fallback goes, and the one ${whose(after)} takes its place: the network still has a fallback, and that one cannot be taken away.`
						: `What ${n.home.self} sets of the fallback goes, and the one ${whose(after)} takes its place: the network still has a fallback. To have none, take it away in ${place(ctx, after)}.`)
					: 'The network travels over its first transport alone.'),
				// Automatic in this folder as well as above it: with the fallback
				// gone, switching would be automatic still, and every AP's config
				// held for it.
				dropping && !above && sw?.value === 'automatic' && h('div', { class: 'sub warn' },
					`Switching would be automatic still, ${whose(sw)}, which needs a fallback. Set Switching to report there, or here first, and then take the fallback away.`),
				locked.length > 0 && h('div', { class: 'sub' }, `The lock${locked.length === 1 ? '' : 's'} ${n.home.self} put on ${locked.join(', ')} ${locked.length === 1 ? 'goes' : 'go'} with ${locked.length === 1 ? 'it' : 'them'}.`),
				h('div', { class: 'sub' }, n.home.reach(n)),
			];
		},
		notes: (values) => {
			const sets = Object.keys(values).filter((k) => values[k] !== UNSET);
			const dropping = !!had && values[typePath] === UNSET;
			return [h('div', { class: 'sub warn' }, !dropping && probeOnly(sets) ? PROBE_ONLY : RESTART)];
		},
	});
	// A field changed: what is wrong, if anything, under the form; and its
	// value, for the network's switches.
	const edited = (e) => {
		msg.replaceChildren();
		try {
			read();
		} catch (err) {
			msg.replaceChildren(err.message);
		}
		const path = [...inputs].find(([, it]) => it.el === e.target || it.el.contains?.(e.target))?.[0];
		let v;
		try {
			v = path && inputs.get(path).read();
		} catch {
			return save.changed(part);
		}
		save.changed(part, path && v !== undefined ? { [path]: v } : undefined);
	};
	const el = h('div', { class: 'fieldform', 'data-editing': true },
		body,
		msg,
		h('div', { class: 'actions' },
			h('button', { type: 'button', class: 'button', onclick: shut }, 'Cancel')));
	el.addEventListener('input', edited);
	el.addEventListener('change', edited);
	part.take(save.drafts(part));
	off = save.register(part);
	return { el, off };
}

// addForm adds a network, where ({ folder, site }) says: in a profile, on
// its own page; or at a site, its own, on the site's (0442), no profile
// made or changed for it. Its name in the schema comes from its SSID.
function addForm(ctx, d, where, nets, box, lib) {
	const home = where.folder || where.site;
	const { body, inputs, rows, sync, clash } = form(d, 'new', {}, null, lib);
	// A new network travels over a VLAN unless the person picks otherwise.
	const primary = inputs.get('network.new.transport.primary.type');
	if (primary) {
		primary.el.value = 'vlan';
		sync();
	}
	const msg = h('div', { class: 'error' });
	const out = h('div', { class: 'edit flush' });
	const review = async () => {
		msg.replaceChildren();
		if (clash()) {
			msg.replaceChildren(clash());
			return;
		}
		let values;
		try {
			values = changedValues(inputs, rows);
		} catch (e) {
			msg.replaceChildren(e.message);
			return;
		}
		const ssid = values['network.new.ssid'];
		if (!ssid) {
			msg.replaceChildren('Give it an SSID.');
			return;
		}
		// The set says it makes a network, and the manager refuses it where
		// the ID is one a site or profile it would be laid together with has
		// already, which this page may not show (0443): the next is tried.
		const taken = new Set(nets.map((n) => n.id));
		let id, renamed, op;
		const next = () => {
			id = name(ssid, d.names.network, taken);
			taken.add(id);
			renamed = Object.fromEntries(Object.entries(values).map(([p, v]) => [p.replace(/^network\.new\./, `network.${id}.`), v]));
			op = { ...setOp(home, renamed), network: id };
			return op;
		};
		next();
		let tries = 0;
		const p = await ask(out, op, box, (e) => (e.status === 409 && /with that ID already/.test(e.message) && ++tries < 20 ? next() : null));
		if (!p) return;
		confirm(ctx, out, op, p, [
			h('div', null, h('strong', null, where.site ? `Add ${ssid} at ${home.label}` : `Add ${ssid} to ${home.label}`)),
			h('ul', { class: 'becomes' }, Object.entries(renamed).map(([path, v]) => h('li', null, `${group(path).label}: `, shown(path, v)))),
			h('div', { class: 'sub' }, where.site
				? `It is ${home.label}’s own, saved there as network "${id}": no profile has it.`
				: `Every site that uses ${home.label} offers it. It is saved as network "${id}".`),
		], [
			h('div', { class: 'sub warn' }, 'Applying restarts the Wi-Fi on each AP listed; its clients drop for a few seconds and reconnect.'),
		]);
	};
	box.replaceChildren(h('section', { class: 'panel', 'data-editing': true },
		h('h2', null, 'Add a network'),
		h('div', { class: 'fieldform' },
			h('div', { class: 'sub' }, where.site
				? `${home.label}’s own: it and what is below it offer it. No profile changes; a network for many sites is added in its profile.`
				: `In ${home.label}, for every site that uses it.`),
			body,
			msg,
			h('div', { class: 'actions' },
				h('button', { type: 'button', class: 'button primary', onclick: review }, 'Review'),
				h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel')),
			out)));
}

// The names a network cannot have: Aeolus keeps them for its own sections on
// an AP (0054).
const KEPT = /^(vlan[0-9]+$|port-)/;

// name makes a network's name from its SSID, as the schema's pattern allows
// and unlike any taken. It starts with a letter.
function name(ssid, pattern, taken) {
	let base = ssid.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 28) || 'network';
	if (!/^[a-z]/.test(base) || KEPT.test(base)) base = 'n' + base;
	const ok = new RegExp(pattern);
	let id = base;
	for (let i = 2; taken.has(id) || !ok.test(id) || KEPT.test(id); i++) id = `${base}-${i}`;
	return id;
}
