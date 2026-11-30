// The bytes of a frame: the helpers that build and read its fields, for the
// modules that make or read frames (the prober's probe.uc, the wire test's
// wiretest.uc, the journey's reading of hostapd's frames, and captures),
// and for those that read or write bytes of any other kind (hex for
// hostapd and wpa_supplicant, radiotap, pcapng, Bluetooth, btsnoop).
// Numbers are big-endian, as on the wire, but where a name ends in le:
// those are little-endian, as radiotap, pcapng and Bluetooth have them.
//
// ucode's numbers are 64 bits wide on every AP (looked at on a 32-bit ARM
// and a 64-bit one, 2026-11-21), so a 32-bit number read with shifts is
// never negative.
//
// Pure: no socket, no file, so the same code runs on the AP and in CI. It
// imports nothing, so nothing an AP lacks can keep it from loading.

'use strict';

// bytes is a list of numbers as a string of bytes.
function bytes(list) {
	return join('', map(list, b => chr(b)));
}

// u16 is a number as two bytes, high byte first.
function u16(n) {
	return chr((n >> 8) & 255) + chr(n & 255);
}

// get16 is the 16-bit number at a place in a string, high byte first.
function get16(s, at) {
	return ord(s, at) << 8 | ord(s, at + 1);
}

// u32 is a number as four bytes, high byte first.
function u32(n) {
	return u16((n >> 16) & 0xffff) + u16(n & 0xffff);
}

// get32 is the 32-bit number at a place in a string, high byte first.
function get32(s, at) {
	return get16(s, at) << 16 | get16(s, at + 2);
}

// get16le is the 16-bit number at a place in a string, low byte first.
function get16le(s, at) {
	return ord(s, at) | ord(s, at + 1) << 8;
}

// get32le is the 32-bit number at a place in a string, low byte first.
function get32le(s, at) {
	return get16le(s, at) | get16le(s, at + 2) << 16;
}

// u16le is a number as two bytes, low byte first.
function u16le(n) {
	return chr(n & 255, (n >> 8) & 255);
}

// u32le is a number as four bytes, low byte first.
function u32le(n) {
	return chr(n & 255, (n >> 8) & 255, (n >> 16) & 255, (n >> 24) & 255);
}

// hexstr is a string's bytes in hex, in lower case.
function hexstr(s) {
	let o = '';
	for (let i = 0; i < length(s); i++)
		o += sprintf('%02x', ord(s, i));
	return o;
}

// The hex digits, for unhex: each character is looked up here, and not
// matched by a pattern between ^ and $, which a newline in the string gets
// past.
const HEX = '0123456789abcdefABCDEF';

// unhex reads hex digits as bytes, or returns null: for what is no string,
// for an odd count of digits, and for anything that is no hex digit.
function unhex(h) {
	if (type(h) != 'string' || length(h) % 2)
		return null;
	for (let i = 0; i < length(h); i++)
		if (index(HEX, substr(h, i, 1)) < 0)
			return null;
	let o = '';
	for (let i = 0; i < length(h); i += 2)
		o += chr(hex(substr(h, i, 2)));
	return o;
}

// pad fills a frame out with zeros to 60 bytes, the least Ethernet carries.
function pad(f) {
	while (length(f) < 60)
		f += chr(0);
	return f;
}

// mac is a MAC address, written with colons, as its six bytes.
function mac(text) {
	return bytes(map(split(text, ':'), x => hex(x)));
}

// mac_text writes the six bytes at a place in a string as a MAC address.
function mac_text(s, at) {
	return join(':', map([0, 1, 2, 3, 4, 5], i => sprintf('%02x', ord(s, at + i))));
}

// ip4 is an IPv4 address, written with dots, as its four bytes.
function ip4(text) {
	return bytes(map(split(text, '.'), x => +x));
}

// ip4_text writes the four bytes at a place in a string as an IPv4 address.
function ip4_text(s, at) {
	return join('.', map([0, 1, 2, 3], i => ord(s, at + i)));
}

// checksum is the Internet checksum (RFC 1071).
function checksum(data) {
	let sum = 0;
	for (let i = 0; i < length(data); i += 2)
		sum += ord(data, i) << 8 | (i + 1 < length(data) ? ord(data, i + 1) : 0);
	while (sum >> 16)
		sum = (sum & 0xffff) + (sum >> 16);
	return ~sum & 0xffff;
}

export { bytes, u16, get16, u32, get32, get16le, get32le, u16le, u32le, hexstr, unhex, pad, mac, mac_text, ip4, ip4_text, checksum };
