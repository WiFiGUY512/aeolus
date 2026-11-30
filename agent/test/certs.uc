// The manager's certificates an AP holds (0375): what a file of them holds,
// what the manager's word names, and what the file is to be through a
// renewal, a switch, a manager put back from a backup, and a word that is
// not as it should be. certs.out is what it must print.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/certs.uc

'use strict';

import { blocks, sum, held, said, wanted, lacking, bundle } from 'aeolus.certs';

// Three certificates made for this test, and what openssl says each one's
// SHA-256 is.
const A = `-----BEGIN CERTIFICATE-----
MIIBnTCCAUKgAwIBAgIUUcQPoEF3aYLa5IMurViyhavHBjMwCgYIKoZIzj0EAwIw
ETEPMA0GA1UEAwwGYWVvbHVzMB4XDTI2MTExNTAxMTU1MloXDTI4MTExNDAxMTU1
MlowETEPMA0GA1UEAwwGYWVvbHVzMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE
1sYmZCBkooSREiQQD/iafHIHXQDaxIF7JadwbOXCRQHRYkbEpQhz3qBb2cTr2kjR
YzYEvjdCl+IuX/TJKD7eBqN4MHYwHQYDVR0OBBYEFKlbmAVhmtOpAsXpWiJx+ur5
6OYaMB8GA1UdIwQYMBaAFKlbmAVhmtOpAsXpWiJx+ur56OYaMA8GA1UdEwEB/wQF
MAMBAf8wIwYDVR0RBBwwGoISYWVvbHVzLmV4YW1wbGUuY29thwTAAAIKMAoGCCqG
SM49BAMCA0kAMEYCIQCqsQnkLUuijE8TyqkcfmJoE3HzkeSG1oKrbKJKl6wy9AIh
ALtcLZT1UIPYm3WH1BN3FotYl4kAy4fXuS4zTS/wPBW6
-----END CERTIFICATE-----
`;
const B = `-----BEGIN CERTIFICATE-----
MIIBmzCCAUKgAwIBAgIUI2Uj/0RZt0zMh7h3jFqZewTQBDAwCgYIKoZIzj0EAwIw
ETEPMA0GA1UEAwwGYWVvbHVzMB4XDTI2MTExNTAxMTU1MloXDTI4MTExNDAxMTU1
MlowETEPMA0GA1UEAwwGYWVvbHVzMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE
Yv/gTtyjvaZRkgmNIelytjG4G5mx/MrqfkEdy+bgOLk0igmv/GhbWSsNIUYD7mdv
Gd4lxib6H86p/9mlXfksGaN4MHYwHQYDVR0OBBYEFKKiTdddOZm/DxTRkx1Z5Owx
+GHqMB8GA1UdIwQYMBaAFKKiTdddOZm/DxTRkx1Z5Owx+GHqMA8GA1UdEwEB/wQF
MAMBAf8wIwYDVR0RBBwwGoISYWVvbHVzLmV4YW1wbGUuY29thwTAAAIKMAoGCCqG
SM49BAMCA0cAMEQCIA+r/SGQfEiuUqueKrLe2O++/HAoVaFCsOJ8eGkBb6jEAiBZ
M2ozNbhF5BcGSMgmhzapvIzhJrqUZl1iq3QxVcFvzg==
-----END CERTIFICATE-----
`;
const C = `-----BEGIN CERTIFICATE-----
MIIBmzCCAUKgAwIBAgIUUvgeQA0QYYRyLqL7SbkXcz6Ey8YwCgYIKoZIzj0EAwIw
ETEPMA0GA1UEAwwGYWVvbHVzMB4XDTI2MTExNTAxMTU1MloXDTI4MTExNDAxMTU1
MlowETEPMA0GA1UEAwwGYWVvbHVzMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE
py1oDEtNN2LMoMD7rAB60VnxBAn2CKECOY649AfITgHOEIoiprVN1NWdjwF4dWOn
UqjFKdwiPmjvgNoY8hFFzaN4MHYwHQYDVR0OBBYEFNVh4E3VnjumRXrU6P8Rp9ay
lTu9MB8GA1UdIwQYMBaAFNVh4E3VnjumRXrU6P8Rp9aylTu9MA8GA1UdEwEB/wQF
MAMBAf8wIwYDVR0RBBwwGoISYWVvbHVzLmV4YW1wbGUuY29thwTAAAIKMAoGCCqG
SM49BAMCA0cAMEQCIE+BPcpuOClZa1TI6gtJPpaIqgsSKPyYEvaRIUFObIqEAiAS
ZgG20ZIgvSOmXqjwmo4INye5wWqW2ZT1OuYszALmSw==
-----END CERTIFICATE-----
`;
const SA = '8c4511e031f1d00736ff5431b95eef66990c733325f762718ab08955de2982cf';
const SB = 'c8128a6c6f993543cfd865a55c75ee7862fa66808eb1fbd9580740202d584fb9';
const SC = '86b607a2c446978e4c1c6630545e2cba2a578c00dac5735696d1cdc4bb36632d';
const NAME = {};
NAME[SA] = 'A';
NAME[SB] = 'B';
NAME[SC] = 'C';

