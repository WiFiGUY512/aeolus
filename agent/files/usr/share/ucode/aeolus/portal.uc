// aeolus.portal: a network's guest portal (0371), as the agent's portal
// serves it. A client the network has not let on is sent here by the AP's
// own firewall, whatever web page it asked for: it reads what the site
// says, agrees, and is let on for as long as the network says. Who is let
// on is a set of MACs a network, which the firewall reads; the APs of a
// network come to the same set through the manager.
//
// A network whose portal takes vouchers (0372) lets a client on by a code
// a person made at the manager: the AP holds each voucher's hash, and
// checks what a guest types itself.
//
// It is the judgement and checking of it and nothing else: no files, no
// sockets, no clock. The requests it reads come from people who are not
// yet let on to anything: it reads little of them, and trusts none of it.

'use strict';

import { sha256 } from 'digest';

const HEAD_MOST = 8192;    // bytes of a request's head read at most
const BODY_MOST = 2048;    // and of its body: a form with a field or two
const WAIT = 5;            // seconds a request has to be all there
const AT_ONCE = 64;        // requests in hand at once, an AP: the next waits for one to end
const SESSIONS_MOST = 4096; // clients let on at once, a network
const TRIES = 6;           // codes a client may try in TRIES_OVER seconds, before it is asked to wait
const TRIES_OVER = 60;
const MAC = /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/;

