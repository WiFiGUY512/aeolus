// DHCP on Networks (0454). The Org summary covers every reporting AP
// before paging. A site or AP already has its own complete set of reads.
import { h, icon, link } from '../dom.js';
import { get } from '../api.js';
import { ago, plural, dhcpChip, competingServers } from '../format.js';

const PAGE = 60;
const AP_PAGE = 12;
const key = (id, name) => JSON.stringify([id, name]);
const severity = (n) => n.silent || n.conflicts ? 0 : n.unanswered ? 1 : 2;
const failures = (d) => ({
	silent: d.unanswered > 0 && !d.answered ? 1 : 0,
	conflicts: competingServers(d).length ? 1 : 0,
});

function observations(reports) {
	const groups = new Map();
	let missing = 0;
	for (const { ap, cfg } of reports) {
		const state = cfg?.condition?.state;
		if (!state?.report || cfg.condition.stale) {
			missing++;
			continue;
		}
		for (const [id, d] of Object.entries(state.report.dhcp || {})) {
			const ssid = cfg.document?.network?.[id]?.ssid || '';
			const k = key(id, ssid);
			if (!groups.has(k)) groups.set(k, { network: id, ssid, rows: [] });
			groups.get(k).rows.push({ ...d, id: ap.id, name: ap.name, at: state.at, ...failures(d) });
		}
	}
	return { groups, missing };
}

function total({ network, ssid, rows }) {
	const sum = (field) => rows.reduce((s, r) => s + (r[field] || 0), 0);
	const servers = new Set(rows.flatMap((d) => (d.servers || []).map((s) => s.id)));
	return { network, ssid, aps: rows.length, servers: [...servers].sort(),
		answered: sum('answered'), unanswered: sum('unanswered'), silent: sum('silent'), conflicts: sum('conflicts') };
}

function status(n, partial) {
	const chip = (style, text) => h('span', { class: 'chip ' + style }, text);
	const issues = [];
	if (n.silent) issues.push(chip('bad', `No replies on ${plural(n.silent, 'AP')}`));
	else if (n.unanswered) issues.push(chip('warn', 'Some unanswered'));
	if (n.conflicts) issues.push(chip('bad', `Competing replies on ${plural(n.conflicts, 'AP')}`));
	if (issues.length) return issues;
	if (!n.answered) return chip('idle', 'No requests');
	return partial ? chip('idle', 'Replies seen') : chip('ok', 'Healthy');
}

function apRow(d) {
	const dup = new Set(competingServers(d));
	const count = (n, style) => n ? h('span', { class: 'chip ' + style }, String(n)) : '0';
	const servers = (d.servers || []).map((s) => h('div', null,
		h('span', { class: 'mono', title: `${plural(s.answers, 'answer')} · last ${s.ago}s before report` }, s.id),
		dup.has(s.id) && h('span', { class: 'chip bad' }, 'Competing reply'),
		h('div', { class: 'sub mono' }, s.mac)));
	const without = (d.without || []).map((c) => h('div', { class: 'dhcp-client' },
		dhcpChip(c.address ? 'static' : 'none', c.address), h('span', { class: 'mono' }, c.mac)));
	return h('tr', null,
		h('th', { scope: 'row' }, link(`/aps/${encodeURIComponent(d.id)}`, d.name), h('div', { class: 'sub' }, ago(d.at))),
		h('td', null, servers.length ? servers : '—', [...dup].filter((id) => !d.servers?.some((s) => s.id === id))
			.map((id) => h('div', { class: 'chip bad' }, `Competing reply ${id}`))),
		h('td', null, h('span', { class: 'dhcp-small' }, 'Answered '), String(d.answered || 0)),
		h('td', null, h('span', { class: 'dhcp-small' }, 'Unanswered '), count(d.unanswered, d.answered ? 'warn' : 'bad'),
			(d.unanswered_clients || []).map((m) => h('div', { class: 'sub mono' }, m))),
		h('td', { class: without.length ? 'dhcp-without' : 'dhcp-empty' }, without.length ? [h('span', { class: 'dhcp-small' }, 'No DHCP Request'), without] : '—'));
}

