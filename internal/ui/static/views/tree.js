// A site or a profile (0439; the API's Locations and Services folders): its
// values and where they come from, its overrides, and what it holds (0012,
// 0013). A site's are in eight tabs (0284, 0439): Overview, APs, Clients,
// Radios, Wired, Networks, Health and Settings; a tab with parts has them
// in one row under it, and the band picker for every radio number on the
// page sits at the right of the tab row. New APs lists the APs waiting in
// it (0032).

import { openManager } from '../viewing.js';
import { gatewayProfilesPanel } from './gatewayprofiles.js';
import { h, link, icon } from '../dom.js';
import { get } from '../api.js';
import { group, value, ago, rule } from '../format.js';
import { treeAside, crumbs, fleetMap, tabBar, pick, keepPath, moved, bandRow, presentBands, pageBand, moreMenu } from '../layout.js';
import { treeHref, oneOf, titleOf, shownName } from '../words.js';
import { redrawNow } from '../refresh.js';
import { fieldPanels, editing } from './fields.js';
import { apPage } from './ap.js';
import { part, systemSection, configs, channelsSection } from './sections.js';
import { fleetList } from './fleetlist.js';
import { renameButton } from './rename.js';
import { moveButton } from './move.js';
import { newFolderButton } from './newfolder.js';
import { removable, removeFolderButton } from './removefolder.js';
import { networksTab, folderNetworksTab } from './networks.js';
import { radiosTab, radiosBar, radiosPart, radiosLive, wiredTab } from './interfaces.js';
import { clientsTab } from './clients.js';
import { templatesTab } from './templates.js';
import { healthTab } from './threats.js';
import { overviewTab } from './overview.js';
import { overview4Tab } from './overview4.js';
import { r4 } from '../look.js';
import { bluetoothFolderTab } from './bluetooth.js';
import { IOT_CLIENTS, iotClients } from './otherradios.js';
import { testNetworkPanel } from './testnet.js';
import { pageSave } from './pagesave.js';
import { roamingPanel } from './roaming.js';
import { detected } from './aps.js';
import { leavingPanel } from './leaving.js';
import { stickyPanel } from './sticky.js';
import { healthPanel } from './clienthealth.js';
import { heardPanel } from './heard.js';
import { addAPs } from './addaps.js';
import { clientMapPanel } from './clientmap.js';
import { appliesAtPanel } from './servicefolders.js';

// A profile's tabs (0435): its networks as cards, the sites it is used at,
// and every value it has, with where each comes from. The address keeps
// offered for Used at.
const SERVICE_TABS = [['networks', 'Networks'], ['offered', 'Used at'], ['settings', 'All settings']];
// Problems and Assurance are one tab, Health (0439).
const TABS = [['overview', 'Overview'], ['aps', 'APs'], ['clients', 'Clients'], ['radios', 'Radios'], ['wired', 'Wired'], ['networks', 'Networks'], ['health', 'Health'], ['settings', 'Settings']];
// A site's Clients (0337): the Wi-Fi clients; how they roamed and why
// they left; those that held on weakly (0340); what the Bluetooth radios
// hear.
// With the devices of the radios beside the Wi-Fi's: Bluetooth's, Thread's and Zigbee's (0388).
const CLIENTS = [['wifi', 'Wi-Fi'], ['map', 'Map'], ['heard', 'Heard'], ['health', 'Health'], ['roaming', 'Wi-Fi roaming'], ['sticky', 'Sticky'], ['bluetooth', 'Bluetooth'], ...IOT_CLIENTS];