// escape makes text safe in a page.
function escape(s) {
	s = replace('' + (s ?? ''), /&/g, '&amp;');
	s = replace(s, /</g, '&lt;');
	s = replace(s, />/g, '&gt;');
	return replace(s, /"/g, '&quot;');
}

// unescape is a form's field as it was typed.
function unescape(s) {
	s = replace(s ?? '', /\+/g, ' ');
	return replace(s, /%([0-9a-fA-F]{2})/g, (m, h) => chr(hex(h)));
}

// form is the fields of a form as a browser posts it.
function form(body) {
	let out = {};
	for (let kv in split(body ?? '', '&')) {
		let p = split(kv, '=', 2);
		if (length(p[0]) && length(p[0]) <= 64)
			out[unescape(p[0])] = substr(unescape(p[1] ?? ''), 0, 256);
	}
	return out;
}

// request reads an HTTP request as far as it has come. null while it is
// not all there and may yet be; false for what is no request, or is longer
// than a portal reads; else its method, its path without what follows a
// question mark, the host it was for, without a port, and its body.
function request(buf) {
	let end = index(buf, '\r\n\r\n');
	if (end < 0)
		return length(buf) > HEAD_MOST ? false : null;
	if (end > HEAD_MOST)
		return false;
	let lines = split(substr(buf, 0, end), '\r\n');
	// No count in the pattern past what every C library's takes: musl's
	// stops at 255, and what it cannot compile ends the program (the first
	// request of the first trial, 2026-11-14).
	let m = match(lines[0] ?? '', /^([A-Z]+) ([^ ]+) HTTP\/1\.[01]$/);
	if (!m || length(m[1]) > 8 || length(m[2]) > 2048)
		return false;
	let headers = {};
	for (let i = 1; i < length(lines); i++) {
		let h = match(lines[i], /^([A-Za-z0-9-]+):[ \t]*(.*)$/);
		if (h)
			headers[lc(h[1])] = h[2];
	}
	let want = headers['content-length'] != null ? +headers['content-length'] : 0;
	if (!(want >= 0) || want > BODY_MOST)
		return false;
	let body = substr(buf, end + 4);
	if (length(body) < want)
		return null;
	return {
		method: m[1], path: split(m[2], '?')[0],
		host: lc(replace(headers.host ?? '', /:[0-9]+$/, '')), body: substr(body, 0, want),
	};
}

// response is an HTTP answer: never kept by a browser, and the last on its
// connection.
function response(status, reason, headers, body) {
	body ??= '';
	let out = [`HTTP/1.1 ${status} ${reason}`, 'Connection: close', 'Cache-Control: no-store', `Content-Length: ${length(body)}`];
	for (let k in headers)
		push(out, `${k}: ${headers[k]}`);
	return join('\r\n', out) + '\r\n\r\n' + body;
}

// page is one page of the portal: plain, small, and readable in the sheet
// a phone shows a portal in, light or dark.
function page(p, inner) {
	let title = escape(length(p.title ?? '') ? p.title : 'Welcome');
	return '<!doctype html><html lang="en"><head><meta charset="utf-8">' +
		'<meta name="viewport" content="width=device-width, initial-scale=1">' +
		`<title>${title}</title>` +
		'<style>:root{color-scheme:light dark}body{font:16px/1.5 system-ui,sans-serif;margin:0;padding:24px;max-width:34rem;margin-inline:auto}' +
		'h1{font-size:1.4rem;margin:0 0 12px}p{margin:0 0 12px}button{font:inherit;padding:12px 20px;border-radius:8px;border:0;background:#1a6c8c;color:#fff;width:100%}' +
		'.sub{opacity:.7;font-size:.9rem}</style></head><body>' +
		`<h1>${title}</h1>${inner}</body></html>`;
}

// said is what the site says to its guests, a paragraph a line: its text
// comes with its line ends written as a backslash and an n, as the AP's
// config keeps it on one line.
function said(p) {
	return join('', map(filter(split(p.text ?? '', '\\n'), l => length(trim(l))), l => `<p>${escape(l)}</p>`));
}

// span is so many seconds as a person says them.
function span(s) {
	let said = (n, unit) => sprintf('%d %s%s', n, unit, n == 1 ? '' : 's');
	if (s >= 2 * 86400)
		return said(s / 86400, 'day');
	if (s >= 2 * 3600)
		return said(s / 3600, 'hour');
	return said(max(1, s / 60), 'minute');
}

// code is a voucher's code as it is compared: its letters and digits, the
// letters capital, whatever was typed between them.
function code(typed) {
	return replace(uc('' + (typed ?? '')), /[^A-Z0-9]/g, '');
}

// voucher_hash is what an AP holds of a voucher's code on a network, and
// makes of what a guest types: the manager makes the same.
function voucher_hash(network, typed) {
	return sha256('aeolus-voucher:' + network + ':' + code(typed));
}

// REFUSALS is what a guest is told of a code that does not let it on.
const REFUSALS = {
	unknown: 'That code is not known here. Check it, and try again.',
	expired: 'That code was not used in its time, and is no longer good.',
	over: 'That code\'s time has run out.',
	devices: 'That code is in use on as many devices as it allows.',
	wait: 'Too many tries. Wait a minute, and try again.',
};

// redeem says whether a code lets a client on now (0372): vouchers, the
// network's, as the manager sent them, each with its hash, its minutes, the
// devices it allows, until when it may be first used, when it was, and the
// MACs that used it; here, the clients this AP holds as let on, for those
// it let on by the voucher and the manager has not yet counted. It returns
// ok with the voucher's ID and when the client's time ends: a voucher's
// minutes run from its first use, for every device of it. Or why not.
function redeem(vouchers, network, typed, mac, now, here) {
	if (!length(code(typed)))
		return { why: 'unknown' };
	let hash = voucher_hash(network, typed);
	let v = filter(vouchers ?? [], x => x?.hash == hash)[0];
	if (!v)
		return { why: 'unknown' };
	if (!v.started && now >= v.expires)
		return { why: 'expired' };
	let end = (v.started || now) + 60 * v.minutes;
	if (now >= end)
		return { why: 'over' };
	let used = {};
	for (let m in v.used ?? [])
		used[m] = true;
	for (let x in here ?? [])
		if (x.voucher == v.id)
			used[x.mac] = true;
	if (!used[mac] && length(used) >= v.devices)
		return { why: 'devices' };
	return { ok: true, voucher: v.id, until: end };
}

// welcome is the page a client that is not let on is shown: what the site
// says, and a button to agree by; or, where the portal takes vouchers, a
// place to type a code, with why the last one typed did not do.
function welcome(p, why) {
	if (p.kind == 'voucher')
		return page(p, said(p) +
			(why ? `<p><strong>${escape(REFUSALS[why] ?? REFUSALS.unknown)}</strong></p>` : '') +
			'<form method="post" action="/accept"><p><input name="code" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="Your code" ' +
			'style="font:inherit;padding:12px;width:100%;box-sizing:border-box;border-radius:8px;border:1px solid #888"></p>' +
			'<button type="submit">Connect</button></form>');
	return page(p, said(p) +
		'<form method="post" action="/accept"><button type="submit">Accept and connect</button></form>' +
		`<p class="sub">You are connected for ${span(60 * (+p.session || 1440))} once you accept.</p>`);
}

// connected is the page of one that is.
function connected(p, left) {
	return page(p, `<p>You are connected.</p><p class="sub">For ${span(left)} more.</p>`);
}

// answer is what the portal says to one request (0371): reply, the bytes
// to send; and accept, true where the client is to be let on, with, where
// a voucher let it on (0372), the voucher and until when. p is the portal,
// as the AP's config has it; req what request() made of what came; client
// the one who asked: its MAC, where the AP knows it; left, the seconds it
// is let on for still, where it is; and for a portal that takes vouchers,
// the network's vouchers, the clients this AP holds as let on, the time,
// and whether the client has tried too many codes of late. wrong says a
// code was tried that did not do, for the count of those.
//
// Whatever a client asked of any other site, it is sent to the portal's
// own address: that is its own check for a portal, which then shows it one,
// or a page it wanted, which it gets once let on. Only that address has
// pages.
function answer(p, req, client) {
	if (req === false)
		return { reply: response(400, 'Bad Request', {}, '') };
	let home = `http://${p.known_as}/`;
	if (req.host != p.known_as)
		return { reply: response(302, 'Found', { Location: home }, '') };
	if (req.method == 'POST' && req.path == '/accept') {
		if (!match(client?.mac ?? '', MAC))
			return { reply: response(503, 'Service Unavailable', { 'Content-Type': 'text/plain' }, 'This access point does not know your device yet. Try again.\n') };
		if (p.kind == 'voucher') {
			let r = client.throttled ? { why: 'wait' }
				: redeem(client.vouchers, p.network, form(req.body).code, client.mac, client.now, client.here);
			if (!r.ok)
				return { wrong: r.why != 'wait', reply: response(200, 'OK', { 'Content-Type': 'text/html; charset=utf-8' }, welcome(p, r.why)) };
			return { accept: true, voucher: r.voucher, until: r.until, reply: response(303, 'See Other', { Location: home }, '') };
		}
		return { accept: true, reply: response(303, 'See Other', { Location: home }, '') };
	}
	if (req.method != 'GET' && req.method != 'HEAD')
		return { reply: response(405, 'Method Not Allowed', { Allow: 'GET, HEAD, POST' }, '') };
	if (req.path != '/')
		return { reply: response(302, 'Found', { Location: home }, '') };
	let body = client?.left > 0 ? connected(p, client.left) : welcome(p);
	let r = response(200, 'OK', { 'Content-Type': 'text/html; charset=utf-8' }, body);
	// A HEAD's answer is a GET's without its body.
	return { reply: req.method == 'HEAD' ? substr(r, 0, index(r, '\r\n\r\n') + 4) : r };
}

// session says whether x is one client let on, as the AP keeps it and as
// the manager sends it: its MAC and when that ends, in seconds of the
// clock.
function session(x) {
	return type(x) == 'object' && type(x.mac) == 'string' && match(x.mac, MAC) && type(x.until) == 'int' && x.until > 0;
}

// live is the sessions of a list that have not ended at now, the latest
// end of each MAC, at most SESSIONS_MOST, those that end last.
function live(list, now) {
	let by = {};
	for (let x in list ?? [])
		if (session(x) && x.until > now && !(by[x.mac]?.until >= x.until))
			by[x.mac] = x;
	let out = sort(values(by), (a, b) => b.until - a.until || (a.mac < b.mac ? -1 : 1));
	return slice(out, 0, SESSIONS_MOST);
}

// take is a network's sessions once the manager has said its own (0371):
// have, what the AP holds, each with here true where this AP let it on and
// told true where the manager has it; from, the manager's, every AP's
// together. What the manager says is taken; what this AP let on and the
// manager does not have yet is kept, to be told; what the manager had and
// has no longer, ended there by a person or by time, goes.
function take(have, from, now) {
	let theirs = {};
	for (let x in live(from, now))
		theirs[x.mac] = x;
	let out = [];
	for (let x in live(have, now)) {
		let t = theirs[x.mac];
		if (t) {
			let y = { mac: x.mac, until: t.until, at: x.at, here: !!x.here, told: true };
			if (t.voucher ?? x.voucher)
				y.voucher = t.voucher ?? x.voucher;
			push(out, y);
			delete theirs[x.mac];
		}
		else if (x.here && !x.told)
			push(out, x);
	}
	for (let mac in theirs) {
		let y = { mac: mac, until: theirs[mac].until, told: true };
		if (theirs[mac].voucher)
			y.voucher = theirs[mac].voucher;
		push(out, y);
	}
	return live(out, now);
}

// tried is a client's tries of codes that did not do, of late, with one
// more at now where again is true: the times of them, the old ones gone.
function tried(times, now, again) {
	let out = filter(times ?? [], t => now - t < TRIES_OVER);
	if (again)
		push(out, now);
	return out;
}

// untold is what this AP let on and has yet to tell the manager.
function untold(have, now) {
	return filter(live(have, now), x => x.here && !x.told);
}

// set_text is who is let on on a network, as nftables takes it: the set
// emptied and filled, so what it holds is what the AP does, each MAC until
// its time. marker is a MAC no client has, kept in the set for good: a set
// without it was emptied behind the portal's back, and is filled again.
function set_text(table, tag, list, now, marker) {
	let el = [marker];
	for (let x in live(list, now))
		push(el, `${x.mac} timeout ${x.until - now}s`);
	return `flush set bridge ${table} ok_${tag}\nadd element bridge ${table} ok_${tag} { ${join(', ', el)} }\n`;
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { WAIT, AT_ONCE, HEAD_MOST, SESSIONS_MOST, TRIES, request, form, response, answer, session, live, take, untold, set_text, span, code, voucher_hash, redeem, tried };
