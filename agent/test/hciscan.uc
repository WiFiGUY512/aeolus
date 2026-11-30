// Tests how a Bluetooth controller is had to scan (0385): what its answer
// to hcitool says of the way it scans, what a command it is told says of
// scanning, and the shell that has one with extended advertising scan.
// TestAgentHCIScan runs this with the real ucode and compares what it
// prints with hciscan.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/hciscan.uc

'use strict';

import * as hciscan from 'aeolus.hciscan';

// What `hcitool cmd 0x08 0x0003` printed on three controllers: an Arista
// C-460's, which has extended advertising (2026-11-15); one that has not;
// and one that answers with an error.
let said = (bytes) => '< HCI Command: ogf 0x08, ocf 0x0003, plen 0\n> HCI Event: 0x0e plen 12\n  ' + bytes + ' \n';
printf('extended: %J; not: %J; an error: %J\n', hciscan.extended(said('01 03 20 00 2D D9 00 00 00 00 00 00')),
	hciscan.extended(said('01 03 20 00 2D 49 00 00 00 00 00 00')), hciscan.extended(said('01 03 20 01 00 00 00 00 00 00 00 00')));
// No answer: the controller down, nothing printed, another command's
// answer, one cut short, and one with a second line where a byte should be.
printf('no answer: %J %J %J %J %J %J\n', hciscan.extended('Invalid device: Network is down\n'), hciscan.extended(''), hciscan.extended(null),
	hciscan.extended(said('01 01 10 00 0D 00 00 0D FF 02 00 00')), hciscan.extended(said('01 03 20 00 2D')),
	hciscan.extended('> HCI Event: 0x0e plen 12\n  01 03 20 00 2D D9 00 00 00 00 00 zz\n'));
printf('an answer: %J; none: %J\n', hciscan.answer(said('01 42 20 0C')), hciscan.answer('< HCI Command: ogf 0x08, ocf 0x0042, plen 6\n'));

// What the controller is told, as hcidump writes it.
let tell = {
	'scan, every advertisement': '01 0C 20 02 01 00',
	'scan, each device once': '01 0C 20 02 01 01',
	'stop': '01 0C 20 02 00 00',
	'extended: scan, every advertisement': '01 42 20 06 01 00 00 00 00 00',
	'extended: scan, each device once': '01 42 20 06 01 01 00 00 00 00',
	'extended: scan, once a period': '01 42 20 06 01 02 00 00 00 00',
	'extended: stop': '01 42 20 06 00 00 00 00 00 00',
	'in small letters': '01 0c 20 02 01 00',
};
for (let k in sort(keys(tell)))
	printf('%s: %J\n', k, hciscan.told(tell[k]));
// Not of scanning: the scan's settings, an event, another group's command
// of the same number, one cut short, nothing, and one with a second line.
printf('not of scanning: %J %J %J %J %J %J %J\n', hciscan.told('01 41 20 08 00 00 01 00 10 00 10 00'), hciscan.told('04 0E 04 01 42 20 00'),
	hciscan.told('01 0C 04 02 01 00'), hciscan.told('01 0C 20 02 01'), hciscan.told(''), hciscan.told(null), hciscan.told("01 0C 20 02 zz 00"));
printf('the first line alone is read: %J\n', hciscan.told("01 42 20 06 01 00 00 00 00 00\n  more"));

// A radio the controller shares (0390), by what the AP's firmware says of
// its Thread and Zigbee radio: this controller is its Bluetooth, and
// Thread or Zigbee is on.
let radio = (more) => ({ chip: 'EFR32MG24', enabled: true, bluetooth: { hci: 'hci0' }, thread: { enabled: true }, zigbee: { enabled: true }, ...(more ?? {}) });
printf('shared: %J %J %J; not: %J %J %J %J %J %J\n', hciscan.shared(radio(), 'hci0'), hciscan.shared(radio({ zigbee: { enabled: false } }), 'hci0'),
	hciscan.shared(radio({ thread: { enabled: false } }), 'hci0'),
	hciscan.shared(radio({ thread: { enabled: false }, zigbee: { enabled: false } }), 'hci0'), hciscan.shared(radio(), 'hci1'), hciscan.shared(radio({ enabled: false }), 'hci0'),
	hciscan.shared(radio({ bluetooth: null }), 'hci0'), hciscan.shared(null, 'hci0'), hciscan.shared('ok', 'hci0'));

// What stops a scan left running, each way.
printf('stop: %s\nstop, extended: %s\n', hciscan.stop('hci0', false), hciscan.stop('hci0', true));

// The shell that has an extended controller scan: listening, and actively.
printf('== listening\n%s\n== actively\n%s\n', hciscan.script('hci0', false, '/var/run/aeolus/ble-scan.pid'), hciscan.script('hci1', true, '/tmp/x/ble-scan.pid'));
// On a radio it shares: 30 ms of each 320, listening and actively.
printf('== listening, on a shared radio\n%s\n== actively, on a shared radio\n%s\n', split(hciscan.script('hci0', false, '/tmp/p', true), "\n")[2], split(hciscan.script('hci0', true, '/tmp/p', true), "\n")[2]);