// treePage is a site's or a profile's page: the tab the address names, of
// the node id, or of the tree's root where it names none.
export async function treePage(ctx, tree, id, tab, sub, view) {
	const t = ctx.trees[tree];
	id = id || t.root;
	if (!id) return { main: [h('div', { class: 'banner info' }, 'You have no role in this tree.')] };
	// Links to where a value was set can point at an AP; it has its own page.
	if (tree === 'locations' && t.nodes.get(id)?.kind === 'ap') return apPage(ctx, id, tab, sub, view);
	const [page, fleet] = await Promise.all([
		get(`/v1/trees/${tree}/nodes/${encodeURIComponent(id)}`),
		tree === 'locations' ? get('/v1/aps') : null,
	]);
	const status = fleet ? fleetMap(fleet.aps) : null;
	const n = page.node;
	const branch = page.ancestry.map((a) => t.nodes.get(a)).find((x) => x?.broken);
	const word = oneOf(tree);
	const kind = n.kind === 'org'
		? `Org · the top of ${titleOf(tree)}`
		: n.isolated ? 'Outside the hierarchy · new APs wait here, with no config, until one is adopted into a site' : word[0].toUpperCase() + word.slice(1);

	// A site or a profile can be renamed, and moved into another with
	// everything in it, by someone who may change it (0076): in the head's ⋯
	// (0439). The Org and New APs stay where they are.
	const renameBox = h('div', { class: 'edit' });
	const movable = n.kind !== 'org' && !n.isolated;
	const edit = editing(ctx, tree, page);
	const main = [
		crumbs(ctx, tree, page.ancestry),
		h('div', { class: 'head' },
			h('div', { class: 'title' },
				h('h1', null, shownName(n), n.broken && h('span', { class: 'chip break' }, 'Break Hierarchy')),
				h('div', { class: 'sub' }, kind, ' · your role here: ', page.role)),
			h('div', { class: 'headacts' },
				// A site inside this one, where people look for it (0439).
				edit && !n.isolated && newFolderButton(ctx, tree, { id, name: n.name }, renameBox, 'headbtn'),
				// Nothing is set in New APs, so it overrides nothing.
				!n.isolated && overrides(ctx, tree, page.overrides),
				edit && moreMenu([
					renameButton(ctx, tree, { id, name: n.name, kind: n.kind }, renameBox, 'menuitem'),
					movable && moveButton(ctx, tree, { id, name: n.name, kind: n.kind }, renameBox, 'menuitem'),
					// One that holds nothing can be removed (0125).
					removable(ctx, tree, { id, kind: n.kind, isolated: n.isolated }) && removeFolderButton(ctx, tree, { id, name: n.name }, renameBox, 'menuitem danger'),
				], `this ${n.kind === 'org' ? 'Org' : word}`))),
		renameBox,
		branch && h('div', { class: 'banner branch' },
			h('strong', null, 'Break Hierarchy'),
			h('span', null, `${branch.name} starts its own branch. Locks from above stop there, and the branch owns its configuration and the inheritance below it. Values marked Branch baseline were copied when the break was made.`)),
		page.problems?.length > 0 && h('div', { class: 'banner problems' },
			h('strong', null, `What is set here breaks ${page.problems.length} rule${page.problems.length === 1 ? '' : 's'}`),
			h('ul', null, page.problems.map((p) => h('li', null, rule(p))))),
	];
	let refresh = 0;
	if (n.isolated) {
		main.push(await landingZone(ctx, t, id, fleet));
		refresh = 30;
	} else if (tree === 'locations') {
		const base = treeHref('locations', id);
		[tab, sub, view] = moved(base, tab, sub, view, true);
		tab = pick(TABS, tab);
		if (tab === 'clients') sub = pick(CLIENTS, sub);
		// The band picker, on the tabs that show radio numbers: Clients may
		// show every band (Griff, 2026-10-22), and the band cards are one a
		// band already.
		const bands = tab === 'overview' || tab === 'aps' || (tab === 'clients' && (sub === 'wifi' || sub === 'map' || sub === 'sticky')) || (tab === 'radios' && radiosPart(sub) !== 'bands') || (tab === 'health' && sub === 'tests')
			? bandRow(presentBands(page), tab === 'clients' && sub === 'wifi', redrawNow) : null;
		// A tab with parts has them under it, the picker at their right.
		const parts = tab === 'radios' ? radiosBar(base, sub, bands)
			: tab === 'clients' ? tabBar(`${base}/clients`, CLIENTS, sub, true, bands) : null;
		main.push(tabBar(base, TABS, tab, false, parts ? null : bands), parts);
		// A test network switched on here, or one to switch on (0179), first.
		// The R4 Overview, unless this browser picked the classic look (0448, 0449).
		if (tab === 'overview') main.push(testNetworkPanel(ctx, id, page), ...await (r4() ? overview4Tab : overviewTab)(ctx, id, page, fleet));
		else if (tab === 'radios') main.push(...await radiosTab(ctx, base, id, page, sub, null, editing(ctx, tree, page)));
		else if (tab === 'wired') main.push(...await wiredTab(ctx, base, id, page, sub, null, editing(ctx, tree, page)));
		else if (tab === 'aps') {
			// Each radio's noise floor, under its band's channel; at the Org,
			// the devices that may be APs not yet enrolled (0034, 0284).
			const editAPs = !!editing(ctx, tree, page, 'aps');
			if (n.kind === 'org') {
				const [list, found] = await Promise.all([fleetList('aps', id, pageBand() || '5g'), get('/v1/detected').catch(() => null)]);
				const rows = list.rows.map((ap) => ({ ap, summary: ap }));
				main.push(list.error || channelsSection(ctx, rows, status, editAPs, list.noise, fleet, id, list), detected(ctx, found));
			} else {
				const [rows, noise] = await Promise.all([configs([...(page.hardware?.aps || []), ...(page.hardware?.unknown || [])]),
					get(`/v1/noise?under=${encodeURIComponent(id)}`).catch(() => null)]);
				main.push(channelsSection(ctx, rows, status, editAPs, noise, fleet, id));
			}
		}
		else if (tab === 'networks') main.push(await networksTab(ctx, id, page, fleet));
		// What the APs' Bluetooth radios hear (0157); how its clients roam
		// (0136) and why they left (0255), a part of their own (0337).
		else if (tab === 'clients') main.push(...(sub === 'bluetooth' ? [await bluetoothFolderTab(ctx, page, id)]
			: sub === 'thread' || sub === 'zigbee' ? iotClients(await configs(page.hardware?.aps || []), false, sub)
			: sub === 'roaming' ? await Promise.all([get(`/v1/roaming?under=${encodeURIComponent(id)}`).then(roamingPanel, () => roamingPanel(null)), leavingPanel({ under: id })])
				: sub === 'sticky' ? [await stickyPanel(id, pageBand())]
					// Those a fault touches, by cause (0368).
					: sub === 'health' ? [await healthPanel(id)]
					// The devices heard asking that are on none of the networks (0413).
					: sub === 'heard' ? [await heardPanel(id)]
					// Every client on the band, by the radios that hear it (0436).
					: sub === 'map' ? [await clientMapPanel(ctx, page, id, pageBand())]
					: [await clientsTab(ctx, page, null)]));
		// Alerts, rogues and the APs' own tests (0439).
		else if (tab === 'health') main.push(...await healthTab(ctx, base, id, page, sub, editing(ctx, tree, page)));
		else {
			// System and the templates picked here, one page with one save
			// (0284).
			const edit = editing(ctx, tree, page);
			const shared = edit ? pageSave(ctx, 'locations', id) : null;
			main.push(await systemSection(ctx, id, page, edit, undefined, shared), part('AP templates'), await templatesTab(ctx, id, page, edit, shared), shared?.bar);
		}
		if ((tab === 'radios' && radiosLive(sub)) || tab === 'wired' || tab === 'clients' || tab === 'aps' || tab === 'health' || tab === 'overview') refresh = 30; // live
	} else {
		const base = treeHref('services', id);
		tab = pick(SERVICE_TABS, tab);
		main.push(tabBar(base, SERVICE_TABS, tab));
		// Its networks, each with its Access: keys, portal, vouchers, guests (0434).
		if (tab === 'networks') main.push(...await folderNetworksTab(ctx, id, page));
		else if (tab === 'offered') {
			// The sites its networks go to, and Use at… for more or fewer (0320,
			// 0432): what it changes is the sites', saved as one.
			const applies = pageSave(ctx, 'services', id);
			main.push(appliesAtPanel(ctx, id, page, applies), applies.bar);
		} else main.push(fieldPanels(ctx, tree, id, page.fields, editing(ctx, tree, page)));
	}
	// A site's APs, with their state, are on its APs tab, and its sites in
	// the tree beside it.
	if (tree !== 'locations') main.push(inside(ctx, tree, t, id, status));
	// The Gateway profiles (0481), with the others.
	if (tree !== 'locations' && n.kind === 'org') main.push(await gatewayProfilesPanel());
	// Moving to another site or AP in the tree keeps the tab, so sites can be
	// compared side by side.
	const keep = !n.isolated && tab ? keepPath(tab, tree === 'locations' ? sub : undefined) : '';
	return { aside: treeAside(ctx, tree, id, status, keep), main, refresh };
}

