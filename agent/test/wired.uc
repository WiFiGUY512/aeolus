// The hosts on an AP's own Ethernet ports (0378): what is made of the
// bridges' forwarding entries, what is remembered past the bridge's own
// forgetting, what is reported, and what counts as news. TestAgentWired
// runs this with the real ucode and compares what it prints with wired.out.
// The entries are as rtnl gave them on a W-318 on 2026-11-14, their
// addresses made up, of those the public copy keeps as they are (0326):
// what is printed is in their order.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/wired.uc

'use strict';

import { HOLD, MOST, NEWS_MOST, port, take, hosts, key } from 'aeolus.wired';

// learned is an entry the bridge learned on a device, updated hundredths
// of a second ago.
let learned = (dev, mac, vlan, updated) => ({
	family: 7, dev, state: 2, flags: 0, type: 0, lladdr: mac, master: 'br-lan', vlan,
	cacheinfo: { confirmed: 0, used: updated, updated, refcnt: 0 },
});
// own is one of the bridge's own: a port's address, or a group's.
let own = (dev, mac) => ({ family: 7, dev, state: 128, flags: 2, type: 0, lladdr: mac });

let entries = [
	own('eth0', '02:00:00:00:00:01'),
	own('lan2', '02:00:00:00:00:02'),
	own('lan2', '33:33:00:00:00:01'),
	learned('uplink', '02:00:00:00:0a:10', 1, 120),          // the uplink is not looked at
	learned('lan2', '02:00:00:00:0A:20', 30, 4500),          // a camera, 45 s ago
	learned('lan2', '02:00:00:00:0a:21', 30, 100),
	learned('lan3', '02:00:00:00:0a:30', 1, 0),
	learned('lan3', '01:00:5e:00:00:fb', 1, 0),              // a group address, learned from no one
	learned('lan3', 'not a mac', 1, 0),
	{ family: 7, dev: 'lan3', state: 64, lladdr: '02:00:00:00:0a:31', master: 'br-lan', vlan: 1 },   // set by hand
	{ family: 7, dev: 'aeolus_p_lan4', state: 2, lladdr: '02:00:00:00:0a:40', master: 'aeolus_7_br' },   // a tunnel port's, its bridge without VLANs
	learned('phy0-ap0', '02:00:00:00:0a:50', 20, 10),        // a Wi-Fi client is not a wired host
	// What a switch learned itself, as a WAC104's did on 2026-11-14: no
	// bridge named, and no time. Beside the bridge's own entry of it, it is
	// one host.
	{ family: 7, dev: 'lan3', state: 2, flags: 2, type: 0, lladdr: '02:00:00:00:0a:32', vlan: 1 },
	{ family: 7, dev: 'lan3', state: 2, flags: 2, type: 0, lladdr: '02:00:00:00:0a:30', vlan: 1 },
];
// lan2 and lan3 are the bridge's, lan4 a tunnel port under an 802.1Q
// device; lan1's link is down, so it is not among them.
let devs = { lan2: 'lan2', lan3: 'lan3', aeolus_p_lan4: 'lan4' };

let seen = take({}, entries, devs, 1000);
printf('first look:\n');
for (let h in hosts(seen, 1000))
	printf('  %J\n', h);
printf('news: %s\n', key(seen));

// Five minutes on the bridge has forgotten the camera; it is remembered.
let later = filter(entries, e => e.lladdr != '02:00:00:00:0A:20');
seen = take(seen, later, devs, 1300);
printf('the camera quiet, 300 s on: %J\n', filter(hosts(seen, 1300), h => h.mac == '02:00:00:00:0a:20'));
printf('news is the same: %s\n', key(seen) == key(take({}, entries, devs, 1000)) ? 'yes' : 'no');

// It stays until HOLD after its last frame, and then is gone.
seen = take(seen, later, devs, 1000 - 45 + HOLD - 1);
printf('a second before HOLD: %J\n', filter(hosts(seen, 1000 - 45 + HOLD - 1), h => h.mac == '02:00:00:00:0a:20'));
seen = take(seen, later, devs, 1000 - 45 + HOLD);
printf('at HOLD: %J\n', filter(hosts(seen, 1000 - 45 + HOLD), h => h.mac == '02:00:00:00:0a:20'));
printf('news without it: %s\n', key(seen));

