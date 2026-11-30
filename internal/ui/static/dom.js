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

// icon draws one of the few icons the UI uses.
export function icon(name) {
	const paths = {
		folder: ['M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z'],
		ap: ['M8.5 13.5a5 5 0 0 1 7 0', 'M5.5 10.5a9 9 0 0 1 13 0'],
		lock: ['M8 11V8a4 4 0 0 1 8 0v3'],
		chevron: ['M6 9l6 6 6-6'],
	}[name] || [];
	return svg('svg', { width: 16, height: 16, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor',
		'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
		paths.map((d) => svg('path', { d })),
		name === 'ap' && svg('circle', { cx: 12, cy: 17, r: 1.5 }),
		name === 'lock' && svg('rect', { x: 5, y: 11, width: 14, height: 9, rx: 2 }));
}