// overrides is the mockup's Overrides menu (0012): what differs from above,
// here and below, each a link to where it was set.
function overrides(ctx, tree, ov) {
	const inEffect = ov?.in_effect || [];
	const below = ov?.below || [];
	const item = (o) => h('a', { href: '#' + treeHref(tree, o.node) },
		labelOf(o.path),
		h('small', null, h('span', { class: 'mono' }, value(o.path, o.value, (id) => ctx.name('services', id))), ' · set at ', ctx.name(tree, o.node)));
	const drop = h('div', { class: 'drop', hidden: true },
		inEffect.length > 0 && [h('h3', null, 'In effect here'), inEffect.map(item)],
		below.length > 0 && [h('h3', null, 'Made below this level'), below.map(item)],
		!inEffect.length && !below.length && h('div', { class: 'empty' }, 'No overrides: everything here comes straight from above.'));
	const button = h('button', { type: 'button', 'aria-expanded': 'false', onclick: () => {
		drop.hidden = !drop.hidden;
		button.setAttribute('aria-expanded', String(!drop.hidden));
	} }, 'Overrides', h('span', { class: 'count' }, inEffect.length + below.length), icon('chevron'));
	return h('div', { class: 'menu' }, button, drop);
}

// labelOf is a field's path as people read it: its network or group, then its label.
function labelOf(path) {
	const g = group(path);
	return g.network ? `${g.network} · ${g.label}` : `${g.title} · ${g.label}`;
}

