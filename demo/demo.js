// The canned demo (0438): the UI as the manager serves it, its calls to
// the API answered from what a real manager answered of a made-up Org,
// recorded by cmd/demo. A script of its own, not a module, so it runs
// before the UI's modules ask anything.
//
// A call is answered by the recording of its path whose query is most like
// its own: every parameter recorded matches, and of those the one with the
// most. Times in an answer are moved on by as long as it has been since
// the recording, so what was a minute old then is a minute old now. A
// change is answered plainly: this is a demo, and nothing is saved.
(function () {
	'use strict';
	const real = window.fetch.bind(window);
	const data = new URL('demo-data/', document.baseURI);
	const DAY = 86400000;
	const SAVED = 'This demo is read-only. Changes cannot be saved.';
	const ISO = /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/;
	let recording = null;
	// What was asked and not recorded, for whoever looks: a page of the UI
	// asking something new the recorder does not.
	const misses = [];
	window.aeolusDemo = { misses };

	function index() {
		recording ??= real(new URL('index.json', data)).then((r) => {
			if (!r.ok) throw new Error('the demo has no recording');
			return r.json();
		});
		return recording;
	}

	function reply(status, body) {
		return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
	}

	// pick is the file of the recording whose query is most like q.
	function pick(entries, q) {
		let best = null;
		let size = -1;
		for (const [want, file] of entries || []) {
			const keys = Object.keys(want);
			if (keys.length > size && keys.every((k) => q.get(k) === want[k])) {
				best = file;
				size = keys.length;
			}
		}
		return best;
	}

	// moved is an answer with its times moved on by shift milliseconds:
	// RFC 3339 times, and whole seconds or milliseconds since 1970, that
	// fall near when it was recorded.
	function moved(v, now, shift) {
		const lo = now - 60 * DAY;
		const hi = now + 45 * DAY;
		const walk = (x) => {
			if (typeof x === 'string') {
				if (!ISO.test(x)) return x;
				const t = Date.parse(x);
				return t >= lo && t <= hi ? new Date(t + shift).toISOString() : x;
			}
			if (typeof x === 'number' && Number.isInteger(x)) {
				if (x >= lo / 1000 && x <= hi / 1000) return x + Math.round(shift / 1000);
				if (x >= lo && x <= hi) return x + shift;
				return x;
			}
			if (Array.isArray(x)) return x.map(walk);
			if (x && typeof x === 'object') {
				const out = {};
				for (const k of Object.keys(x)) out[k] = walk(x[k]);
				return out;
			}
			return x;
		};
		return walk(v);
	}

	async function answer(url, method) {
		const rec = await index();
		if (method !== 'GET' && method !== 'HEAD') {
			// Signing in and out is let be, so the pages can be seen again.
			if (url.pathname === '/v1/session') return reply(200, {});
			return reply(403, { error: SAVED });
		}
		const path = decodeURIComponent(url.pathname);
		const file = pick(rec.routes[path], url.searchParams);
		if (!file) {
			misses.push(url.pathname + url.search);
			return reply(404, { error: 'This view is outside the sample recording.' });
		}
		const res = await real(new URL(file, data));
		if (!res.ok) {
			misses.push(url.pathname + url.search + ' (' + file + ')');
			return reply(404, { error: 'This view is outside the sample recording.' });
		}
		// Moved on by whole minutes, so times on the minute or the hour stay so.
		const shift = Math.round((Date.now() - rec.now) / 60000) * 60000;
		return reply(200, moved(await res.json(), rec.now, shift));
	}

	window.fetch = function (input, init) {
		const req = input instanceof Request ? input : null;
		const url = new URL(req ? req.url : String(input), location.href);
		if (url.origin !== location.origin || !(url.pathname.startsWith('/v1/') || url.pathname === '/healthz')) return real(input, init);
		const method = String(init?.method || req?.method || 'GET').toUpperCase();
		return answer(url, method);
	};

	// The badge that says so, on every page.
	function badge() {
		const b = document.createElement('div');
		b.className = 'demo-badge';
		b.textContent = 'Demo';
		if (window.self === window.top) {
			const back = document.createElement('a');
			back.href = '../tour.html';
			back.textContent = 'Read-only demo \u00b7 Guided tour';
			b.replaceChildren(back);
		}
		b.title = 'A fictional hotel. Changes stay off the network.';
		document.body.append(b);
	}
	if (document.body) badge();
	else document.addEventListener('DOMContentLoaded', badge);
}());