// Keep the open card and any unsaved form independent of the diagnostics
// pager. Only a network split across Org pages needs a separate read.
function details(node, n, rows, box) {
	const local = rows.length === n.aps;
	if (local) rows.sort((a, b) => severity(a) - severity(b) || a.name.localeCompare(b.name));
	const button = (label, offset, disabled) => h('button', { type: 'button', class: 'button small', disabled, onclick: () => load(offset) }, label);
	async function load(offset) {
		let page;
		if (local) {
			page = { rows: rows.slice(offset, offset + AP_PAGE), offset, total: rows.length, next: offset + AP_PAGE < rows.length ? offset + AP_PAGE : 0 };
		} else {
			box.replaceChildren(h('p', { class: 'sub pad', role: 'status' }, 'Reading AP reports…'));
			const params = new URLSearchParams({ of: 'networks', node, dhcpNetwork: n.network, dhcpSSID: n.ssid, cursor: offset, limit: AP_PAGE });
			page = await get(`/v1/summary?${params}`).catch(() => null);
		}
		if (!page?.rows || page.warning || !page.total) {
			box.replaceChildren(h('div', { class: 'banner warn', role: 'alert' },
				page?.warning || (page?.total === 0 ? 'No current AP reports for this network.' : 'AP details could not be read.'), ' ', button('Retry', offset)));
			return;
		}
		const { total, next } = page;
		const heading = ['AP · Reported', 'DHCP server', 'Answered', 'Unanswered', 'No DHCP Request'];
		const pager = total > AP_PAGE ? h('div', { class: 'filters' }, h('span', { role: 'status' }, `${page.offset + 1}–${page.offset + page.rows.length} of ${total} APs`),
			button('Previous', Math.max(0, page.offset - AP_PAGE), !page.offset), button('Next', next, !next)) : '';
		box.replaceChildren(pager, h('div', { class: 'widetable' },
			h('table', { class: 'dhcp-aps', 'aria-label': `DHCP on ${n.ssid || n.network}` },
				h('thead', null, h('tr', null, heading.map((text) => h('th', { scope: 'col' }, text)))),
				h('tbody', null, page.rows.map(apRow)))),
			page.rows.some((d) => d.without?.length) ? h('p', { class: 'sub pad' },
				'The AP saw no DHCP request for 60 seconds after the client joined. Static IP may include a retained lease. Unknown IP means no IPv4 address was observed on this connection.') : '');
	}
	load(0);
}

export function dhcpStatus(node, reports, summary) {
	if (summary?.error) return null;
	const { groups, missing } = observations(reports);
	const gap = summary ? summary.coverage.unheard + summary.coverage.failed : missing;
	const nets = summary ? summary.dhcp || [] : [...groups.values()].map(total);
	if (!nets.length) return null;
	nets.sort((a, b) => severity(a) - severity(b) || (a.ssid || a.network).localeCompare(b.ssid || b.network) || a.network.localeCompare(b.network));
	const names = new Map();
	for (const n of nets) names.set(n.ssid, (names.get(n.ssid) || 0) + 1);
	const row = (n) => {
		const box = h('div', { class: 'dhcp-detail' });
		const metric = (label, text) => h('span', null, h('span', { class: 'dhcp-small' }, label + ' '), text);
		const name = n.ssid || n.network;
		const label = h('summary', { class: 'dhcp-grid', title: `Show or hide AP details for ${name}` },
			h('span', { class: 'dhcp-name' }, icon('chevron'), h('span', null, name,
				h('span', { class: 'sub' }, names.get(n.ssid) > 1 && n.ssid ? n.network + ' · ' : '', plural(n.aps, 'AP')))),
			metric('Server', n.servers.join(', ') || '—'),
			metric('Answered', String(n.answered)), metric('Unanswered', String(n.unanswered)),
			h('span', { class: 'dhcp-status' }, status(n, gap)));
		return h('details', { ontoggle: (e) => {
			if (e.target.open && !box.hasChildNodes()) details(node, n, groups.get(key(n.network, n.ssid))?.rows || [], box);
		} }, label, box);
	};
	const head = ['Network', 'DHCP server', 'Answered', 'Unanswered', 'Status'];
	const list = h('div', null);
	let offset = 0;
	const more = h('button', { type: 'button', class: 'button small', onclick: append });
	function append() {
		list.append(...nets.slice(offset, offset + PAGE).map(row));
		offset = Math.min(offset + PAGE, nets.length);
		more.hidden = offset >= nets.length;
		more.textContent = `Show ${Math.min(PAGE, nets.length - offset)} more networks`;
	}
	append();
	const issues = nets.filter((n) => severity(n) < 2).length;
	return h('section', { class: 'panel dhcp' },
		h('h2', null, 'DHCP by network', h('span', { class: 'note' }, 'Requests in the 10 minutes before each AP report')),
		gap > 0 && h('p', { class: 'sub pad' }, `Partial results · ${plural(gap, 'AP')} not reporting`),
		issues > PAGE && h('div', { class: 'banner warn' }, `${plural(issues, 'network')} with unanswered requests or competing replies`),
		h('div', { class: 'dhcp-head dhcp-grid' }, head.map((s) => h('span', null, s))),
		list, nets.length > PAGE && h('div', { class: 'filters' }, more));
}
