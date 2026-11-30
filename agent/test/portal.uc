// A network's guest portal as the agent's portal serves it (0371):
// TestAgentPortal runs this with the real ucode and compares what it prints
// with portal.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/portal.uc

'use strict';

import * as portal from 'aeolus.portal';

const NOW = 1794670000;
const P = { network: 'guest', tag: 'be5cd', known_as: '192.0.2.1', title: 'The <Farmhouse>', text: 'Be kind.\\nNo "torrents" & such.\\n\\n', session: '720' };
const A = '02:00:00:00:00:0a', B = '02:00:00:00:00:0b', C = '02:00:00:00:00:0c';

function head(reply) {
	return join(' | ', split(substr(reply, 0, index(reply, '\r\n\r\n')), '\r\n'));
}

print('== Requests, as far as they have come\n');
printf('  half a head, more may come: %J\n', portal.request('GET / HTTP/1.1\r\nHost: 192.0'));
printf('  a phone\'s own check for a portal: %J\n', portal.request('GET /generate_204 HTTP/1.1\r\nHost: connectivitycheck.gstatic.com\r\nUser-Agent: x\r\n\r\n'));
printf('  a host with its port, a path with a question: %J\n', portal.request('GET /a/b?c=d HTTP/1.0\r\nHOST: Example.COM:80\r\n\r\n'));
printf('  a form whose body has not all come: %J\n', portal.request('POST /accept HTTP/1.1\r\nHost: 192.0.2.1\r\nContent-Length: 9\r\n\r\nagree='));
printf('  and has: %J\n', portal.request('POST /accept HTTP/1.1\r\nHost: 192.0.2.1\r\nContent-Length: 9\r\n\r\nagree=yes&more'));
printf('  no request: %J; a body longer than a portal reads: %J; a length that is none: %J\n',
	portal.request('hello there\r\n\r\n'),
	portal.request('POST /accept HTTP/1.1\r\nContent-Length: 99999\r\n\r\n'),
	portal.request('POST /accept HTTP/1.1\r\nContent-Length: lots\r\n\r\n'));
let long = 'GET / HTTP/1.1\r\n';
while (length(long) <= portal.HEAD_MOST)
	long += 'X-Pad: ' + 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\r\n';
printf('  a head that never ends: %J\n', portal.request(long));
printf('  a form\'s fields: %J\n', portal.form('code=AB+12%2Fx&empty=&=nameless&agree'));

print('\n== What the portal says back\n');
let ask = (text, client) => portal.answer(P, portal.request(text), client);
let check = ask('GET /generate_204 HTTP/1.1\r\nHost: connectivitycheck.gstatic.com\r\n\r\n', { mac: A });
printf('  to a phone\'s check, or any page of any site: %s\n', head(check.reply));
let home = ask('GET / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n', { mac: A });
printf('  at its own address, to one not let on: %s\n', head(home.reply));
printf('    the page: %s\n', substr(home.reply, index(home.reply, '<body>')));
let yes = ask('POST /accept HTTP/1.1\r\nHost: 192.0.2.1\r\nContent-Length: 0\r\n\r\n', { mac: A });
printf('  to one that agrees: accept %J, %s\n', yes.accept, head(yes.reply));
let unknown = ask('POST /accept HTTP/1.1\r\nHost: 192.0.2.1\r\nContent-Length: 0\r\n\r\n', {});
printf('  to one that agrees whose MAC the AP does not know: accept %J, %s\n', unknown.accept ?? false, head(unknown.reply));
let on = ask('GET / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n', { mac: A, left: 7200 });
printf('  to one let on: %s\n    the page: %s\n', head(on.reply), substr(on.reply, index(on.reply, '<body>')));
let hd = ask('HEAD / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n', { mac: A });
printf('  to a HEAD: %s, and %d bytes after\n', head(hd.reply), length(hd.reply) - index(hd.reply, '\r\n\r\n') - 4);
printf('  to another page of its own: %s\n', head(ask('GET /favicon.ico HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n', { mac: A }).reply));
printf('  to a DELETE: %s\n', head(ask('DELETE / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n', { mac: A }).reply));
printf('  to what is no request: %s\n', head(portal.answer(P, false, {}).reply));
printf('  with no title and nothing to say: %s\n', substr(portal.answer({ known_as: '192.0.2.1' }, portal.request('GET / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n'), {}).reply, -200));
printf('  spans: %s, %s, %s, %s\n', portal.span(40), portal.span(5400), portal.span(7200), portal.span(3 * 86400));

