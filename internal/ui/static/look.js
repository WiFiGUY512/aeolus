// The look of the UI: R4 (0448), the default since 0449, or the classic
// look it replaced, a pick away in the account menu while R4 settles in.
// R4 puts its colours on every page, in the light theme and the dark, and
// draws a site's Overview the R4 way (views/overview4.js); the classic look
// is the UI as it was before. Nothing on the manager or the APs changes
// with it, and it is kept in this browser alone: only the classic look is
// kept, so a browser that never picked follows the default. theme.js puts
// it on the page before the page is drawn; this changes it after.

import { h } from './dom.js';

const KEY = 'aeolus.look';
const LOOKS = [['r4', 'R4'], ['classic', 'Classic']];

// kept is the choice where the browser keeps nothing: for as long as the
// page is open.
let kept = null;

// r4 says whether the R4 look is on: everywhere the classic look was not
// picked.
export function r4() {
	try {
		return (localStorage.getItem(KEY) || kept) !== 'classic';
	} catch {
		return kept !== 'classic';
	}
}

// apply puts the look chosen on the page.
function apply() {
	if (r4()) document.documentElement.dataset.look = 'r4';
	else delete document.documentElement.dataset.look;
}

// choose keeps the look v, puts it on the page, and has it drawn again.
export function chooseLook(v, redraw) {
	kept = v === 'classic' ? 'classic' : null;
	try {
		if (v === 'classic') localStorage.setItem(KEY, 'classic');
		else localStorage.removeItem(KEY);
	} catch { /* kept for this page only */ }
	apply();
	redraw();
}

// lookPick is the account menu's pulldown for it.
export function lookPick(redraw) {
	const now = r4() ? 'r4' : 'classic';
	return h('select', {
		class: 'themepick', 'aria-label': 'Look', title: 'R4, the look of Aeolus; or Classic, the look before it, while R4 settles in. Kept in this browser only.', 'data-kept': true,
		onchange: (e) => chooseLook(e.target.value, redraw),
	}, LOOKS.map(([v, name]) => h('option', { value: v, selected: v === now }, name)));
}
