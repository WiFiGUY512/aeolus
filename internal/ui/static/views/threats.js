// Health (0284, 0439): a site's alerts; its threats (0160), what the APs
// here find that should not be here; and its APs' own tests (assurance,
// 0350), which were a tab of their own before 0439. Rogues is the rogue APs, the suspects
// and the known ones the APs hear now, as Networks heard lists them (0362:
// one list, and one meaning of each word), and the clients heard on them;
// Rogue DHCP is the networks on which more than one DHCP server answers.

import { h, link } from '../dom.js';
import { get } from '../api.js';
import { ago, when } from '../format.js';
import { tabBar, pick } from '../layout.js';
import { HOURS, KIND, kindChips, networksTable } from './airspace.js';
import { alertsTab } from './alerts.js';
import { assuranceTab } from './assurance.js';

// The parts' keys are those of the old Threats tab's, so its links land;
// tests are Assurance's.
const PARTS = [['alerts', 'Alerts'], ['wireless', 'Rogues'], ['network', 'Rogue DHCP'], ['tests', 'Tests']];

// healthTab draws the Health tab of the site at base (0284, 0439): what
// needs attention, its Alerts (0099); what should not be here, its Threats
// (0160); and how its APs' own tests go (0350), as the parts sub. edit is
// whether the tests' settings may be changed here.
export async function healthTab(ctx, base, id, page, sub, edit) {
	sub = pick(PARTS, sub);
	const [res, alerts] = await Promise.all([
		get(`/v1/threats?under=${encodeURIComponent(id)}&hours=${HOURS}`),
		get(`/v1/alerts?under=${encodeURIComponent(id)}`),
	]);
	const c = res.counts || {};
	const a = alerts.counts || {};
	const count = (n) => (n ? ` (${n})` : '');
	const bar = tabBar(`${base}/health`, [['alerts', `Alerts${count((a.critical || 0) + (a.warning || 0))}`],
		['wireless', `Rogues${count((c.rogue || 0) + (c.suspect || 0))}`], ['network', `Rogue DHCP${count(c.dhcp)}`], ['tests', 'Tests']], sub, true);
	if (sub === 'alerts') return [bar, await alertsTab(ctx, id, alerts)];
	if (sub === 'tests') return [bar, ...await assuranceTab(ctx, id, page, edit)];
	if (sub === 'network') return [bar, dhcpSection(ctx, res.dhcp || [])];
	const at = { node: id, nodeName: page.node.name, page };
	return [bar, roguesSection(ctx, at, base, res.rogues || [], c), clientsSection(ctx, res.clients || [])];
}

// roguesSection is the rogue APs heard: how many of each kind, and each
// one, as Networks heard draws it, with the way to the whole of that list.
function roguesSection(ctx, at, base, rogues, c) {
	const out = h('div', { class: 'edit flush' });
	return h('section', { class: 'panel' },
		h('h2', null, 'Rogue APs', h('span', { class: 'note' }, 'only APs with a scan radio check the wire · ', link(`${base}/radios/airspace`, 'every network heard'))),
		rogues.length > 0 && h('div', { class: 'sub' }, kindChips(c, ['rogue', 'suspect', 'known'])),
		out,
		!rogues.length
			? h('div', { class: 'sub' }, 'None heard: no AP here hears one of your SSIDs from an AP that is not yours, or a stranger’s AP on your wire.')
			: networksTable(ctx, at, rogues, out));
}

// clientsSection is the clients heard on a rogue or a suspect in the last week.
function clientsSection(ctx, clients) {
	return h('section', { class: 'panel' },
		h('h2', null, 'Rogue clients', h('span', { class: 'note' }, 'heard on a rogue or a suspect in the last week, the last first')),
		!clients.length
			? h('div', { class: 'sub' }, 'None heard. Only APs with a scan radio hear the clients of other APs.')
			: h('table', { class: 'list' },
				h('tr', null, ['Client', 'On', 'First heard', 'Last heard', 'Frames', 'Heard by'].map((x) => h('th', null, x))),
				clients.map((x) => {
					const [chip, label, means] = KIND[x.kind] || ['idle', 'gone', 'no AP hears it now'];
					return h('tr', null,
						h('td', null, h('div', { class: 'mono' }, x.mac),
							x.ours && h('div', { class: 'sub' }, `yours${x.host ? `: ${x.host}` : ''}`),
							(x.blocked || []).length > 0 && h('div', null, h('span', { class: 'chip bad' }, `blocked on ${x.blocked.join(', ')}`))),
						h('td', null, h('div', null, x.ssid || h('em', null, 'hidden'), ' ', h('span', { class: `chip ${chip}`, title: means }, label)), h('div', { class: 'sub mono' }, x.bssid)),
						h('td', null, when(x.first_at)),
						h('td', null, ago(x.last_at)),
						h('td', null, x.frames.toLocaleString()),
						h('td', null, x.heard_by.map((a) => h('div', null, a.name))));
				})));
}

// dhcpSection is the networks on which a DHCP server answered that is not
// one of their own.
function dhcpSection(ctx, nets) {
	return h('section', { class: 'panel' },
		h('h2', null, 'Rogue DHCP servers', h('span', { class: 'note' }, 'networks on which a DHCP server answered in the last hour that is not one of their own, or more than one where a network does not say its own, as the APs say')),
		!nets.length
			? h('div', { class: 'sub' }, 'None: on every network only its own DHCP server answers.')
			: nets.map((n) => {
				// Where the network says the servers it has (0160), the others.
				const listed = n.servers.some((s) => s.known);
				return [
				h('h3', null, n.ssid || n.network, n.ssid && h('span', { class: 'sub mono' }, ` ${n.network}`)),
				h('div', { class: 'sub' }, listed
					? 'A server that is not one the network says it has answers: a rogue, or one set up by mistake. If it is the network’s own, add it to the network’s DHCP servers.'
					: `${n.servers.length} servers answer. One is a rogue, or set up by mistake: the one you did not set up is it. If they are both the network’s own, as a failover pair, list them in the network’s DHCP servers.`),
				h('table', { class: 'list' },
					h('tr', null, ['Server', 'MAC', 'Answers', 'Last answered', 'Seen by'].map((x) => h('th', null, x))),
					n.servers.map((s) => h('tr', null,
						h('td', { class: 'mono' }, s.id, listed && ' ', listed && h('span', { class: `chip ${s.known ? 'ok' : 'bad'}` }, s.known ? 'its own' : 'not its own')),
						h('td', { class: 'mono' }, s.mac),
						h('td', null, s.answers.toLocaleString()),
						h('td', null, ago(s.seen)),
						h('td', null, s.aps.map((a) => h('div', null, link(`/aps/${encodeURIComponent(a.ap)}`, a.name))))))),
				];
			}));
}