// A port whose link went down loses its hosts at once.
seen = take(take({}, entries, devs, 1000), entries, { lan3: 'lan3', aeolus_p_lan4: 'lan4' }, 1010);
printf('lan2 unplugged: %s\n', key(seen));

// A host that moved is where it was heard last, once.
seen = take(take({}, entries, devs, 1000), [learned('lan3', '02:00:00:00:0a:21', 30, 0)], devs, 1020);
printf('moved to lan3: %J\n', filter(hosts(seen, 1020), h => h.mac == '02:00:00:00:0a:21'));
// An older entry on another port does not take it back.
seen = take(seen, [learned('lan2', '02:00:00:00:0a:21', 30, 9000)], devs, 1030);
printf('an older entry elsewhere: %J\n', filter(hosts(seen, 1030), h => h.mac == '02:00:00:00:0a:21'));
// The same address on another VLAN is another host.
seen = take({}, [learned('lan2', '02:00:00:00:0a:20', 30, 0), learned('lan2', '02:00:00:00:0a:20', 40, 0)], devs, 1000);
printf('on two VLANs: %d hosts\n', length(hosts(seen, 1000)));

// A switch behind a port: MOST are listed, the latest heard first, and
// their coming and going is no news.
let many = [];
for (let i = 0; i < MOST + 10; i++)
	push(many, learned('lan2', sprintf('02:00:00:00:0b:%02x', i), 30, i * 100));
push(many, learned('lan3', '02:00:00:00:0a:30', 1, 0));
seen = take({}, many, devs, 5000);
let list = hosts(seen, 5000);
printf('behind a switch: %d listed of %d, first %s (%d s), last %s (%d s)\n', length(filter(list, h => h.port == 'lan2')), MOST + 10,
	list[0].mac, list[0].ago, list[MOST - 1].mac, list[MOST - 1].ago);
printf('news: %s\n', key(seen));
let fewer = take({}, slice(many, 5), devs, 5000);
printf('five fewer behind it is no news: %s\n', key(fewer) == key(seen) ? 'yes' : 'no');
let few = [];
for (let i = 0; i < NEWS_MOST; i++)
	push(few, learned('lan2', sprintf('02:00:00:00:0b:%02x', i), 30, 0));
printf('NEWS_MOST on a port are told: %s\n', index(key(take({}, few, devs, 5000)), 'many') < 0 ? 'yes' : 'no');

// Which of a bridge's devices is a port to look on: a plain Ethernet one
// and a switch's are; what Aeolus made, a tunnel and a Wi-Fi interface are
// not, as a WAC104's bridge held on 2026-11-14.
for (let d in [
	['lan2', 'DEVTYPE=dsa\nINTERFACE=lan2\nIFINDEX=5\n'],
	['eth1', 'INTERFACE=eth1\nIFINDEX=3\n'],
	['eth1', null],
	['bond0', 'DEVTYPE=bond\nINTERFACE=bond0\n'],
	['aeolus_b9003', 'DEVTYPE=vxlan\nINTERFACE=aeolus_b9003\nIFINDEX=31\n'],
	['aeolus_port_x', 'INTERFACE=aeolus_port_x\n'],
	['vx-own', 'INTERFACE=vx-own\nDEVTYPE=vxlan\n'],
	['gre4t-site', 'DEVTYPE=gretap\n'],
	['phy0-ap0', 'DEVTYPE=wlan\nINTERFACE=phy0-ap0\n'],
	['lan9', 'NOTDEVTYPE=vxlan\n'],
	[null, ''],
])
	printf('%s (%s): %s\n', d[0], trim(replace(d[1] ?? 'no uevent', /\n/g, ' ')), port(d[0], d[1]) ? 'a port' : 'not a port');

// Nothing to look at, and nothing said.
printf('no ports: %J, %J\n', hosts(take(seen, many, {}, 5000), 5000), key(take(seen, many, {}, 5000)));
printf('nothing learned: %J\n', hosts(take(null, null, devs, 1), 1));