let named = (sums) => length(sums) ? join(' ', map(sums, s => NAME[s] ?? '?')) : 'none';

print('-- a certificate by its SHA-256, as openssl has it\n');
print(`A ${sum(A) == SA}, B ${sum(B) == SB}, C ${sum(C) == SC}\n`);
print(`with Windows line ends: ${sum(replace(A, /\n/g, '\r\n')) == SA}\n`);
print(`two at once: ${sum(A + B)}, none: ${sum('')}, not one: ${sum('-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n')}\n`);

print('-- what a file holds\n');
print(`one: ${named(held(A).sums)}\n`);
print(`two, with words around them: ${named(held('# the manager\n' + B + '\nand\n' + A).sums)}\n`);
print(`one twice: ${named(held(A + A).sums)}\n`);
print(`cut short: ${named(held(substr(A, 0, 300)).sums)}, ${length(blocks(substr(A, 0, 300)))} blocks\n`);

print("-- the manager's word\n");
function word(h) {
	let w = said(h);
	return w ? `serves ${NAME[w.cur]}` + (w.next ? `, next ${NAME[w.next]}` : '') + (w.prev ? `, before ${NAME[w.prev]}` : '') : 'not read';
}
print(`${word('cur:' + SA)}\n`);
print(`${word('cur:' + SA + ',next:' + SB)}\n`);
print(`${word('cur:' + SB + ', prev:' + SA)}\n`);
print(`no header: ${word(null)}; empty: ${word('')}; no current: ${word('next:' + SB)}\n`);
print(`a role unknown: ${word('cur:' + SA + ',old:' + SB)}; a sum cut short: ${word('cur:' + substr(SA, 0, 60))}; in capitals: ${word('cur:' + uc(SA))}\n`);
print(`one role twice: ${word('cur:' + SA + ',cur:' + SB)}\n`);

// step is an AP's file through one poll: what it lacks, and what the file
// is once got hands it those.
function step(what, text, header, got) {
	let w = said(header), h = held(text);
	let need = w ? lacking(h.pems, w) : [];
	for (let s in need)
		if (got?.[s] && sum(got[s]) == s)
			h.pems[s] = blocks(got[s])[0];
	let out = w ? bundle(h.pems, w) : null;
	print(`${what}: lacks ${named(need)}; file ${out == null ? 'left as it is' : out == text ? 'unchanged' : 'now ' + named(held(out).sums)}\n`);
	return out ?? text;
}

print('-- through a renewal\n');
let all = {};
all[SA] = A;
all[SB] = B;
all[SC] = C;
let f = A;
f = step('nothing new', f, 'cur:' + SA, all);
f = step('the next is made', f, 'cur:' + SA + ',next:' + SB, all);
f = step('and held', f, 'cur:' + SA + ',next:' + SB, all);
f = step('the next is served', f, 'cur:' + SB + ',prev:' + SA, all);
f = step('the one before has ended', f, 'cur:' + SB, all);
print(`the file is B alone, as the manager made it: ${f == B}\n`);

print('-- a next one dropped, and another made\n');
f = step('a next', B, 'cur:' + SB + ',next:' + SC, all);
f = step('dropped', f, 'cur:' + SB, all);
f = step('another', f, 'cur:' + SB + ',next:' + SA, all);

print('-- a manager put back from a backup made before the switch\n');
f = step('after the switch', B + A, 'cur:' + SB + ',prev:' + SA, all);
f = step('the old one serves again, and renews', f, 'cur:' + SA + ',next:' + SC, all);

print('-- what is not as it should be changes nothing\n');
step('a word not read', A + B, 'cur:' + SA + ',junk', all);
step('the AP does not hold the one served', A, 'cur:' + SC + ',prev:' + SA, all);
step('the next cannot be fetched', A, 'cur:' + SA + ',next:' + SB, {});
let wrong = {};
wrong[SB] = C;
step('what is fetched is another', A, 'cur:' + SA + ',next:' + SB, wrong);
print(`wanted of no word: ${length(wanted(null))}\n`);
