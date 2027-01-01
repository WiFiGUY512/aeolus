// Prints what aeolus-mdns's library makes of what it is asked (0488), for a
// test to compare with mdns.out. The names and addresses are made up.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/mdns.uc

'use strict';

import * as mdns from 'aeolus.mdns';

function hexed(s) {
	let out = '';
	for (let i = 0; i < length(s ?? ''); i++)
		out += sprintf('%02x', ord(s, i));
	return s == null ? 'nothing' : out;
}

// ask is a message with questions, each [the name as the wire has it, kind,
// class].
function ask(id, flags, ...questions) {
	let m = chr(id >> 8, id & 255, flags >> 8, flags & 255, 0, length(questions), 0, 0, 0, 0, 0, 0);
	for (let q in questions)
		m += q[0] + chr(q[1] >> 8, q[1] & 255, q[2] >> 8, q[2] & 255);
	return m;
}

const NAME = 'ap-1.local', IP = '192.0.2.7';
let wire = chr(4) + 'AP-1' + chr(5) + 'local' + chr(0), other = chr(4) + 'ap-2' + chr(5) + 'local' + chr(0);

print('== the name a hostname makes\n');
for (let h in ['Arista1', 'ap-1.example.com', 'aeolus', 'Aeolus', 'a b', '', null, 'x\ny'])
	print(sprintf('%J', h), ': ', mdns.name_of(h) ?? 'none', '\n');

print('== who is on the network\n');
for (let t in [['192.0.2.9', 24], ['192.0.3.9', 24], ['192.0.3.9', 23], ['192.0.2.7', 32], ['192.0.2.8', 32], ['200.0.0.1', 1], ['nobody', 24], ['192.0.2.9', null]])
	print(t[0], '/', t[1], ': ', mdns.on_link(t[0], IP, t[1]), '\n');

function show(what, m, plain) {
	let q = mdns.asked(m, NAME, plain);
	print(what, ': ', q ? sprintf('%s%s%s', q.address ? 'address ' : '', q.other ? 'other ' : '', q.plain || q.direct ? 'straight back' : 'to all') : 'not asked', '\n');
	if (q)
		print('  ', hexed(mdns.answer(q, NAME, IP)), '\n');
}

print('== what is asked, and the answer\n');
show('its address', ask(0, 0, [wire, 1, 1]));
show('its address, straight back', ask(0, 0, [wire, 1, 0x8001]));
show('its IPv6 address', ask(0, 0, [wire, 28, 1]));
show('both at once, the second by a pointer', ask(0, 0, [wire, 1, 1], [chr(0xc0, 12), 28, 1]));
show('anything of it', ask(0, 0, [wire, 255, 1]));
show('after another name', ask(0, 0, [other, 1, 1], [wire, 1, 1]));
show('by a plain resolver', ask(0x1234, 0x0100, [wire, 1, 1]), true);
show('by a plain resolver, its IPv6 address', ask(0x1234, 0x0100, [wire, 28, 1]), true);

print('== what is not answered\n');
show('another name', ask(0, 0, [other, 1, 1]));
show('an answer', ask(0, 0x8400, [wire, 1, 1]));
show('another class', ask(0, 0, [wire, 1, 3]));
show('a name that points at itself', ask(0, 0, [chr(0xc0, 12), 1, 1]));
show('cut short', substr(ask(0, 0, [wire, 1, 1]), 0, 20));
show('no message', '');
show('more questions than there are', chr(0, 0, 0, 0, 255, 255, 0, 0, 0, 0, 0, 0) + wire);
