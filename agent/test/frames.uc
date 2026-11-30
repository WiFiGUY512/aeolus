// The bytes the agent reads and writes (aeolus.frames): hex both ways, and
// numbers of 16 and 32 bits with either byte first. TestAgentFrames runs
// this with the real ucode and compares what it prints with frames.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/frames.uc
//
// Seven modules each had some of these in lines of their own until they
// were written once (consolidation S7, 2026-11-21). Each is kept below as
// it was, and held against the one that took its place, so that an AP's own
// ucode can say they are the same: run this on the AP.

'use strict';

import * as frames from 'aeolus.frames';

// Hex, both ways.
printf('hex "%s", of nothing "%s"\n', frames.hexstr(chr(0, 1, 127, 128, 255) + 'Az'), frames.hexstr(''));
printf('unhex %J, upper case %J, nothing %J\n', frames.hexstr(frames.unhex('00017f80ff')), frames.hexstr(frames.unhex('DEADBEEF')), frames.unhex(''));
printf('unhex an odd count %J, no digit %J, no string %J %J\n', frames.unhex('abc'), frames.unhex('abcg'), frames.unhex(null), frames.unhex(1234));
// A newline is no digit, wherever it is, and neither is a byte of nothing:
// a pattern between ^ and $ let each of these through, and made bytes of
// it. The pattern ends its line at a newline, and the string at such a byte.
printf('unhex with a newline: at the end %J, in the middle %J, alone %J, after what is no hex %J\n',
	frames.unhex("abc\n"), frames.unhex("ab\ncd\n"), frames.unhex("\n\n"), frames.unhex("zz\n\n"));
printf('unhex with a byte of nothing: %J %J\n', frames.unhex('ab' + chr(0) + 'b'), frames.unhex(chr(0) + 'z'));

// Numbers read: the top bit set is a large number, not one below nothing,
// and past the end of the string reads as nothing.
let top = chr(0xff, 0xfe, 0xfd, 0xfc);
printf('16 bits: high byte first %d, low byte first %d\n', frames.get16(top, 0), frames.get16le(top, 0));
printf('32 bits: high byte first %d, low byte first %d\n', frames.get32(top, 0), frames.get32le(top, 0));
printf('past the end: %d %d %d %d\n', frames.get16le(top, 4), frames.get32le(top, 2), frames.get32(top, 3), frames.get32le('', 0));

// Numbers written, low byte first.
printf('written: %s %s %s %s %s\n', frames.hexstr(frames.u16le(0x1234)), frames.hexstr(frames.u16le(0)), frames.hexstr(frames.u32le(0x1a2b3c4d)),
	frames.hexstr(frames.u32le(0xffffffff)), frames.hexstr(frames.u32le(1)));
printf('and read back: %d %d\n', frames.get16le(frames.u16le(0xfffe), 0), frames.get32le(frames.u32le(0xfffffffe), 0));

// Each as its module had it.
function capture_u32(s, at) {
	return ord(s, at) | (ord(s, at + 1) << 8) | (ord(s, at + 2) << 16) | (ord(s, at + 3) * 16777216);
}

function capture_u32be(s, at) {
	return ord(s, at) * 16777216 + ((ord(s, at + 1) << 16) | (ord(s, at + 2) << 8) | ord(s, at + 3));
}

function capture_le16(n) {
	return chr(n & 255, (n >> 8) & 255);
}

function capture_le32(n) {
	return chr(n & 255, (n >> 8) & 255, (n >> 16) & 255, (n >> 24) & 255);
}

function esphome_be32(s, at) {
	return (ord(s, at) << 24) | (ord(s, at + 1) << 16) | (ord(s, at + 2) << 8) | ord(s, at + 3);
}

function journey_get32(s, at) {
	return frames.get16(s, at) * 65536 + frames.get16(s, at + 2);
}

function rrm_le32(s, i) {
	return ord(s, i) | ord(s, i + 1) << 8 | ord(s, i + 2) << 16 | ord(s, i + 3) << 24;
}

function btad_le16(s, at) {
	return ord(s, at) | (ord(s, at + 1) << 8);
}

function old_hexstr(s) {
	let o = '';
	for (let i = 0; i < length(s); i++)
		o += sprintf('%02x', ord(s, i));
	return o;
}

function rrm_unhex(h) {
	if (type(h) != 'string' || length(h) % 2 || !match(h, /^[0-9a-fA-F]*$/))
		return null;
	let o = '';
	for (let i = 0; i < length(h); i += 2)
		o += chr(hex(substr(h, i, 2)));
	return o;
}

function radius_bin(h) {
	let out = '';
	for (let i = 0; i + 1 < length(h); i += 2)
		out += chr(hex(substr(h, i, 2)));
	return out;
}

// Bytes to read: the same every run, of every value, the ends among them.
let seed = 20261121;
function next() {
	seed = (seed * 1103515245 + 12345) & 0x7fffffff;
	return (seed >> 16) & 255;
}

let strings = ['', chr(0), chr(255), chr(0, 0, 0, 0), chr(255, 255, 255, 255), chr(128, 0, 0, 0), chr(0, 0, 0, 128), chr(127, 255, 255, 255)];
for (let n = 0; n < 200; n++) {
	let s = '';
	for (let i = n % 23; i > 0; i--)
		s += chr(next());
	push(strings, s);
}

// Read at every place in each, and at four past its end.
let reads = 0, differ = 0;
for (let s in strings) {
	for (let at = 0; at < length(s) + 4; at++) {
		let be = frames.get32(s, at), le = frames.get32le(s, at), le16 = frames.get16le(s, at);
		reads++;
		if (be != capture_u32be(s, at) || be != esphome_be32(s, at) || be != journey_get32(s, at) || be < 0)
			differ++;
		if (le != capture_u32(s, at) || le != rrm_le32(s, at) || le < 0)
			differ++;
		if (le16 != btad_le16(s, at))
			differ++;
	}
}
printf('read at %d places in %d strings: %d differ from what capture, esphome, journey, rrm and btad had\n', reads, length(strings), differ);

// Written: the ends, and numbers between.
let numbers = [0, 1, 255, 256, 65535, 65536, 0x7fffffff, 0x80000000, 0xfffffffe, 0xffffffff];
for (let n = 0; n < 200; n++)
	push(numbers, next() * 16777216 + next() * 65536 + next() * 256 + next());
differ = 0;
for (let n in numbers)
	if (frames.u16le(n & 0xffff) != capture_le16(n & 0xffff) || frames.u32le(n) != capture_le32(n) ||
	    frames.get32le(frames.u32le(n), 0) != n || frames.get16le(frames.u16le(n & 0xffff), 0) != (n & 0xffff))
		differ++;
printf('wrote %d numbers: %d differ from what capture had, or do not read back\n', length(numbers), differ);

// Hex: of every string above; and back, with what is no hex among it (an
// odd count, a letter past f, a space), but no newline and no byte of
// nothing, which is where the two part, as above.
differ = 0;
let hexes = 0;
for (let s in strings) {
	let h = frames.hexstr(s);
	if (h != old_hexstr(s) || frames.unhex(h) != s || rrm_unhex(h) != s || radius_bin(h) != s || frames.unhex(uc(h)) != s)
		differ++;
	for (let bad in [h + 'a', 'g' + h + 'a', h + ' ' + h + '0', h + 'G0']) {
		hexes++;
		if (frames.unhex(bad) != rrm_unhex(bad))
			differ++;
	}
}
printf('hex of %d strings and back, and %d that are not hex: %d differ from what clienttest, rrm and radius had\n', length(strings), hexes, differ);
