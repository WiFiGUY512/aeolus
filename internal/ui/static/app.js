// The Aeolus UI (0042): a hash-routed page over the API. Part 1 reads only.

import { h, icon } from './dom.js';
import { get, signOut, APIError, managerPath } from './api.js';
import { openManager } from './viewing.js';
import { setRedraw, isEditing, interval, currentFlash, flashKind, redrawNow, flash, typedSince, isReading } from './refresh.js';
import { begin as beginReads, banner as readsBanner } from './coverage.js';
import { foldsOf, putFolds } from './folds.js';
import { watchTables } from './tables.js';
import { watchDown, noBand, dropMenu, watchMenus, showSelected } from './layout.js';
import { treeOfPath, treePath, treeHref, shownName } from './words.js';
import { loadNames } from './names.js';
import { findBox } from './find.js';
import { unsaved, askLeave, asking, drawn, leave, drafted, makingNow } from './leave.js';
import { know, runsPeople } from './rights.js';
import { signinPage, passwordPage } from './views/signin.js';
import { registerPage } from './views/register.js';
import { treePage } from './views/tree.js';
import { apPage } from './views/ap.js';
import { libraryPage } from './views/library.js';
import { gatewayProfilePage } from './views/gatewayprofiles.js';
import { templatePage } from './views/templates.js';
import { changesPage } from './views/changes.js';
import { advisorPage, seesLocations } from './views/advisor.js';
import { capturesPage } from './views/captures.js';
import { bluetoothDevicePage } from './views/bluetooth.js';
import { clientPage } from './views/journey.js';
import { adminPage, accountPage } from './views/admin.js';
import { updateOf, updateBanner } from './views/updates.js';
import { themePick, watchTheme } from './themes.js';
import { lookPick } from './look.js';
import { suggestButton } from './views/suggest.js';
import { about } from './views/about.js';

const routes = [
	// Sites and profiles (0439), the trees the API calls locations and services.
	[/^\/(sites|profiles)(?:\/([^/]+)(?:\/([^/]+))?(?:\/([^/]+))?(?:\/([^/]+))?)?$/, (ctx, m) => treePage(ctx, treeOfPath(m[1]), m[2] && decodeURIComponent(m[2]), m[3], m[4], m[5])],
	// Every AP is on the Org's APs tab (0284).
	[/^\/aps$/, (ctx) => {
		try { history.replaceState(history.state, '', '#' + treeHref('locations', ctx.trees.locations.root, 'aps')); } catch { /* the address stays */ }
		return treePage(ctx, 'locations', ctx.trees.locations.root, 'aps');
	}],
	[/^\/aps\/([^/]+)(?:\/([^/]+))?(?:\/([^/]+))?(?:\/([^/]+))?$/, (ctx, m) => apPage(ctx, decodeURIComponent(m[1]), m[2], m[3], m[4])],
	[/^\/library$/, (ctx) => libraryPage(ctx)],
	[/^\/gateway-profiles\/([^/]+)$/, (ctx, m) => gatewayProfilePage(ctx, decodeURIComponent(m[1]))],
	[/^\/library\/([^/]+)$/, (ctx, m) => templatePage(ctx, decodeURIComponent(m[1]))],
	[/^\/changes$/, (ctx) => changesPage(ctx)],
	// What the advisor found (0205).
	[/^\/advisor$/, (ctx) => advisorPage(ctx)],
	// The captures people started (0148).
	[/^\/captures$/, (ctx) => capturesPage(ctx, redrawNow)],
	// A Bluetooth device's own page: where and when the APs heard it (0158).
	[/^\/bluetooth\/([0-9a-f]{2}(?::[0-9a-f]{2}){5})$/, (ctx, m) => bluetoothDevicePage(ctx, m[1])],
	// A Wi-Fi client's own page (0222): everything it did, and where; at an
	// attempt of its, where one is named.
	// A client's page (0222), its tabs (0337); an attempt on Activity, and
	// one from before the tabs, by its ID alone.
	[/^\/clients\/([0-9A-Fa-f]{2}(?::[0-9A-Fa-f]{2}){5})(?:\/(overview|activity|stays))?(?:\/(\d+))?$/, (ctx, m) => clientPage(ctx, m[1], m[2], m[3])],
	// The admin section, and one's own account (0176).
	[/^\/admin(?:\/(people|signins|suggestions|manager))?$/, (ctx, m) => adminPage(ctx, m[1])],
	[/^\/admin\/accounts\/([^/]+)$/, (ctx, m) => accountPage(ctx, decodeURIComponent(m[1]))],
	[/^\/me$/, (ctx) => accountPage(ctx, ctx.who.account, true)],
	// One's own password, set or changed (0176).
	[/^\/password$/, (ctx) => ({ main: [passwordPage(() => { flash('Your password is changed.'); location.hash = '#/sites'; }, { hasPassword: ctx.who.has_password !== false })] })],
];

