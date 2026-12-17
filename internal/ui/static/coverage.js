// What a page could not read (0444). A page that counts or lists what its
// APs say asks the manager for each AP's config and condition (configs);
// an AP it did not get is missing from what the page shows, which is not
// the same as an AP with nothing to show. Where every AP was read, the
// page says nothing of it; where one or more was not, it says how many,
// of how many, and offers Retry. A part of the page that says so itself,
// in its own words (a site's client list, a client's page), tells this so,
// and the page does not say it twice.
//
// An AP that is not heard from (0392) is apart from this: the manager has
// said what it knows of it, and the page says so where it matters.

import { h } from './dom.js';

// reading is what the page now being drawn asked for and did not get.
let reading = null;

// begin starts a page's reading, and answers it, for banner.
export function begin() {
	reading = { asked: new Set(), failed: new Map(), told: new Set() };
	return reading;
}

// noteRead notes that the page asked for an AP, and, where err is given,
// that it did not get it, and why.
export function noteRead(id, err) {
	if (!reading) return;
	reading.asked.add(id);
	if (err) reading.failed.set(id, err);
	else reading.failed.delete(id);
}

// told is told that a part of the page says itself that the APs ids were
// not read.
export function told(ids) {
	for (const id of ids) reading?.told.add(id);
}

// banner is, for a page's reading, a line saying how many APs could not be
// read and that what the page shows leaves them out, with retry; nothing
// where it read all it asked for, or says so itself. The reading ends.
export function banner(rec, retry) {
	if (reading === rec) reading = null;
	const left = [...rec.failed].filter(([id]) => !rec.told.has(id));
	if (!left.length) return null;
	const n = left.length, of = rec.asked.size;
	const which = of === 1 ? 'The AP this page reads' : n === of ? `None of the ${of} APs this page reads` : `${n} of the ${of} APs this page reads`;
	return h('div', { class: 'banner problems', role: 'status', title: `The first one: ${left[0][1]}` },
		`${which} ${n === of && of > 1 ? 'could be' : 'could not be'} read just now: this page leaves ${n === 1 ? 'it' : 'them'} out, so a count may be short and an empty list may not be empty. `,
		h('button', { type: 'button', class: 'button small', onclick: retry }, 'Retry'));
}

// unread is, of rows ([{ ap, cfg, err }]), those the page asked for and
// did not get.
export function unread(rows) {
	return rows.filter((r) => r.err);
}
