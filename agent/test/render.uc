// Renders one test case and prints the result as `uci export` text, for the
// manager's contract test (internal/rendercheck, 0040). With "clamp" after
// the case, it prints the MSS clamp's file made from it instead (0054); with
// "reach", the file of what each network's clients may reach (0370); with
// "portal", the file of its portals, and with "portal-in", the line the
// firewall lets their clients in by (0371); with "traffic", the file of
// how fast each network's clients go and what class they ride (0373).
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/render.uc agent/test/cases/sandbox.json

'use strict';

import * as fs from 'fs';
import { render, clamp, reach, traffic, portal, portal_in, PACKAGES, without_keys } from 'aeolus.render';
import { text } from 'aeolus.uciexport';

let path = ARGV[0];
let c = json(fs.readfile(path));
let dir = match(path, /^(.*)\/cases\//)?.[1] ?? '.';
let current = json(fs.readfile(dir + '/' + c.current));

// A leftover the renderer must remove.
for (let name in c.stale ?? [])
	current.wireless[name] = { '.anonymous': false, '.type': 'wifi-iface', '.name': name, '.index': 99, device: 'radio0', mode: 'ap', ssid: 'Gone' };

// Sections the AP has beyond the fixture, such as ones Aeolus made earlier.
for (let pkg in c.extra ?? {}) {
	current[pkg] ??= {};
	for (let name in c.extra[pkg])
		current[pkg][name] = c.extra[pkg][name];
}

let out = render(c.intent, current, c.facts);
for (let e in out.errors)
	warn('render: ' + e + '\n');
if (ARGV[1] == 'clamp')
	print(clamp(out.config.network, out.config.aeolus));
else if (ARGV[1] == 'reach')
	print(reach(out.config.wireless));
else if (ARGV[1] == 'traffic')
	print(traffic(out.config.wireless));
else if (ARGV[1] == 'portal')
	print(portal(out.config.aeolus));
else if (ARGV[1] == 'portal-in')
	print(portal_in(out.config.aeolus));
else
	print(join('\n', map(PACKAGES, p => text(p, p == 'wireless' ? without_keys(out.config[p]) : out.config[p]))));
