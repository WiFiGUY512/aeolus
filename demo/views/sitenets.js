// The networks that reach a place (0442, 0444): those of the profiles it
// uses, and a site's own. Its Networks tab draws them; adopting an AP into
// a site says them.

import { get } from '../api.js';

// networksAt reads the networks that reach a site: those of the profiles it
// uses, as each resolves them, with what the site, or one above it, sets of
// them laid over, unless the profile locks it; and its own, that no profile
// has, where it, or one above it, names its SSID (0442). What is set of a
// network that is neither reaches no AP, and is not drawn. Each keeps its
// profile's values, as profile, for what a site's would go back to.
export async function networksAt(page, home, canEdit) {
	const assigned = page.fields?.services?.value || [];
	const pages = await Promise.allSettled(assigned.map((sid) => get(`/v1/trees/services/nodes/${encodeURIComponent(sid)}`)));
	const folders = [];
	const nets = new Map();
	// The profiles that could not be read, and why (0443).
	const failed = [];
	pages.forEach((p, i) => {
		const sid = assigned[i];
		if (p.status !== 'fulfilled') {
			failed.push({ id: sid, why: p.reason?.message || String(p.reason) });
			return;
		}
		folders.push({ id: sid, canEdit: !!p.value.may?.includes('configure') });
		netsOf(sid, p.value, canEdit, home, nets);
	});
	for (const n of nets.values()) n.profile = { ...n.fields };
	const set = new Map();
	for (const [path, r] of Object.entries(page.fields || {})) {
		const m = path.match(/^network\.([^.]+)\.(.+)$/);
		if (!m) continue;
		if (!set.has(m[1])) set.set(m[1], {});
		set.get(m[1])[m[2]] = { ...r, tree: 'locations' };
	}
	for (const [nid, fields] of set) {
		let n = nets.get(nid);
		if (!n) {
			if (!fields.ssid) continue;
			// With a profile not read, one that looks the site's own may be
			// that profile's network, its SSID set here: it is left as it is
			// until the profile is read (0443).
			n = { id: nid, from: fields.ssid.from, site: true, uncertain: failed.length > 0, canEdit: canEdit && !failed.length, home, profile: {}, fields: {} };
			nets.set(nid, n);
		}
		for (const [k, r] of Object.entries(fields))
			if (!(n.fields[k]?.origin === 'locked' && !n.fields[k].tree)) n.fields[k] = r;
	}
	return { folders, nets: [...nets.values()], failed };
}

// netsOf adds to nets each network a services folder's page has, as its
// values there say, from that folder; one already from another folder is
// left as it is.
export function netsOf(sid, page, canEdit, home, nets = new Map()) {
	for (const [path, r] of Object.entries(page.fields || {})) {
		const m = path.match(/^network\.([^.]+)\.(.+)$/);
		if (!m) continue;
		if (!nets.has(m[1])) nets.set(m[1], { id: m[1], from: sid, canEdit, home, fields: {} });
		const n = nets.get(m[1]);
		if (n.from === sid) n.fields[m[2]] = r;
	}
	return nets;
}