// landingZone lists the APs waiting to be adopted, with what they said about
// themselves when they enrolled (0033), so a person can tell a real AP from
// an impostor; and before them, those adopted already that enrolled again,
// their tokens gone, which wait on their own pages to be let back in (0223).
async function landingZone(ctx, t, id, fleet) {
	const back = t.list.filter((n) => n.kind === 'ap' && n.again);
	const again = back.length > 0 && h('section', { class: 'panel' },
		h('h2', null, 'Asking to come back', h('span', { class: 'note' }, 'adopted APs that enrolled again, their tokens gone as after a reflash: each waits on its own page to be let back in')),
		h('table', { class: 'list' }, back.map((n) => h('tr', null,
			h('td', null, link(`/aps/${encodeURIComponent(n.id)}`, n.name)),
			h('td', { class: 'sub' }, n.parent ? ctx.name('locations', n.parent) : '')))));
	const waiting = t.list.some((n) => n.parent === id && n.kind === 'ap');
	// The manager that has no line to give has no agent to add an AP with.
	const byHand = !ctx.who.viewing && await addAnAP();
	const add = ctx.who.viewing ? addInManager(ctx.who.viewing) : byHand && [addAPs(ctx), byHand];
	// With none waiting, how one is added is the page; with some, they are.
	if (waiting || !add) return [again, await waitingToBeAdopted(ctx, t, id, fleet), add];
	return [again, add, h('div', { class: 'banner info' }, 'No APs are waiting. An AP that replaces an adopted AP is put in its place from that AP’s page, Replace…')];
}

// addInManager is New APs on the viewing listener's pages (0464): an AP is
// found and adopted in the manager's own.
function addInManager(viewing) {
	return h('section', { class: 'panel' },
		h('h2', null, 'Add an AP'),
		h('p', { class: 'sub pad' }, 'APs are found and adopted in the manager, under New APs. ', openManager(viewing)));
}

