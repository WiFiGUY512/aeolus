// When the page redraws itself. Pages that show live AP state redraw every
// 30 s; while a person is editing, they do not, so nothing they typed is
// lost; and just after a change, every page redraws every few seconds, so
// the tree's dots show the APs picking it up. Anything open for editing (a
// form, a preview) carries a data-editing attribute: while one is on the
// page, it is not redrawn; nor while someone is filling a field in.

let redraw = null;
let fastUntil = 0;

// setRedraw is called once by the app with its render function. It starts
// watching for fields people fill in, too.
export function setRedraw(fn) {
	redraw = fn;
	document.addEventListener('selectionchange', () => { marked = Date.now(); });
	document.addEventListener('pointerdown', opens, true);
	document.addEventListener('keydown', opens, true);
	document.addEventListener('change', () => { listOpened = 0; }, true);
	document.addEventListener('input', (e) => {
		if (!e.target?.matches?.('input, textarea, select')) return;
		lastInput = Date.now();
		now(e.target);
		if (!e.target.matches('[data-kept]')) touched.add(e.target);
	}, true);
	document.addEventListener('change', (e) => {
		if (e.target?.matches?.('input, textarea, select')) now(e.target);
	}, true);
}

// The field whose input or change is being told now, while it is (0446):
// until the event has been told to every listener, the form's own among
// them. A microtask would end it too soon, after this listener alone.
let editing = null;
let ending = 0;
function now(el) {
	editing = el;
	clearTimeout(ending);
	ending = setTimeout(() => { editing = null; }, 0);
}

// editedNow is the field whose input or change is being told now, if any:
// for a page's save to know the fields its parts are told of (0446). While
// another event is being told, such as a click that came in the same turn,
// it is none: that event's change is not the field's.
export function editedNow() {
	if (editing && window.event && window.event.target !== editing) return null;
	return editing;
}

// redrawNow redraws the current page, keeping its scroll position.
export function redrawNow() {
	redraw?.(true);
}

let note = null;

// flash shows a message at the top of the page for a while, across redraws:
// of a thing done, or with kind 'problems', of one that could not be.
export function flash(text, seconds = 90, kind = 'done') {
	note = { text, kind, until: Date.now() + seconds * 1000 };
}

// currentFlash is the note being shown, or null once its time is up.
export function currentFlash() {
	return note && Date.now() < note.until ? note.text : null;
}

// flashKind is the kind of the note being shown: done or problems.
export function flashKind() {
	return note?.kind || 'done';
}

// The fields someone has typed in or picked from, since only a person's
// input fires an input event (setRedraw watches for them), or a button that
// fills one in, which fires one too. A field counts while it still holds
// what they gave it: once cleared, as after a key is added, the page may
// redraw again. A field marked data-kept, such as a filter, the page keeps
// across a redraw itself, so it counts only while someone types in it.
const touched = new Set();
let lastInput = 0;

// FIELDS are the kinds of input a person types or picks in.
const FIELDS = 'textarea, select, input:not([type=button]):not([type=submit]):not([type=reset]):not([type=checkbox]):not([type=radio]):not([type=hidden])';

// typing says whether someone is in the middle of filling a field in: one
// has the focus, or holds what they typed or picked (Griff, 2026-10-06: a
// key half typed was lost to a redraw every few seconds).
function typing() {
	const a = document.activeElement;
	if (a?.matches?.(FIELDS) && (!a.matches('[data-kept]') || Date.now() - lastInput < 5000)) return true;
	for (const el of touched) {
		if (!el.isConnected) {
			touched.delete(el);
			continue;
		}
		if (el.tagName === 'SELECT') {
			const first = [...el.options].findIndex((o) => o.defaultSelected);
			if (el.selectedIndex !== Math.max(first, 0)) return true;
		} else if (el.value !== '' && el.value !== el.defaultValue) return true;
	}
	return false;
}

// typedSince says whether someone typed in or picked from a field since
// t (milliseconds), as a page was being read to be drawn again (0444).
export function typedSince(t) {
	return lastInput >= t;
}

// changed says whether a field holds other than it came with.
function changed(el) {
	if (el.tagName === 'SELECT') {
		// One with no option marked selected comes with its first.
		const first = [...el.options].findIndex((o) => o.defaultSelected);
		return el.selectedIndex !== Math.max(first, 0);
	}
	if (el.type === 'checkbox' || el.type === 'radio') return el.checked !== el.defaultChecked;
	return el.value !== el.defaultValue;
}

// changedFields says whether a field someone filled in, in a form open for
// editing (data-editing), holds other than it came with: work not saved
// yet (0443). A field the page keeps itself (data-kept), such as a filter,
// and one outside any form, such as Find's, is none; nor one skip says is
// not to be counted (0446).
export function changedFields(skip) {
	for (const el of touched) {
		if (!el.isConnected) {
			touched.delete(el);
			continue;
		}
		if (el.closest('[data-editing]') && changed(el) && !skip?.(el)) return true;
	}
	return false;
}

// isEditing says whether redrawing now would lose someone's work: a form or
// preview open for editing, or a field they are filling in.
export function isEditing() {
	return document.querySelector('[data-editing]') !== null || typing();
}

// A list (select) whose choices may be open, such as a filter, and since
// when: the page is not told that one is, only that it was pressed.
let listOpened = 0;
let list = null;
function opens(e) {
	if (e.type === 'keydown' && !['ArrowDown', 'ArrowUp', ' ', 'Enter'].includes(e.key)) {
		if (e.key === 'Escape' || e.key === 'Tab') listOpened = 0;
		return;
	}
	list = e.target?.closest?.('select') || null;
	listOpened = list ? Date.now() : 0;
}

// When the text marked on the page last changed, and how long marked text
// or a pressed list holds the page (0484): long enough to copy it or to
// pick from it, and not so long that a page left so grows old.
let marked = 0;
const READ_FOR = 120000;
const LIST_FOR = 30000;

// isReading says whether drawing the page again now would take away what
// someone is using on it: text they marked, to copy it; a menu that is
// open; or a list whose choices are. since, where given, asks only of what
// began after it: a page a person's own click draws again is not held by
// what they had marked before.
export function isReading(since = 0) {
	const sel = document.getSelection();
	const main = document.querySelector('main');
	if (sel && !sel.isCollapsed && marked >= since && Date.now() - marked < READ_FOR && main && sel.rangeCount && sel.getRangeAt(0).intersectsNode(main)) return true;
	if (!since && document.querySelector('.menu > .drop:not([hidden])')) return true;
	return listOpened > since && Date.now() - listOpened < LIST_FOR && !!list?.isConnected && document.activeElement === list;
}

// hurry redraws often for a while, to watch a change land.
export function hurry(seconds) {
	fastUntil = Date.now() + seconds * 1000;
}

// interval is how long to wait before the next redraw, given the page's own:
// a few seconds just after a change, whatever the page.
export function interval(page) {
	// Never slower than the page's own, where that is sooner still: a capture
	// that is about to begin is looked at every second (0148).
	if (Date.now() < fastUntil) return page ? Math.min(5, page) : 5;
	return page || 0;
}