// The sections down the rail (0439), each with its icon. The library holds
// AP templates (0085). Every AP is on the Org's APs tab, and captures are
// taken from an AP's or a client's page (0284); their own pages stay,
// without a section, as do a client's and an AP's, which are of the sites.
const SECTIONS = [['/sites', 'Sites', 'sites'], ['/profiles', 'Profiles', 'profiles'], ['/library', 'Library', 'library'], ['/changes', 'Changes', 'changes'], ['/advisor', 'Advisor', 'advisor'], ['/admin', 'Admin', 'admin']];
const OF_SITES = ['/aps', '/clients', '/bluetooth', '/captures'];

let timer = null;
let rendering = 0;

// Each entry of the page's history is numbered, in its state, as it is
// drawn: a move by Back or Forward is known by how far it went, so one
// away from a page with unsaved work can be undone while the person is
// asked (0443). shownAt is the entry drawn, shownHash its address.
const entry = () => history.state?.aeolus;
let shownAt = null;
function numbered() {
	if (entry() == null) {
		try { history.replaceState({ ...(history.state || {}), aeolus: shownAt == null ? 0 : shownAt + 1 }, ''); } catch { /* unnumbered: taken as a new page */ }
	}
	shownAt = entry() ?? shownAt;
}

// route is the page the address names after its #: the sites, for none.
// An address from before 0439, of locations or services, is read as the
// sites' or the profiles' and put in its place, so bookmarks keep working.
function route() {
	const raw = location.hash.replace(/^#/, '');
	const old = raw.match(/^\/(locations|services)(\/.*)?$/);
	if (old) {
		const now = `/${treePath(old[1])}${old[2] || ''}`;
		try { history.replaceState(history.state, '', '#' + now); } catch { /* read as the new one all the same */ }
		return decodeURI(now);
	}
	return decodeURI(raw) || '/sites';
}

// context is what every page needs: who is signed in, and both trees.
async function context() {
	// And the names people gave clients (0153), which every view calls them by.
	const [who, loc, svc] = await Promise.all([get('/v1/whoami'), get('/v1/trees/locations'), get('/v1/trees/services'), loadNames()]);
	// A builtin is shown by its name in the words of 0439 (words.js).
	const trees = { locations: index(loc.nodes.map((n) => ({ ...n, name: shownName(n) }))), services: index(svc.nodes) };
	return {
		who,
		trees,
		org: trees.locations.list[0]?.name || trees.services.list[0]?.name || '',
		name: (tree, id) => trees[tree].nodes.get(id)?.name || id,
	};
}

// index is a tree's nodes as a list and by ID, with its root.
function index(list) {
	const nodes = new Map(list.map((n) => [n.id, n]));
	return { list, nodes, root: list[0]?.id };
}

// render draws the page the address names. The sign-in page and an
// invite's are drawn by themselves; any other is drawn in the frame, once
// the manager has said who is signed in. quiet is the same page drawn
// again, as a refresh does: it keeps its place where it was scrolled to.
//
// A move to another page (0444): the page left takes no more input while
// the next is read, and says the next is coming, so nothing can be typed
// into it to be lost when the next is drawn; a link or Find still moves on
// from it, and the newest move wins. A page that could not be read says
// why, with Retry. A page drawn again where it was (a refresh) is not drawn
// over a change someone began while it was read: it is left as it is, and
// tried again later. One the page asks for itself (redrawNow: a band
// picked, a Retry) over a draft of its page save asks first (0444).
async function render(quiet) {
	clearTimeout(timer);
	numbered();
	const app = document.getElementById('app');
	const r = route();
	// Signed in or not, the manager says: a session's cookie goes by
	// itself, so only its answer tells (0176).
	if (r === '/signin') {
		drawn();
		app.replaceChildren(signinPage(() => { location.hash = '#/sites'; render(); }));
		return;
	}
	// An invite's link (0336), for one with no account yet.
	const invited = r.match(/^\/register\/([^/]+)$/);
	if (invited) {
		drawn();
		app.replaceChildren(registerPage(invited[1], () => { location.hash = '#/sites'; render(); }));
		return;
	}
	const mine = ++rendering;
	const old = app.querySelector('main');
	const scroll = quiet && old ? old.scrollTop : 0;
	if (!quiet && old) leaving(old);
	const began = Date.now();
	const draftAtBegin = drafted();
	const reads = beginReads();
	let page;
	let ctx;
	try {
		ctx = await context();
		know(ctx);
		// The manager's own releases (0183), for one who may run them.
		ctx.update = await updateOf(ctx);
		noBand();
		const match = routes.map(([re, fn]) => [r.match(re), fn]).find(([m]) => m);
		page = match ? await match[1](ctx, match[0]) : { main: [h('div', { class: 'error' }, 'There is no page at ', r)] };
	} catch (e) {
		if (e instanceof APIError && e.status === 401) {
			signOut();
			location.hash = '#/signin';
			return;
		}
		// Signed in with a temporary password: it is changed first (0176).
		if (e instanceof APIError && e.mustChange) {
			app.replaceChildren(passwordPage(() => render(), { forced: true }));
			return;
		}
		page = { main: [h('div', { class: 'error' }, e.message || String(e), ' ', h('button', { type: 'button', class: 'button small', onclick: () => render() }, 'Retry'))] };
	}
	if (mine !== rendering || !page) return; // a newer render took over
	if (quiet && old?.isConnected && !old.inert && ((drafted() && !draftAtBegin) || (typedSince(began) && isEditing()) || isReading(began))) {
		schedule(interval(page.refresh) || 30, page.refresh);
		return;
	}
	drawn();
	// The tree is where it was scrolled to, and shows the one open now.
	const treeAt = app.querySelector('aside.tree')?.scrollTop || 0;
	const note = currentFlash();
	const main = h('main', null, note && h('div', { class: `banner ${flashKind()}` }, note), ctx && updateBanner(ctx, ctx.update), readsBanner(reads, () => redrawNow()), page.main);
	// What a person opened on it stays open, where it is the same page.
	const folds = quiet ? foldsOf(old) : new Map();
	app.replaceChildren(
		rail(ctx, r),
		h('div', { class: 'frame' }, header(ctx), h('div', { class: 'body' }, page.aside || null, main)),
	);
	putFolds(main, folds);
	main.scrollTop = scroll;
	const side = app.querySelector('aside.tree');
	if (side) {
		side.scrollTop = treeAt;
		showSelected(side);
	}
	schedule(interval(page.refresh), page.refresh);
}

// leaving marks the page being left (0444): it takes no input, says it is
// busy, and shows that the next page is coming.
function leaving(main) {
	main.inert = true;
	main.setAttribute('aria-busy', 'true');
	main.classList.add('leaving');
	main.prepend(h('div', { class: 'loadbar', role: 'status' }, 'Opening…'));
}

// schedule redraws the page after a while, but not while someone is
// editing on it, or has a menu open or text marked on it.
function schedule(seconds, own) {
	if (!seconds) return;
	timer = setTimeout(() => {
		if (isEditing() || isReading()) schedule(interval(own), own);
		else render(true);
	}, seconds * 1000);
}

// rail is the dark strip down the left of every page (0439): the mark,
// then the sections the person may open, each an icon over its name.
function rail(ctx, r) {
	const on = (path) => r === path || r.startsWith(path + '/') || (path === '/sites' && OF_SITES.some((p) => r === p || r.startsWith(p + '/')));
	return h('nav', { class: 'rail', 'aria-label': 'Sections' },
		// The mark (0437), and the name under it: it opens About Aeolus,
		// its release and where its code is kept (0441).
		h('button', { type: 'button', class: 'home', title: 'About Aeolus: its release, and where its code is kept', onclick: () => about(ctx) },
			h('img', { class: 'mark', src: managerPath('/ui/mark-head.svg'), alt: '' }), h('span', null, 'AEOLUS')),
		// Admin, for those who run people; a site's advisor's findings, for
		// those who see the site (0212).
		ctx && SECTIONS.filter(([path]) => (path !== '/admin' || runsPeople()) && (path !== '/advisor' || seesLocations(ctx)))
			.map(([path, label, ic]) => h('a', { href: '#' + path, class: on(path) ? 'sec on' : 'sec', 'aria-current': on(path) ? 'page' : null }, icon(ic), h('span', null, label))));
}

// header is the bar across the top of every page: the Org, the Find box,
// and who is signed in, whose menu holds the theme, Suggest a feature,
// their account, signing out and the manager's own release.
function header(ctx) {
	return h('header', { class: 'top' },
		ctx?.org && h('div', { class: 'org' }, ctx.org),
		ctx && findBox(ctx),
		h('div', { class: 'spacer' }),
		ctx?.who.viewing ? viewingLine(ctx.who.viewing) : null,
		ctx && whoMenu(ctx),
	);
}

// viewingLine is what the top bar says on the viewing listener's pages
// (0464), which another site shows inside its own, as Home Assistant's
// sidebar does: that they only show, and the link to the manager's own
// pages, where things are changed.
function viewingLine(v) {
	return h('div', { class: 'viewing', title: 'These pages only show. Changes are made in the manager\'s own pages, with your Aeolus account.' },
		h('span', { class: 'chip idle' }, 'Viewing'),
		openManager(v));
}

// whoMenu is the signed-in person's menu, at the top bar's right. On the
// viewing listener's pages nobody is signed in: it holds what is the
// browser's own, the theme and the look, and the release.
function whoMenu(ctx) {
	const name = ctx.who.name || ctx.who.account;
	const viewing = Boolean(ctx.who.viewing);
	return dropMenu({ class: 'whobtn', title: 'Theme, Suggest a feature, your account, signing out', label: [h('span', { class: 'avatar', 'aria-hidden': 'true' }, (name || '?').slice(0, 1).toUpperCase()), h('span', { class: 'whoname' }, name), icon('chevron')] }, [
		h('div', { class: 'menuhead' }, h('b', null, name), viewing ? h('div', { class: 'sub' }, 'viewing only') : null, !viewing && name !== ctx.who.account ? h('div', { class: 'sub' }, ctx.who.account) : null),
		h('label', { class: 'menurow' }, h('span', null, 'Theme'), themePick(restyle)),
		// The look: R4, the default (0449), or the classic one (0448).
		h('label', { class: 'menurow' }, h('span', null, 'Look'), lookPick(restyle)),
		// Suggest a feature, from the page one is on (0323).
		viewing ? null : suggestButton(ctx),
		viewing ? null : h('a', { href: '#/me', title: 'Your password, API tokens and where you are signed in' }, 'My account'),
		viewing ? null : h('button', { type: 'button', onclick: () => leave(() => { signOut(); location.hash = '#/signin'; render(); }) }, 'Sign out'),
		// The manager's own release, which a problem report names.
		ctx.who.version && h('div', { class: 'release', title: 'This manager\'s release' }, `Aeolus ${ctx.who.version}`),
	], 'who');
}

// restyle is the page drawn again in a theme just put on, for its charts'
// colours; but not over a change not saved, or a form open (0444): the
// page's own colours follow the theme without it, and its charts take the
// new ones when it is next drawn.
function restyle() {
	if (!unsaved() && !document.querySelector('[data-editing]')) redrawNow();
}

// The page drawn again where it is, as it asks (redrawNow): over a draft of
// its page save, only once the person lets it go (0444).
setRedraw((quiet) => {
	if (!drafted()) render(quiet);
	else askLeave().then((discard) => { if (discard) render(quiet); });
});
watchTheme(restyle);
// A move to another page, by a link, Find, Back or Forward (0443): where
// the page drawn holds unsaved work, the move is undone and the person
// asked; on Discard it is made again. The move back to the page drawn is
// none.
window.addEventListener('hashchange', () => {
	const at = entry();
	if (at != null && at === shownAt) return;
	if (unsaved()) {
		// A new address is the entry after the one drawn.
		const step = at == null ? 1 : at - shownAt;
		history.go(-step);
		if (asking()) return;
		askLeave().then((discard) => { if (discard) history.go(step); });
		return;
	}
	render();
});
// A reload, or the tab closed, with unsaved work: the browser asks.
window.addEventListener('beforeunload', (e) => {
	if (!unsaved() && !makingNow()) return;
	e.preventDefault();
	e.returnValue = '';
});
// Every table can be fitted by whoever looks at it: columns made wider or
// narrower, and hidden or shown (tables.js).
watchTables(document.getElementById('app'));
// The tree's dots go red as an AP goes, not at the page's next drawing (0165).
watchDown(document.getElementById('app'));
// A menu shuts when a click lands outside it, or on Escape (0439).
watchMenus();
// Ctrl K, or ⌘ K, goes to Find from anywhere (0439).
document.addEventListener('keydown', (e) => {
	if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 'k') return;
	const find = document.querySelector('form.find input');
	if (!find) return;
	e.preventDefault();
	find.focus();
	find.select();
});
render();
