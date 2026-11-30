// Sign-in on the AP's own Ethernet ports (0383): what hostapd is told for a
// port, and what the daemon does with what it sees. TestAgentPortAuth runs
// this with the real ucode and compares what it prints with portauth.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/portauth.uc

'use strict';

import * as pa from 'aeolus.portauth';

print('== The daemon\'s section, as the renderer writes it\n');
printf('%J %J\n', pa.way_of('802.1x'), pa.way_of('mac'));
printf('%J\n', pa.port_of('lan2 8021x'));
printf('none: %J %J %J %J\n', pa.port_of('lan2'), pa.port_of('lan2 mac'), pa.port_of('LAN 2 8021x'), pa.port_of(null));
// What would start a line of hostapd's config is no entry, and no setting:
// said byte by byte, as ^ and $ are a line's on some builds of ucode.
printf('with a line in it: %J %J; plain: %J %J %J %J\n', pa.port_of("lan2 8021x\nlan3 8021x"), pa.port_of("lan2\nx 8021x"),
	pa.plain('made-up secret ~!'), pa.plain("a\nb"), pa.plain("tab\there"), pa.plain(7));
let section = { port: ['lan2 8021x', 'lan3 8021x', 'lan2 8021x', 'x y'], auth_server: '192.0.2.10', auth_port: '1812', auth_secret: 'made-up-secret', nas_id: 'ap one' };
let want = pa.settings_of(section);
printf('%J\n', want);
printf('one port, said alone, and the port unset: %J\n', pa.settings_of({ port: 'lan2 8021x', auth_server: '192.0.2.10', auth_secret: 's' }));
printf('no server; a secret that would start a line; a server with a space; a port there is none of: %J %J %J %J\n',
	pa.settings_of({ port: ['lan2 8021x'] }).radius, pa.settings_of({ ...section, auth_secret: "a\nb" }).radius,
	pa.settings_of({ ...section, auth_server: '192.0.2.10 x' }).radius, pa.settings_of({ ...section, auth_port: '70000' }).radius);
let many = [];
for (let i = 0; i < 40; i++)
	push(many, `lan${i} 8021x`);
printf('of forty ports, %d\n', length(pa.settings_of({ port: many }).ports));

print('\n== What hostapd is told for a port\n');
print(pa.conf('lan2', want.radius));
printf('with the server\'s name looked up, and no NAS identifier: %s\n', replace(pa.conf('lan2', { server: 'radius.example', port: 1812, secret: 's' }, '192.0.2.10'), /\n/g, ' | '));

// The daemon's looks. A port as it is seen: its link, whether hostapd has
// it, its clients, the config it is to have and the one in its file, and
// whether netifd has it open.
let text = pa.conf('lan2', want.radius);
let st = pa.fresh(), t = 0;
let one = pa.settings_of({ ...section, port: ['lan2 8021x'] });
function at(what, seen) {
	t += 5;
	let acts = pa.look(st, one, seen, t);
	printf('%3d  %s: %s\n', t, what, length(acts) ? join(', ', map(acts, a => `${a.do} ${a.port}`)) : 'nothing');
	return acts;
}
let said = () => printf('     %J\n', pa.state(st, one, t));
const A1 = '02:00:00:00:00:a1', A2 = '02:00:00:00:00:a2';

print('\n== A port with sign-in, a device that signs in, and its cable pulled\n');
at('hostapd has not the port', { lan2: { link: false, there: false, clients: null, text } });
said();
at('it has, and no cable', { lan2: { link: false, there: true, clients: {}, text, file: text } });
said();
at('a cable, and no one signed in', { lan2: { link: true, there: true, clients: {}, text, file: text } });
at('a device that has not signed in yet', { lan2: { link: true, there: true, clients: { [A1]: { authorized: false } }, text, file: text } });
said();
at('it signs in', { lan2: { link: true, there: true, clients: { [A1]: { authorized: true } }, text, file: text } });
said();
at('hostapd lets go of it, and the port stays open', { lan2: { link: true, there: true, clients: {}, text, file: text, open: true } });
at('hostapd says nothing, and it stays open', { lan2: { link: true, there: true, clients: null, text, file: text, open: true } });
at('netifd has forgotten, and is told again', { lan2: { link: true, there: true, clients: {}, text, file: text, open: false } });
said();
at('its cable is pulled', { lan2: { link: false, there: true, clients: {}, text, file: text } });
said();
at('and stays out', { lan2: { link: false, there: true, clients: {}, text, file: text } });
at('another device, plugged in, has not signed in', { lan2: { link: true, there: true, clients: { [A2]: { authorized: false } }, text, file: text } });
said();
at('and signs in', { lan2: { link: true, there: true, clients: { [A2]: { authorized: true } }, text, file: text } });

print('\n== The server changes, and the device that signed in stays in; hostapd will not take the port\n');
let other = pa.conf('lan2', { ...want.radius, server: '192.0.2.11' });
at('a new server: the port is given to hostapd again', { lan2: { link: true, there: true, clients: { [A2]: { authorized: true } }, text: other, file: text, open: true } });
pa.failed(st, 'lan2', 'hostapd did not take its config');
said();
at('tried again', { lan2: { link: true, there: false, clients: null, text: other, file: other, open: true } });
at('taken', { lan2: { link: true, there: true, clients: {}, text: other, file: other, open: true } });
said();
at('no server can be written', { lan2: { link: true, there: true, clients: {}, text: null, file: other, open: true } });
said();
one = pa.settings_of({ ...section, port: [] });
at('sign-in taken off the port', { lan2: { link: true, there: true, clients: {}, text: other, file: other } });
said();
at('and nothing after', {});

print('\n== The daemon starts again: a port hostapd has by the same config is left, and one netifd has open is one signed in\n');
st = pa.fresh();
one = pa.settings_of({ ...section, port: ['lan2 8021x', 'lan3 8021x'] });
let text3 = pa.conf('lan3', want.radius);
at('first look', { lan2: { link: true, there: true, clients: {}, text, file: text, open: true }, lan3: { link: true, there: true, clients: { [A1]: { authorized: true } }, text: text3, file: 'an older config\n', open: true } });
said();
at('second, hostapd saying who', { lan2: { link: true, there: true, clients: { [A2]: { authorized: true } }, text, file: text, open: true }, lan3: { link: true, there: true, clients: { [A1]: { authorized: true } }, text: text3, file: text3, open: true } });
said();

print('\n== What is no MAC is no one signed in\n');
st = pa.fresh();
one = pa.settings_of({ ...section, port: ['lan2 8021x'] });
at('first look', { lan2: { link: true, there: true, clients: { 'not a mac': { authorized: true } }, text, file: text } });
said();
