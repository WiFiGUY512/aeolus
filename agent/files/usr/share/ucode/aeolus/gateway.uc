// The AP as the internet gateway (0470): which of its internet connections
// carries the traffic. This is what decides, from what aeolus-gateway sees:
// it asks nothing and does nothing itself, so that every case can be tried
// without a network.
//
// A connection works while one of the addresses it is checked against
// answers over it, not only while it has a link: a dish with no sky has
// one. The traffic is on the best that works. It leaves one that stops at
// once, and goes back to a better one only once that has worked a while.

'use strict';

const EVERY = 5;       // seconds between checks of the connection in use, and of one in doubt
const SPARE = 30;      // and of the others
const MISSES = 3;      // checks in a row unanswered, and a connection is down
const SETTLE = 20;     // seconds a start waits for a better connection's link, address and first answer
const EAGER = 60;      // seconds after a start, or the order changed, that a better one is taken at once
const RETRY = 600;     // seconds before a connection let go of for its addresses is tried again
const MOVES = 10;      // moves remembered
const CHECK = ['1.1.1.1', '8.8.8.8', '9.9.9.9'];

const ENTRY = /^([a-z][a-z0-9-]{0,15}) (aeolus_wan_[a-z0-9_]{1,16}) ([a-z][a-z0-9._-]{0,14}) ([a-z][a-z0-9._-]{0,14})( modem)?$/;
const ADDRESS = /^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}$/;

// list is a value as a list: none for null, itself where it is one, else it alone.
function list(v) {
	return v == null ? [] : (type(v) == 'array' ? v : [v]);
}

// settings_of is the agent's section for a gateway as the renderer wrote it:
// the interface the network is on, the connections in the order they are
// used, how long a better one must have worked, and what they are checked
// against. Null where the AP is no gateway. What does not read as an entry
// is none, as each goes into a command.
function settings_of(s) {
	if (s?.['.type'] != 'gateway')
		return null;
	let out = { inside: s.inside, connections: [], check: filter(list(s.check), a => match(a, ADDRESS)), go_back: null };
	for (let e in list(s.connection)) {
		let m = index(e, "\n") < 0 ? match(e, ENTRY) : null;
		if (m)
			push(out.connections, m[5] ? { id: m[1], iface: m[2], port: m[3], dev: m[4], modem: true } : { id: m[1], iface: m[2], port: m[3], dev: m[4] });
	}
	if (length(out.check) < 2)
		out.check = CHECK;
	if (match(s.go_back ?? '', /^[0-9]{1,4}$/))
		out.go_back = +s.go_back * 60;
	else if (s.go_back != 'manual')
		out.go_back = 300;
	return length(out.connections) ? out : null;
}

// key says which connections there are, in their order, as one line.
function key(want) {
	return join(',', map(want?.connections ?? [], c => c.id + '=' + c.dev));
}

// number is an IPv4 address as a number, or null.
function number(a) {
	if (type(a) != 'string' || !match(a, ADDRESS))
		return null;
	let n = 0;
	for (let p in split(a, '.')) {
		if (+p > 255)
			return null;
		n = n * 256 + +p;
	}
	return n;
}

// overlaps says whether two subnets have an address in common.
function overlaps(a, a_bits, b, b_bits) {
	let x = number(a), y = number(b);
	if (x == null || y == null)
		return false;
	let bits = min(a_bits, b_bits);
	return (x >> (32 - bits)) == (y >> (32 - bits));
}

// fresh is what is remembered before anything was seen.
function fresh(now) {
	return { active: null, since: now, started: now, order: null, eager: now + EAGER, conns: {}, moves: [] };
}

// set gives a connection a state, and says since when it is in it.
function set(k, state, now) {
	if (k.state == state)
		return;
	k.state = state;
	k.since = now;
}

// unfit is why a connection cannot even be checked as it is seen, or null:
// no link, no address, or an address of the network's own, as when its
// cable goes back into the network, or the provider's box uses the same
// ones. inside is the AP's other networks, each { address, bits }.
function unfit(s, inside) {
	if (!s?.link)
		return 'no-link';
	if (!s.address)
		return 'no-address';
	for (let n in inside)
		if (overlaps(s.address, s.bits, n.address, n.bits))
			return 'overlap';
	return null;
}

// due is the connections to check now, of those that can be.
function due(st, want, seen, inside, now) {
	return filter(want.connections, c => !unfit(seen[c.id], inside) && now >= (st.conns[c.id]?.next ?? 0));
}

