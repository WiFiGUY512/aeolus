// A change on its way to the log (0042): previewed first, showing what it
// does, the APs that get a new config and any rule it would break; then
// Apply. Nothing is recorded until Apply, and the change is logged under
// the person's name and the time; it asks for no note (Griff, 2026-10-21:
// "get rid of the reason for a change").

import { h } from '../dom.js';
import { post } from '../api.js';
import { hurry, flash, redrawNow, changedFields } from '../refresh.js';
import { rule } from '../format.js';
import { settle, askLeave, applying } from '../leave.js';

// The "Checking…" each preview was asked in, by the preview (0446): the
// preview is shown only where it still is, so an answer that comes after
// the form was asked again, emptied or closed is let go, however late.
const askedIn = new WeakMap();

// ask previews op, showing progress and any error in box. It returns the
// preview, or null if there is none. A preview is of the draft as it was
// asked (0443): where box is asked again, emptied or filled with something
// else before the answer comes, as a draft changed, Undo or a second Save
// does, the answer is of a draft that is no longer there, and is let go,
// an error with it. form, where given, is what the draft is typed in: a
// change in it takes away the preview, asked or shown, so Apply is only
// ever of what the form says. again, where given, is told an error the
// manager answered, and may give another change to ask instead, as a new
// network's next ID where the first is taken; the caller keeps the one it
// gave last, for the preview is of it.
export async function ask(box, op, form, again) {
	const checking = h('div', { class: 'sub', 'data-editing': true }, 'Checking…');
	box.replaceChildren(checking);
	if (form) dropOnEdit(form, box);
	const live = () => checking.parentNode === box;
	for (;;) {
		try {
			const p = await post('/v1/preview', { op });
			if (!live()) return null;
			if (p && typeof p === 'object') askedIn.set(p, checking);
			return p;
		} catch (e) {
			if (!live()) return null;
			const next = again?.(e);
			if (next) {
				op = next;
				continue;
			}
			box.replaceChildren(h('div', { 'data-editing': true }, h('div', { class: 'error' }, e.message), cancelButton(box)));
			return null;
		}
	}
}

// The forms whose edits empty a preview box, each once (0443).
const watched = new WeakMap();

// dropOnEdit empties box, what it previews or the asking of it, when a
// field of form changes: one outside box, as the preview may have fields
// of its own.
function dropOnEdit(form, box) {
	const boxes = watched.get(form) || new Set();
	if (boxes.has(box)) return;
	boxes.add(box);
	watched.set(form, boxes);
	const drop = (e) => {
		if (box.contains(e.target) || !box.firstChild) return;
		box.replaceChildren();
	};
	form.addEventListener('input', drop);
	form.addEventListener('change', drop);
}

// resolvedAt is what a preview p says the fields of node in tree would
// resolve to once the change is made, by path; null for one nothing would
// set (0046). A batch's preview says it for each of its changes (0203).
export function resolvedAt(p, tree, node) {
	if (!Array.isArray(p?.resolved)) return p?.resolved || {};
	return Object.assign({}, ...p.resolved.filter((r) => r.tree === tree && r.node === node).map((r) => r.resolved || {}));
}

// ownerOf is what holds the draft a preview in box is of: the page's save,
// or the form the box is in, or else the box.
function ownerOf(box) {
	return box.closest('.pagesave') || box.parentElement?.closest('[data-editing]') || box;
}

// otherWork says whether the page holds changes not saved apart from own's
// (0446): the page's save, where own is a form of its own, or a field filled
// in elsewhere. A field of a part of the page's save is the save's own.
function otherWork(own) {
	const save = own.matches('.pagesave');
	if (!save && [...document.querySelectorAll('[data-unsaved]')].some((e) => !own.contains(e))) return true;
	return changedFields((el) => own.contains(el) || (save && el.matches('[data-part]')));
}

// told says what became of a change on the page shown now: across its next
// drawing, and on it now where it is drawn already, as when the person moved
// to another page while the change was being made.
function told(text, kind) {
	flash(text, 90, kind);
	const main = document.querySelector('main');
	if (main && !main.classList.contains('leaving')) main.prepend(h('div', { class: `banner ${kind}` }, text));
}

// holdStill keeps the page as it is while a change is being made (0446):
// nothing on it can be changed, so nothing is changed that the answer would
// draw over; Apply says it is saving. It returns what lets the page go again,
// for an error: the draft is as it was, to be applied again or changed.
function holdStill(main, apply) {
	const label = apply.textContent;
	apply.textContent = 'Saving…';
	if (main) {
		main.inert = true;
		main.setAttribute('aria-busy', 'true');
		main.classList.add('saving');
	}
	return () => {
		apply.textContent = label;
		if (!main) return;
		main.classList.remove('saving');
		main.removeAttribute('aria-busy');
		if (!main.classList.contains('leaving')) main.inert = false;
	};
}

