// This manager, under Admin (0486): its releases (0183), its own health
// (0219), its backups of itself (0374) and its certificate (0375), for an
// admin at the Org. What is set of them is the Org's, as everything set is.

import { h } from '../dom.js';
import { get, schema } from '../api.js';
import { mayAt } from '../rights.js';
import { systemEditor, UPDATES, BACKUPS } from './system.js';
import { updatesPanel, managerPanel } from './updates.js';
import { backupsPanel } from './backups.js';
import { certificatePanel } from './certificate.js';

// seesManager says whether they have it: an admin at the Org.
export const seesManager = (ctx) => !!ctx.trees.locations.root && mayAt('locations', ctx.trees.locations.root, 'administer');

export async function managerSection(ctx) {
	const org = ctx.trees.locations.root;
	const [d, page] = await Promise.all([schema(), get(`/v1/trees/locations/nodes/${encodeURIComponent(org)}`)]);
	const box = h('div', { class: 'edit flush' });
	const edit = (sections, what, title) => h('button', { type: 'button', class: 'button small', title, onclick: () => {
		systemEditor(ctx, d, org, page.node.name, page.fields || {}, box, { sections, heading: `Edit ${what.toLowerCase()}`, what });
		box.scrollIntoView({ block: 'nearest' });
	} }, 'Edit…');
	const [health, backups, certificate] = await Promise.all([
		managerPanel(),
		backupsPanel(edit(BACKUPS, 'Backups', 'How often, how many are kept, and the passphrase they are sealed with')),
		certificatePanel(),
	]);
	return [box, updatesPanel(ctx, ctx.update, edit(UPDATES, 'Updates', 'Which releases, and whether and when they are installed by themselves')), health, backups, certificate];
}