print('\n== Who is let on\n');
let have = [
	{ mac: A, until: NOW + 3600, at: NOW - 60, here: true, told: false },
	{ mac: B, until: NOW + 600, told: true },
	{ mac: C, until: NOW - 5, at: NOW - 4000, here: true, told: true },
	{ mac: 'nonsense', until: NOW + 600 },
	{ mac: A, until: NOW + 60, here: true, told: false },
];
printf('  live now, the latest end of each: %J\n', portal.live(have, NOW));
printf('  what this AP has yet to tell the manager: %J\n', portal.untold(have, NOW));
let theirs = [{ mac: A, until: NOW + 3600 }, { mac: C, until: NOW + 900 }];
let after = portal.take(have, theirs, NOW);
printf('  once the manager said its own: %J\n', after);
printf('    A is told now; B, which the manager has no longer, went; C, let on at another AP, came\n');
printf('  and nothing left to tell: %J\n', portal.untold(after, NOW));
printf('  the manager saying no one, what this AP let on and has not told stays: %J\n', portal.take(have, [], NOW));
printf('  as nftables takes it:\n%s', portal.set_text('aeolus_portal', 'be5cd', after, NOW, '00:00:5e:00:53:ff'));
printf('  and with no one:\n%s', portal.set_text('aeolus_portal', 'be5cd', [], NOW, '00:00:5e:00:53:ff'));

print('\n== Vouchers (0372)\n');
const V = { ...P, kind: 'voucher', network: 'lobby' };
printf('  a code as it is compared: %J, %J, %J\n', portal.code('abcd-2345'), portal.code(' AB cd 23/45 '), portal.code(null));
printf('  its hash, as the manager makes it: %s\n', portal.voucher_hash('lobby', 'abcd-2345'));
let vs = [
	{ id: 'v000000000a', hash: portal.voucher_hash('lobby', 'ABCD2345'), minutes: 60, devices: 2, expires: NOW + 86400, used: [] },
	{ id: 'v000000000b', hash: portal.voucher_hash('lobby', 'BEGUN234'), minutes: 60, devices: 1, expires: NOW - 10, started: NOW - 1800, used: [B] },
	{ id: 'v000000000c', hash: portal.voucher_hash('lobby', 'STALE234'), minutes: 60, devices: 1, expires: NOW - 10, used: [] },
	{ id: 'v000000000d', hash: portal.voucher_hash('lobby', 'SPENT234'), minutes: 60, devices: 1, expires: NOW + 86400, started: NOW - 4000, used: [B] },
];
printf('  a code never used, typed with a dash and small: %J\n', portal.redeem(vs, 'lobby', 'abcd-2345', A, NOW, []));
printf('  one begun half an hour ago, by the device that began it: %J\n', portal.redeem(vs, 'lobby', 'BEGUN234', B, NOW, []));
printf('  the same, by another device, of the one it allows: %J\n', portal.redeem(vs, 'lobby', 'BEGUN234', A, NOW, []));
printf('  one never used in its time: %J; one whose minutes ran out: %J\n', portal.redeem(vs, 'lobby', 'STALE234', A, NOW, []), portal.redeem(vs, 'lobby', 'SPENT234', B, NOW, []));
printf('  no such code: %J; nothing typed: %J; another network\'s code: %J\n', portal.redeem(vs, 'lobby', 'NOSUCH22', A, NOW, []), portal.redeem(vs, 'lobby', ' - ', A, NOW, []), portal.redeem(vs, 'guest', 'ABCD2345', A, NOW, []));
let here = [{ mac: A, until: NOW + 3600, voucher: 'v000000000a' }, { mac: B, until: NOW + 3600, voucher: 'v000000000a' }];
printf('  a code for two devices, which two this AP let on and the manager has not counted yet, by a third: %J; by one of the two: %J\n',
	portal.redeem(vs, 'lobby', 'ABCD2345', C, NOW, here), portal.redeem(vs, 'lobby', 'ABCD2345', B, NOW, here));
let vask = (body, client) => portal.answer(V, portal.request(`POST /accept HTTP/1.1\r\nHost: 192.0.2.1\r\nContent-Length: ${length(body)}\r\n\r\n${body}`), { mac: A, now: NOW, vouchers: vs, here: [], ...client });
let vpage = portal.answer(V, portal.request('GET / HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n'), { mac: A });
printf('  the page of a portal that takes them: %s\n', substr(vpage.reply, index(vpage.reply, '<form')));
let good = vask('code=abcd-2345', {});
printf('  a good code: accept %J, voucher %J, for %s, %s\n', good.accept, good.voucher, portal.span(good.until - NOW), head(good.reply));
let bad = vask('code=nosuch22', {});
printf('  a code that is none: accept %J, wrong %J, %s\n    it is told: %s\n', bad.accept ?? false, bad.wrong, head(bad.reply), match(bad.reply, /<strong>([^<]*)<\/strong>/)?.[1]);
let slow = vask('code=abcd-2345', { throttled: true });
printf('  a good code after too many tries: accept %J, wrong %J; it is told: %s\n', slow.accept ?? false, slow.wrong, match(slow.reply, /<strong>([^<]*)<\/strong>/)?.[1]);
let times = [];
for (let i = 0; i < 4; i++)
	times = portal.tried(times, NOW + i, true);
printf('  four tries in four seconds: %d counted; a minute on: %d; six are too many: %J\n', length(times), length(portal.tried(times, NOW + 62)), portal.TRIES);
let vheld = portal.take([{ mac: A, until: NOW + 3600, at: NOW, here: true, told: false, voucher: 'v000000000a' }], [{ mac: A, until: NOW + 3000, voucher: 'v000000000a' }, { mac: C, until: NOW + 900, voucher: 'v000000000d' }], NOW);
printf('  the manager\'s word of a voucher\'s clients, its end of time taken: %J\n', vheld);