// confirm fills box with the preview p of op: lines say what it does, and
// notes, shown when APs would apply it, say what applying means for them.
// done, where there is one, runs once the change is made, before the page
// is drawn again: for a change after which the page is another's. current,
// where given, says whether the form still says what was previewed; Apply
// asks it first (0446). A preview whose box was asked again, emptied or
// closed since it was asked is not shown: confirm answers false.
export function confirm(ctx, box, op, p, lines, notes, done, current) {
	const at = askedIn.get(p);
	if (at && at.parentNode !== box) return false;
	const name = (id) => ctx.name('locations', id);
	const problems = Object.entries(p.checks || {});
	// What it newly breaks at a folder, by the folder's own rules (0424):
	// a network no AP runs yet, such as a test network switched off, that
	// is left without what it needs.
	const rules = p.rules || [];
	const affected = p.reversioned || [];
	const apply = h('button', { type: 'button', class: 'button primary', disabled: problems.length > 0 || rules.length > 0 }, 'Apply');
	apply.addEventListener('click', async () => {
		if (apply.disabled) return;
		// The form changed since its review, as a choice changed while its
		// preview was asked: this preview is not of it (0446).
		if (current && !current()) {
			box.replaceChildren(h('div', { 'data-editing': true }, h('div', { class: 'error' }, 'The form changed since this was reviewed: review it again.'), cancelButton(box)));
			return;
		}
		// The page is drawn again once the change is made: other changes on
		// it not saved would go with it, so the person says first (0446).
		if (otherWork(ownerOf(box)) && !(await askLeave({
			title: 'Other changes not saved',
			text: 'Another part of this page has changes that are not saved. Applying this change draws the page again, and they go. Go back to save or undo them first; Apply anyway lets them go.',
			stay: 'Go back', go: 'Apply anyway', keep: true,
		}))) return;
		if (!box.contains(apply)) return;
		apply.disabled = true;
		const main = box.closest('main');
		const release = holdStill(main, apply);
		const endApplying = applying();
		// Whether the page that made the change is the one shown still.
		const here = () => box.isConnected && main?.isConnected && !main.classList.contains('leaving');
		try {
			const res = await post('/v1/changes', { op });
			endApplying();
			hurry(150);
			const who = affected.length === 1 ? name(affected[0]) : `The ${affected.length} APs`;
			const said = `Saved as change #${res.change.seq}. ${affected.length ? `${who} pick${affected.length === 1 ? 's' : ''} it up on the next poll, within about a minute.` : 'No AP\'s config changed.'}`;
			if (!here()) {
				release();
				told(said, 'done');
				return;
			}
			box.replaceChildren();
			flash(said);
			done?.();
			// What was drafted is saved now: the page is drawn again to show
			// it, held still until it is, so nothing is changed on it that the
			// drawing would lose; let go in the end if it is not drawn again.
			settle();
			redrawNow();
			setTimeout(() => { if (main.isConnected) release(); }, 20000);
		} catch (e) {
			endApplying();
			release();
			if (!here()) {
				told(`The change was not saved: ${e.message}`, 'problems');
				return;
			}
			apply.disabled = false;
			box.querySelector('.error')?.remove();
			box.append(h('div', { class: 'error' }, e.message));
			apply.focus();
		}
	});
	box.replaceChildren(h('div', { class: 'preview', 'data-editing': true },
		lines,
		h('div', { class: 'sub' }, affected.length
			? `New config version for ${affected.length <= 5 ? affected.map(name).join(', ') : `${affected.length} APs`}.`
			: 'No AP gets a new config: what each one runs stays the same.'),
		rules.length > 0 && h('div', { class: 'banner problems' },
			h('strong', null, 'This would break what these sites or profiles need, so it cannot be saved as it is:'),
			h('ul', null, rules.flatMap((r) => r.problems.map((x) => h('li', null, `${ctx.name(r.tree, r.node)}: ${rule(x)}`))))),
		problems.length > 0 && h('div', { class: 'banner problems' },
			h('strong', null, 'Aeolus would hold these configs, so the APs would not apply them:'),
			h('ul', null, problems.flatMap(([id, list]) => list.map((x) => h('li', null, `${name(id)}: ${rule(x)}`))))),
		problems.length === 0 && rules.length === 0 && affected.length > 0 && notes,
		h('div', { class: 'actions' }, apply, cancelButton(box))));
	apply.focus();
	return true;
}

// cancelButton is a Cancel that empties the box it is in.
export function cancelButton(box) {
	return h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel');
}
