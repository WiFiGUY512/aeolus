// Work kept (0443): what a person changed on a page and has not saved is not
// lost to a move to another page, the browser's Back or Forward, or a
// reload, unless they say so. Only a page that holds such a change asks:
// Stay, the default, keeps it as it is; Discard lets the change go.

import { h } from './dom.js';
import { changedFields } from './refresh.js';

// Set once the person chose Discard: the page's drafts are let go, and
// nothing on it is unsaved until the next page is drawn.
let discarded = false;

// The changes being made now (0446): Apply pressed, the manager not yet
// answered.
let making = 0;

// applying is told that a change is being made, and returns what is told
// that the manager answered. While one is, its page is held still, and a
// move to another page is not asked about: the change is made or not, and
// said so on the page shown, whichever it is.
export function applying() {
	making++;
	let ended = false;
	return () => {
		if (!ended) making--;
		ended = true;
	};
}

// makingNow says whether a change is being made now.
export function makingNow() {
	return making > 0;
}

// unsaved says whether the page holds a change not yet saved: a page's save
// with a draft in it (pagesave.js marks it data-unsaved), or a field of a
// form open for editing that holds other than it came with.
export function unsaved() {
	if (discarded || making > 0) return false;
	return document.querySelector('[data-unsaved]') !== null || changedFields();
}

// drawn is told that a page is drawn anew: what was let go is gone with the
// page before it.
export function drawn() {
	discarded = false;
}

// settle is told that what the page held is saved (0444): a change was
// made, and the page is drawn again to show it; nothing on it is unsaved
// until it is.
export function settle() {
	discarded = true;
}

// drafted says whether the page holds a draft of its page save (0444), not
// saved and not let go.
export function drafted() {
	return !discarded && document.querySelector('[data-unsaved]') !== null;
}

// The question open now, so a second move while it is asked asks nothing
// more.
let open = null;

// asking says whether the question is open now.
export function asking() {
	return open !== null;
}

// askLeave asks whether to let the page's unsaved changes go, and answers
// true for Discard, false for Stay. Stay has the focus, so Enter or Escape
// keeps the page as it is. words, where given, asks it of something else
// (0446): its title, text and two buttons' names; with keep, the changes
// are not let go by the answer itself, but by what is done on it.
export function askLeave(words = {}) {
	if (open) return open;
	open = new Promise((resolve) => {
		const stay = h('button', { type: 'button', class: 'button primary' }, words.stay || 'Stay');
		const go = h('button', { type: 'button', class: 'button danger' }, words.go || 'Discard');
		const dialog = h('dialog', { class: 'leave', 'aria-labelledby': 'leave-title', 'aria-describedby': 'leave-what' },
			h('div', { class: 'leavebody' },
				h('h2', { id: 'leave-title' }, words.title || 'Changes not saved'),
				h('p', { id: 'leave-what' }, words.text || 'This page has changes that are not saved. Stay to save or undo them; Discard lets them go.'),
				h('div', { class: 'actions' }, stay, go)));
		const end = (leave) => {
			if (!open) return;
			open = null;
			if (leave && !words.keep) discarded = true;
			if (dialog.open) dialog.close();
			dialog.remove();
			resolve(leave);
		};
		stay.addEventListener('click', () => end(false));
		go.addEventListener('click', () => end(true));
		// Escape is Stay.
		dialog.addEventListener('cancel', (e) => {
			e.preventDefault();
			end(false);
		});
		// A click on the backdrop lands on the dialog itself: Stay.
		dialog.addEventListener('click', (e) => { if (e.target === dialog) end(false); });
		document.body.append(dialog);
		dialog.showModal();
		stay.focus();
	});
	return open;
}

// leave runs then at once where nothing is unsaved; else it asks first, and
// runs then only on Discard.
export async function leave(then) {
	if (!unsaved() || await askLeave()) then();
}
