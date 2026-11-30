// Having a Bluetooth controller scan (0156), the way it takes (0385).
//
// A controller scans by one of two sets of commands. The first, which
// hcitool's lescan sends, is all an older one has. One that has extended
// advertising (Bluetooth 5) has a second set, and once its host has used
// any of that set it refuses the first: Linux uses it wherever the
// controller has it, so on such an AP lescan is refused outright, as on an
// Arista C-460's (2026-11-15: "command disallowed"). There the scan is
// started by the second set's two commands, sent with hcitool, and what the
// controller hears comes as extended advertising reports (aeolus.esphome).
//
// Pure: what hcitool prints is given, and what to run is returned.

'use strict';

// The commands, of the LE group (0x08): to scan and to stop the first way,
// and the two of the second.
const SET_SCAN_ENABLE = 0x000c, SET_EXT_SCAN_PARAMS = 0x0041, SET_EXT_SCAN_ENABLE = 0x0042;
// A scan with no gap in it: each 10 ms, 10 ms listened, as lescan has it.
const INTERVAL = '10 00', WINDOW = '10 00';
// A scan that leaves the radio to others most of the time (0390): 30 ms
// listened of each 320, in units of 0.625 ms, as ESPHome's own proxies
// scan beside their Wi-Fi.
const SHARED_INTERVAL = '00 02', SHARED_WINDOW = '30 00';
// The feature a controller has the second set by: LE Extended Advertising.
const FEATURE_EXTENDED = 12;

// octet is a byte written as two hex digits, or null: by its characters,
// as a pattern anchored at a line's ends takes a second line with it on a
// newer ucode.
function octet(s) {
	if (type(s) != 'string' || length(s) != 2)
		return null;
	let v = 0;
	for (let i = 0; i < 2; i++) {
		let c = ord(s, i);
		let d = c >= 48 && c <= 57 ? c - 48 : c >= 65 && c <= 70 ? c - 55 : c >= 97 && c <= 102 ? c - 87 : -1;
		if (d < 0)
			return null;
		v = v * 16 + d;
	}
	return v;
}

// octets is a line of bytes as hcitool and hcidump write them, "01 0C 20",
// or null where anything else is on it.
function octets(line) {
	let out = [];
	for (let part in split(trim(line ?? ''), /[ \t]+/)) {
		let b = octet(part);
		if (b == null)
			return null;
		push(out, b);
	}
	return length(out) ? out : null;
}

// answer is what the controller answered a command hcitool sent, from what
// `hcitool cmd` printed: the bytes of its Command Complete, which are how
// many commands it takes, the command's two bytes, its status, and what it
// returns. null where it gave none, as where the controller is down.
function answer(text) {
	let lines = split(text ?? '', "\n");
	for (let i = 0; i < length(lines) - 1; i++)
		if (index(lines[i], '> HCI Event: 0x0e') == 0)
			return octets(lines[i + 1]);
	return null;
}

// extended says whether the controller scans the second way, from its
// answer to LE Read Local Supported Features (`hcitool cmd 0x08 0x0003`):
// true, false, or null where it did not answer, and is to be asked again.
function extended(text) {
	let b = answer(text);
	if (b == null || length(b) < 12 || b[1] != 0x03 || b[2] != 0x20)
		return null;
	if (b[3] != 0)
		return false;
	return (b[4 + (FEATURE_EXTENDED >> 3)] & (1 << (FEATURE_EXTENDED & 7))) != 0;
}

// told is what a command to the controller says of scanning, as hcidump
// writes it with its H4 byte first: to scan or to stop, the first way ("01
// 0C 20 02 ...") or the second ("01 42 20 06 ..."), and whether each device
// is to be told of once, which is not how this daemon scans. null for any
// other command.
function told(text) {
	let b = octets(split(text ?? '', "\n")[0]);
	if (b == null || length(b) < 6 || b[0] != 0x01 || b[2] != 0x20)
		return null;
	if (b[1] == SET_SCAN_ENABLE && b[3] == 2)
		return { scan: b[4] == 1, once: b[5] == 1 };
	if (b[1] == SET_EXT_SCAN_ENABLE && b[3] == 6)
		return { scan: b[4] == 1, once: b[5] != 0 };
	return null;
}

// shared says whether the controller hci is the Bluetooth of a radio that
// serves other networks too (0390), from the firmware's reply to `iot-radio
// status`: the Thread and Zigbee radio some APs carry is one chip, which
// gives the AP its Bluetooth controller as well. Where Thread or Zigbee is
// on there, a scan that never pauses leaves them no air: an Arista C-460's
// radio stopped sending twice in an evening under one (2026-11-15).
function shared(reply, hci) {
	return type(reply) == 'object' && reply.enabled === true && type(hci) == 'string' && reply.bluetooth?.hci === hci &&
		(reply.thread?.enabled === true || reply.zigbee?.enabled === true);
}

// stop is the hcitool command that tells the controller to stop scanning,
// the way it scans.
function stop(hci, ext) {
	return ext ? sprintf('hcitool -i %s cmd 0x08 0x%04x 00 00 00 00 00 00', hci, SET_EXT_SCAN_ENABLE)
		: sprintf('hcitool -i %s cmd 0x08 0x%04x 00 00', hci, SET_SCAN_ENABLE);
}

// script is the shell that has a controller scan the second way until it
// is stopped, as `hcitool lescan --duplicates` does the first: it writes
// its PID to pidfile, sets the scan (on the 1M PHY; listening only, or
// active, asking from the controller's random address as lescan's
// --privacy does), starts it with every advertisement reported, and waits.
// Interrupted, it tells the controller to stop, and ends with 0; killed
// outright, it tells it nothing. Where the controller refuses either
// command it ends with 1 at once, as lescan does. With low, on a radio
// that is shared (0390), it listens 30 ms of each 320 and leaves the rest
// to the radio's other networks.
function script(hci, active, pidfile, low) {
	let c = sprintf('c() { hcitool -i %s cmd 0x08 "$@" 2>/dev/null | awk \'END { exit !($4 == "00") }\'; }', hci);
	return join('\n', [
		sprintf("echo $$ > '%s'", pidfile),
		c,
		sprintf('c 0x%04x %s 00 01 %s %s %s || exit 1', SET_EXT_SCAN_PARAMS, active ? '01' : '00', active ? '01' : '00', low ? SHARED_INTERVAL : INTERVAL, low ? SHARED_WINDOW : WINDOW),
		sprintf('c 0x%04x 01 00 00 00 00 00 || exit 1', SET_EXT_SCAN_ENABLE),
		sprintf("trap 'kill $s 2>/dev/null; c 0x%04x 00 00 00 00 00 00; exit 0' INT TERM", SET_EXT_SCAN_ENABLE),
		'while :; do sleep 30 & s=$!; wait $s; done',
	]);
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { answer, extended, told, stop, script, shared };