// addAnAP is how an AP comes to wait here (0463): the one line to run on
// it, as the manager gives it, to copy. Nothing where the manager hands out
// no agent.
async function addAnAP() {
	const said = await get('/v1/install/line').catch(() => null);
	if (!said?.line) return false;
	const copied = h('span', { class: 'sub' });
	const line = h('pre', { class: 'log', style: { 'word-break': 'break-all' } }, said.line);
	const copy = h('button', { type: 'button', class: 'button small', onclick: () => {
		const taken = () => copied.replaceChildren(' Copied.');
		const marked = () => getSelection().selectAllChildren(line);
		if (navigator.clipboard) navigator.clipboard.writeText(said.line).then(taken, marked);
		else marked();
	} }, 'Copy');
	// A name is no use to an AP unless it was told to give one out: OpenWrt's
	// DNS refuses a name that answers with a private address.
	const byNumber = /^https:\/\/(\[|\d+\.\d+\.\d+\.\d+(:|$))/.test(said.url);
	const reached = said.advertised ? ''
		: byNumber ? ' The address is the one this page was opened at: the AP must reach the manager by it too.'
			: ' The address is the name this page was opened by. Put the manager’s IP address in its place: OpenWrt’s DNS refuses a name that answers with a private address.';
	return h('section', { class: 'panel' },
		h('h2', null, 'Or by hand', h('span', { class: 'note' }, 'OpenWrt 24.10 or later: run this on the AP as root, over SSH')),
		line,
		h('p', { class: 'sub pad' }, copy, copied,
			' It checks this manager’s certificate against the fingerprint in the line, installs the agent, and the AP then waits here: nothing on it changes until it is moved into a site.',
			reached));
}

// waitingToBeAdopted is New APs' own APs, as landingZone lists them.
async function waitingToBeAdopted(ctx, t, id, fleet) {
	const waiting = t.list.filter((n) => n.parent === id && n.kind === 'ap');
	if (!waiting.length) return h('div', { class: 'banner info' }, 'No APs are waiting. An AP running the agent lands here when it enrolls; one that replaces an adopted AP is put in its place from that AP’s page, Replace…');
	const pages = await Promise.all(waiting.map((n) => get(`/v1/trees/locations/nodes/${encodeURIComponent(n.id)}`)));
	const seen = new Map((fleet?.aps || []).map((a) => [a.id, a.seen]));
	return h('section', { class: 'panel' },
		h('h2', null, 'Waiting to be adopted', h('span', { class: 'note' }, 'open one to adopt it into a site')),
		h('table', { class: 'list' },
			h('tr', null, ['AP', 'MAC', 'Model', 'OpenWrt', 'Enrolled from', 'Last seen'].map((c) => h('th', null, c))),
			pages.map((p) => {
				const f = p.facts || {};
				return h('tr', null,
					h('td', null, link(`/aps/${encodeURIComponent(p.node.id)}`, p.node.name)),
					h('td', { class: 'mono' }, f.mac || '—'),
					h('td', null, f.model || '—'),
					h('td', null, f.openwrt || '—'),
					h('td', { class: 'mono' }, f.source || '—'),
					h('td', null, ago(seen.get(p.node.id)?.at)));
			})));
}

// inside lists what a profile holds.
function inside(ctx, tree, t, id, status) {
	const kids = t.list.filter((n) => n.parent === id && !(t.nodes.get(id)?.isolated && n.kind === 'ap'));
	if (!kids.length) return null;
	return h('section', { class: 'panel' },
		h('h2', null, 'Inside ' + ctx.name(tree, id)),
		h('table', { class: 'list' }, kids.map((n) => {
			const ap = n.kind === 'ap';
			const st = ap && status ? status.get(n.id) : null;
			return h('tr', null,
				h('td', null, link(ap ? `/aps/${encodeURIComponent(n.id)}` : treeHref(tree, n.id), n.name)),
				h('td', null, ap ? 'AP' : n.isolated ? 'Outside the hierarchy' : oneOf(tree)[0].toUpperCase() + oneOf(tree).slice(1), n.broken && ' · breaks hierarchy'),
				h('td', null, st && h('span', { class: 'chip ' + st.chip }, st.label)));
		})));
}
