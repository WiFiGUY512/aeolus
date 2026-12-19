// The two Org lists (0445, 0452). A cursor belongs to one query.
// Each change starts an app render, so the existing generation check
// discards late results. An answer never changes the saved selection.
import { h } from '../dom.js';
import { get } from '../api.js';
import { leave } from '../leave.js';
import { redrawNow } from '../refresh.js';
import { bandName, plural } from '../format.js';

const PAGE = 60;
const choices = new Map();

export async function fleetList(of, node, band) {
	const aps = of === 'aps';
	const name = aps ? 'APs' : 'networks';
	const old = choices.get(of);
	const state = old?.node === node ? { ...old } : { node, q: '', sort: aps ? 'status' : 'clients', dir: aps ? 'asc' : 'desc', cursor: 0, detail: 0 };
	if (band !== state.band) state.cursor = 0;
	state.band = band;
	choices.set(of, state);
	const update = (change) => leave(() => {
		choices.set(of, { ...state, cursor: 0, ...change });
		redrawNow();
	});
	const { q, sort, dir, cursor, detail } = state;
	const params = new URLSearchParams({ of, node, q, sort, dir, cursor, hours: 24, limit: PAGE });
	if (aps) params.set('band', band);
	else params.set('detail', detail);
	const data = await get(`/v1/summary?${params}`).catch(() => null);
	if (!data?.counts) return { rows: [], reports: [], error: h('div', { class: 'banner warn', role: 'alert' },
		data?.warning || `Current ${aps ? 'AP' : 'network'} data could not be read.`, ' ',
		h('button', { type: 'button', class: 'button small', onclick: () => leave(() => redrawNow()) }, 'Retry')) };
	const { coverage: cov, counts } = data;
	const partial = cov.unheard + cov.failed > 0;
	const gaps = [cov.unheard && `${plural(cov.unheard, 'AP')} not reporting`, cov.failed && `${plural(cov.failed, 'AP')} unread`].filter(Boolean);
	const count = (n) => n == null ? '—' : partial && !n ? 'none seen' : `${partial ? 'at least ' : ''}${n.toLocaleString()}`;
	const total = aps ? data.matching : counts.matching;
	const pager = (what, start, next, size, move) => h('span', { role: 'group', 'aria-label': what + ' pages' },
		h('span', { class: 'note', role: 'status' }, size ? `${start + 1}–${Math.min(start + PAGE, size)} of ${size}` : 'No matches'), ' ',
		size > PAGE && [h('button', { type: 'button', class: 'button small', disabled: !start, onclick: () => move(Math.max(0, start - PAGE)) }, 'Previous'), ' ',
			h('button', { type: 'button', class: 'button small', disabled: !next, onclick: () => move(next) }, 'Next')]);
	const find = aps ? 'Find APs' : 'Find networks';
	const search = h('input', { type: 'search', size: 20, maxlength: 64, placeholder: aps ? 'AP, site or model' : 'SSID or network ID',
		'aria-label': find, value: q, 'data-kept': true });
	const submit = () => {
		const text = search.value.trim();
		if (new TextEncoder().encode(text).length > 64) {
			search.setCustomValidity('Shorten the search to 64 bytes or fewer.');
			search.reportValidity();
			return;
		}
		update({ q: text });
	};
	search.addEventListener('input', () => search.setCustomValidity(''));
	const filters = h('form', { class: 'filters', role: 'search', onsubmit: (e) => { e.preventDefault(); submit(); } },
		search, h('button', { type: 'submit', class: 'button small' }, 'Find'),
		q && h('button', { type: 'button', class: 'button small', onclick: () => update({ q: '' }) }, 'Clear'),
		pager(name, data.offset, data.next, total, (cursor) => update({ cursor })));
	const header = (label, key) => {
		if (!key) return h('th', null, label);
		const on = sort === key, asc = dir === 'asc';
		const pick = () => update({ sort: key, dir: (on ? !asc : ['name', 'ssid', 'status'].includes(key)) ? 'asc' : 'desc' });
		return h('th', { class: on ? 'sortable on' : 'sortable', tabindex: '0', 'aria-sort': on ? asc ? 'ascending' : 'descending' : 'none',
			onclick: pick, onkeydown: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); pick(); } } },
			label, on && h('span', { class: 'sortmark', 'aria-hidden': 'true' }, asc ? ' ↑' : ' ↓'));
	};
	const coverage = h('p', { class: 'sub pad' }, [
		aps ? `${counts.up} of ${cov.total} APs up` : `${plural(counts.networks, 'network')} across ${plural(cov.total, 'AP')}`,
		counts.clients == null ? 'Current clients unknown' : partial && !counts.clients ? 'No clients seen on reporting APs' : `${count(counts.clients)} clients now`, ...gaps,
	].join(' · '));
	const details = counts.details > PAGE && h('div', { class: 'filters' }, 'AP diagnostics below',
		pager('Diagnostics', data.detailOffset, data.detailNext, counts.details, (detail) => update({ cursor: data.offset, detail })));
	return { ...data, header, filters, coverageLine: coverage, count, details };
}

// The editable cards above describe this location. This table also
// includes networks assigned farther down the tree and observed SSIDs.
export function networkList(summary) {
	if (summary.error) return summary.error;
	const { header, count } = summary;
	return h('section', { class: 'panel orgnetworks' },
		h('h2', null, 'Wi-Fi across sites', h('span', { class: 'note' }, 'Configured APs and clients seen now')),
		summary.coverageLine, summary.filters,
		h('div', { class: 'widetable' }, h('table', { class: 'list' },
			h('tr', null, header('SSID', 'ssid'), header('Network ID'), header('Configured APs', 'configured'),
				header('APs with clients', 'active'), header('Clients', 'clients'), header('By band')),
			summary.rows.map((row) => h('tr', null, h('td', null, row.ssid || 'Unnamed'),
				h('td', { class: 'mono' }, row.network || '—'), h('td', null, String(row.configured)),
				h('td', null, count(row.active)), h('td', null, count(row.clients)),
				h('td', null, ['2g', '5g', '6g'].filter((b) => row.band?.[b]).map((b) => `${bandName(b)} ${count(row.band[b])}`).join(' · ') || '—'))))));
}