// PIN is what OpenWrt says of a SIM's PIN. It is not tried twice as it is:
// a few wrong ones lock the SIM.
const PIN = /^(MM_)?(PIN|PUK|CHECK_UNLOCK)/;

// blocked says whether a modem OpenWrt has given up on is to be tried again
// now. OpenWrt starts it no more, not even with its settings changed: a PIN
// put right, or a SIM put in, would do nothing. Changed settings are tried
// once the network has had time to take them up; the same ones after a
// while. After its PIN was refused, only another PIN is a change.
//
// OpenWrt forgets why once the settings change, and so it is kept here for
// as long as the modem is not started. What changed while it worked has
// been tried already.
function blocked(k, s, now) {
	let was = k.asked, is = s?.asked;
	if (!s?.blocked) {
		k.asked = is ?? was;
		delete k.again;
		delete k.changed;
		delete k.why;
		delete k.says;
		return false;
	}
	if (s.why) {
		k.why = s.why;
		k.says = s.says;
	}
	let pin = !!match(k.why ?? '', PIN);
	let changed = k.again != null && was != null && is != null && (was.pin != is.pin || (!pin && was.rest != is.rest));
	k.asked = is ?? was;
	if (changed || k.again == null) {
		k.changed = changed;
		k.again = now + (changed ? SETTLE : RETRY);
	}
	if (now < k.again || (!k.changed && pin))
		return false;
	delete k.changed;
	k.again = now + RETRY;
	return true;
}

// take takes in a look: seen is each connection as it is, by ID, { link,
// address, bits, router }, and of a modem why it has no connection (why, a word, and
// says, in words), whether
// OpenWrt has given up on it (blocked) and its settings (asked, { pin, rest }); answers, for each that was checked, whether
// anything answered; best, that a person said to use the best one now. It
// changes st, and returns what is to be done: 'release', to give up the
// address of one that overlaps the network, 'retry', to try such a one
// again, and 'move', to put the traffic on another.
function take(st, want, seen, inside, answers, now, best) {
	let acts = [], conns = {};
	let any_up = length(filter(want.connections, c => st.conns[c.id]?.state == 'up')) > 0;
	for (let c in want.connections) {
		let k = st.conns[c.id];
		if (!k || k.dev != c.dev)
			k = { state: 'checking', since: now, fails: 0, next: 0, dev: c.dev };
		conns[c.id] = k;
		let s = seen[c.id];
		// One let go of for its addresses has none, and is so still, until
		// it is tried again: after a while, or at once with its cable moved.
		// Letting go turns its port off, and a port turned on again has no
		// link for a few seconds: a cable is out only where one was in.
		if (k.held != null) {
			if (!s?.link)
				k.unplugged = !!k.linked;
			else if (now < k.held && !k.unplugged)
				k.linked = true;
			else {
				delete k.held;
				delete k.linked;
				delete k.unplugged;
				set(k, 'no-address', now);
				push(acts, { do: 'retry', id: c.id });
			}
			continue;
		}
		if (c.modem && blocked(k, s, now))
			push(acts, { do: 'retry', id: c.id });
		let bad = unfit(s, inside);
		if (bad) {
			set(k, bad, now);
			k.fails = 0;
			k.next = 0;
			delete k.good;
			if (bad == 'overlap') {
				k.address = `${s.address}/${s.bits}`;
				k.held = now + RETRY;
				k.linked = false;
				push(acts, { do: 'release', id: c.id });
			}
			continue;
		}
		delete k.address;
		if (k.state in ['no-link', 'no-address', 'overlap'])
			set(k, 'checking', now);
		if (answers[c.id] === true) {
			k.fails = 0;
			set(k, 'up', now);
			k.good ??= now;
			k.next = now + (c.id == st.active ? EVERY : SPARE);
		}
		else if (answers[c.id] === false) {
			k.fails++;
			delete k.good;
			if (k.fails >= MISSES)
				set(k, 'down', now);
			// One known to be down is looked at as often as a spare, but
			// for when nothing works: the first to come back is wanted.
			k.next = now + (k.state == 'down' && any_up ? SPARE : EVERY);
		}
	}
	st.conns = conns;

	let order = key(want);
	if (st.order != order) {
		// The first look has no order to have changed.
		if (st.order != null)
			st.eager = now + EAGER;
		st.order = order;
	}
	let first = null, waiting = false;
	for (let c in want.connections) {
		if (first == null && conns[c.id].state == 'up')
			first = c.id;
		if (first == null && conns[c.id].state in ['checking', 'no-link', 'no-address'])
			waiting = true;
	}
	let to = null, why = null, on = st.active != null ? conns[st.active] : null;
	if (!on) {
		// At a start, or with the one in use taken away: the best that
		// works, once those before it have had their chance.
		if (first != null && (!waiting || now - st.started >= SETTLE || st.active != null)) {
			to = first;
			why = st.active != null ? 'removed' : 'start';
		}
	}
	else if (on.state != 'up') {
		if (first != null) {
			to = first;
			why = on.state;
		}
	}
	else if (first != st.active) {
		if (best || now < st.eager) {
			to = first;
			why = 'asked';
		}
		else if (want.go_back != null)
			for (let c in want.connections) {
				if (c.id == st.active)
					break;
				let k = conns[c.id];
				if (k.state == 'up' && k.good != null && now - k.good >= want.go_back) {
					to = c.id;
					why = 'better';
					break;
				}
			}
	}
	if (to != null && to != st.active) {
		// The first choice after a start is no move: nothing was moved.
		if (st.active != null)
			st.moves = slice([{ at: now, from: st.active, to, why }, ...st.moves], 0, MOVES);
		push(acts, { do: 'move', id: to, from: st.active, why });
		st.active = to;
		st.since = now;
		conns[to].next = min(conns[to].next, now + EVERY);
	}
	return acts;
}

