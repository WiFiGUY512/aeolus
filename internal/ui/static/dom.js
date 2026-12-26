// Building the page (0042). Everything shown comes from the API and is added
// as text, never as HTML, so a name, an SSID or a reason cannot inject markup.

// h makes an element. attrs: "class", "on<event>" handlers, "style" as an
// object of CSS properties (set through the DOM, which the page's CSP
// allows), or plain attributes. Children are nodes, strings or arrays;
// null and false are skipped.
export function h(tag, attrs, ...children) {
	const el = document.createElement(tag);
	for (const [k, v] of Object.entries(attrs || {})) {
		if (v == null || v === false) continue;
		if (k === 'class') el.className = v;
		else if (k === 'style') for (const [p, x] of Object.entries(v)) el.style.setProperty(p, x);
		else if (k.startsWith('on')) el.addEventListener(k.slice(2).toLowerCase(), v);
		else el.setAttribute(k, v === true ? '' : String(v));
	}
	add(el, children);
	return el;
}

// add appends children to an element: lists within lists flattened, null
// and false left out, and text made of what is not a node.
function add(el, children) {
	for (const c of children.flat(Infinity)) {
		if (c == null || c === false) continue;
		el.append(c instanceof Node ? c : document.createTextNode(String(c)));
	}
}

// link makes an in-app link to a route.
export function link(route, ...children) {
	return h('a', { href: '#' + route }, ...children);
}

// heading is a table's heading cell, attrs its attributes. A column of one
// unit says it once, there: [name, unit] is "Signal (dBm)", over numbers
// alone (0469). What a viewer chose of the table's columns is kept by the
// name without its unit (tables.js).
export function heading(t, attrs) {
	if (!Array.isArray(t)) return h('th', attrs, t);
	const [name, unit] = t;
	return h('th', { ...attrs, 'data-col': name }, name, ' ', h('span', { class: 'unit' }, `(${unit})`));
}

const SVG = 'http://www.w3.org/2000/svg';

// svg makes an SVG element, as h makes an HTML one: its attributes, those
// that are null left out, and its children, elements or text, those that
// are null or false left out.
export function svg(tag, attrs, ...kids) {
	const el = document.createElementNS(SVG, tag);
	for (const [k, v] of Object.entries(attrs || {})) if (v != null) el.setAttribute(k, String(v));
	for (const k of kids.flat()) if (k != null && k !== false) el.append(k instanceof Node ? k : document.createTextNode(String(k)));
	return el;
}

// ICONS are the few icons the UI uses, each its paths and circles on a
// 24-unit grid, drawn as lines in the text's colour.
const ICONS = {
	folder: { d: ['M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z'] },
	ap: { d: ['M8.5 13.5a5 5 0 0 1 7 0', 'M5.5 10.5a9 9 0 0 1 13 0'], c: [[12, 17, 1.5]] },
	lock: { d: ['M8 11V8a4 4 0 0 1 8 0v3', 'M7 11h10a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2z'] },
	chevron: { d: ['M6 9l6 6 6-6'] },
	// The rail's sections (0439): a site is a place, a profile a stack of
	// layers applied to it.
	sites: { d: ['M12 21s-6.5-5.8-6.5-11.2a6.5 6.5 0 0 1 13 0C18.5 15.2 12 21 12 21z'], c: [[12, 9.8, 2.3]] },
	site: { d: ['M12 21s-6.5-5.8-6.5-11.2a6.5 6.5 0 0 1 13 0C18.5 15.2 12 21 12 21z'], c: [[12, 9.8, 2.3]] },
	profiles: { d: ['M12 3l9 5-9 5-9-5z', 'M3 13l9 5 9-5'] },
	profile: { d: ['M12 3l9 5-9 5-9-5z', 'M3 13l9 5 9-5'] },
	library: { d: ['M5 4.5h10a3 3 0 0 1 3 3V20H8a3 3 0 0 1-3-3z', 'M5 17a3 3 0 0 1 3-3h10'] },
	changes: { d: ['M3.5 12a8.5 8.5 0 1 0 2.6-6.1L3.5 8.5', 'M3.5 3.5v5h5', 'M12 7.5V12l3 2'] },
	advisor: { d: ['M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z', 'M18.5 16.5l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7z'] },
	admin: { d: ['M12 2.5v3', 'M12 18.5v3', 'M2.5 12h3', 'M18.5 12h3', 'M5.3 5.3l2.1 2.1', 'M16.6 16.6l2.1 2.1', 'M5.3 18.7l2.1-2.1', 'M16.6 7.4l2.1-2.1'], c: [[12, 12, 3.5]] },
	search: { d: ['M20 20l-4-4'], c: [[11, 11, 6.5]] },
	more: { d: [], c: [[5, 12, 1.3], [12, 12, 1.3], [19, 12, 1.3]] },
	// The R4 Overview's (0448): its cards, and what needs attention.
	users: { d: ['M15.5 20v-1.5a3.5 3.5 0 0 0-3.5-3.5H6.5A3.5 3.5 0 0 0 3 18.5V20', 'M21 20v-1.5a3.5 3.5 0 0 0-2.6-3.4', 'M15.5 4.6a3.5 3.5 0 0 1 0 6.8'], c: [[9.25, 8, 3.5]] },
	join: { d: ['M10 16.5l4.5-4.5L10 7.5', 'M14.5 12H3', 'M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4'] },
	pulse: { d: ['M3 12h4l3-7.5 4 15 3-7.5h4'] },
	alert: { d: ['M12 3.8l9 15.7H3z', 'M12 10v4.2', 'M12 17v.2'] },
	stop: { d: ['M12 7.5v5.2', 'M12 16.2v.2'], c: [[12, 12, 9]] },
	signal: { d: ['M5 20v-3', 'M10 20v-7', 'M15 20v-11', 'M20 20V5'] },
	check: { d: ['M5 12.5l4.5 4.5L19 7.5'] },
	right: { d: ['M9 6l6 6-6 6'] },
	// The internet gateway's emblem (0470): a closed gate, and one crossed
	// where the internet does not work, so it does not rest on its colour.
	gate: { d: ['M3 21V4', 'M21 21V4', 'M3 8h18', 'M3 17.5h18', 'M7.5 8v9.5', 'M12 8v9.5', 'M16.5 8v9.5'] },
	gatedown: { d: ['M3 21V4', 'M21 21V4', 'M3 8h18', 'M3 17.5h18', 'M8.5 9.5l7 6.5', 'M15.5 9.5l-7 6.5'] },
};

// icon draws one of ICONS.
export function icon(name) {
	const { d = [], c = [] } = ICONS[name] || {};
	return svg('svg', { width: 16, height: 16, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
		'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
		d.map((x) => svg('path', { d: x })),
		c.map(([cx, cy, r]) => svg('circle', { cx, cy, r, fill: name === 'more' ? 'currentColor' : null })));
}
