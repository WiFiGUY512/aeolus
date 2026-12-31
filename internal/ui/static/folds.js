// What a person opened stays open when the page is drawn again (0484). A
// refresh puts new elements in place of the old, and a new fold (details)
// is as its view draws it: shut, most of them. So the folds a person opened
// or shut are noted before the page is replaced, and the same ones are put
// back as they were after.

// How each fold came, as its view drew it: only one that is otherwise when
// the page is replaced was opened or shut by a person.
const came = new WeakMap();

// keysOf is every fold under root by a key that is the same in the page
// drawn again: data-fold where its view gives one; else its line without
// its numbers, which count on (offline for 5 minutes), within the fold it is
// in, and which of those alike it is.
function keysOf(root) {
	const out = new Map();
	const by = new Map();
	for (const d of root.querySelectorAll('details')) {
		const inside = by.get(d.parentElement?.closest('details')) || '';
		const line = d.dataset.fold || (d.querySelector(':scope > summary')?.textContent || '').replace(/\d+/g, '#').trim();
		let key = `${inside}/${line}`;
		for (let n = 2; out.has(key); n++) key = `${inside}/${line} ${n}`;
		out.set(key, d);
		by.set(d, key);
	}
	return out;
}

// foldsOf is the folds under root a person opened or shut, by key, and how
// each is now.
export function foldsOf(root) {
	const out = new Map();
	if (root) for (const [key, d] of keysOf(root)) if (came.has(d) && came.get(d) !== d.open) out.set(key, d.open);
	return out;
}

// putFolds notes how the folds under root came, and puts back those in was.
export function putFolds(root, was) {
	for (const [key, d] of keysOf(root)) {
		came.set(d, d.open);
		if (was.has(key)) d.open = was.get(key);
	}
}
