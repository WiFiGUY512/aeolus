// An AP answers for its own name under .local (0488): what is asked of it,
// and what it says, as multicast DNS has it (RFC 6762). No I/O here:
// aeolus-mdns hears and sends, so this is tested anywhere.
//
// It is the least of a responder: one name, the AP's hostname, and its one
// IPv4 address. Asked for anything else of that name, as the IPv6 address a
// computer asks for beside it, it says there is none (NSEC), so that nobody
// waits for an answer that is not coming.

'use strict';

const A = 1, NSEC = 47, ANY = 255, IN = 1;
const TTL = 120;         // seconds an answer may be kept
const TTL_PLAIN = 10;    // and one sent to a plain resolver (6.7)
const QUESTIONS = 32;    // the most questions read of one message

// name_of is the name under .local a hostname makes: its first label, in
// lower case. None where that cannot be a name, and none for aeolus, which
// is the manager's (0151): APs that look for it believe who answers.
function name_of(hostname) {
	let label = lc(split(hostname ?? '', '.')[0] ?? '');
	if (!length(label) || length(label) > 63 || match(label, /[^a-z0-9-]/) || label == 'aeolus')
		return null;
	return label + '.local';
}

// number is an address as a number, or null.
function number(address) {
	let p = split(address ?? '', '.');
	if (length(p) != 4)
		return null;
	let n = 0;
	for (let o in p) {
		if (!match(o, /^[0-9]+$/) || int(o) > 255)
			return null;
		n = n * 256 + int(o);
	}
	return n;
}

// on_link says whether an asker is on the AP's own network there: no other
// is answered (11).
function on_link(from, address, bits) {
	let f = number(from), a = number(address);
	if (f == null || a == null || type(bits) != 'int' || bits < 1 || bits > 32)
		return false;
	let size = 1 << (32 - bits);
	return int(f / size) == int(a / size);
}

function u16(m, at) {
	return ord(m, at) * 256 + ord(m, at + 1);
}

function put16(n) {
	return chr((n >> 8) & 255, n & 255);
}

function put32(n) {
	return put16(n >> 16) + put16(n & 65535);
}

// name_at reads the name at a place in a message: the name, in lower case,
// and where what follows it begins. A name may end in a pointer back into
// the message; one that points in circles is given up on.
function name_at(m, at) {
	let labels = [], next = null, hops = 0;
	while (at < length(m)) {
		let n = ord(m, at);
		if (n == 0)
			return [lc(join('.', labels)), next ?? at + 1];
		if ((n & 0xc0) == 0xc0) {
			if (at + 1 >= length(m) || ++hops > 16)
				return null;
			next ??= at + 2;
			at = (n & 0x3f) * 256 + ord(m, at + 1);
			continue;
		}
		if (n > 63 || at + 1 + n > length(m))
			return null;
		push(labels, substr(m, at + 1, n));
		at += 1 + n;
	}
	return null;
}

// wire is a name as a message holds it.
function wire(name) {
	let out = '';
	for (let l in split(name, '.'))
		out += chr(length(l)) + l;
	return out + chr(0);
}

// asked is what a message asks of name, or null where it asks nothing of
// it: whether for its address, whether for anything else, and whether the
// answer is wanted straight back. plain is an asker that is no multicast
// resolver, as it asks from a port other than 5353: one question, answered
// to it alone, with its own ID and question sent back.
function asked(m, name, plain) {
	if (length(m) < 12 || (ord(m, 2) & 0xf8))
		return null;   // an answer, or no plain question
	let count = u16(m, 4), at = 12, out = null;
	if (count > QUESTIONS)
		return null;
	for (let i = 0; i < count; i++) {
		let n = name_at(m, at);
		if (!n || n[1] + 4 > length(m))
			return null;
		let kind = u16(m, n[1]), cls = u16(m, n[1] + 2);
		at = n[1] + 4;
		if (n[0] != name || !((cls & 0x7fff) in [IN, ANY]))
			continue;
		out ??= { id: u16(m, 0), plain: !!plain, direct: true, address: false, other: false, kind: kind };
		if (kind in [A, ANY])
			out.address = true;
		else
			out.other = true;
		if (!plain && !(cls & 0x8000))
			out.direct = false;
		if (plain)
			break;
	}
	return out;
}

// record is one record of name's.
function record(name, kind, cls, ttl, data) {
	return wire(name) + put16(kind) + put16(cls) + put32(ttl) + put16(length(data)) + data;
}

// answer is the message that answers what asked found: name's address, and
// that it has nothing but that.
function answer(q, name, address) {
	let n = number(address);
	if (!q || n == null)
		return null;
	let ip = put32(n);
	if (q.plain) {
		// As a plain DNS answer: no bit a plain resolver would not know, and
		// no record where it asked for one there is not.
		return put16(q.id) + put16(0x8400) + put16(1) + put16(q.address ? 1 : 0) + put16(0) + put16(0) +
			wire(name) + put16(q.kind) + put16(IN) +
			(q.address ? record(name, A, IN, TTL_PLAIN, ip) : '');
	}
	// The top bit of the class: this is all there is, so drop what is kept.
	let has = record(name, A, IN | 0x8000, TTL, ip);
	let only = record(name, NSEC, IN | 0x8000, TTL, wire(name) + chr(0, 1, 0x40));
	let first = (q.address ? 1 : 0) + (q.other ? 1 : 0);
	return put16(0) + put16(0x8400) + put16(0) + put16(first) + put16(0) + put16(2 - first) +
		(q.address ? has + only : only + has);
}

export { name_of, on_link, asked, answer };