// online says whether the connection in use works.
function online(st) {
	return st.active != null && st.conns[st.active]?.state == 'up';
}

// state is what the agent reports, and what a daemon started again takes up
// from: times are how long ago.
function state(st, want, seen, now) {
	let ago = t => max(0, int(now - t));
	return {
		key: key(want),
		online: online(st),
		active: st.active,
		since: ago(st.since),
		connections: map(want.connections, c => {
			let k = st.conns[c.id] ?? {}, s = seen[c.id] ?? {};
			let o = { id: c.id, port: c.port, state: k.state ?? 'checking', ago: ago(k.since ?? now), link: s.link === true };
			let address = k.address ?? (s.address ? `${s.address}/${s.bits}` : null);
			if (address)
				o.address = address;
			if (s.router)
				o.router = s.router;
			// Why OpenWrt has no connection over it, in its own word.
			if (!s.address && (s.why ?? k.why))
				o.why = s.why ?? k.why;
			// What its protocol says of it, in words: what it does now, or why
			// it gave up; and in how many seconds it is tried again.
			if (!s.address && (s.says ?? k.says))
				o.says = s.says ?? k.says;
			if (!s.address && s.blocked && k.again != null && (k.changed || !match(k.why ?? '', PIN)))
				o.again = max(int(k.again - now), 0);
			if (k.good != null)
				o.good = ago(k.good);
			return o;
		}),
		moves: map(st.moves, m => ({ ago: ago(m.at), from: m.from, to: m.to, why: m.why })),
	};
}

// again is what a daemon started again remembers, from the state it wrote
// age seconds before: the connection in use stays in use, and how long each
// has worked still counts, so an update of the agent moves nothing.
function again(was, want, age, now) {
	let st = fresh(now);
	if (type(was) != 'object' || was.key != key(want) || type(was.connections) != 'array')
		return st;
	st.order = was.key;
	st.eager = 0;
	st.active = was.active;
	st.since = now - age - (was.since ?? 0);
	st.moves = map(list(was.moves), m => ({ at: now - age - m.ago, from: m.from, to: m.to, why: m.why }));
	for (let i, c in want.connections) {
		let o = was.connections[i];
		if (o?.id != c.id)
			return fresh(now);
		st.conns[c.id] = { state: o.state, since: now - age - o.ago, fails: 0, next: 0, dev: c.dev };
		// Its address was given up, and it is down until it is tried again: now.
		if (o.state == 'overlap') {
			st.conns[c.id].held = now;
			st.conns[c.id].address = o.address;
		}
		if (o.why)
			st.conns[c.id].why = o.why;
		if (o.why && o.says)
			st.conns[c.id].says = o.says;
		if (o.good != null)
			st.conns[c.id].good = now - age - o.good;
	}
	return st;
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { EVERY, SPARE, MISSES, SETTLE, EAGER, RETRY, CHECK, settings_of, key, overlaps, fresh, due, take, online, state, again };
